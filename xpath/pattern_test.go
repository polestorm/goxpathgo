package xpath

import (
	"context"
	"strings"
	"testing"
)

// matching zwraca wartości tekstowe węzłów dokumentu (elementy, atrybuty, tekst) pasujących do wzorca.
func matching(t *testing.T, d *Document, src string) string {
	t.Helper()
	alts, err := CompilePattern(src, testNamespaces)
	if err != nil {
		t.Fatalf("CompilePattern(%q): %v", src, err)
	}
	var got []string
	var walk func(n *Node)
	walk = func(n *Node) {
		cands := append([]*Node{n}, n.Attrs()...)
		for _, c := range cands {
			for _, a := range alts {
				ok, err := a.Matches(context.Background(), c, EvalOptions{Variables: testVariables})
				if err != nil {
					t.Fatalf("%q: %v", src, err)
				}
				if ok {
					label := c.StringValue()
					if c.Kind() == KindRoot {
						label = "ROOT"
					}
					got = append(got, label)
					break
				}
			}
		}
		for _, ch := range n.Children() {
			walk(ch)
		}
	}
	walk(d.Root())
	return strings.Join(got, "|")
}

// REQ: XP-007
func TestPatterns(t *testing.T) {
	d := doc(t, testDoc)
	tests := []struct{ pattern, want string }{
		{"/", "ROOT"},
		{"title", "A|B"},
		{"chapter/title", "A|B"},
		{"/doc/chapter/title", "A|B"},
		{"/chapter", ""},
		{"doc//para", "a1|a2|b1|c1|c2|c3"},
		{"//para[2]", "a2|c2"},
		{"para[last()]", "a2|b1|c3"},
		{"chapter[$n]/title", "B"},
		{"*[local-name()='title'] | *[local-name()='x']", "A|B|px"},
		{"*[local-name()='chapter']/*[local-name()='title']", "A|B"},
		{"@n", "1|2|3"},
		{"chapter/@n[. > 1]", "2|3"},
		{"p:*", "px"},
		{"@p:a", "7"},
		{"text()[. = 'b1']", "b1"},
		{"comment()", "c"},
		{"processing-instruction('pi')", "data"},
		{"para[@type]", "a2"},
		{"child::para[position() = 1]", "a1|b1|c1"},
		// dodane przy przeniesieniu do goxpathgo
		{"/doc//chapter[3]/para[last()]", "c3"},
	}
	for _, tt := range tests {
		if got := matching(t, d, tt.pattern); got != tt.want {
			t.Errorf("pattern %q matched %q, want %q", tt.pattern, got, tt.want)
		}
	}
}

// REQ: XP-007
func TestPatternPriority(t *testing.T) {
	tests := map[string][]float64{
		"para":                          {0},
		"@n":                            {0},
		"child::para":                   {0},
		"p:*":                           {-0.25},
		"*":                             {-0.5},
		"@*":                            {-0.5},
		"node()":                        {-0.5},
		"text()":                        {-0.5},
		"processing-instruction('pi')":  {0},
		"processing-instruction()":      {-0.5},
		"chapter/para":                  {0.5},
		"para[1]":                       {0.5},
		"//para":                        {0.5},
		"/":                             {0.5},
		"*[local-name()='a'] | b | p:*": {0.5, 0, -0.25},
	}
	for src, want := range tests {
		alts, err := CompilePattern(src, testNamespaces)
		if err != nil {
			t.Fatalf("%q: %v", src, err)
		}
		if len(alts) != len(want) {
			t.Fatalf("%q: %d alternatives", src, len(alts))
		}
		for i, a := range alts {
			if a.DefaultPriority() != want[i] {
				t.Errorf("%q alternative %d: priority %v, want %v", src, i, a.DefaultPriority(), want[i])
			}
		}
	}
}

// REQ: XP-007
func TestNotPatterns(t *testing.T) {
	for _, src := range []string{"1", "$x", "../a", "a/..", "ancestor::a", "a | 1", "concat('a','b')", "descendant::a", "id($x)"} {
		if _, err := CompilePattern(src, CompileOptions{}); err == nil || err.(*Error).Code != CodePattern {
			t.Errorf("CompilePattern(%q) = %v, want %s", src, err, CodePattern)
		}
	}
}

// REQ: XP-007
func TestPatternAnchors(t *testing.T) {
	d := doc(t, `<list><item xml:id="i1"><b>one</b><sub><b>deep</b></sub></item><item xml:id="i2"><b>two</b></item></list>`)
	tests := []struct{ pattern, want string }{
		{"id('i2')", "two"},
		{"id('i2')/b", "two"},
		{"id('i1')//b", "one|deep"},
		{"id('i1 i2')/b", "one|two"},
		{"id('none')/b", ""},
		{"item//b[1]", "one|deep|two"},
		{"/list/item[2]/b", "two"},
		{"//sub/b", "deep"},
	}
	for _, tt := range tests {
		if got := matching(t, d, tt.pattern); got != tt.want {
			t.Errorf("pattern %q matched %q, want %q", tt.pattern, got, tt.want)
		}
	}
}

// TestPatternPositionForms: pozycja w predykacie wzorca w mniej oczywistych zapisach i szybka ścieżka [k].
// REQ: XP-007
func TestPatternPositionForms(t *testing.T) {
	d := doc(t, `<r><a/><b/><a/><a/><b/></r>`)
	kids := d.Root().FirstChild().Children()
	for _, c := range []struct {
		pattern string
		want    string // dla każdego dziecka r: 1 pasuje, 0 nie
	}{
		{"a[1]", "10000"},
		{"a[2]", "00100"},
		{"a[3]", "00010"},
		{"a[4]", "00000"},
		{"a[0]", "00000"},
		{"a[1.5]", "00000"},
		{"*[2]", "01000"},
		{"*[5]", "00001"},
		{"b[2]", "00001"},
		{"a[-position() = -2]", "00100"},
		{"a[-(position()) = -3]", "00010"},
		{"a[last()]", "00010"},
		{"a[(position() = 1)]", "10000"},
		{"a[position() = 2 or position() = 3]", "00110"},
		{"a[2][1]", "00100"},
		{"a[1][2]", "00000"},
		{"r/a[2]", "00100"},
	} {
		ps, err := CompilePattern(c.pattern, CompileOptions{})
		if err != nil {
			t.Fatalf("%s: %v", c.pattern, err)
		}
		got := ""
		for _, k := range kids {
			ok, err := ps[0].Matches(context.Background(), k, EvalOptions{})
			if err != nil {
				t.Fatalf("%s: %v", c.pattern, err)
			}
			if ok {
				got += "1"
			} else {
				got += "0"
			}
		}
		if got != c.want {
			t.Errorf("%s: matches %s, want %s", c.pattern, got, c.want)
		}
	}
}
