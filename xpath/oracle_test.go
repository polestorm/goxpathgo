package xpath

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Porównanie z wyrocznią: testdata/oracle/expected.tsv to wyniki xsltproc (libxml2 jako czarna skrzynka) dla
// wyrażeń z cases.txt, zapisane przez tools/oracle. Wynik ma być taki sam, z wyjątkiem przypadków wypisanych
// w differences.tsv, gdzie trzymamy się rekomendacji (ADR 0003): tam wynik ma być dokładnie ten zapisany.

var oracleNamespaces = CompileOptions{Namespaces: Namespaces{"p": "urn:p", "q": "urn:q", "d": "urn:d"}}

// oraclePath zapisuje tożsamość węzła tak samo jak szablon „path” w tools/oracle.
func oraclePath(n *Node) string {
	var b strings.Builder
	var elems []*Node
	for e := n; e != nil; e = e.Parent() {
		if e.Kind() == KindElement {
			elems = append(elems, e)
		}
	}
	slices.Reverse(elems)
	for _, e := range elems {
		k := 1
		for s := e.PrevSibling(); s != nil; s = s.PrevSibling() {
			if s.Kind() == KindElement {
				k++
			}
		}
		b.WriteString("/" + e.QName() + "[" + strconv.Itoa(k) + "]")
	}
	sameKind := func() string {
		k := 1
		for s := n.PrevSibling(); s != nil; s = s.PrevSibling() {
			if s.Kind() == n.Kind() {
				k++
			}
		}
		return "[" + strconv.Itoa(k) + "]"
	}
	switch n.Kind() {
	case KindRoot:
		b.WriteString("/")
	case KindText:
		b.WriteString("/text()" + sameKind())
	case KindComment:
		b.WriteString("/comment()" + sameKind())
	case KindProcInst:
		b.WriteString("/processing-instruction()" + sameKind())
	case KindAttribute:
		b.WriteString("/@" + n.QName())
	case KindNamespace:
		b.WriteString("/namespace::" + n.Local())
	}
	return b.String()
}

func oracleShow(v Value) string {
	switch x := v.(type) {
	case NodeSet:
		parts := []string{"node-set"}
		for _, n := range x {
			parts = append(parts, oraclePath(n))
		}
		return strings.Join(parts, " ")
	case string:
		return "string " + strconv.Quote(x)
	case float64:
		return "number " + NumberToString(x)
	case bool:
		return "boolean " + strconv.FormatBool(x)
	}
	return "unknown"
}

// oracleEqual porównuje wyniki. Zbiór węzłów w XPath 1.0 nie ma kolejności, a xsl:for-each wyroczni nie zawsze
// podaje węzły w kolejności dokumentu (i kolejność węzłów przestrzeni nazw zależy od implementacji, XPath 5.4),
// więc zbiory porównujemy bez kolejności; kolejność naszego wyniku sprawdza TestOracle osobno.
func oracleEqual(a, b string) bool {
	if a == b {
		return true
	}
	if !strings.HasPrefix(a, "node-set ") || !strings.HasPrefix(b, "node-set ") {
		return false
	}
	x, y := strings.Fields(a), strings.Fields(b)
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(x, y)
}

func readTSV(t *testing.T, path string, fields int) [][]string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out [][]string
	for i, line := range strings.Split(string(b), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != fields {
			t.Fatalf("%s:%d: %d fields, want %d", path, i+1, len(f), fields)
		}
		out = append(out, f)
	}
	return out
}

// REQ: XP-001, XP-002, XP-003, XP-004, XP-005, XP-006, XP-008
func TestOracle(t *testing.T) {
	root := filepath.Join("..", "testdata", "oracle")
	type key struct{ doc, ctx, expr string }
	type diff struct {
		ours, reason string
		seen         bool
	}
	diffs := map[key]*diff{}
	adr, err := os.ReadFile(filepath.Join("..", "docs", "adr", "0003-spec-over-libxml2.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range readTSV(t, filepath.Join(root, "differences.tsv"), 5) {
		if !strings.Contains(string(adr), "| `"+f[4]+"` |") {
			t.Errorf("differences.tsv: reason %q is not in ADR 0003", f[4])
		}
		diffs[key{f[0], f[1], f[2]}] = &diff{ours: f[3], reason: f[4]}
	}
	docs := map[string]*Document{}
	ctx := context.Background()
	equal, different := 0, 0
	for _, f := range readTSV(t, filepath.Join(root, "expected.tsv"), 4) {
		k, want := key{f[0], f[1], f[2]}, f[3]
		d := docs[k.doc]
		if d == nil {
			src, err := os.Open(filepath.Join(root, "docs", k.doc))
			if err != nil {
				t.Fatal(err)
			}
			d, err = Parse(src, ParseOptions{})
			src.Close()
			if err != nil {
				t.Fatalf("%s: %v", k.doc, err)
			}
			docs[k.doc] = d
		}
		vars := VariableMap{{Local: "n"}: 2.0, {Local: "s"}: "b1", {Local: "t"}: true, {Local: "e"}: "",
			{Local: "first"}: NodeSet{d.Root().FirstChild()}}
		for c := d.Root().FirstChild(); c != nil; c = c.NextSibling() {
			if c.Kind() == KindElement {
				vars[Name{Local: "first"}] = NodeSet{c}
			}
		}
		ce, err := Compile(k.ctx, oracleNamespaces)
		if err != nil {
			t.Fatalf("context %q: %v", k.ctx, err)
		}
		cv, err := ce.Evaluate(ctx, d.Root(), EvalOptions{Variables: vars})
		cn, _ := cv.(NodeSet)
		if err != nil || len(cn) != 1 {
			t.Fatalf("context %q of %s does not select one node (%v)", k.ctx, k.doc, err)
		}
		got := "error"
		if e, err := Compile(k.expr, oracleNamespaces); err == nil {
			if v, err := e.Evaluate(ctx, cn[0], EvalOptions{Variables: vars}); err == nil {
				got = oracleShow(v)
				if ns, ok := v.(NodeSet); ok {
					for i := 1; i < len(ns); i++ {
						if !Before(ns[i-1], ns[i]) {
							t.Errorf("%s | %s | %s: the node-set is not in document order", k.doc, k.ctx, k.expr)
							break
						}
					}
				}
			}
		}
		dd := diffs[k]
		switch {
		case oracleEqual(want, got):
			equal++
			if dd != nil {
				t.Errorf("%s | %s | %s: listed in differences.tsv but equal to the oracle (%s)", k.doc, k.ctx, k.expr, got)
			}
		case dd == nil:
			t.Errorf("DIFF\t%s\t%s\t%s\t%s\t(oracle: %s)", k.doc, k.ctx, k.expr, got, want)
		case dd.ours != got:
			t.Errorf("%s | %s | %s: got %s, differences.tsv says %s (oracle: %s)", k.doc, k.ctx, k.expr, got, dd.ours, want)
		default:
			different++
		}
		if dd != nil {
			dd.seen = true
		}
	}
	for k, dd := range diffs {
		if !dd.seen {
			t.Errorf("differences.tsv: %s | %s | %s is not in expected.tsv", k.doc, k.ctx, k.expr)
		}
	}
	t.Logf("oracle: %d equal, %d different on purpose", equal, different)
}
