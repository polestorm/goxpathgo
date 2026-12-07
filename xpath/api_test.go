package xpath_test

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/polestorm/goxpathgo/xpath"
)

// Testy z zewnątrz pakietu: tylko publiczne API, tak jak użyje go goxsltgo.

func parse(t testing.TB, s string) *xpath.Document {
	t.Helper()
	d, err := xpath.Parse(strings.NewReader(s), xpath.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func code(err error) string {
	var xe *xpath.Error
	if errors.As(err, &xe) {
		return xe.Code
	}
	return ""
}

// env to stan jednego wartościowania po stronie wywołującego (w XSLT: zmienne, węzeł bieżący, transformacja).
type env struct {
	vars    map[xpath.Name]xpath.Value
	current *xpath.Node
	loaded  map[string]*xpath.Document
}

var errNoSuchDocument = errors.New("no such document")

func (e *env) Variable(name xpath.Name) (xpath.Value, bool, error) {
	if name.Local == "broken" {
		return nil, false, errNoSuchDocument
	}
	v, ok := e.vars[name]
	return v, ok, nil
}

// functions to funkcje dodatkowe w stylu XSLT: stan biorą z Context.Variables.
var functions = map[xpath.Name]*xpath.Function{
	{Local: "current"}: {MinArgs: 0, MaxArgs: 0, Call: func(c *xpath.Context, _ []xpath.Value) (xpath.Value, error) {
		return xpath.NodeSet{c.Variables().(*env).current}, nil
	}},
	{Local: "document"}: {MinArgs: 1, MaxArgs: 2, Call: func(c *xpath.Context, args []xpath.Value) (xpath.Value, error) {
		e := c.Variables().(*env)
		var out []*xpath.Node
		for _, uri := range strings.Fields(xpath.ToString(args[0])) {
			d, ok := e.loaded[uri]
			if !ok {
				return nil, errNoSuchDocument
			}
			out = append(out, d.Root())
		}
		return xpath.SortUnique(out), nil
	}},
	{Space: "urn:ext", Local: "context"}: {MinArgs: 0, MaxArgs: -1, Call: func(c *xpath.Context, args []xpath.Value) (xpath.Value, error) {
		if c.Context() == nil {
			return nil, errors.New("no context")
		}
		return c.Node().Local() + " " + xpath.NumberToString(float64(c.Position())) + "/" +
			xpath.NumberToString(float64(c.Size())) + " " + xpath.NumberToString(float64(len(args))), nil
	}},
	{Local: "bad"}: {Call: func(*xpath.Context, []xpath.Value) (xpath.Value, error) { return 7, nil }},
	// funkcja bez przestrzeni nazw nie zastępuje funkcji rdzenia
	{Local: "count"}:   {MinArgs: 0, MaxArgs: 0, Call: func(*xpath.Context, []xpath.Value) (xpath.Value, error) { return -1.0, nil }},
	{Local: "missing"}: {},
}

// REQ: API-005
func TestCallerFunctionsAndVariables(t *testing.T) {
	src := parse(t, `<inv><row n="1">a</row><row n="2">b</row></inv>`)
	other, err := xpath.Parse(strings.NewReader(`<codes><c>x</c></codes>`), xpath.ParseOptions{URI: "codes.xml", Sequence: 2})
	if err != nil {
		t.Fatal(err)
	}
	row2 := src.Root().Child(0).Child(1)
	e := &env{
		vars:    map[xpath.Name]xpath.Value{{Local: "n"}: 2.0, {Space: "urn:ext", Local: "v"}: "ext"},
		current: row2,
		loaded:  map[string]*xpath.Document{"codes.xml": other},
	}
	opts := xpath.CompileOptions{Namespaces: xpath.Namespaces{"x": "urn:ext"}, Functions: functions}
	tests := []struct{ expr, want string }{
		{"string(current()/@n)", "2"},
		{"string(/inv/row[@n = current()/@n])", "b"},
		{"string(document('codes.xml')/codes/c)", "x"},
		{"count(document('codes.xml codes.xml') | /inv)", "2"},
		{"string((document('codes.xml') | /)[1]/*/@n)", ""}, // dokument źródłowy ma Sequence 0, jest pierwszy
		{"local-name((document('codes.xml') | /)[2]/*)", "codes"},
		{"x:context()", "row 3/5 0"},
		{"x:context(1, 'a', /)", "row 3/5 3"},
		{"string(/inv/row[x:context() = 'row 2/2 0'])", "b"},
		{"concat($n, $x:v)", "2ext"},
		{"count(/inv/row)", "2"},
	}
	for _, tt := range tests {
		c, err := xpath.Compile(tt.expr, opts)
		if err != nil {
			t.Errorf("%s: %v", tt.expr, err)
			continue
		}
		v, err := c.Evaluate(context.Background(), row2, xpath.EvalOptions{Variables: e, Position: 3, Size: 5})
		if err != nil {
			t.Errorf("%s: %v", tt.expr, err)
			continue
		}
		if got := xpath.ToString(v); got != tt.want {
			t.Errorf("%s = %q, want %q", tt.expr, got, tt.want)
		}
	}
	// błędy kompilacji
	for expr, want := range map[string]string{
		"current(1)":   xpath.CodeArity,
		"document()":   xpath.CodeArity,
		"y:context()":  xpath.CodeUnknownPrefix,
		"x:current()":  xpath.CodeUnknownFunction,
		"key('k', 1)":  xpath.CodeUnknownFunction,
		"missing()":    xpath.CodeUnknownFunction,
		"x:count(/)":   xpath.CodeUnknownFunction,
		"count()":      xpath.CodeArity,
		"$y:v":         xpath.CodeUnknownPrefix,
		"current() +":  xpath.CodeSyntax,
		"current()[1":  xpath.CodeSyntax,
		"document(1)x": xpath.CodeSyntax,
	} {
		if _, err := xpath.Compile(expr, opts); code(err) != want {
			t.Errorf("Compile(%q): %v, want %s", expr, err, want)
		}
	}
	// błędy wartościowania
	for expr, want := range map[string]string{
		"document('nope.xml')": xpath.CodeFunction,
		"$broken":              xpath.CodeVariable,
		"$unknown":             xpath.CodeUnknownVariable,
		"bad()":                xpath.CodeValue,
		"$n/a":                 xpath.CodeNotNodeSet,
		"$n[1]":                xpath.CodeNotNodeSet,
		"$n | /":               xpath.CodeNotNodeSet,
		"count('a')":           xpath.CodeNotNodeSet,
		"sum(1)":               xpath.CodeNotNodeSet,
		"name(1)":              xpath.CodeNotNodeSet,
	} {
		c, err := xpath.Compile(expr, opts)
		if err != nil {
			t.Errorf("%s: %v", expr, err)
			continue
		}
		_, err = c.Evaluate(context.Background(), row2, xpath.EvalOptions{Variables: e})
		if code(err) != want {
			t.Errorf("%s: %v, want %s", expr, err, want)
		}
		var xe *xpath.Error
		if errors.As(err, &xe) && xe.Expr != expr {
			t.Errorf("%s: the error names %q", expr, xe.Expr)
		}
		if (want == xpath.CodeFunction || want == xpath.CodeVariable) && !errors.Is(err, errNoSuchDocument) {
			t.Errorf("%s: the caller's error is not wrapped: %v", expr, err)
		}
	}
	// zmienna o wartości spoza czterech typów
	c, _ := xpath.Compile("$v", xpath.CompileOptions{})
	_, err = c.Evaluate(context.Background(), row2, xpath.EvalOptions{Variables: xpath.VariableMap{{Local: "v"}: 1}})
	if code(err) != xpath.CodeValue {
		t.Errorf("an int variable: %v", err)
	}
	// bez zmiennych
	if _, err := c.Evaluate(context.Background(), row2, xpath.EvalOptions{}); code(err) != xpath.CodeUnknownVariable {
		t.Errorf("no variables: %v", err)
	}
}

// Drzewo wyniku XSLT: budowa Builderem, fragment jako zbiór z jednym korzeniem, kopiowanie między drzewami.
// REQ: MOD-002, MOD-008, API-005
func TestResultTreeFragment(t *testing.T) {
	src := parse(t, `<inv xmlns:p="urn:p"><row n="1">a</row><p:row n="2">b</p:row></inv>`)
	// <xsl:variable name="r"><x>1</x><y>2</y></xsl:variable>
	b := xpath.NewBuilder(xpath.BuildOptions{Sequence: 1, Opaque: true})
	for _, el := range []struct{ name, text string }{{"x", "1"}, {"y", "2"}} {
		if err := b.StartElement("", el.name, "", nil); err != nil {
			t.Fatal(err)
		}
		if err := b.Text(el.text); err != nil {
			t.Fatal(err)
		}
		if err := b.EndElement(); err != nil {
			t.Fatal(err)
		}
	}
	// xsl:copy-of select="/inv/p:row" do fragmentu
	if err := b.Copy(src.Root().Child(0).Child(1)); err != nil {
		t.Fatal(err)
	}
	frag, err := b.Document()
	if err != nil {
		t.Fatal(err)
	}
	vars := xpath.VariableMap{{Local: "r"}: xpath.NodeSet{frag.Root()}, {Local: "empty"}: xpath.NodeSet{emptyFragment(t).Root()}}
	for expr, want := range map[string]string{
		"$r = '12b'":              "true", // XSLT 11.1: jak zbiór z jednym węzłem korzenia
		"string($r)":              "12b",
		"string-length($r)":       "3",
		"boolean($empty)":         "true", // fragment jest zawsze prawdą
		"string($empty)":          "",
		"number($r) = number($r)": "false",
		"concat($r, '|', $empty)": "12b|",
		"$r = /inv/row":           "false",
		"$r != /inv/row":          "true",
	} {
		c, err := xpath.Compile(expr, xpath.CompileOptions{})
		if err != nil {
			t.Fatal(err)
		}
		v, err := c.Evaluate(context.Background(), src.Root(), xpath.EvalOptions{Variables: vars})
		if err != nil {
			t.Errorf("%s: %v", expr, err)
			continue
		}
		if got := xpath.ToString(v); got != want {
			t.Errorf("%s = %q, want %q", expr, got, want)
		}
	}
	// XSLT 11.1: do fragmentu nie wolno wejść ścieżką ani użyć go jako zbioru węzłów
	if !frag.Opaque() || src.Opaque() {
		t.Error("Opaque")
	}
	for _, expr := range []string{"$r/x", "$r//y", "$r[1]", "$r | /inv", "/inv | $r", "count($r)", "sum($r)", "name($r)", "($r)/x", "$empty/x"} {
		c, err := xpath.Compile(expr, xpath.CompileOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.Evaluate(context.Background(), src.Root(), xpath.EvalOptions{Variables: vars}); code(err) != xpath.CodeNotNodeSet {
			t.Errorf("%s on a fragment: %v, want %s", expr, err, xpath.CodeNotNodeSet)
		}
	}
	// ten sam dokument bez znacznika jest zwykłym zbiorem węzłów
	plain := xpath.NewBuilder(xpath.BuildOptions{})
	if err := plain.Copy(frag.Root()); err != nil {
		t.Fatal(err)
	}
	pd, _ := plain.Document()
	c, _ := xpath.Compile("string($r/y)", xpath.CompileOptions{})
	if v, err := c.Evaluate(context.Background(), src.Root(), xpath.EvalOptions{Variables: xpath.VariableMap{{Local: "r"}: xpath.NodeSet{pd.Root()}}}); err != nil || v != "2" {
		t.Errorf("a plain built document: %v, %v", v, err)
	}
	// skopiowany element niesie przestrzenie nazw z zasięgu oryginału
	row := frag.Root().Child(2)
	if u, ok := row.LookupNamespace("p"); !ok || u != "urn:p" || row.QName() != "p:row" {
		t.Errorf("copied element: %s, p bound to %q", row.QName(), u)
	}
	var got []string
	for _, ns := range row.InScopeNamespaces() {
		got = append(got, ns.Prefix)
	}
	if strings.Join(got, ",") != "p,xml" {
		t.Errorf("namespaces in scope of the copy: %v", got)
	}
	// węzły fragmentu są po węzłach źródła (Sequence 1 po 0)
	if !xpath.Before(src.Root().Child(0), frag.Root()) || xpath.Before(frag.Root(), src.Root()) {
		t.Error("order of the fragment and the source")
	}
}

func emptyFragment(t *testing.T) *xpath.Document {
	d, err := xpath.NewBuilder(xpath.BuildOptions{Sequence: 2, Opaque: true}).Document()
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// Funkcje pomocnicze liczą to samo co funkcje rdzenia.
// REQ: XP-005, API-007
func TestConversions(t *testing.T) {
	d := parse(t, `<a>12<b>.5</b></a>`)
	a := xpath.NodeSet{d.Root().Child(0)}
	nan := math.NaN()
	for _, tt := range []struct {
		v      xpath.Value
		s      string
		n      float64
		b      bool
		isNode bool
	}{
		{a, "12.5", 12.5, true, true},
		{xpath.NodeSet{}, "", nan, false, true},
		{"", "", nan, false, false},
		{" -7 ", " -7 ", -7, true, false},
		{"abc", "abc", nan, true, false},
		{0.0, "0", 0, false, false},
		{math.Copysign(0, -1), "0", 0, false, false},
		{nan, "NaN", nan, false, false},
		{math.Inf(-1), "-Infinity", math.Inf(-1), true, false},
		{1e21, "1000000000000000000000", 1e21, true, false},
		{0.1, "0.1", 0.1, true, false},
		{true, "true", 1, true, false},
		{false, "false", 0, false, false},
		{nil, "", nan, false, false},
	} {
		if got := xpath.ToString(tt.v); got != tt.s {
			t.Errorf("ToString(%v) = %q, want %q", tt.v, got, tt.s)
		}
		if got := xpath.ToNumber(tt.v); got != tt.n && !(math.IsNaN(got) && math.IsNaN(tt.n)) {
			t.Errorf("ToNumber(%v) = %v, want %v", tt.v, got, tt.n)
		}
		if got := xpath.ToBool(tt.v); got != tt.b {
			t.Errorf("ToBool(%v) = %v, want %v", tt.v, got, tt.b)
		}
	}
	for s, want := range map[string]float64{
		"1": 1, " 1.50 ": 1.5, "-.5": -0.5, "5.": 5, "\t\n-0\r": 0, "+1": nan, "1e3": nan, "": nan, ".": nan, "-": nan,
		"1 2": nan, "1.2.3": nan, "--1": nan, "0x10": nan, "Infinity": nan, "１": nan,
	} {
		if got := xpath.StringToNumber(s); got != want && !(math.IsNaN(got) && math.IsNaN(want)) {
			t.Errorf("StringToNumber(%q) = %v, want %v", s, got, want)
		}
	}
	if got := xpath.StringToNumber("-0"); !math.Signbit(got) {
		t.Error("StringToNumber(-0) lost the sign")
	}
	for f, want := range map[float64]float64{
		2.5: 3, -2.5: -2, 2.4: 2, -2.6: -3, 0.49999999999999994: 0, 4503599627370497: 4503599627370497, 1e300: 1e300,
	} {
		if got := xpath.Round(f); got != want {
			t.Errorf("Round(%v) = %v, want %v", f, got, want)
		}
	}
	if !math.IsNaN(xpath.Round(nan)) || !math.IsInf(xpath.Round(math.Inf(1)), 1) {
		t.Error("Round of NaN or infinity")
	}
	if got := xpath.Round(-0.3); got != 0 || !math.Signbit(got) {
		t.Errorf("Round(-0.3) = %v, want negative zero", got)
	}
	if got := xpath.Round(-0.5); got != 0 || !math.Signbit(got) {
		t.Errorf("Round(-0.5) = %v, want negative zero", got)
	}
	// to samo przez funkcje rdzenia
	for expr, want := range map[string]string{
		"string(number(' 1.50 '))": xpath.NumberToString(xpath.StringToNumber(" 1.50 ")),
		"string(round(-2.5))":      xpath.NumberToString(xpath.Round(-2.5)),
		"string(number(/a))":       xpath.NumberToString(xpath.ToNumber(a)),
		"string(1 div 3)":          xpath.NumberToString(1.0 / 3),
	} {
		c, _ := xpath.Compile(expr, xpath.CompileOptions{})
		v, err := c.Evaluate(context.Background(), d.Root(), xpath.EvalOptions{})
		if err != nil || v != want {
			t.Errorf("%s = %v, %v; want %q", expr, v, err, want)
		}
	}
	if (xpath.Name{Space: "urn:x", Local: "f"}).String() != "{urn:x}f" || (xpath.Name{Local: "f"}).String() != "f" {
		t.Error("Name.String")
	}
}

// //T to to samo co /descendant-or-self::node()/child::T, także z predykatami i z wielu węzłów kontekstu.
// REQ: XP-003
func TestAbbreviatedDescendant(t *testing.T) {
	d := parse(t, `<a><b><c>1</c><c>2</c><b><c>3</c></b></b><c>4</c><b n="x"><c>5</c><c>6</c></b></a>`)
	show := func(expr string) string {
		c, err := xpath.Compile(expr, xpath.CompileOptions{})
		if err != nil {
			t.Fatal(err)
		}
		v, err := c.Evaluate(context.Background(), d.Root().Child(0), xpath.EvalOptions{})
		if err != nil {
			t.Fatal(err)
		}
		var parts []string
		for _, n := range v.(xpath.NodeSet) {
			parts = append(parts, n.Kind().String()+":"+n.StringValue())
		}
		return strings.Join(parts, " ")
	}
	for short, long := range map[string]string{
		"//c":           "/descendant-or-self::node()/child::c",
		"//c[1]":        "/descendant-or-self::node()/child::c[1]",
		"//c[last()]":   "/descendant-or-self::node()/child::c[last()]",
		"//b//c":        "/descendant-or-self::node()/child::b/descendant-or-self::node()/child::c",
		".//c":          "self::node()/descendant-or-self::node()/child::c",
		"b//c":          "child::b/descendant-or-self::node()/child::c",
		"//b//c[2]":     "/descendant-or-self::node()/child::b/descendant-or-self::node()/child::c[2]",
		"//@n":          "/descendant-or-self::node()/attribute::n",
		"//text()":      "/descendant-or-self::node()/child::text()",
		"//*":           "/descendant-or-self::node()/child::*",
		"//node()":      "/descendant-or-self::node()/child::node()",
		"//b[c]//c/..":  "/descendant-or-self::node()/child::b[child::c]/descendant-or-self::node()/child::c/parent::node()",
		"(//b)[2]//c":   "(/descendant-or-self::node()/child::b)[2]/descendant-or-self::node()/child::c",
		"//c/self::c":   "/descendant::c",
		"//b/c | //c/.": "/descendant::c",
	} {
		if a, b := show(short), show(long); a != b {
			t.Errorf("%s gave %q, %s gave %q", short, a, long, b)
		}
	}
	if got := show("//c"); got != "element:1 element:2 element:3 element:4 element:5 element:6" {
		t.Errorf("//c = %s", got)
	}
	if got := show("//c[1]"); got != "element:1 element:3 element:4 element:5" {
		t.Errorf("//c[1] = %s", got)
	}
}
