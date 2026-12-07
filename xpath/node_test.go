package xpath

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/polestorm/goxmlgo/xmlreader"
	"github.com/polestorm/goxmlgo/xmltree"
)

// dump zapisuje cały model: rodzaj, nazwę, wartość, numer kolejności, deklaracje, atrybuty i dzieci.
func dump(n *Node) string {
	var b strings.Builder
	var walk func(n *Node, depth int)
	walk = func(n *Node, depth int) {
		fmt.Fprintf(&b, "%*s%s #%d {%s}%s %q", depth*2, "", n.Kind(), n.order, n.Space(), n.QName(), n.Value())
		for _, d := range n.DeclaredNamespaces() {
			fmt.Fprintf(&b, " xmlns:%s=%q", d.Prefix, d.URI)
		}
		fmt.Fprintf(&b, " @%d:%d\n", n.Line(), n.Column())
		for i := 0; i < n.NumAttrs(); i++ {
			a := n.AttrAt(i)
			if a.Parent() != n {
				fmt.Fprintf(&b, "BAD PARENT of attribute %s\n", a.QName())
			}
			walk(a, depth+1)
		}
		for i := 0; i < n.NumChildren(); i++ {
			c := n.Child(i)
			if c.Parent() != n || int(c.index) != i || c.Document() != n.Document() {
				fmt.Fprintf(&b, "BAD LINKS of child %d\n", i)
			}
			walk(c, depth+1)
		}
	}
	walk(n, 0)
	return b.String()
}

func fromTree(t testing.TB, s string, opts ParseOptions) *Document {
	t.Helper()
	x, err := xmltree.Parse(strings.NewReader(s), xmltree.Options{})
	if err != nil {
		t.Fatal(err)
	}
	d, err := FromTree(x, opts)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

const modelDoc = `<?xml version="1.0"?>
<!DOCTYPE a [<!ATTLIST b code ID #IMPLIED kind CDATA "plain"> <!ENTITY e "ent">]>
<!-- before -->
<?first one?>
<a xmlns="urn:d" xmlns:p="urn:p" p:x="1" y="2">x<![CDATA[<y>]]>z&e;<!--c--><b code="k1"/> <b xml:id="k2" xmlns="">t<?pi  data ?></b>
<p:c Id="k3"><![CDATA[]]></p:c></a>
<!-- after -->`

// REQ: XP-002, MOD-001
func TestParseMergesTextAndCDATA(t *testing.T) {
	d := doc(t, `<a>x<![CDATA[<y>]]>z<!--c--><b/></a>`)
	a := d.Root().Child(0)
	if a.NumChildren() != 3 || a.Child(0).Kind() != KindText || a.Child(0).Value() != "x<y>z" {
		t.Fatalf("children:\n%s", dump(a))
	}
	if a.StringValue() != "x<y>z" {
		t.Errorf("string value %q", a.StringValue())
	}
	if n := d.NumNodes(); n != 5 {
		t.Errorf("NumNodes = %d, want 5", n)
	}
}

// Budowa ze strumienia i z drzewa goxmlgo daje ten sam model, z tymi samymi numerami kolejności i miejscami
// w źródle.
// REQ: MOD-001, MOD-003
func TestParseEqualsFromTree(t *testing.T) {
	for _, src := range []string{modelDoc, testDoc, `<a/>`, `<a>  <b/>  </a>`, `<a><![CDATA[]]></a>`} {
		opts := ParseOptions{IDAttributes: []string{"Id"}}
		p, err := Parse(strings.NewReader(src), opts)
		if err != nil {
			t.Fatal(err)
		}
		f := fromTree(t, src, opts)
		if dp, df := dump(p.Root()), dump(f.Root()); dp != df {
			t.Errorf("Parse and FromTree differ for %q:\n%s\n---\n%s", src, dp, df)
		}
		if p.NumNodes() != f.NumNodes() {
			t.Errorf("NumNodes %d and %d", p.NumNodes(), f.NumNodes())
		}
	}
}

// REQ: XP-002, MOD-001
func TestModelOfDocument(t *testing.T) {
	d := doc(t, modelDoc)
	root := d.Root()
	// korzeń: komentarz, instrukcja, element, komentarz; białe znaki poza elementem nie są węzłami
	kinds := ""
	for _, c := range root.Children() {
		kinds += c.Kind().String() + " "
	}
	if kinds != "comment processing-instruction element comment " {
		t.Fatalf("children of the root: %s", kinds)
	}
	if root.Parent() != nil || root.Kind() != KindRoot || root.Document() != d || d.Root() != root {
		t.Error("root links")
	}
	a := root.Child(2)
	if a.Space() != "urn:d" || a.Local() != "a" || a.Prefix() != "" || a.QName() != "a" {
		t.Errorf("name of a: %q %q %q", a.Space(), a.Local(), a.Prefix())
	}
	if got := a.Child(0).Value(); got != "x<y>zent" {
		t.Errorf("merged text %q", got)
	}
	if v, ok := a.Attr("urn:p", "x"); !ok || v != "1" {
		t.Errorf("p:x = %q, %v", v, ok)
	}
	if _, ok := a.Attr("", "x"); ok {
		t.Error("x without a namespace found")
	}
	b1 := a.Child(2)
	if v, _ := b1.Attr("", "kind"); v != "plain" || b1.NumAttrs() != 2 {
		t.Errorf("default attribute from the DTD: %q, %d attributes", v, b1.NumAttrs())
	}
	b2 := a.Child(4)
	if b2.Space() != "" || b2.StringValue() != "t" || b2.Child(1).Local() != "pi" || b2.Child(1).Value() != "data " {
		t.Errorf("b2:\n%s", dump(b2))
	}
	c := a.Child(6)
	if c.QName() != "p:c" || c.NumChildren() != 0 {
		t.Errorf("empty CDATA must not make a text node:\n%s", dump(c))
	}
	// rodzeństwo
	if b1.NextSibling().Kind() != KindText || b1.NextSibling().NextSibling() != b2 || b2.PrevSibling().PrevSibling() != b1 {
		t.Error("sibling links")
	}
	if a.FirstChild() != a.Child(0) || a.LastChild() != c || c.NextSibling() != nil || a.FirstChild().PrevSibling() != nil {
		t.Error("first and last child")
	}
	if at := a.AttrAt(0); at.NextSibling() != nil || at.PrevSibling() != nil || at.Kind() != KindAttribute {
		t.Error("an attribute has no siblings")
	}
	if a.Child(-1) != nil || a.Child(99) != nil || a.AttrAt(2) != nil {
		t.Error("out of range")
	}
	// miejsce w źródle
	if a.Line() != 5 || a.Column() != 1 || root.Line() != 0 {
		t.Errorf("a at %d:%d", a.Line(), a.Column())
	}
	if at := a.AttrAt(1); at.Line() != 5 || at.Column() == 0 {
		t.Errorf("attribute y at %d:%d", at.Line(), at.Column())
	}
}

// Wynik metod nie daje dostępu do wnętrza węzła.
// REQ: MOD-004
func TestAccessorsReturnCopies(t *testing.T) {
	d := doc(t, `<a xmlns:p="urn:p" x="1"><b/><c/></a>`)
	a := d.Root().Child(0)
	before := dump(d.Root())
	ch := a.Children()
	ch[0], ch[1] = ch[1], ch[0]
	_ = append(ch[:1], a)
	at := a.Attrs()
	at[0] = nil
	ds := a.DeclaredNamespaces()
	ds[0].URI = "urn:changed"
	sc := a.InScopeNamespaces()
	sc[0].URI = "urn:changed"
	if after := dump(d.Root()); after != before {
		t.Errorf("the document changed:\n%s\n---\n%s", before, after)
	}
	if u, _ := a.LookupNamespace("p"); u != "urn:p" {
		t.Errorf("p bound to %q", u)
	}
}

// REQ: XP-002, MOD-005
func TestDocumentOrder(t *testing.T) {
	d := doc(t, `<a xmlns:p="urn:p" p:x="1" y="2"><b/>t</a>`)
	a := d.Root().Child(0)
	ns := a.namespaceNodes()
	if len(ns) != 2 || ns[0].Local() != "p" || ns[1].Local() != "xml" || ns[0].Value() != "urn:p" || ns[0].Parent() != a {
		t.Fatalf("namespace nodes %+v", ns)
	}
	order := []*Node{d.Root(), a, ns[0], ns[1], a.AttrAt(0), a.AttrAt(1), a.Child(0), a.Child(1)}
	for i := range order {
		for j := range order {
			if got := Before(order[i], order[j]); got != (i < j) {
				t.Errorf("Before(%d, %d) = %v", i, j, got)
			}
		}
	}
	shuffled := []*Node{order[7], order[2], order[0], order[4], a.namespaceNodes()[0], order[1]}
	got := SortUnique(shuffled)
	if len(got) != 5 || got[0] != d.Root() || got[2].Kind() != KindNamespace || got[4] != order[7] {
		t.Errorf("SortUnique gave %d nodes", len(got))
	}
	// już uporządkowane: bez zmian; odwrócone: odwrócenie
	sorted := []*Node{order[0], order[1], order[4], order[6]}
	if got := SortUnique(sorted); len(got) != 4 || got[3] != order[6] {
		t.Error("sorted input changed")
	}
	if got := SortUnique([]*Node{order[6], order[4], order[1]}); got[0] != order[1] || got[2] != order[6] {
		t.Error("reversed input not put in order")
	}
	if got := SortUnique([]*Node{order[6], order[6]}); len(got) != 1 {
		t.Error("duplicates kept")
	}
	if !Same(ns[0], a.namespaceNodes()[0]) || Same(ns[0], ns[1]) || Same(a, a.Child(0)) || !Same(a, a) || Same(a, nil) {
		t.Error("Same")
	}
	if at := a.AttrAt(0); at.Space() != "urn:p" || at.Parent() != a {
		t.Errorf("attribute %s", dump(at))
	}
}

// Kolejność węzłów z różnych dokumentów: najpierw Sequence, przy remisie kolejność utworzenia.
// REQ: MOD-005
func TestOrderAcrossDocuments(t *testing.T) {
	mk := func(seq int) *Node {
		d, err := Parse(strings.NewReader(`<a/>`), ParseOptions{Sequence: seq})
		if err != nil {
			t.Fatal(err)
		}
		if d.Sequence() != seq {
			t.Errorf("Sequence = %d", d.Sequence())
		}
		return d.Root().Child(0)
	}
	late, early, tie1, tie2 := mk(7), mk(3), mk(5), mk(5)
	got := SortUnique([]*Node{late, tie2, early, tie1, late})
	want := []*Node{early, tie1, tie2, late}
	if len(got) != len(want) {
		t.Fatalf("%d nodes", len(got))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("position %d is wrong", i)
		}
	}
	if !Before(tie1, tie2) || Before(tie2, tie1) {
		t.Error("documents with the same Sequence are not ordered by creation")
	}
}

// REQ: XP-002, MOD-006
func TestNamespacesInScope(t *testing.T) {
	d := doc(t, `<a xmlns="urn:d" xmlns:p="urn:p" xmlns:q="urn:q"><b xmlns="" xmlns:p="urn:p2" at="1"><c>t</c></b></a>`)
	a := d.Root().Child(0)
	b := a.Child(0)
	c := b.Child(0)
	if _, ok := c.LookupNamespace(""); ok {
		t.Error("default namespace should be undeclared")
	}
	if u, _ := a.LookupNamespace(""); u != "urn:d" {
		t.Errorf("got %q", u)
	}
	if u, ok := c.LookupNamespace("xml"); !ok || u != NamespaceXML {
		t.Errorf("xml bound to %q", u)
	}
	if _, ok := c.LookupNamespace("zz"); ok {
		t.Error("zz is bound")
	}
	show := func(bs []Binding) string {
		s := ""
		for _, b := range bs {
			s += b.Prefix + "=" + b.URI + " "
		}
		return s
	}
	if got := show(a.InScopeNamespaces()); got != "=urn:d p=urn:p q=urn:q xml="+NamespaceXML+" " {
		t.Errorf("in scope of a: %s", got)
	}
	want := "p=urn:p2 q=urn:q xml=" + NamespaceXML + " "
	if got := show(c.InScopeNamespaces()); got != want {
		t.Errorf("in scope of c: %s", got)
	}
	// węzeł, który nie jest elementem, ma zasięg swojego elementu
	if got := show(c.Child(0).InScopeNamespaces()); got != want {
		t.Errorf("in scope of the text: %s", got)
	}
	if u, _ := b.AttrAt(0).LookupNamespace("p"); u != "urn:p2" {
		t.Errorf("scope of an attribute: %q", u)
	}
	if got := show(b.DeclaredNamespaces()); got != "= p=urn:p2 " {
		t.Errorf("declared on b: %q", got)
	}
	if c.DeclaredNamespaces() != nil {
		t.Error("c declares nothing")
	}
	// *Node jest NamespaceResolver: wyrażenie zapisane w dokumencie kompiluje się w zasięgu elementu
	e, err := Compile("count(//p:x)", CompileOptions{Namespaces: c})
	if err != nil {
		t.Fatal(err)
	}
	if e.String() != "count(//p:x)" {
		t.Errorf("String = %q", e.String())
	}
	if _, err := Compile("//zz:x", CompileOptions{Namespaces: c}); codeOf(err) != CodeUnknownPrefix {
		t.Errorf("unbound prefix: %v", err)
	}
}

func codeOf(err error) string {
	var xe *Error
	if errors.As(err, &xe) {
		return xe.Code
	}
	if err != nil {
		return "not an *Error: " + err.Error()
	}
	return ""
}

// REQ: MOD-007
func TestIdentifiers(t *testing.T) {
	d, err := Parse(strings.NewReader(modelDoc), ParseOptions{IDAttributes: []string{"Id"}})
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{"k1": "b", "k2": "b", "k3": "p:c"} {
		el := d.ElementByID(id)
		if el == nil || el.QName() != want {
			t.Errorf("ElementByID(%q) = %v", id, el)
		}
	}
	if d.ElementByID("plain") != nil || d.ElementByID("") != nil {
		t.Error("found an element that has no such identifier")
	}
	if got := show(eval(t, d.Root(), "id('k3 k1 k1')")); got != "{|}" {
		t.Errorf("id() = %q", got)
	}
	// bez IDAttributes atrybut Id nie jest identyfikatorem; pierwszy element z danym identyfikatorem wygrywa
	d = doc(t, `<a><b xml:id="x">1</b><c xml:id="x" Id="y">2</c></a>`)
	if d.ElementByID("y") != nil {
		t.Error("Id is an identifier without IDAttributes")
	}
	if got := show(eval(t, d.Root(), "id('x')")); got != "{1}" {
		t.Errorf("first wins: %q", got)
	}
	// id() ze zbioru węzłów: identyfikatory z wartości tekstowych
	d = doc(t, `<a><r>x  y</r><b xml:id="x">1</b><c xml:id="y">2</c></a>`)
	if got := show(eval(t, d.Root(), "id(//r)")); got != "{1|2}" {
		t.Errorf("id(node-set) = %q", got)
	}
}

// REQ: MOD-003
func TestFromTreeSources(t *testing.T) {
	x, err := xmltree.Parse(strings.NewReader(`<a p="1">x<![CDATA[y]]><b/><!--c--><?pi d?></a>`), xmltree.Options{})
	if err != nil {
		t.Fatal(err)
	}
	d, err := FromTree(x, ParseOptions{URI: "urn:doc"})
	if err != nil {
		t.Fatal(err)
	}
	if d.URI() != "urn:doc" {
		t.Errorf("URI = %q", d.URI())
	}
	xa := x.Root()
	a := d.Root().Child(0)
	if d.Root().Source() != x.Node() || a.Source() != xa {
		t.Error("source of the root or of the element")
	}
	if a.AttrAt(0).Source() != xa {
		t.Error("the source of an attribute is its element")
	}
	if a.Child(0).Value() != "xy" || a.Child(0).Source() != xa.FirstChild() {
		t.Error("the source of merged text is its first piece")
	}
	if a.Child(1).Source() != xa.FirstChild().NextSibling().NextSibling() || a.Child(1).Source().Name().Local != "b" {
		t.Error("source of b")
	}
	if a.Child(2).Source().Data() != "c" || a.Child(3).Source().Name().Local != "pi" {
		t.Error("source of the comment or of the processing instruction")
	}
	// wynik wyrażenia prowadzi do węzła drzewa, który można zmienić
	v := eval(t, d.Root(), "/a/b")
	if err := v.(NodeSet)[0].Source().SetAttr(xmlreader.Name{Local: "found"}, "yes"); err != nil {
		t.Fatal(err)
	}
	if got, _ := xa.Children()[2].Attr("", "found"); got != "yes" {
		t.Error("the tree was not changed through Source")
	}
	// dokument z Parse nie ma źródeł
	if doc(t, `<a/>`).Root().Child(0).Source() != nil {
		t.Error("Source of a parsed node")
	}
}

// REQ: MOD-001
func TestParseErrors(t *testing.T) {
	_, err := Parse(strings.NewReader(`<a><b></a>`), ParseOptions{})
	if codeOf(err) != CodeDocument {
		t.Fatalf("got %v", err)
	}
	var re *xmlreader.Error
	if !errors.As(err, &re) || re.Line != 1 || re.Code == "" {
		t.Errorf("the reader's error is not wrapped: %v", err)
	}
	_, err = Parse(errReader{}, ParseOptions{})
	if codeOf(err) != CodeDocument || !errors.Is(err, errRead) {
		t.Errorf("read error: %v", err)
	}
	// źródło tokenów, które nie daje dokumentu
	for _, toks := range [][]xmlreader.Token{
		{{Kind: xmlreader.KindEndElement}},
		{{Kind: xmlreader.KindStartElement, Name: xmlreader.Name{Local: "a"}}},
	} {
		if _, err := ReadDocument(&tokens{toks: toks}, ParseOptions{}); codeOf(err) != CodeDocument {
			t.Errorf("broken token source: %v", err)
		}
	}
}

var errRead = errors.New("read failed")

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errRead }

type tokens struct {
	toks []xmlreader.Token
	i    int
}

func (s *tokens) Next() (xmlreader.Token, error) {
	if s.i >= len(s.toks) {
		return xmlreader.Token{}, errEOF
	}
	s.i++
	return s.toks[s.i-1], nil
}

// Gotowy dokument, wyrażenie i wzorzec można czytać z wielu gorutyn (sprawdza detektor wyścigów w CI).
// REQ: MOD-004, API-006
func TestConcurrentUse(t *testing.T) {
	d := doc(t, testDoc)
	e, err := Compile("count(//para[. != $s]/ancestor::*/namespace::*) + string-length(/)", testNamespaces)
	if err != nil {
		t.Fatal(err)
	}
	alts, err := CompilePattern("chapter[$n]/para[last()]", testNamespaces)
	if err != nil {
		t.Fatal(err)
	}
	want, err := e.Evaluate(context.Background(), d.Root(), EvalOptions{Variables: testVariables})
	if err != nil {
		t.Fatal(err)
	}
	b1 := d.Root().Child(0).Child(3).Child(1)
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				got, err := e.Evaluate(context.Background(), d.Root(), EvalOptions{Variables: testVariables})
				if err != nil || got != want {
					t.Errorf("got %v, %v", got, err)
				}
				ok, err := alts[0].Matches(context.Background(), b1, EvalOptions{Variables: testVariables})
				if err != nil || !ok {
					t.Errorf("Matches = %v, %v", ok, err)
				}
				_ = d.Root().StringValue()
				_ = b1.InScopeNamespaces()
			}
		}()
	}
	wg.Wait()
}
