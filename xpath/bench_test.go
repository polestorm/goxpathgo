package xpath

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/polestorm/goxmlgo/xmlreader"
	"github.com/polestorm/goxmlgo/xmltree"
)

// benchDocument buduje powtarzalny dokument: katalog z n pozycjami, każda z atrybutami, czterema elementami
// i tekstem (ok. 190 bajtów i 14 węzłów na pozycję).
func benchDocument(n int) []byte {
	var b bytes.Buffer
	b.WriteString(`<catalog xmlns:p="urn:p">` + "\n")
	for i := 1; i <= n; i++ {
		id := strconv.Itoa(i)
		b.WriteString(`<item id="` + id + `" kind="k` + strconv.Itoa(i%7) + `"><name>Item ` + id + `</name><price>` +
			strconv.Itoa(i%100) + `.` + strconv.Itoa(i%10) + `0</price><p:tag p:w="` + strconv.Itoa(i%3) + `">t` +
			strconv.Itoa(i%13) + `</p:tag><note>Some text of item ` + id + `.</note></item>` + "\n")
	}
	b.WriteString(`</catalog>`)
	return b.Bytes()
}

const benchItems = 5000

func BenchmarkParse(b *testing.B) {
	src := benchDocument(benchItems)
	b.SetBytes(int64(len(src)))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Parse(bytes.NewReader(src), ParseOptions{}); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkReader mierzy samo czytanie tokenów przez goxmlgo, bez budowy modelu: różnica wobec BenchmarkParse
// to koszt tego pakietu.
func BenchmarkReader(b *testing.B) {
	src := benchDocument(benchItems)
	b.SetBytes(int64(len(src)))
	b.ReportAllocs()
	for b.Loop() {
		r := xmlreader.New(bytes.NewReader(src), xmlreader.Options{})
		for {
			if _, err := r.Next(); err == io.EOF {
				break
			} else if err != nil {
				b.Fatal(err)
			}
		}
	}
}

func BenchmarkFromTree(b *testing.B) {
	src := benchDocument(benchItems)
	tree, err := xmltree.Parse(bytes.NewReader(src), xmltree.Options{})
	if err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(src)))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := FromTree(tree, ParseOptions{}); err != nil {
			b.Fatal(err)
		}
	}
}

// oracleExprs zwraca wyrażenia korpusu wyroczni z dokumentu chapters.xml i kontekstu korzenia, które się kompilują.
func oracleExprs(b *testing.B) []string {
	raw, err := os.ReadFile(filepath.Join("..", "testdata", "oracle", "expected.tsv"))
	if err != nil {
		b.Fatal(err)
	}
	var out []string
	for _, line := range strings.Split(string(raw), "\n") {
		f := strings.Split(line, "\t")
		if len(f) != 4 || f[0] != "chapters.xml" || f[1] != "/" {
			continue
		}
		if _, err := Compile(f[2], oracleNamespaces); err == nil {
			out = append(out, f[2])
		}
	}
	return out
}

// BenchmarkCompileCorpus: kompilacja wyrażeń korpusu wyroczni; ns/expr to czas na jedno wyrażenie.
func BenchmarkCompileCorpus(b *testing.B) {
	exprs := oracleExprs(b)
	b.ReportAllocs()
	for b.Loop() {
		for _, e := range exprs {
			if _, err := Compile(e, oracleNamespaces); err != nil {
				b.Fatal(err)
			}
		}
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*len(exprs)), "ns/expr")
}

// BenchmarkEvaluateCorpus: wartościowanie tych samych wyrażeń na małym dokumencie (chapters.xml).
func BenchmarkEvaluateCorpus(b *testing.B) {
	src, err := os.ReadFile(filepath.Join("..", "testdata", "oracle", "docs", "chapters.xml"))
	if err != nil {
		b.Fatal(err)
	}
	d, err := Parse(bytes.NewReader(src), ParseOptions{})
	if err != nil {
		b.Fatal(err)
	}
	vars := VariableMap{{Local: "n"}: 2.0, {Local: "s"}: "b1", {Local: "t"}: true, {Local: "e"}: "",
		{Local: "first"}: NodeSet{d.Root().LastChild().PrevSibling()}}
	var compiled []*Expr
	for _, s := range oracleExprs(b) {
		e, _ := Compile(s, oracleNamespaces)
		if _, err := e.Evaluate(context.Background(), d.Root(), EvalOptions{Variables: vars}); err == nil {
			compiled = append(compiled, e)
		}
	}
	ctx := context.Background()
	b.ReportAllocs()
	for b.Loop() {
		for _, e := range compiled {
			if _, err := e.Evaluate(ctx, d.Root(), EvalOptions{Variables: vars}); err != nil {
				b.Fatal(err)
			}
		}
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*len(compiled)), "ns/expr")
}

// BenchmarkEvaluate: typowe wyrażenia na dokumencie z 5000 pozycji (ok. 70 000 węzłów).
func BenchmarkEvaluate(b *testing.B) {
	d, err := Parse(bytes.NewReader(benchDocument(benchItems)), ParseOptions{})
	if err != nil {
		b.Fatal(err)
	}
	ctx := context.Background()
	for _, c := range []struct{ name, expr string }{
		{"child-path", "/catalog/item/name"},
		{"descendant", "//name"},
		{"count-descendant", "count(//item)"},
		{"attribute-equals", "/catalog/item[@id = '2500']"},
		{"descendant-attribute-equals", "//item[@id = '2500']/name"},
		{"position", "/catalog/item[2500]/name"},
		{"last", "/catalog/item[last()]/name"},
		{"number-compare", "/catalog/item[price > 90]"},
		{"sum", "sum(/catalog/item/price)"},
		{"string-function", "/catalog/item[contains(note, 'item 49')]"},
		{"prefixed", "//p:tag[@p:w = '1']"},
		{"union", "/catalog/item[@kind = 'k1'] | /catalog/item[@kind = 'k2']"},
		{"preceding-sibling", "/catalog/item[4000]/preceding-sibling::item[1]/name"},
		{"following", "count(/catalog/item[4000]/following::name)"},
		{"ancestor", "//note[. = 'Some text of item 4000.']/ancestor::item/@id"},
		{"string-value", "string(/catalog)"},
	} {
		e, err := Compile(c.expr, oracleNamespaces)
		if err != nil {
			b.Fatal(err)
		}
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := e.Evaluate(ctx, d.Root(), EvalOptions{}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkPatternMatch: dopasowanie wzorców XSLT do każdego elementu dokumentu z 5000 pozycji.
func BenchmarkPatternMatch(b *testing.B) {
	d, err := Parse(bytes.NewReader(benchDocument(benchItems)), ParseOptions{})
	if err != nil {
		b.Fatal(err)
	}
	e, _ := Compile("//*", CompileOptions{})
	v, err := e.Evaluate(context.Background(), d.Root(), EvalOptions{})
	if err != nil {
		b.Fatal(err)
	}
	nodes := v.(NodeSet)
	ctx := context.Background()
	for _, c := range []struct{ name, pattern string }{
		{"name", "name"},
		{"path", "catalog/item/name"},
		{"predicate", "item[@kind = 'k3']"},
		{"descendant", "catalog//p:tag"},
		{"position", "item[1]"},
	} {
		ps, err := CompilePattern(c.pattern, oracleNamespaces)
		if err != nil {
			b.Fatal(err)
		}
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				for _, n := range nodes {
					if _, err := ps[0].Matches(ctx, n, EvalOptions{}); err != nil {
						b.Fatal(err)
					}
				}
			}
			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*len(nodes)), "ns/node")
		})
	}
}
