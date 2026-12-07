package xpath

import (
	"slices"
	"strconv"
	"strings"
)

// DefaultMaxExprDepth is the default limit on the nesting of an expression. It protects the stacks of
// the compiler and of the evaluator (docs/adr/0004-limits-from-budget.md).
const DefaultMaxExprDepth = 256

// NamespaceResolver gives the namespace bound to a prefix used in an expression. A Namespaces map is one;
// so are a *Node (the scope of an element of a document, as XSLT needs) and the nodes and scopes of goxmlgo.
type NamespaceResolver interface {
	LookupNamespace(prefix string) (uri string, ok bool)
}

// Namespaces is a NamespaceResolver made of a map from prefix to namespace name.
type Namespaces map[string]string

// LookupNamespace returns the namespace name of prefix.
func (m Namespaces) LookupNamespace(prefix string) (string, bool) {
	uri, ok := m[prefix]
	return uri, ok
}

// Name is an expanded name: a namespace name (empty for none) and a local part. Functions and variables of
// the caller are found by it, whatever prefix the expression uses.
type Name struct {
	// Space is the namespace name; empty for a name in no namespace.
	Space string
	// Local is the local part of the name.
	Local string
}

// String returns the name as {space}local, or local when there is no namespace.
func (n Name) String() string {
	if n.Space == "" {
		return n.Local
	}
	return "{" + n.Space + "}" + n.Local
}

// CompileOptions are the static context of an expression (XPath 1.0, section 1). The zero value is the
// default: no prefixes except xml, only the core function library.
type CompileOptions struct {
	// Namespaces binds the prefixes used in the expression. The prefix xml is always bound. A name without
	// a prefix is in no namespace: XPath 1.0 has no default namespace for names in expressions.
	Namespaces NamespaceResolver
	// Functions are functions in addition to the 27 of the core library (XPath 1.0, section 4), by expanded
	// name. A function without a namespace cannot replace a core function of the same name. The expression
	// keeps the Function values it calls; the map itself is not kept.
	Functions map[Name]*Function
	// MaxDepth limits the nesting of the expression: of parentheses, predicates and function arguments, and
	// the length of a chain of operators. Zero or a negative value means DefaultMaxExprDepth. Exceeding it is
	// CodeLimitExprDepth.
	MaxDepth int
}

func (o *CompileOptions) maxDepth() int {
	if o.MaxDepth <= 0 {
		return DefaultMaxExprDepth
	}
	return o.MaxDepth
}

// Expr is a compiled expression. It never changes, so one Expr can be evaluated from several goroutines at
// once.
type Expr struct {
	src  string
	root node
}

// String returns the text the expression was compiled from.
func (e *Expr) String() string { return e.src }

type parser struct {
	src   string
	toks  []token
	i     int
	opts  *CompileOptions
	depth int
	max   int
	// pattern: kompilujemy wzorzec; nest: zagnieżdżenie w predykatach, argumentach i nawiasach. Ścieżka na
	// wierzchu wzorca zostaje dosłowna, bo wzorzec rozpoznaje w niej znacznik //.
	pattern bool
	nest    int
}

// Compile compiles an XPath 1.0 expression. Syntax errors, unknown functions and prefixes and a wrong number
// of arguments are found here, with the offset in the expression.
func Compile(expr string, opts CompileOptions) (*Expr, error) {
	n, err := parseExpr(expr, &opts, false)
	if err != nil {
		return nil, err
	}
	return &Expr{src: expr, root: n}, nil
}

func parseExpr(src string, opts *CompileOptions, pattern bool) (node, error) {
	toks, err := lex(src)
	if err != nil {
		return nil, err
	}
	p := &parser{src: src, toks: toks, opts: opts, max: opts.maxDepth(), pattern: pattern}
	n, err := p.orExpr()
	if err != nil {
		return nil, err
	}
	if p.peek().kind != tEOF {
		return nil, p.errHere("unexpected " + describe(p.peek()))
	}
	// zagnieżdżenie nawiasów ograniczył parser; tu wysokość drzewa, od której zależy głębokość rekursji
	// wartościowania (łańcuch operatorów daje drzewo lewostronne bez rekursji parsera)
	if exprHeight(n) > p.max {
		return nil, p.depthErr(0)
	}
	return n, nil
}

func (p *parser) depthErr(pos int) error {
	return &Error{Code: CodeLimitExprDepth, Expr: p.src, Offset: pos,
		Message: "the expression is nested deeper than " + strconv.Itoa(p.max)}
}

// enter liczy zagnieżdżenie rekursji parsera; każde wejście ma parę w leave.
func (p *parser) enter() error {
	p.depth++
	if p.depth > p.max {
		return p.depthErr(p.peek().pos)
	}
	return nil
}

func (p *parser) leave() { p.depth-- }

// exprHeight liczy wysokość drzewa wyrażenia bez rekursji (drzewo może być bardzo głębokie).
func exprHeight(root node) int {
	type item struct {
		n node
		h int
	}
	stack := []item{{root, 1}}
	height := 0
	for len(stack) > 0 {
		it := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		height = max(height, it.h)
		push := func(n node) { stack = append(stack, item{n, it.h + 1}) }
		switch x := it.n.(type) {
		case *negNode:
			push(x.e)
		case *binaryNode:
			push(x.l)
			push(x.r)
		case *unionNode:
			push(x.l)
			push(x.r)
		case *filterNode:
			push(x.e)
			for _, pr := range x.preds {
				push(pr)
			}
		case *pathNode:
			if x.filter != nil {
				push(x.filter)
			}
			for _, s := range x.steps {
				for _, pr := range s.preds {
					push(pr)
				}
			}
		case *callNode:
			for _, a := range x.args {
				push(a)
			}
		}
	}
	return height
}

func describe(t token) string {
	if t.kind == tEOF {
		return "end of expression"
	}
	if t.kind == tLiteral {
		return "literal " + strconv.Quote(t.text)
	}
	return strconv.Quote(t.text)
}

func (p *parser) peek() token { return p.toks[p.i] }
func (p *parser) next() token {
	t := p.toks[p.i]
	if t.kind != tEOF {
		p.i++
	}
	return t
}
func (p *parser) isOp(op string) bool {
	t := p.peek()
	return t.kind == tOperator && t.text == op
}
func (p *parser) errHere(msg string) error { return syntaxErr(p.src, p.peek().pos, msg) }

func (p *parser) expect(k tokKind, what string) error {
	if p.peek().kind != k {
		return p.errHere(what + " expected, found " + describe(p.peek()))
	}
	p.next()
	return nil
}

func (p *parser) binary(sub func() (node, error), ops ...string) (node, error) {
	l, err := sub()
	if err != nil {
		return nil, err
	}
	for {
		t := p.peek()
		matched := ""
		if t.kind == tOperator {
			for _, op := range ops {
				if t.text == op {
					matched = op
				}
			}
		}
		if matched == "" {
			return l, nil
		}
		p.next()
		r, err := sub()
		if err != nil {
			return nil, err
		}
		l = &binaryNode{op: matched, l: l, r: r}
	}
}

func (p *parser) orExpr() (node, error) {
	if err := p.enter(); err != nil {
		return nil, err
	}
	defer p.leave()
	return p.binary(p.andExpr, "or")
}

func (p *parser) andExpr() (node, error) { return p.binary(p.eqExpr, "and") }
func (p *parser) eqExpr() (node, error)  { return p.binary(p.relExpr, "=", "!=") }
func (p *parser) relExpr() (node, error) { return p.binary(p.addExpr, "<", ">", "<=", ">=") }
func (p *parser) addExpr() (node, error) { return p.binary(p.mulExpr, "+", "-") }
func (p *parser) mulExpr() (node, error) { return p.binary(p.unaryExpr, "*", "div", "mod") }

func (p *parser) unaryExpr() (node, error) {
	if p.isOp("-") {
		if err := p.enter(); err != nil {
			return nil, err
		}
		defer p.leave()
		p.next()
		e, err := p.unaryExpr()
		if err != nil {
			return nil, err
		}
		return &negNode{e: e}, nil
	}
	return p.unionExpr()
}

func (p *parser) unionExpr() (node, error) {
	l, err := p.pathExpr()
	if err != nil {
		return nil, err
	}
	for p.isOp("|") {
		p.next()
		r, err := p.pathExpr()
		if err != nil {
			return nil, err
		}
		l = &unionNode{l: l, r: r}
	}
	return l, nil
}

func (p *parser) pathExpr() (node, error) {
	n, err := p.rawPathExpr()
	if path, ok := n.(*pathNode); ok && err == nil && (!p.pattern || p.nest > 0) {
		path.steps = fuseDescendant(path.steps)
	}
	return n, err
}

// fuseDescendant zamienia parę kroków descendant-or-self::node()/child::T, czyli zapis //T, na jeden krok
// descendant::T. Zbiór jest ten sam (dzieci wszystkich potomków i samego węzła to wszyscy potomkowie), a nie
// powstaje zbiór pośredni ze wszystkimi węzłami. Krok z predykatem, którego wynik może zależeć od pozycji
// (isPositional), zostaje, bo pozycja liczy się wśród dzieci jednego rodzica; predykaty niezależne od pozycji
// (//item[@id = 'x']) przechodzą na nowy krok.
func fuseDescendant(steps []*step) []*step {
	out := steps[:0]
	for i := 0; i < len(steps); i++ {
		s := steps[i]
		if i+1 < len(steps) && s.axis == axisDescendantOrSelf && s.test.kind == testNode && len(s.preds) == 0 {
			if next := steps[i+1]; next.axis == axisChild && !slices.ContainsFunc(next.preds, isPositional) {
				out = append(out, &step{axis: axisDescendant, test: next.test, preds: next.preds})
				i++
				continue
			}
		}
		out = append(out, s)
	}
	return out
}

func (p *parser) rawPathExpr() (node, error) {
	switch p.peek().kind {
	case tVarRef, tLParen, tLiteral, tNumber, tFuncName:
		f, err := p.filterExpr()
		if err != nil {
			return nil, err
		}
		if p.isOp("/") || p.isOp("//") {
			path := &pathNode{start: startFilter, filter: f}
			if err := p.relativePath(path); err != nil {
				return nil, err
			}
			return path, nil
		}
		return f, nil
	}
	return p.locationPath()
}

func (p *parser) filterExpr() (node, error) {
	prim, err := p.primary()
	if err != nil {
		return nil, err
	}
	var preds []node
	for p.peek().kind == tLBracket {
		pr, err := p.predicate()
		if err != nil {
			return nil, err
		}
		preds = append(preds, pr)
	}
	if len(preds) == 0 {
		return prim, nil
	}
	return &filterNode{e: prim, preds: preds}, nil
}

func (p *parser) primary() (node, error) {
	t := p.next()
	switch t.kind {
	case tVarRef:
		space, local, err := p.resolveQName(t.text, t.pos)
		if err != nil {
			return nil, err
		}
		return &varNode{space: space, local: local, name: t.text}, nil
	case tLParen:
		p.nest++
		e, err := p.orExpr()
		p.nest--
		if err != nil {
			return nil, err
		}
		if err := p.expect(tRParen, "')'"); err != nil {
			return nil, err
		}
		return e, nil
	case tLiteral:
		return &literalNode{v: t.text}, nil
	case tNumber:
		f, _ := strconv.ParseFloat(t.text, 64)
		return &numberNode{v: f}, nil
	case tFuncName:
		return p.funcCall(t)
	}
	return nil, syntaxErr(p.src, t.pos, "expression expected, found "+describe(t))
}

func (p *parser) funcCall(t token) (node, error) {
	if err := p.expect(tLParen, "'('"); err != nil {
		return nil, err
	}
	var args []node
	p.nest++
	defer func() { p.nest-- }()
	if p.peek().kind != tRParen {
		for {
			a, err := p.orExpr()
			if err != nil {
				return nil, err
			}
			args = append(args, a)
			if p.peek().kind != tComma {
				break
			}
			p.next()
		}
	}
	if err := p.expect(tRParen, "')' or ','"); err != nil {
		return nil, err
	}
	space, local, err := p.resolveQName(t.text, t.pos)
	if err != nil {
		return nil, err
	}
	var f *Function
	if space == "" {
		f = coreFuncs[local]
	}
	if f == nil {
		f = p.opts.Functions[Name{space, local}]
	}
	if f != nil && f.Call == nil {
		f = nil
	}
	if f == nil {
		return nil, &Error{Code: CodeUnknownFunction, Expr: p.src, Offset: t.pos, Message: "unknown function " + t.text + "()"}
	}
	if len(args) < f.MinArgs || (f.MaxArgs >= 0 && len(args) > f.MaxArgs) {
		return nil, &Error{Code: CodeArity, Expr: p.src, Offset: t.pos,
			Message: t.text + "() takes " + arity(f) + " arguments, got " + strconv.Itoa(len(args))}
	}
	return &callNode{name: t.text, f: f, args: args}, nil
}

func arity(f *Function) string {
	switch {
	case f.MaxArgs < 0:
		return "at least " + strconv.Itoa(f.MinArgs)
	case f.MinArgs == f.MaxArgs:
		return strconv.Itoa(f.MinArgs)
	}
	return strconv.Itoa(f.MinArgs) + " to " + strconv.Itoa(f.MaxArgs)
}

func (p *parser) resolveQName(qn string, pos int) (space, local string, err error) {
	prefix, loc, ok := strings.Cut(qn, ":")
	if !ok {
		return "", qn, nil
	}
	if prefix == "xml" {
		return NamespaceXML, loc, nil
	}
	if p.opts.Namespaces != nil {
		if uri, ok := p.opts.Namespaces.LookupNamespace(prefix); ok && uri != "" {
			return uri, loc, nil
		}
	}
	return "", "", &Error{Code: CodeUnknownPrefix, Expr: p.src, Offset: pos, Message: "undeclared namespace prefix " + strconv.Quote(prefix)}
}

func (p *parser) predicate() (node, error) {
	p.next() // [
	p.nest++
	e, err := p.orExpr()
	p.nest--
	if err != nil {
		return nil, err
	}
	if err := p.expect(tRBracket, "']'"); err != nil {
		return nil, err
	}
	return e, nil
}

func (p *parser) locationPath() (node, error) {
	path := &pathNode{start: startContext}
	if p.isOp("/") {
		p.next()
		path.start = startRoot
		// samo "/" albo "/" z dalszą ścieżką
		switch p.peek().kind {
		case tNameTest, tNodeType, tAxisName, tAt, tDot, tDotDot:
		default:
			return path, nil
		}
		if err := p.steps(path); err != nil {
			return nil, err
		}
		return path, nil
	}
	if p.isOp("//") {
		p.next()
		path.start = startRoot
		path.steps = append(path.steps, descendantOrSelfStep())
	}
	if err := p.steps(path); err != nil {
		return nil, err
	}
	return path, nil
}

// relativePath czyta "/" albo "//" i ścieżkę względną po wyrażeniu filtrującym.
func (p *parser) relativePath(path *pathNode) error {
	if p.isOp("//") {
		path.steps = append(path.steps, descendantOrSelfStep())
	}
	p.next()
	return p.steps(path)
}

func descendantOrSelfStep() *step {
	return &step{axis: axisDescendantOrSelf, test: nodeTest{kind: testNode}}
}

func (p *parser) steps(path *pathNode) error {
	for {
		s, err := p.step()
		if err != nil {
			return err
		}
		path.steps = append(path.steps, s)
		switch {
		case p.isOp("/"):
			p.next()
		case p.isOp("//"):
			p.next()
			path.steps = append(path.steps, descendantOrSelfStep())
		default:
			return nil
		}
	}
}

func (p *parser) step() (*step, error) {
	t := p.peek()
	switch t.kind {
	case tDot:
		p.next()
		return &step{axis: axisSelf, test: nodeTest{kind: testNode}}, nil
	case tDotDot:
		p.next()
		return &step{axis: axisParent, test: nodeTest{kind: testNode}}, nil
	}
	s := &step{axis: axisChild}
	switch t.kind {
	case tAt:
		p.next()
		s.axis = axisAttribute
	case tAxisName:
		p.next()
		s.axis = axisByName[t.text]
		if s.axis == 0 {
			return nil, syntaxErr(p.src, t.pos, "unknown axis "+t.text)
		}
		if err := p.expect(tColonColon, "'::'"); err != nil {
			return nil, err
		}
	}
	if err := p.nodeTest(s); err != nil {
		return nil, err
	}
	for p.peek().kind == tLBracket {
		pr, err := p.predicate()
		if err != nil {
			return nil, err
		}
		s.preds = append(s.preds, pr)
	}
	return s, nil
}

func (p *parser) nodeTest(s *step) error {
	t := p.next()
	switch t.kind {
	case tNameTest:
		switch {
		case t.text == "*":
			s.test = nodeTest{kind: testAny}
		case strings.HasSuffix(t.text, ":*"):
			space, _, err := p.resolveQName(strings.TrimSuffix(t.text, "*")+"x", t.pos)
			if err != nil {
				return err
			}
			s.test = nodeTest{kind: testNamespace, space: space}
		default:
			space, local, err := p.resolveQName(t.text, t.pos)
			if err != nil {
				return err
			}
			s.test = nodeTest{kind: testName, space: space, local: local}
		}
		return nil
	case tNodeType:
		if err := p.expect(tLParen, "'('"); err != nil {
			return err
		}
		switch t.text {
		case "node":
			s.test = nodeTest{kind: testNode}
		case "text":
			s.test = nodeTest{kind: testText}
		case "comment":
			s.test = nodeTest{kind: testComment}
		case "processing-instruction":
			s.test = nodeTest{kind: testPI}
			if p.peek().kind == tLiteral {
				s.test.local = p.next().text
				s.test.hasTarget = true
			}
		}
		return p.expect(tRParen, "')'")
	}
	return syntaxErr(p.src, t.pos, "node test expected, found "+describe(t))
}
