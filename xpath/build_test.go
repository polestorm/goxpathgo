package xpath

import (
	"io"
	"strings"
	"testing"
)

var errEOF = io.EOF

// REQ: MOD-002
func TestBuilder(t *testing.T) {
	b := NewBuilder(BuildOptions{URI: "urn:out", Sequence: 4})
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(b.Comment("head"))
	must(b.StartElement("urn:h", "html", "h", []Binding{{"h", "urn:h"}}))
	must(b.Attribute("", "lang", "", "pl"))
	must(b.Attribute("urn:x", "a", "x", "1"))
	must(b.Attribute("", "lang", "", "en")) // zastępuje, zostaje na pierwszym miejscu
	must(b.Namespace("x", "urn:x"))
	must(b.Text("a"))
	must(b.Text(""))
	must(b.Text("b"))
	must(b.Text("c"))
	must(b.StartElement("", "br", "", nil))
	must(b.EndElement())
	must(b.Text("d"))
	must(b.ProcInst("pi", "data"))
	must(b.EndElement())
	must(b.Text("tail"))
	d, err := b.Document()
	must(err)
	got := dump(d.Root())
	want := `root #0 {} "" @0:0
  comment #1 {} "head" @0:0
  element #2 {urn:h}h:html "" xmlns:h="urn:h" xmlns:x="urn:x" @0:0
    attribute #3 {}lang "en" @0:0
    attribute #4 {urn:x}x:a "1" @0:0
    text #5 {} "abc" @0:0
    element #6 {}br "" @0:0
    text #7 {} "d" @0:0
    processing-instruction #8 {}pi "data" @0:0
  text #9 {} "tail" @0:0
`
	if got != want {
		t.Errorf("built:\n%s\nwant:\n%s", got, want)
	}
	if d.URI() != "urn:out" || d.Sequence() != 4 || d.NumNodes() != 10 {
		t.Errorf("URI %q, Sequence %d, NumNodes %d", d.URI(), d.Sequence(), d.NumNodes())
	}
	// dokument zbudowany zachowuje się jak wczytany
	if got := show(eval(t, d.Root(), "//*[namespace-uri()='urn:h']/@*[local-name()='a'] | //br/preceding-sibling::text()")); got != "{1|abc}" {
		t.Errorf("expression on a built document: %q", got)
	}
	if d2, err := b.Document(); err != nil || d2 != d {
		t.Error("Document called twice")
	}
	if err := b.Text("x"); codeOf(err) != CodeBuild {
		t.Errorf("adding to a finished document: %v", err)
	}
}

// REQ: MOD-002
func TestBuilderRefusals(t *testing.T) {
	b := NewBuilder(BuildOptions{})
	if err := b.Attribute("", "a", "", "1"); codeOf(err) != CodeBuild {
		t.Errorf("attribute on the root: %v", err)
	}
	if err := b.Namespace("p", "urn:p"); codeOf(err) != CodeBuild {
		t.Errorf("namespace on the root: %v", err)
	}
	if err := b.EndElement(); codeOf(err) != CodeBuild {
		t.Errorf("EndElement on the root: %v", err)
	}
	if err := b.StartElement("", "e", "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Document(); codeOf(err) != CodeBuild {
		t.Errorf("Document with an open element: %v", err)
	}
	if err := b.Text("t"); err != nil {
		t.Fatal(err)
	}
	if err := b.Attribute("", "a", "", "1"); codeOf(err) != CodeBuild || !strings.Contains(err.Error(), "after children of element e") {
		t.Errorf("attribute after text: %v", err)
	}
	if err := b.Namespace("p", "urn:p"); codeOf(err) != CodeBuild {
		t.Errorf("namespace after text: %v", err)
	}
	// odmowa nie psuje budowy
	if err := b.EndElement(); err != nil {
		t.Fatal(err)
	}
	d, err := b.Document()
	if err != nil || d.Root().StringValue() != "t" {
		t.Errorf("Document after refusals: %v", err)
	}
}

// Current pokazuje gotowe dzieci; tekst dopisany potem nadal łączy się z poprzednim.
// REQ: MOD-002
func TestBuilderCurrent(t *testing.T) {
	b := NewBuilder(BuildOptions{})
	if b.Current().Kind() != KindRoot {
		t.Error("Current at the start")
	}
	b.StartElement("", "e", "", nil)
	b.Text("one")
	cur := b.Current()
	if cur.Local() != "e" || cur.NumChildren() != 1 || cur.Child(0).Value() != "one" {
		t.Fatalf("Current:\n%s", dump(cur))
	}
	b.Text(" two")
	b.Text(" three")
	if cur := b.Current(); cur.NumChildren() != 1 || cur.Child(0).Value() != "one two three" {
		t.Fatalf("text not merged after Current:\n%s", dump(cur))
	}
	b.Comment("c")
	b.Text("x")
	b.EndElement()
	d, err := b.Document()
	if err != nil {
		t.Fatal(err)
	}
	want := `root #0 {} "" @0:0
  element #1 {}e "" @0:0
    text #2 {} "one two three" @0:0
    comment #3 {} "c" @0:0
    text #4 {} "x" @0:0
`
	if got := dump(d.Root()); got != want {
		t.Errorf("built:\n%s", got)
	}
	if d.NumNodes() != 5 {
		t.Errorf("NumNodes = %d", d.NumNodes())
	}
}

// Dużo małych kawałków tekstu i dużo węzłów: bloki węzłów i bufor tekstu.
// REQ: MOD-002
func TestBuilderManyNodes(t *testing.T) {
	b := NewBuilder(BuildOptions{})
	b.StartElement("", "list", "", nil)
	var want strings.Builder
	for i := 0; i < 5000; i++ {
		b.StartElement("", "item", "", nil)
		for j := 0; j < 3; j++ {
			b.Text("ab")
			want.WriteString("ab")
		}
		b.EndElement()
	}
	b.EndElement()
	d, err := b.Document()
	if err != nil {
		t.Fatal(err)
	}
	if d.NumNodes() != 2+2*5000 {
		t.Errorf("NumNodes = %d", d.NumNodes())
	}
	if d.Root().StringValue() != want.String() {
		t.Error("text lost")
	}
	list := d.Root().Child(0)
	for i := 0; i < list.NumChildren(); i++ {
		it := list.Child(i)
		if it.order != 2+2*i || it.Parent() != list || it.Child(0).Value() != "ababab" || it.Child(0).order != it.order+1 {
			t.Fatalf("item %d is wrong", i)
		}
	}
	if got := show(eval(t, d.Root(), "count(//item[position() mod 2 = 0]/text())")); got != "2500" {
		t.Errorf("count = %s", got)
	}
}

// REQ: MOD-002
func TestBuilderCopy(t *testing.T) {
	src := doc(t, `<a xmlns="urn:d" xmlns:p="urn:p"><b p:x="1" xml:id="i">t<!--c--><c xmlns:q="urn:q"><?pi d?></c></b></a>`)
	a := src.Root().Child(0)
	bEl := a.Child(0)
	b := NewBuilder(BuildOptions{})
	b.StartElement("", "out", "", nil)
	// przestrzeń nazw i atrybut jako węzły, potem element z potomkami i tekst
	if err := b.Copy(bEl.namespaceNodes()[1]); err != nil {
		t.Fatal(err)
	}
	if err := b.Copy(bEl.AttrAt(0)); err != nil {
		t.Fatal(err)
	}
	if err := b.Copy(bEl); err != nil {
		t.Fatal(err)
	}
	if err := b.Copy(bEl.Child(0)); err != nil {
		t.Fatal(err)
	}
	if err := b.Copy(bEl.AttrAt(0)); codeOf(err) != CodeBuild {
		t.Errorf("attribute copied after children: %v", err)
	}
	b.EndElement()
	// korzeń kopiuje się jako swoje dzieci
	if err := b.Copy(src.Root()); err != nil {
		t.Fatal(err)
	}
	d, err := b.Document()
	if err != nil {
		t.Fatal(err)
	}
	want := `root #0 {} "" @0:0
  element #1 {}out "" xmlns:p="urn:p" @0:0
    attribute #2 {urn:p}p:x "1" @0:0
    element #3 {urn:d}b "" xmlns:="urn:d" xmlns:p="urn:p" @0:0
      attribute #4 {urn:p}p:x "1" @0:0
      attribute #5 {http://www.w3.org/XML/1998/namespace}xml:id "i" @0:0
      text #6 {} "t" @0:0
      comment #7 {} "c" @0:0
      element #8 {urn:d}c "" xmlns:q="urn:q" @0:0
        processing-instruction #9 {}pi "d" @0:0
    text #10 {} "t" @0:0
  element #11 {urn:d}a "" xmlns:="urn:d" xmlns:p="urn:p" @0:0
    element #12 {urn:d}b "" @0:0
      attribute #13 {urn:p}p:x "1" @0:0
      attribute #14 {http://www.w3.org/XML/1998/namespace}xml:id "i" @0:0
      text #15 {} "t" @0:0
      comment #16 {} "c" @0:0
      element #17 {urn:d}c "" xmlns:q="urn:q" @0:0
        processing-instruction #18 {}pi "d" @0:0
`
	if got := dump(d.Root()); got != want {
		t.Errorf("copied:\n%s\nwant:\n%s", got, want)
	}
	if d.ElementByID("i") != nil {
		t.Error("identifiers are not copied")
	}
	// kopia ma te same przestrzenie nazw w zasięgu co oryginał
	const count = "count(.//*[local-name()='c']/namespace::*)"
	v1 := eval(t, src.Root(), count)
	v2 := eval(t, d.Root().Child(1), count)
	if v1 != v2 || v1 != 4.0 {
		t.Errorf("namespaces in scope: %v and %v", v1, v2)
	}
}
