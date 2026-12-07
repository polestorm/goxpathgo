package xpath

import (
	"context"
	"math"
	"strings"
	"testing"
)

const testDoc = `<doc xmlns:p="urn:p" xml:lang="en-GB">
<chapter n="1"><title>A</title><para>a1</para><para type="warning">a2</para></chapter>
<chapter n="2"><title>B</title><para>b1</para><!--c--><?pi data?></chapter>
<chapter n="3"><p:x p:a="7">px</p:x><para>c1</para><para>c2</para><para>c3</para></chapter>
</doc>`

func doc(t testing.TB, s string) *Document {
	t.Helper()
	d, err := Parse(strings.NewReader(s), ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

var testNamespaces = CompileOptions{Namespaces: Namespaces{"p": "urn:p"}}

var testVariables = VariableMap{{Local: "n"}: 2.0, {Local: "s"}: "b1"}

func eval(t *testing.T, n *Node, expr string) Value {
	t.Helper()
	e, err := Compile(expr, testNamespaces)
	if err != nil {
		t.Fatalf("compile %q: %v", expr, err)
	}
	v, err := e.Evaluate(context.Background(), n, EvalOptions{Variables: testVariables})
	if err != nil {
		t.Fatalf("eval %q: %v", expr, err)
	}
	return v
}

// show zapisuje wynik do porównania: zbiór węzłów jako wartości tekstowe rozdzielone |.
func show(v Value) string {
	if ns, ok := v.(NodeSet); ok {
		var parts []string
		for _, n := range ns {
			parts = append(parts, n.StringValue())
		}
		return "{" + strings.Join(parts, "|") + "}"
	}
	return ToString(v)
}

// REQ: XP-001, XP-003, XP-004, XP-006
func TestExpressions(t *testing.T) {
	d := doc(t, testDoc)
	root := d.Root()
	tests := []struct{ expr, want string }{
		// 2.5 skróty
		{"/doc/chapter[2]/title", "{B}"},
		{"//para", "{a1|a2|b1|c1|c2|c3}"},
		{"//chapter[3]/para[last()]", "{c3}"},
		{"//para[@type='warning']", "{a2}"},
		{"//para[@type=\"warning\"][1]", "{a2}"},
		{"//chapter[title='B']/para", "{b1}"},
		{"/doc/chapter[para][2]/@n", "{2}"},
		{"count(//chapter[para][@n > 1])", "2"},
		{"//para[position() = last() - 1]", "{a1|c2}"},
		{"/descendant::para[3]", "{b1}"},
		{"//chapter/para[2]", "{a2|c2}"},
		{"(//para)[2]", "{a2}"},
		{"//title/..", "{Aa1a2|Bb1}"},
		{"//para[1]/following-sibling::*", "{a2|c2|c3}"},
		{"//chapter[3]/para[1]/preceding-sibling::*", "{px}"},
		{"//chapter[3]/para[3]/preceding::para[1]", "{c2}"},
		{"(//chapter[3]/para[3]/preceding::para)[1]", "{a1}"},
		{"//chapter[2]/title/following::para[1]", "{b1}"},
		{"//p:x/ancestor::*", "{" + "\nAa1a2\nBb1\npxc1c2c3\n" + "|pxc1c2c3}"},
		{"//p:x/@p:a", "{7}"},
		{"//p:*", "{px}"},
		{"//comment()", "{c}"},
		{"//processing-instruction('pi')", "{data}"},
		{"//processing-instruction('other')", "{}"},
		{"//chapter[2]/node()[3]", "{c}"},
		{"//chapter/text()", "{}"},
		{"//para[. = $s]", "{b1}"},
		{"//chapter[$n]/title", "{B}"},
		{"//para | //title", "{A|a1|a2|B|b1|c1|c2|c3}"},
		{"local-name(//p:x)", "x"},
		{"name(//p:x/@p:a)", "p:a"},
		{"namespace-uri(//p:x)", "urn:p"},
		{"count(//p:x/namespace::*)", "2"},
		{"count(//para[lang('en')])", "6"},
		{"count(//para[lang('pl')])", "0"},
		// 3.4 porównania
		{"//para = 'c2'", "true"},
		{"//para != 'c2'", "true"},
		{"//chapter/@n > 2", "true"},
		{"//chapter/@n > 3", "false"},
		{"//chapter/@n = 2.0", "true"},
		{"//title = //para", "false"},
		{"//nothing = false()", "true"},
		{"true() = 'x'", "true"},
		{"1 = '1.0'", "true"},
		{"'1' = '1.0'", "false"},
		{"'abc' < 'abd'", "false"},
		{"2 < 3 and 3 > 2", "true"},
		{"1 or 0 and 0", "true"},
		// 3.5 liczby
		{"7 mod 3", "1"},
		{"-7 mod 3", "-1"},
		{"7 div 2", "3.5"},
		{"1 div 0", "Infinity"},
		{"-1 div 0", "-Infinity"},
		{"0 div 0", "NaN"},
		{"- - 3", "3"},
		{"2*3-1", "5"},
		{"0.1 + 0.2", "0.30000000000000004"},
		{"1000000 * 1000000 * 1000000 * 1000", "1000000000000000000000"},
		{"-0", "0"},
		{".5 + 1.", "1.5"},
		// 4 funkcje
		{"string(12.50)", "12.5"},
		{"concat('a', 1, true())", "a1true"},
		{"substring('12345', 1.5, 2.6)", "234"},
		{"substring('12345', 0, 3)", "12"},
		{"substring('12345', 0 div 0, 3)", ""},
		{"substring('12345', 1, 0 div 0)", ""},
		{"substring('12345', -42, 1 div 0)", "12345"},
		{"substring('12345', -1 div 0, 1 div 0)", ""},
		{"substring('zażółć', 3)", "żółć"},
		{"string-length('zażółć')", "6"},
		{"substring-before('1999/04/01', '/')", "1999"},
		{"substring-after('1999/04/01', '/')", "04/01"},
		{"substring-after('abc', '')", "abc"},
		{"normalize-space('  a \n\t b  ')", "a b"},
		{"translate('bar', 'abc', 'ABC')", "BAr"},
		{"translate('--aaa--', 'abc-', 'ABC')", "AAA"},
		{"starts-with('abc', 'ab')", "true"},
		{"contains('abc', 'd')", "false"},
		{"number(' 12 ')", "12"},
		{"number('1e3')", "NaN"},
		{"number('+1')", "NaN"},
		{"number('-.5')", "-0.5"},
		{"sum(//chapter/@n)", "6"},
		{"floor(-1.5)", "-2"},
		{"ceiling(1.2)", "2"},
		{"round(2.5)", "3"},
		{"round(-2.5)", "-2"},
		{"round(-0.4)", "0"},
		{"1 div round(-0.4)", "-Infinity"},
		{"boolean('')", "false"},
		{"boolean(//nothing)", "false"},
		{"not(0 div 0)", "true"},
		{"string(//para)", "a1"},
		{"string(/doc/chapter[1])", "Aa1a2"},
		// dodane przy przeniesieniu do goxpathgo
		{"//chapter[3]/para[3]/preceding::*", "{Aa1a2|A|a1|a2|Bb1|B|b1|px|c1|c2}"},
		{"//chapter[2]/title/preceding::*[1]", "{a2}"},
		{"count(//chapter[2]/@n/preceding::para)", "2"},
		{"count(//chapter[2]/@n/following::para)", "4"},
		{"//chapter[1]/para[2]/ancestor-or-self::*[1]", "{a2}"},
		{"count(//para/ancestor::*)", "4"},
		{"name(//p:x/namespace::*[1])", "p"},
		{"string(//p:x/namespace::xml)", "http://www.w3.org/XML/1998/namespace"},
		{"count(//namespace::*)", "26"},
		{"//para[3]", "{c3}"},
		{"//para[0]", "{}"},
		{"//para[1.5]", "{}"},
		{"round(0.49999999999999994)", "0"},
		{"round(-0.5)", "0"},
		{"round(4503599627370497)", "4503599627370497"},
		{"number('99999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999')", "Infinity"},
		{"substring('zażółć', 2, 3)", "ażó"},
		{"substring('12345', 2)", "2345"},
		{"substring('12345', 6)", ""},
		{"translate('zażółć', 'żół', 'zol')", "zazolć"},
		{"translate('aabb', 'aab', 'xyz')", "xxzz"},
		{"xml:a | //title", "{A|B}"},
	}
	for _, tt := range tests {
		if got := show(eval(t, root, tt.expr)); got != tt.want {
			t.Errorf("%s = %q, want %q", tt.expr, got, tt.want)
		}
	}
}

// REQ: XP-006
func TestContextFunctions(t *testing.T) {
	d := doc(t, testDoc)
	x := d.Root().Child(0).Child(5).Child(0) // p:x
	if got := show(eval(t, x, "string()")); got != "px" {
		t.Errorf("string() = %q", got)
	}
	if got := show(eval(t, x, "name()")); got != "p:x" {
		t.Errorf("name() = %q", got)
	}
	if got := show(eval(t, x, "../@n")); got != "{3}" {
		t.Errorf("../@n = %q", got)
	}
	if got := show(eval(t, x, "following::para[2]")); got != "{c2}" {
		t.Errorf("following::para[2] = %q", got)
	}
	if got := show(eval(t, x.AttrAt(0), "following::text()[1]")); got != "{px}" {
		t.Errorf("following of attribute = %q", got)
	}
}

// REQ: XP-005
func TestNumberToString(t *testing.T) {
	tests := map[float64]string{
		1: "1", -1: "-1", 0.5: "0.5", 1e21: "1000000000000000000000", 1e-7: "0.0000001",
		math.Copysign(0, -1): "0", 123456789.125: "123456789.125",
	}
	for f, want := range tests {
		if got := NumberToString(f); got != want {
			t.Errorf("NumberToString(%v) = %q, want %q", f, got, want)
		}
	}
}

// REQ: XP-001
func TestSyntaxErrors(t *testing.T) {
	tests := map[string]string{
		"":              CodeSyntax,
		"//":            CodeSyntax,
		"a[":            CodeSyntax,
		"'abc":          CodeSyntax,
		"foo()":         CodeUnknownFunction,
		"concat('a')":   CodeArity,
		"q:a":           CodeUnknownPrefix,
		"bogus::a":      CodeSyntax,
		"1 +":           CodeSyntax,
		"a b":           CodeSyntax,
		"$":             CodeSyntax,
		"count(1, 2)":   CodeArity,
		"child::text":   "",
		"div div div":   "",
		"*  * *":        "",
		"and":           "",
		"a/and/or[or]":  "",
		"@*[1] | /":     "",
		"- -1":          "",
		"(1)[1]":        "",
		"$n[1]/a":       "",
		"text ()":       "",
		"//para[1 = 1]": "",
	}
	for expr, code := range tests {
		_, err := Compile(expr, CompileOptions{})
		got := ""
		if err != nil {
			got = err.(*Error).Code
		}
		if got != code {
			t.Errorf("Compile(%q): code %q, want %q (err %v)", expr, got, code, err)
		}
	}
}

// TestNumberToStringIntegers: liczba całkowita ma zapis dokładny, także powyżej 2^53 (XPath 4.2).
// REQ: XP-005
func TestNumberToStringIntegers(t *testing.T) {
	for _, c := range []struct {
		f    float64
		want string
	}{
		{9007199254740992, "9007199254740992"},
		{9007199254740993, "9007199254740992"},
		{12345678901234567890, "12345678901234567168"},
		{-12345678901234567890, "-12345678901234567168"},
		{1e21, "1000000000000000000000"},
		{1e24, "999999999999999983222784"},
		{123456789012, "123456789012"},
		{math.MaxFloat64, "179769313486231570814527423731704356798070567525844996598917476803157260780028538760589558632766878171540458953514382464234321326889464182768467546703537516986049910576551282076245490090389328944075868508455133942304583236903222948165808559332123348274797826204144723168738177180919299881250404026184124858368"},
		{0.5, "0.5"},
		{1e21 + 0.5, "1000000000000000000000"},
	} {
		if got := NumberToString(c.f); got != c.want {
			t.Errorf("NumberToString(%g) = %s, want %s", c.f, got, c.want)
		}
	}
}
