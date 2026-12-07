package xpath

import (
	"context"
	"math"
	"strconv"
	"strings"
)

// Default limits of one evaluation. They are set from a budget of about one second and 64 MB for one
// evaluation, measured on hostile expressions (docs/adr/0004-limits-from-budget.md).
const (
	// DefaultMaxSteps is the default limit on the steps of one evaluation.
	DefaultMaxSteps = 20_000_000
	// DefaultMaxNodeSet is the default limit on the number of nodes in one node-set.
	DefaultMaxNodeSet = 1_000_000
	// DefaultMaxStringLength is the default limit on the length of a string built by an expression, in bytes.
	DefaultMaxStringLength = 16 << 20
)

// Variables gives the values of the variables an expression refers to (XPath 1.0, section 1).
type Variables interface {
	// Variable returns the value of the variable with the expanded name; ok is false when there is no such
	// variable in scope, which the expression reports as CodeUnknownVariable. An error stops the evaluation
	// and is returned wrapped in an *Error with the code CodeVariable.
	Variable(name Name) (v Value, ok bool, err error)
}

// VariableMap is Variables made of a map from expanded name to value.
type VariableMap map[Name]Value

// Variable returns the value of name.
func (m VariableMap) Variable(name Name) (Value, bool, error) {
	v, ok := m[name]
	return v, ok, nil
}

// EvalOptions are the part of the context of an evaluation that comes from the caller (XPath 1.0,
// section 1), and its limits. The zero value is the default: no variables, context position and size 1.
type EvalOptions struct {
	// Variables are the variable bindings; nil means there are none. Functions of the caller get the same
	// value back from Context.Variables, so it can carry what they need for this evaluation.
	Variables Variables
	// Position and Size are the context position and the context size, what position() and last() return for
	// the context node. Zero means 1.
	Position, Size int
	// MaxSteps limits the work of the evaluation, counted in steps: a node visited on an axis, a predicate
	// applied to a node, a function called, a pair of nodes compared, and every 8 bytes of a string that the
	// expression reads or builds. Zero or a negative value means DefaultMaxSteps. Exceeding it is CodeLimitSteps.
	MaxSteps int
	// MaxNodeSet limits the number of nodes in any node-set the evaluation makes. Zero or a negative value
	// means DefaultMaxNodeSet. Exceeding it is CodeLimitNodeSet.
	MaxNodeSet int
	// MaxStringLength limits the length, in bytes, of a string made by concat(), the one core function whose
	// result can be longer than its arguments and the document. Zero or a negative value means
	// DefaultMaxStringLength. Exceeding it is CodeLimitString.
	MaxStringLength int
}

// run to stan jednego wartościowania: kontekst, zmienne, limity i licznik kroków.
type run struct {
	ctx        context.Context
	vars       Variables
	steps      int
	check      int // liczba kroków, przy której trzeba znów sprawdzić limit i kontekst
	maxSteps   int
	maxNodeSet int
	maxString  int
}

// checkInterval: co tyle kroków sprawdzamy, czy kontekst nie został anulowany.
const checkInterval = 4096

func newRun(ctx context.Context, opts *EvalOptions) (*run, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	r := &run{ctx: ctx, vars: opts.Variables, maxSteps: opts.MaxSteps, maxNodeSet: opts.MaxNodeSet, maxString: opts.MaxStringLength}
	if r.maxSteps <= 0 {
		r.maxSteps = DefaultMaxSteps
	}
	if r.maxNodeSet <= 0 {
		r.maxNodeSet = DefaultMaxNodeSet
	}
	if r.maxString <= 0 {
		r.maxString = DefaultMaxStringLength
	}
	r.check = min(checkInterval, r.maxSteps+1)
	if err := ctx.Err(); err != nil {
		return nil, canceledErr(err)
	}
	return r, nil
}

func canceledErr(err error) *Error {
	return &Error{Code: CodeCanceled, Offset: -1, Message: "the evaluation was stopped: " + err.Error(), Err: err}
}

// tick dolicza n kroków; co checkInterval kroków sprawdza limit i kontekst.
func (r *run) tick(n int) error {
	r.steps += n
	if r.steps < r.check {
		return nil
	}
	if r.steps > r.maxSteps {
		return evalErr(CodeLimitSteps, "the evaluation took more than "+strconv.Itoa(r.maxSteps)+" steps")
	}
	if err := r.ctx.Err(); err != nil {
		return canceledErr(err)
	}
	r.check = min(r.steps+checkInterval, r.maxSteps+1)
	return nil
}

// bytesPerStep: tyle bajtów napisu, który wyrażenie czyta albo buduje, liczy się jako jeden krok. Bez tego
// czas kroku rósłby z długością tekstu w dokumencie (pomiar: docs/testing.md, ADR 0004).
const bytesPerStep = 8

// textCost to liczba kroków za napis o długości n bajtów.
func textCost(n int) int { return n / bytesPerStep }

// stringValue to wartość tekstowa węzła z doliczeniem odwiedzonych potomków i długości napisu do kroków.
func (r *run) stringValue(n *Node) (string, error) {
	if n.kind != KindRoot && n.kind != KindElement {
		if len(n.value) < bytesPerStep {
			return n.value, nil
		}
		return n.value, r.tick(textCost(len(n.value)))
	}
	if len(n.children) == 1 && n.children[0].kind == KindText {
		s := n.children[0].value
		return s, r.tick(1 + textCost(len(s)))
	}
	var b strings.Builder
	visited := 1
	n.appendText(&b, &visited)
	return b.String(), r.tick(visited + textCost(b.Len()))
}

// toString to ToString z doliczeniem kroków.
func (r *run) toString(v Value) (string, error) {
	switch x := v.(type) {
	case NodeSet:
		if len(x) == 0 {
			return "", nil
		}
		return r.stringValue(x[0])
	case string:
		if len(x) < bytesPerStep {
			return x, nil
		}
		return x, r.tick(textCost(len(x)))
	}
	return ToString(v), nil
}

func (r *run) toNumber(v Value) (float64, error) {
	switch x := v.(type) {
	case NodeSet:
		s, err := r.toString(x)
		return StringToNumber(s), err
	case string:
		return StringToNumber(x), r.tick(textCost(len(x)))
	}
	return ToNumber(v), nil
}

// Context is the context of an evaluation as a Function sees it (XPath 1.0, section 1): the context node,
// position and size, and what the caller of Evaluate passed in. It is valid only during the call.
type Context struct {
	node      *Node
	pos, size int
	r         *run
}

// Node returns the context node.
func (c *Context) Node() *Node { return c.node }

// Position returns the context position, what position() gives.
func (c *Context) Position() int { return c.pos }

// Size returns the context size, what last() gives.
func (c *Context) Size() int { return c.size }

// Variables returns EvalOptions.Variables of the evaluation. A caller that needs its own state in its
// functions (XSLT: the current node, the transformation) passes a type of its own there and asserts it here.
func (c *Context) Variables() Variables { return c.r.vars }

// Context returns the context.Context of the evaluation, for functions that do work of their own.
func (c *Context) Context() context.Context { return c.r.ctx }

// Evaluate evaluates the expression with n as the context node and returns a NodeSet, string, float64 or
// bool. ctx is checked while the expression runs: when it is canceled the evaluation stops with
// CodeCanceled. Every error is an *Error.
func (e *Expr) Evaluate(ctx context.Context, n *Node, opts EvalOptions) (Value, error) {
	if n == nil {
		return nil, &Error{Code: CodeUsage, Expr: e.src, Offset: -1, Message: "Evaluate needs a context node"}
	}
	r, err := newRun(ctx, &opts)
	if err != nil {
		return nil, withExpr(err, e.src)
	}
	c := &Context{node: n, pos: max(opts.Position, 1), size: max(opts.Size, 1), r: r}
	v, err := e.root.eval(c)
	if err != nil {
		return nil, withExpr(err, e.src)
	}
	return v, nil
}

// withExpr dopisuje tekst wyrażenia do błędu wartościowania (błędy powstają w głębi bez niego).
func withExpr(err error, src string) error {
	if xe, ok := err.(*Error); ok && xe.Expr == "" {
		xe.Expr = src
	}
	return err
}

type node interface {
	eval(c *Context) (Value, error)
}

type literalNode struct{ v string }
type numberNode struct{ v float64 }

func (n *literalNode) eval(*Context) (Value, error) { return n.v, nil }
func (n *numberNode) eval(*Context) (Value, error)  { return n.v, nil }

type varNode struct{ space, local, name string }

func (n *varNode) eval(c *Context) (Value, error) {
	if c.r.vars != nil {
		v, ok, err := c.r.vars.Variable(Name{n.space, n.local})
		if err != nil {
			return nil, &Error{Code: CodeVariable, Offset: -1, Message: "variable $" + n.name + ": " + err.Error(), Err: err}
		}
		if ok {
			if !validValue(v) {
				return nil, evalErr(CodeValue, "variable $"+n.name+" has a value that is not a node-set, string, number or boolean")
			}
			return v, nil
		}
	}
	return nil, evalErr(CodeUnknownVariable, "variable $"+n.name+" is not in scope")
}

type negNode struct{ e node }

func (n *negNode) eval(c *Context) (Value, error) {
	v, err := n.e.eval(c)
	if err != nil {
		return nil, err
	}
	f, err := c.r.toNumber(v)
	return -f, err
}

type binaryNode struct {
	op   string
	l, r node
}

func (n *binaryNode) eval(c *Context) (Value, error) {
	l, err := n.l.eval(c)
	if err != nil {
		return nil, err
	}
	switch n.op {
	case "or":
		if ToBool(l) {
			return true, nil
		}
		r, err := n.r.eval(c)
		if err != nil {
			return nil, err
		}
		return ToBool(r), nil
	case "and":
		if !ToBool(l) {
			return false, nil
		}
		r, err := n.r.eval(c)
		if err != nil {
			return nil, err
		}
		return ToBool(r), nil
	}
	r, err := n.r.eval(c)
	if err != nil {
		return nil, err
	}
	switch n.op {
	case "=", "!=", "<", ">", "<=", ">=":
		return c.r.compare(n.op, l, r)
	}
	a, err := c.r.toNumber(l)
	if err != nil {
		return nil, err
	}
	b, err := c.r.toNumber(r)
	if err != nil {
		return nil, err
	}
	switch n.op {
	case "+":
		return a + b, nil
	case "-":
		return a - b, nil
	case "*":
		return a * b, nil
	case "div":
		return a / b, nil
	case "mod":
		return math.Mod(a, b), nil
	}
	panic("xpath: unknown operator " + n.op)
}

// stringValues zwraca wartości tekstowe węzłów zbioru.
func (r *run) stringValues(ns NodeSet) ([]string, error) {
	out := make([]string, len(ns))
	for i, n := range ns {
		s, err := r.stringValue(n)
		if err != nil {
			return nil, err
		}
		out[i] = s
	}
	return out, nil
}

// compare porównuje według XPath 3.4.
func (r *run) compare(op string, lv, rv Value) (Value, error) {
	ln, lok := lv.(NodeSet)
	rn, rok := rv.(NodeSet)
	switch {
	case lok && rok:
		// prawda, gdy istnieje para węzłów, których wartości tekstowe spełniają porównanie
		ls, err := r.stringValues(ln)
		if err != nil {
			return nil, err
		}
		rs, err := r.stringValues(rn)
		if err != nil {
			return nil, err
		}
		if op != "=" && op != "!=" {
			// porównanie liczbowe: każdą wartość zamieniamy na liczbę raz, nie przy każdej parze
			lf, rf := make([]float64, len(ls)), make([]float64, len(rs))
			for i, s := range ls {
				lf[i] = StringToNumber(s)
			}
			for i, s := range rs {
				rf[i] = StringToNumber(s)
			}
			for _, a := range lf {
				if err := r.tick(len(rf)); err != nil {
					return nil, err
				}
				for _, b := range rf {
					if compareAtoms(op, a, b) {
						return true, nil
					}
				}
			}
			return false, nil
		}
		for _, a := range ls {
			// napisy tej samej długości porównują się bajt po bajcie, więc ich długość liczy się do kroków
			same := 0
			for _, b := range rs {
				if len(b) == len(a) {
					same++
				}
			}
			if err := r.tick(len(rs) + same*textCost(len(a))); err != nil {
				return nil, err
			}
			for _, b := range rs {
				if (a == b) == (op == "=") {
					return true, nil
				}
			}
		}
		return false, nil
	case lok:
		return r.compareSetAtom(op, ln, rv, false)
	case rok:
		return r.compareSetAtom(op, rn, lv, true)
	}
	// dwie wartości proste: napisy czytamy w całości (porównanie albo zamiana na liczbę)
	cost := 0
	if s, ok := lv.(string); ok {
		cost += textCost(len(s))
	}
	if s, ok := rv.(string); ok {
		cost += textCost(len(s))
	}
	if cost > 0 {
		if err := r.tick(cost); err != nil {
			return nil, err
		}
	}
	return compareAtoms(op, lv, rv), nil
}

func (r *run) compareSetAtom(op string, set NodeSet, atom Value, swapped bool) (Value, error) {
	if b, ok := atom.(bool); ok {
		if swapped {
			return compareAtoms(op, b, ToBool(set)), nil
		}
		return compareAtoms(op, ToBool(set), b), nil
	}
	_, num := atom.(float64)
	str, isString := atom.(string)
	if isString {
		if err := r.tick(textCost(len(str))); err != nil {
			return nil, err
		}
		if op != "=" && op != "!=" {
			// porównanie liczbowe z napisem: napis zamieniamy na liczbę raz
			atom, num = StringToNumber(str), true
		}
	}
	for _, n := range set {
		s, err := r.stringValue(n)
		if err != nil {
			return nil, err
		}
		if isString && !num && len(s) == len(str) && len(s) >= bytesPerStep {
			if err := r.tick(textCost(len(s))); err != nil {
				return nil, err
			}
		}
		var v Value = s
		if num {
			v = StringToNumber(s)
		}
		var ok bool
		if swapped {
			ok = compareAtoms(op, atom, v)
		} else {
			ok = compareAtoms(op, v, atom)
		}
		if ok {
			return true, nil
		}
	}
	return false, nil
}

// compareAtoms porównuje dwie wartości, które nie są zbiorami węzłów.
func compareAtoms(op string, l, r Value) bool {
	if op == "=" || op == "!=" {
		var eq bool
		_, lb := l.(bool)
		_, rb := r.(bool)
		_, lf := l.(float64)
		_, rf := r.(float64)
		switch {
		case lb || rb:
			eq = ToBool(l) == ToBool(r)
		case lf || rf:
			eq = ToNumber(l) == ToNumber(r)
		default:
			eq = ToString(l) == ToString(r)
		}
		if op == "=" {
			return eq
		}
		return !eq
	}
	a, b := ToNumber(l), ToNumber(r)
	switch op {
	case "<":
		return a < b
	case ">":
		return a > b
	case "<=":
		return a <= b
	case ">=":
		return a >= b
	}
	return false
}

func (r *run) nodeSetErr() error {
	return evalErr(CodeLimitNodeSet, "a node-set has more than "+strconv.Itoa(r.maxNodeSet)+" nodes")
}

type unionNode struct{ l, r node }

func (n *unionNode) eval(c *Context) (Value, error) {
	l, err := n.l.eval(c)
	if err != nil {
		return nil, err
	}
	r, err := n.r.eval(c)
	if err != nil {
		return nil, err
	}
	ln, lok := asNodeSet(l)
	rn, rok := asNodeSet(r)
	if !lok || !rok {
		return nil, evalErr(CodeNotNodeSet, "the operands of | must be node-sets")
	}
	if err := c.r.tick(len(ln) + len(rn)); err != nil {
		return nil, err
	}
	all := make([]*Node, 0, len(ln)+len(rn))
	all = SortUnique(append(append(all, ln...), rn...))
	if len(all) > c.r.maxNodeSet {
		return nil, c.r.nodeSetErr()
	}
	return NodeSet(all), nil
}

type filterNode struct {
	e     node
	preds []node
}

func (n *filterNode) eval(c *Context) (Value, error) {
	v, err := n.e.eval(c)
	if err != nil {
		return nil, err
	}
	ns, ok := asNodeSet(v)
	if !ok {
		return nil, evalErr(CodeNotNodeSet, "a predicate applies only to a node-set")
	}
	for _, p := range n.preds {
		ns, err = filter(c, ns, p)
		if err != nil {
			return nil, err
		}
	}
	return ns, nil
}

// filter stosuje predykat do węzłów w podanej kolejności (osi albo dokumentu): liczba porównywana z pozycją,
// inna wartość zamieniana na wartość logiczną (XPath 2.4). Wynik jest nowym wycinkiem.
func filter(c *Context, ns NodeSet, pred node) (NodeSet, error) {
	if num, ok := pred.(*numberNode); ok {
		// [3]: bez wartościowania predykatu dla każdego węzła
		if i := int(num.v); float64(i) == num.v && i >= 1 && i <= len(ns) {
			return ns[i-1 : i : i], c.r.tick(1)
		}
		return nil, c.r.tick(1)
	}
	if err := c.r.tick(len(ns)); err != nil {
		return nil, err
	}
	var out NodeSet
	sub := &Context{size: len(ns), r: c.r}
	for i, x := range ns {
		sub.node, sub.pos = x, i+1
		v, err := pred.eval(sub)
		if err != nil {
			return nil, err
		}
		keep := false
		if f, ok := v.(float64); ok {
			keep = f == float64(i+1)
		} else {
			keep = ToBool(v)
		}
		if keep {
			out = append(out, x)
		}
	}
	return out, nil
}

type startKind uint8

const (
	startContext startKind = iota
	startRoot
	startFilter
)

type pathNode struct {
	start  startKind
	filter node
	steps  []*step
}

func (n *pathNode) eval(c *Context) (Value, error) {
	var cur NodeSet
	switch n.start {
	case startContext:
		cur = NodeSet{c.node}
	case startRoot:
		r := c.node
		for r.parent != nil {
			r = r.parent
		}
		cur = NodeSet{r}
	case startFilter:
		v, err := n.filter.eval(c)
		if err != nil {
			return nil, err
		}
		ns, ok := asNodeSet(v)
		if !ok {
			return nil, evalErr(CodeNotNodeSet, "the expression before / does not give a node-set")
		}
		cur = ns
	}
	r := c.r
	for _, s := range n.steps {
		w := walker{r: r, test: s.test, principal: s.axis.principal()}
		for _, x := range cur {
			if err := s.apply(c, &w, x); err != nil {
				return nil, err
			}
			if len(w.out) > r.maxNodeSet {
				// przed błędem usuwamy powtórzenia: węzły zebrane z wielu węzłów kontekstu mogą się powtarzać
				if err := r.tick(len(w.out)); err != nil {
					return nil, err
				}
				w.out = SortUnique(w.out)
				if len(w.out) > r.maxNodeSet {
					return nil, r.nodeSetErr()
				}
			}
		}
		cur = SortUnique(w.out)
	}
	return cur, nil
}

type step struct {
	axis  axis
	test  nodeTest
	preds []node
}

// apply dopisuje do w.out węzły kroku dla jednego węzła kontekstu, w kolejności osi.
func (s *step) apply(c *Context, w *walker, x *Node) error {
	if len(s.preds) == 0 {
		return w.walk(s.axis, x)
	}
	// predykaty liczą pozycję wśród węzłów tego jednego węzła kontekstu, więc zbieramy je osobno
	all := w.out
	w.out = nil
	err := w.walk(s.axis, x)
	ns := NodeSet(w.out)
	w.out = all
	if err != nil {
		return err
	}
	for _, p := range s.preds {
		ns, err = filter(c, ns, p)
		if err != nil {
			return err
		}
	}
	w.out = append(w.out, ns...)
	return nil
}

type callNode struct {
	name string
	f    *Function
	args []node
}

func (n *callNode) eval(c *Context) (Value, error) {
	if err := c.r.tick(1); err != nil {
		return nil, err
	}
	args := make([]Value, len(n.args))
	for i, a := range n.args {
		v, err := a.eval(c)
		if err != nil {
			return nil, err
		}
		args[i] = v
	}
	v, err := n.f.Call(c, args)
	if err != nil {
		if xe, ok := err.(*Error); ok && n.f.core {
			return nil, xe
		}
		return nil, &Error{Code: CodeFunction, Offset: -1, Message: n.name + "(): " + err.Error(), Err: err}
	}
	if !n.f.core && !validValue(v) {
		return nil, evalErr(CodeValue, n.name+"() returned a value that is not a node-set, string, number or boolean")
	}
	return v, nil
}
