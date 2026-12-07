package xpath

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/polestorm/goxmlgo/xmltree"
)

// fuzzOptions: mały budżet kroków, żeby jedno wejście nie zajęło fuzzera na długo.
var fuzzOptions = EvalOptions{MaxSteps: 200_000, MaxNodeSet: 50_000, MaxStringLength: 1 << 20}

// FuzzCompileEval: dowolne wyrażenie kończy się wartością albo *Error, bez paniki; zbiór węzłów w wyniku jest
// w kolejności dokumentu i bez powtórzeń.
// REQ: XP-008
func FuzzCompileEval(f *testing.F) {
	for _, s := range []string{"1 + 2 * 3", "//a[@b='c']/text()", "substring('abc', 1.5, 2)", "count(//*) div 0",
		"a | b/c[last()]", "-'1' = 1", "string(1e3)", "ancestor-or-self::node()[2]", "translate('a','a','b')",
		"*[. = 'x' or position() mod 2]", "../@*", "id('x y')/self::*", "concat('a', \"b\", 1 > 2)",
		"//d/preceding::node()", "//namespace::*", "//c/following::*[1]", "(//b | //d)[last()]/..", "$v", "//*[lang('en')]",
		"substring(/, 0 div 0)", "sum(//b) >= number(//c)", "//b = //c", "normalize-space(/)", "name(//@*[2])"} {
		f.Add(s)
	}
	d := doc(f, `<a b="c" id="x" xml:lang="en" xmlns:p="urn:p"><b>1</b><c xml:id="y">x<d/></c><!--k--><?pi z?><p:e p:f="g"/></a>`)
	ctxNode := d.Root().Child(0).Child(1)
	f.Fuzz(func(t *testing.T, src string) {
		e, err := Compile(src, CompileOptions{Namespaces: Namespaces{"p": "urn:p"}})
		if err != nil {
			if _, ok := err.(*Error); !ok {
				t.Fatalf("Compile error is %T", err)
			}
			return
		}
		for _, n := range []*Node{d.Root(), ctxNode} {
			v, err := e.Evaluate(context.Background(), n, fuzzOptions)
			if err != nil {
				if _, ok := err.(*Error); !ok {
					t.Fatalf("Evaluate error is %T", err)
				}
				continue
			}
			if !validValue(v) {
				t.Fatalf("value of type %T", v)
			}
			if ns, ok := v.(NodeSet); ok {
				for i := 1; i < len(ns); i++ {
					if !Before(ns[i-1], ns[i]) {
						t.Fatalf("node-set of %q is not in document order at %d", src, i)
					}
				}
			}
		}
	})
}

// FuzzPattern: dowolny wzorzec kończy się alternatywami albo *Error; dopasowanie każdego węzła bez paniki.
// REQ: XP-008
func FuzzPattern(f *testing.F) {
	for _, s := range []string{"/", "a", "a/b", "//c[2]", "id('y')//d", "@*", "p:*", "text()[. = 'x']", "b | c | /a",
		"*[last()]", "a//b[position() = 1]/@c", "processing-instruction('pi')", "node()", "c[d][1]"} {
		f.Add(s)
	}
	d := doc(f, `<a b="c" xmlns:p="urn:p"><b>1</b><c xml:id="y">x<d/><d/></c><!--k--><?pi z?><p:e p:f="g"/></a>`)
	var nodes []*Node
	var walk func(n *Node)
	walk = func(n *Node) {
		nodes = append(nodes, n)
		nodes = append(nodes, n.attrs...)
		for _, c := range n.children {
			walk(c)
		}
	}
	walk(d.Root())
	f.Fuzz(func(t *testing.T, src string) {
		alts, err := CompilePattern(src, CompileOptions{Namespaces: Namespaces{"p": "urn:p"}})
		if err != nil {
			if _, ok := err.(*Error); !ok {
				t.Fatalf("CompilePattern error is %T", err)
			}
			return
		}
		for _, p := range alts {
			for _, n := range nodes {
				if _, err := p.Matches(context.Background(), n, fuzzOptions); err != nil {
					if _, ok := err.(*Error); !ok {
						t.Fatalf("Matches error is %T", err)
					}
				}
			}
		}
	})
}

// FuzzParse: dowolne bajty kończą się dokumentem albo *Error; dokument ze strumienia jest równy dokumentowi
// z drzewa goxmlgo, a jego kopia Builderem ma tę samą treść.
// REQ: SAFE-006
func FuzzParse(f *testing.F) {
	for _, s := range []string{modelDoc, testDoc, `<a/>`, `<a>x<![CDATA[y]]>z</a>`, `<a xmlns="u"><b xmlns=""/></a>`,
		`<?xml version="1.0" encoding="ISO-8859-1"?><a b="&#233;">&lt;</a>`, `<a><b></a>`, ``} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, src []byte) {
		opts := ParseOptions{MaxNodes: 100_000, IDAttributes: []string{"Id"}}
		d, err := Parse(bytes.NewReader(src), opts)
		x, xerr := xmltree.Parse(bytes.NewReader(src), xmltree.Options{})
		if err != nil {
			if _, ok := err.(*Error); !ok {
				t.Fatalf("Parse error is %T", err)
			}
			if xerr == nil && err.(*Error).Code == CodeDocument {
				t.Fatalf("Parse refused a document that goxmlgo reads: %v", err)
			}
			return
		}
		got := dump(d.Root())
		if strings.Contains(got, "BAD ") {
			t.Fatalf("broken links:\n%s", got)
		}
		if xerr != nil {
			return // limit węzłów drzewa goxmlgo liczy inaczej; brak porównania
		}
		ft, err := FromTree(x, opts)
		if err != nil {
			t.Fatalf("FromTree: %v", err)
		}
		if want := dump(ft.Root()); got != want {
			t.Fatalf("Parse and FromTree differ:\n%s\n---\n%s", got, want)
		}
		b := NewBuilder(BuildOptions{})
		if err := b.Copy(d.Root()); err != nil {
			t.Fatalf("Copy: %v", err)
		}
		c, err := b.Document()
		if err != nil {
			t.Fatalf("Document: %v", err)
		}
		if c.NumNodes() != d.NumNodes() || c.Root().StringValue() != d.Root().StringValue() {
			t.Fatalf("the copy differs: %d and %d nodes", c.NumNodes(), d.NumNodes())
		}
	})
}
