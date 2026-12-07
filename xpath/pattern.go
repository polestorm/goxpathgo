package xpath

import "context"

// Pattern is one alternative of an XSLT 1.0 pattern (XSLT 1.0, section 5.2). A pattern with | compiles to
// several alternatives, each with its own default priority (5.5). A Pattern never changes and can be matched
// from several goroutines at once.
type Pattern struct {
	src string
	// root: wzorzec "/" albo ścieżka zaczynająca się od "/"
	root bool
	// anchor: id() albo key() na początku ścieżki (IdKeyPattern)
	anchor node
	// steps: kroki ścieżki od lewej; sep[i] == true, gdy przed krokiem i stoi // (w steps[0]: po anchor albo "/")
	steps []*step
	sep   []bool
	// positional[i][j]: czy predykat j kroku i zależy od pozycji (wtedy liczy się go na zbiorze rodzeństwa)
	positional [][]bool
	priority   float64
}

// String returns the text of the whole pattern the alternative comes from.
func (p *Pattern) String() string { return p.src }

// DefaultPriority returns the default priority of the alternative (XSLT 1.0, section 5.5): 0 for a name,
// -0.25 for prefix:*, -0.5 for another node test alone, 0.5 for everything else.
func (p *Pattern) DefaultPriority() float64 { return p.priority }

// CompilePattern compiles an XSLT 1.0 pattern into its alternatives, in the order they are written.
// A pattern is an expression of a restricted form: location paths with the child and attribute axes and //,
// optionally starting with id() or key() with literal arguments (key() comes from
// CompileOptions.Functions). Text that is an expression but not a pattern gives CodePattern.
func CompilePattern(pattern string, opts CompileOptions) ([]*Pattern, error) {
	n, err := parseExpr(pattern, &opts, true)
	if err != nil {
		return nil, err
	}
	// rozkład unii bez rekursji: drzewo jest lewostronne, alternatywy idą od lewej
	var alts []node
	for stack := []node{n}; len(stack) > 0; {
		x := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if u, ok := x.(*unionNode); ok {
			stack = append(stack, u.r, u.l)
			continue
		}
		alts = append(alts, x)
	}
	var out []*Pattern
	for _, a := range alts {
		p, err := toPattern(pattern, a)
		if err != nil {
			return nil, err
		}
		// dopasowanie schodzi rekursją po krokach, więc ich liczba podlega limitowi zagnieżdżenia
		if len(p.steps) > opts.maxDepth() {
			return nil, &Error{Code: CodeLimitExprDepth, Expr: pattern, Offset: -1, Message: "the pattern has too many steps"}
		}
		out = append(out, p)
	}
	return out, nil
}

// checkAnchor sprawdza IdKeyPattern: id(Literal) albo key(Literal, Literal).
func checkAnchor(src string, call *callNode) error {
	if call.name != "id" && call.name != "key" {
		return patternErr(src, "a pattern may start only with id() or key()")
	}
	for _, a := range call.args {
		if _, lit := a.(*literalNode); !lit {
			return patternErr(src, "id() and key() in a pattern take literal arguments")
		}
	}
	return nil
}

func patternErr(src, msg string) error {
	return &Error{Code: CodePattern, Expr: src, Offset: -1, Message: msg}
}

func toPattern(src string, n node) (*Pattern, error) {
	p := &Pattern{src: src}
	var steps []*step
	switch x := n.(type) {
	case *pathNode:
		switch x.start {
		case startRoot:
			p.root = true
		case startFilter:
			call, ok := x.filter.(*callNode)
			if !ok {
				return nil, patternErr(src, "a pattern may start only with id() or key()")
			}
			if err := checkAnchor(src, call); err != nil {
				return nil, err
			}
			p.anchor = call
		}
		steps = x.steps
	case *callNode:
		if err := checkAnchor(src, x); err != nil {
			return nil, err
		}
		p.anchor = x
	default:
		return nil, patternErr(src, "not a pattern")
	}
	// // zapisany jako krok descendant-or-self::node() zamieniamy na znacznik przy następnym kroku
	pendingDesc := false
	for i, s := range steps {
		isDesc := s.axis == axisDescendantOrSelf && s.test.kind == testNode && len(s.preds) == 0
		if isDesc && i+1 < len(steps) {
			pendingDesc = true
			continue
		}
		if s.axis != axisChild && s.axis != axisAttribute {
			return nil, patternErr(src, "a pattern may use only the child and attribute axes")
		}
		p.steps = append(p.steps, s)
		p.sep = append(p.sep, pendingDesc)
		pendingDesc = false
		pos := make([]bool, len(s.preds))
		for j, pr := range s.preds {
			pos[j] = isPositional(pr)
		}
		p.positional = append(p.positional, pos)
	}
	p.priority = defaultPriority(p)
	return p, nil
}

// defaultPriority według XSLT 1.0, 5.5.
func defaultPriority(p *Pattern) float64 {
	if p.root || p.anchor != nil || len(p.steps) != 1 || p.sep[0] || len(p.steps[0].preds) > 0 {
		return 0.5
	}
	switch t := p.steps[0].test; t.kind {
	case testName:
		return 0
	case testPI:
		if t.hasTarget {
			return 0
		}
		return -0.5
	case testNamespace:
		return -0.25
	}
	return -0.5
}

// isPositional mówi, czy wynik predykatu może zależeć od pozycji węzła: wynik liczbowy (porównywany z pozycją)
// albo użycie position()/last() poza zagnieżdżonymi predykatami. Funkcja wywołującego liczy się jako zależna.
func isPositional(n node) bool {
	switch x := n.(type) {
	case *numberNode, *negNode, *varNode:
		return true
	case *literalNode, *pathNode, *unionNode, *filterNode:
		return false
	case *binaryNode:
		switch x.op {
		case "+", "-", "*", "div", "mod":
			return true
		}
		return usesPosition(x.l) || usesPosition(x.r)
	case *callNode:
		if !x.f.core {
			return true
		}
		switch x.name {
		case "position", "last", "count", "sum", "number", "string-length", "floor", "ceiling", "round":
			return true
		case "not", "boolean", "true", "false", "contains", "starts-with", "lang",
			"string", "concat", "substring", "substring-before", "substring-after", "normalize-space",
			"translate", "local-name", "name", "namespace-uri":
			for _, a := range x.args {
				if usesPosition(a) {
					return true
				}
			}
			return false
		}
		return true
	}
	return true
}

// usesPosition: czy wyrażenie może zależeć od pozycji albo rozmiaru kontekstu predykatu: woła position() albo
// last(), albo funkcję wywołującego (która dostaje kontekst), poza zagnieżdżonymi predykatami.
func usesPosition(n node) bool {
	switch x := n.(type) {
	case *callNode:
		if !x.f.core || x.name == "position" || x.name == "last" {
			return true
		}
		for _, a := range x.args {
			if usesPosition(a) {
				return true
			}
		}
	case *binaryNode:
		return usesPosition(x.l) || usesPosition(x.r)
	case *negNode:
		return usesPosition(x.e)
	case *unionNode:
		return usesPosition(x.l) || usesPosition(x.r)
	case *filterNode:
		return usesPosition(x.e)
	case *pathNode:
		if x.start == startFilter {
			return usesPosition(x.filter)
		}
	}
	return false
}

// Matches reports whether the node matches the alternative: whether there is a context from which the
// pattern, evaluated as an expression, selects the node (XSLT 1.0, section 5.2). opts gives the variables
// and limits for the predicates and for id() and key(); its Position and Size are not used. ctx is checked
// as in Evaluate.
func (p *Pattern) Matches(ctx context.Context, n *Node, opts EvalOptions) (bool, error) {
	if n == nil {
		return false, &Error{Code: CodeUsage, Expr: p.src, Offset: -1, Message: "Matches needs a node"}
	}
	r, err := newRun(ctx, &opts)
	if err != nil {
		return false, withExpr(err, p.src)
	}
	var ok bool
	switch {
	case len(p.steps) > 0:
		ok, err = p.matchStep(r, len(p.steps)-1, n)
	case p.anchor != nil:
		ok, err = p.inAnchor(r, n)
	default:
		ok = n.kind == KindRoot // "/"
	}
	if err != nil {
		return false, withExpr(err, p.src)
	}
	return ok, nil
}

func (p *Pattern) inAnchor(r *run, n *Node) (bool, error) {
	v, err := p.anchor.eval(&Context{node: n, pos: 1, size: 1, r: r})
	if err != nil {
		return false, err
	}
	ns, _ := v.(NodeSet)
	for _, x := range ns {
		if x == n {
			return true, nil
		}
	}
	return false, nil
}

func (p *Pattern) matchStep(r *run, i int, n *Node) (bool, error) {
	if err := r.tick(1); err != nil {
		return false, err
	}
	s := p.steps[i]
	if n.parent == nil {
		return false, nil
	}
	if s.axis == axisAttribute {
		if n.kind != KindAttribute || !s.test.matches(n, KindAttribute) {
			return false, nil
		}
	} else {
		if n.kind == KindAttribute || n.kind == KindNamespace || !s.test.matches(n, KindElement) {
			return false, nil
		}
	}
	if len(s.preds) > 0 {
		ok, err := p.predicatesHold(r, i, n)
		if err != nil || !ok {
			return false, err
		}
	}
	parent := n.parent
	if i == 0 {
		switch {
		case p.root && !p.sep[0]:
			return parent.kind == KindRoot, nil
		case p.anchor != nil && !p.sep[0]:
			return p.inAnchor(r, parent)
		case p.anchor != nil:
			for a := parent; a != nil; a = a.parent {
				if ok, err := p.inAnchor(r, a); err != nil || ok {
					return ok, err
				}
			}
			return false, nil
		}
		return true, nil // ścieżka względna albo "//"
	}
	if !p.sep[i] {
		return p.matchStep(r, i-1, parent)
	}
	for a := parent; a != nil; a = a.parent {
		ok, err := p.matchStep(r, i-1, a)
		if err != nil || ok {
			return ok, err
		}
	}
	return false, nil
}

// predicatesHold liczy predykaty kroku tak, jak przy wyborze węzła osią z rodzica (XSLT 5.2: węzeł pasuje, gdy
// należy do wyniku wzorca dla jakiegoś kontekstu).
func (p *Pattern) predicatesHold(r *run, i int, n *Node) (bool, error) {
	s := p.steps[i]
	anyPositional := false
	for _, b := range p.positional[i] {
		anyPositional = anyPositional || b
	}
	if !anyPositional {
		c := &Context{node: n, pos: 1, size: 1, r: r}
		for _, pr := range s.preds {
			v, err := pr.eval(c)
			if err != nil {
				return false, err
			}
			if !ToBool(v) {
				return false, nil
			}
		}
		return true, r.tick(len(s.preds))
	}
	// [k] na osi child: pozycja to liczba pasujących poprzednich braci plus jeden, bez zbierania rodzeństwa
	if num, ok := s.preds[0].(*numberNode); ok && len(s.preds) == 1 && s.axis == axisChild {
		pos, visited := 1.0, 1
		for x := n.PrevSibling(); x != nil && pos <= num.v; x = x.PrevSibling() {
			visited++
			if s.test.matches(x, KindElement) {
				pos++
			}
		}
		return pos == num.v, r.tick(visited)
	}
	w := walker{r: r, test: s.test, principal: s.axis.principal()}
	if err := s.apply(&Context{node: n.parent, pos: 1, size: 1, r: r}, &w, n.parent); err != nil {
		return false, err
	}
	for _, x := range w.out {
		if x == n {
			return true, nil
		}
	}
	return false, nil
}
