package xpath

import (
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Function is a function an expression can call in addition to the core library: XSLT adds current(),
// document() and key() this way. It is given to Compile in CompileOptions.Functions.
type Function struct {
	// MinArgs and MaxArgs are the smallest and the largest number of arguments; a negative MaxArgs means
	// there is no upper bound. A call with another number of arguments does not compile (CodeArity).
	MinArgs, MaxArgs int
	// Call computes the function from the values of its arguments, each a NodeSet, string, float64 or bool,
	// and returns a value of one of these types. A NodeSet it returns must be in document order and without
	// duplicates (SortUnique). An error stops the evaluation and is returned wrapped in an *Error with the
	// code CodeFunction. Call may run on several goroutines at once when the expression does.
	Call func(c *Context, args []Value) (Value, error)
	// core: funkcja biblioteki rdzenia; jej błędy i wartości nie wymagają sprawdzania
	core bool
}

var coreFuncs map[string]*Function

func init() {
	type fn = func(c *Context, a []Value) (Value, error)
	def := func(minArgs, maxArgs int, call fn) *Function {
		return &Function{MinArgs: minArgs, MaxArgs: maxArgs, Call: call, core: true}
	}
	coreFuncs = map[string]*Function{
		// 4.1 zbiory węzłów
		"last":          def(0, 0, func(c *Context, _ []Value) (Value, error) { return float64(c.size), nil }),
		"position":      def(0, 0, func(c *Context, _ []Value) (Value, error) { return float64(c.pos), nil }),
		"count":         def(1, 1, fnCount),
		"id":            def(1, 1, fnID),
		"local-name":    def(0, 1, nameFunc("local-name", func(n *Node) string { return n.local })),
		"namespace-uri": def(0, 1, nameFunc("namespace-uri", namespaceURI)),
		"name":          def(0, 1, nameFunc("name", qualifiedName)),
		// 4.2 napisy
		"string": def(0, 1, func(c *Context, a []Value) (Value, error) { return c.r.toString(argOrContext(c, a)) }),
		"concat": def(2, -1, fnConcat),
		"starts-with": def(2, 2, stringFunc2(func(s, t string) Value {
			return strings.HasPrefix(s, t)
		})),
		"contains": def(2, 2, stringFunc2(func(s, t string) Value {
			return strings.Contains(s, t)
		})),
		"substring-before": def(2, 2, stringFunc2(func(s, sep string) Value {
			if i := strings.Index(s, sep); i >= 0 {
				return s[:i]
			}
			return ""
		})),
		"substring-after": def(2, 2, stringFunc2(func(s, sep string) Value {
			if i := strings.Index(s, sep); i >= 0 {
				return s[i+len(sep):]
			}
			return ""
		})),
		"substring": def(2, 3, fnSubstring),
		"string-length": def(0, 1, func(c *Context, a []Value) (Value, error) {
			s, err := c.r.toString(argOrContext(c, a))
			return float64(utf8.RuneCountInString(s)), err
		}),
		"normalize-space": def(0, 1, func(c *Context, a []Value) (Value, error) {
			s, err := c.r.toString(argOrContext(c, a))
			return strings.Join(strings.FieldsFunc(s, func(r rune) bool {
				return r == ' ' || r == '\t' || r == '\r' || r == '\n'
			}), " "), err
		}),
		"translate": def(3, 3, fnTranslate),
		// 4.3 wartości logiczne
		"boolean": def(1, 1, func(_ *Context, a []Value) (Value, error) { return ToBool(a[0]), nil }),
		"not":     def(1, 1, func(_ *Context, a []Value) (Value, error) { return !ToBool(a[0]), nil }),
		"true":    def(0, 0, func(*Context, []Value) (Value, error) { return true, nil }),
		"false":   def(0, 0, func(*Context, []Value) (Value, error) { return false, nil }),
		"lang":    def(1, 1, fnLang),
		// 4.4 liczby
		"number":  def(0, 1, func(c *Context, a []Value) (Value, error) { return c.r.toNumber(argOrContext(c, a)) }),
		"sum":     def(1, 1, fnSum),
		"floor":   def(1, 1, numberFunc(math.Floor)),
		"ceiling": def(1, 1, numberFunc(math.Ceil)),
		"round":   def(1, 1, numberFunc(Round)),
	}
}

// argOrContext: funkcje z argumentem domyślnym biorą zbiór z węzłem kontekstu.
func argOrContext(c *Context, a []Value) Value {
	if len(a) == 0 {
		return NodeSet{c.node}
	}
	return a[0]
}

func stringFunc2(f func(s, t string) Value) func(*Context, []Value) (Value, error) {
	return func(c *Context, a []Value) (Value, error) {
		s, err := c.r.toString(a[0])
		if err != nil {
			return nil, err
		}
		t, err := c.r.toString(a[1])
		if err != nil {
			return nil, err
		}
		return f(s, t), nil
	}
}

func numberFunc(f func(float64) float64) func(*Context, []Value) (Value, error) {
	return func(c *Context, a []Value) (Value, error) {
		x, err := c.r.toNumber(a[0])
		return f(x), err
	}
}

func nodeSetArg(name string, v Value) (NodeSet, error) {
	ns, ok := asNodeSet(v)
	if !ok {
		return nil, evalErr(CodeNotNodeSet, name+"() expects a node-set")
	}
	return ns, nil
}

func fnCount(_ *Context, a []Value) (Value, error) {
	ns, err := nodeSetArg("count", a[0])
	if err != nil {
		return nil, err
	}
	return float64(len(ns)), nil
}

func fnSum(c *Context, a []Value) (Value, error) {
	ns, err := nodeSetArg("sum", a[0])
	if err != nil {
		return nil, err
	}
	sum := 0.0
	for _, n := range ns {
		s, err := c.r.stringValue(n)
		if err != nil {
			return nil, err
		}
		sum += StringToNumber(s)
	}
	return sum, nil
}

func fnConcat(c *Context, a []Value) (Value, error) {
	var b strings.Builder
	for _, v := range a {
		s, err := c.r.toString(v)
		if err != nil {
			return nil, err
		}
		if b.Len()+len(s) > c.r.maxString {
			return nil, evalErr(CodeLimitString, "concat() gives a string longer than "+strconv.Itoa(c.r.maxString)+" bytes")
		}
		b.WriteString(s)
	}
	return b.String(), nil
}

func fnID(c *Context, a []Value) (Value, error) {
	var ids []string
	if ns, ok := a[0].(NodeSet); ok {
		for _, n := range ns {
			s, err := c.r.stringValue(n)
			if err != nil {
				return nil, err
			}
			ids = append(ids, strings.Fields(s)...)
		}
	} else {
		s, err := c.r.toString(a[0])
		if err != nil {
			return nil, err
		}
		ids = strings.Fields(s)
	}
	if err := c.r.tick(len(ids)); err != nil {
		return nil, err
	}
	// id() szuka w dokumencie węzła kontekstu (XPath 4.1)
	doc := c.node.doc
	var out []*Node
	for _, id := range ids {
		if el := doc.ElementByID(id); el != nil {
			out = append(out, el)
		}
	}
	return SortUnique(out), nil
}

func nameFunc(name string, f func(*Node) string) func(*Context, []Value) (Value, error) {
	return func(c *Context, a []Value) (Value, error) {
		n := c.node
		if len(a) > 0 {
			ns, err := nodeSetArg(name, a[0])
			if err != nil {
				return nil, err
			}
			if len(ns) == 0 {
				return "", nil
			}
			n = ns[0]
		}
		switch n.kind {
		case KindElement, KindAttribute, KindProcInst, KindNamespace:
			return f(n), nil
		}
		return "", nil
	}
}

func namespaceURI(n *Node) string {
	if n.kind == KindElement || n.kind == KindAttribute {
		return n.space
	}
	return ""
}

func qualifiedName(n *Node) string {
	if n.kind == KindElement || n.kind == KindAttribute {
		return n.QName()
	}
	return n.local
}

// fnSubstring według XPath 4.2: znaki na pozycjach p, dla których round(start) ≤ p < round(start)+round(len).
func fnSubstring(c *Context, a []Value) (Value, error) {
	s, err := c.r.toString(a[0])
	if err != nil {
		return nil, err
	}
	first, err := c.r.toNumber(a[1])
	if err != nil {
		return nil, err
	}
	start := Round(first)
	end := math.Inf(1)
	if len(a) == 3 {
		length, err := c.r.toNumber(a[2])
		if err != nil {
			return nil, err
		}
		end = start + Round(length)
	}
	// from, to: granice w bajtach; pozycje liczone w znakach od 1 (NaN w start albo end nie spełnia żadnego
	// porównania, więc wynik jest pusty)
	from, to, p := -1, len(s), 1.0
	for i := range s {
		if from < 0 && p >= start && p < end {
			from = i
		}
		if from >= 0 && !(p < end) {
			to = i
			break
		}
		p++
	}
	if from < 0 {
		return "", nil
	}
	return s[from:to], nil
}

func fnTranslate(c *Context, a []Value) (Value, error) {
	s, err := c.r.toString(a[0])
	if err != nil {
		return nil, err
	}
	fromStr, err := c.r.toString(a[1])
	if err != nil {
		return nil, err
	}
	toStr, err := c.r.toString(a[2])
	if err != nil {
		return nil, err
	}
	to := []rune(toStr)
	// znaki ASCII idą przez tablicę (0: bez zmiany, -1: usunięcie, inaczej znak docelowy plus jeden), pozostałe
	// przez mapę z tym samym kodowaniem
	var ascii [128]rune
	var other map[rune]rune
	i := 0
	for _, r := range fromStr {
		v := rune(-1)
		if i < len(to) {
			v = to[i] + 1
		}
		i++
		if r < 128 {
			if ascii[r] == 0 {
				ascii[r] = v
			}
			continue
		}
		if other == nil {
			other = map[rune]rune{}
		}
		if _, seen := other[r]; !seen {
			other[r] = v
		}
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		v := rune(0)
		if r < 128 {
			v = ascii[r]
		} else if other != nil {
			v = other[r]
		}
		switch {
		case v == 0:
			b.WriteRune(r)
		case v > 0:
			b.WriteRune(v - 1)
		}
	}
	return b.String(), nil
}

func fnLang(c *Context, a []Value) (Value, error) {
	s, err := c.r.toString(a[0])
	if err != nil {
		return nil, err
	}
	want := strings.ToLower(s)
	for n := c.node; n != nil; n = n.parent {
		if v, ok := n.Attr(NamespaceXML, "lang"); ok {
			v = strings.ToLower(v)
			return v == want || strings.HasPrefix(v, want+"-"), nil
		}
	}
	return false, nil
}
