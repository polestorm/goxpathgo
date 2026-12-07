package xpath

import (
	"slices"
	"strings"
	"sync/atomic"

	"github.com/polestorm/goxmlgo/xmltree"
)

// Kind is the kind of a node of the XPath 1.0 data model (section 5).
type Kind uint8

// The seven kinds of nodes.
const (
	KindRoot Kind = iota + 1
	KindElement
	KindAttribute
	KindText
	KindComment
	KindProcInst
	KindNamespace
)

// String returns the name of the kind as the recommendation spells it ("root", "element", …).
func (k Kind) String() string {
	switch k {
	case KindRoot:
		return "root"
	case KindElement:
		return "element"
	case KindAttribute:
		return "attribute"
	case KindText:
		return "text"
	case KindComment:
		return "comment"
	case KindProcInst:
		return "processing-instruction"
	case KindNamespace:
		return "namespace"
	}
	return "invalid"
}

// NamespaceXML is the namespace of the prefix xml, which is always in scope.
const NamespaceXML = "http://www.w3.org/XML/1998/namespace"

// Binding is a namespace declaration: the prefix (empty for the default namespace) and the namespace name
// (empty when xmlns="" undeclares the default namespace).
type Binding struct {
	// Prefix is the declared prefix; empty for the default namespace.
	Prefix string
	// URI is the namespace name.
	URI string
}

// Node is a node of the XPath data model. Nodes are made only by Parse, ReadDocument, FromTree and a Builder,
// and are read through methods, so the links between them (parent, document order, merged text) always hold.
// The nodes of a finished Document never change and may be read from several goroutines at once.
//
// Namespace nodes are made when the namespace axis asks for them, so the same namespace node may be
// represented by different pointers: compare nodes with Same, not with ==.
type Node struct {
	kind Kind
	// index: pozycja wśród dzieci rodzica; -1 dla korzenia, atrybutów i węzłów przestrzeni nazw
	index        int32
	line, column int32
	// order: numer w kolejności dokumentu; atrybuty po elemencie, przed dziećmi; węzły przestrzeni nazw mają
	// numer swojego elementu
	order int
	// space, local, prefix: nazwa elementu albo atrybutu; instrukcja przetwarzania ma cel w local; węzeł
	// przestrzeni nazw ma prefiks w local (XPath 5.4)
	space, local, prefix string
	// value: tekst, komentarz, dane instrukcji, wartość atrybutu, URI węzła przestrzeni nazw
	value    string
	parent   *Node
	doc      *Document
	children []*Node
	attrs    []*Node
	decls    []Binding
}

// Kind returns the kind of the node.
func (n *Node) Kind() Kind { return n.kind }

// Space returns the namespace name of an element or attribute; it is empty for the other kinds and for a name
// in no namespace.
func (n *Node) Space() string { return n.space }

// Local returns the local part of the name: of an element or attribute its local name, of a processing
// instruction its target, of a namespace node its prefix (XPath 5.4); it is empty for the other kinds.
func (n *Node) Local() string { return n.local }

// Prefix returns the prefix of an element or attribute name as it was written; empty when it has none.
func (n *Node) Prefix() string { return n.prefix }

// QName returns the name as written: prefix:local, or local when there is no prefix.
func (n *Node) QName() string {
	if n.prefix == "" {
		return n.local
	}
	return n.prefix + ":" + n.local
}

// Value returns the content of a node that has no children: the text of a text node or comment, the data of
// a processing instruction, the value of an attribute, the namespace name of a namespace node. It is empty for
// the root and for elements; StringValue gives their text.
func (n *Node) Value() string { return n.value }

// StringValue returns the string-value of the node (XPath 5): for the root and for an element the text of all
// text node descendants in document order, for the other kinds the same as Value.
func (n *Node) StringValue() string {
	switch n.kind {
	case KindRoot, KindElement:
		if len(n.children) == 1 && n.children[0].kind == KindText {
			return n.children[0].value
		}
		var b strings.Builder
		n.appendText(&b, nil)
		return b.String()
	}
	return n.value
}

// appendText dopisuje teksty potomków; visited (jeśli podany) zlicza odwiedzone węzły dla limitu kroków.
func (n *Node) appendText(b *strings.Builder, visited *int) {
	if visited != nil {
		*visited += len(n.children)
	}
	for _, c := range n.children {
		switch c.kind {
		case KindText:
			b.WriteString(c.value)
		case KindElement:
			c.appendText(b, visited)
		}
	}
}

// Parent returns the parent: for a child its element or the root, for an attribute or namespace node its
// element, for the root nil.
func (n *Node) Parent() *Node { return n.parent }

// Document returns the document the node belongs to.
func (n *Node) Document() *Document { return n.doc }

// NumChildren returns the number of children (elements, text nodes, comments, processing instructions).
func (n *Node) NumChildren() int { return len(n.children) }

// Child returns the child at position i, from 0; nil when i is out of range.
func (n *Node) Child(i int) *Node {
	if i < 0 || i >= len(n.children) {
		return nil
	}
	return n.children[i]
}

// Children returns the children in document order. The result is a copy.
func (n *Node) Children() NodeSet {
	if len(n.children) == 0 {
		return nil
	}
	return slices.Clone(n.children)
}

// FirstChild returns the first child, or nil.
func (n *Node) FirstChild() *Node {
	if len(n.children) == 0 {
		return nil
	}
	return n.children[0]
}

// LastChild returns the last child, or nil.
func (n *Node) LastChild() *Node {
	if len(n.children) == 0 {
		return nil
	}
	return n.children[len(n.children)-1]
}

// NextSibling returns the next child of the same parent, or nil; attributes, namespace nodes and the root have
// no siblings.
func (n *Node) NextSibling() *Node {
	if n.index < 0 {
		return nil
	}
	return n.parent.Child(int(n.index) + 1)
}

// PrevSibling returns the previous child of the same parent, or nil.
func (n *Node) PrevSibling() *Node {
	if n.index <= 0 {
		return nil
	}
	return n.parent.children[n.index-1]
}

// NumAttrs returns the number of attributes of an element. Namespace declarations are not attributes.
func (n *Node) NumAttrs() int { return len(n.attrs) }

// AttrAt returns the attribute node at position i, from 0, in document order; nil when i is out of range.
func (n *Node) AttrAt(i int) *Node {
	if i < 0 || i >= len(n.attrs) {
		return nil
	}
	return n.attrs[i]
}

// Attrs returns the attribute nodes of an element in document order. The result is a copy.
func (n *Node) Attrs() NodeSet {
	if len(n.attrs) == 0 {
		return nil
	}
	return slices.Clone(n.attrs)
}

// Attr returns the value of the attribute with the given namespace name (empty: no namespace) and local name.
func (n *Node) Attr(space, local string) (string, bool) {
	for _, a := range n.attrs {
		if a.local == local && a.space == space {
			return a.value, true
		}
	}
	return "", false
}

// DeclaredNamespaces returns the namespace declarations written on the element itself, in document order.
// The result is a copy.
func (n *Node) DeclaredNamespaces() []Binding { return slices.Clone(n.decls) }

// LookupNamespace returns the namespace bound to prefix in the scope of the node: of an element its own scope,
// of any other node the scope of its nearest element. The empty prefix is the default namespace; it is not
// bound (false) outside any declaration and after xmlns="". The prefix xml is always bound.
//
// A *Node is therefore a NamespaceResolver: an expression written inside a document (as in XSLT) is compiled
// with the element it stands on as CompileOptions.Namespaces.
func (n *Node) LookupNamespace(prefix string) (string, bool) {
	if prefix == "xml" {
		return NamespaceXML, true
	}
	for e := n; e != nil; e = e.parent {
		for i := len(e.decls) - 1; i >= 0; i-- {
			if e.decls[i].Prefix == prefix {
				return e.decls[i].URI, e.decls[i].URI != ""
			}
		}
	}
	return "", false
}

// InScopeNamespaces returns the namespaces in scope of an element, one binding for each bound prefix, sorted
// by prefix (the default namespace, with the empty prefix, first). The prefix xml is included: the result is
// what the namespace axis of the element holds (XPath 5.4). For a node that is not an element the result is
// that of its nearest element. The result is a new slice.
func (n *Node) InScopeNamespaces() []Binding {
	var out []Binding
	// seen: prefiksy już rozstrzygnięte bliżej węzła, także odwiązane (xmlns="")
	var seen []string
	for e := n; e != nil; e = e.parent {
		for i := len(e.decls) - 1; i >= 0; i-- {
			b := e.decls[i]
			if b.Prefix == "xml" || slices.Contains(seen, b.Prefix) {
				continue
			}
			seen = append(seen, b.Prefix)
			if b.URI != "" {
				out = append(out, b)
			}
		}
	}
	out = append(out, Binding{"xml", NamespaceXML})
	slices.SortFunc(out, func(a, b Binding) int { return strings.Compare(a.Prefix, b.Prefix) })
	return out
}

// namespaceNodes zwraca węzły przestrzeni nazw elementu (oś namespace), tworzone na żądanie.
func (n *Node) namespaceNodes() []*Node {
	if n.kind != KindElement {
		return nil
	}
	bs := n.InScopeNamespaces()
	nodes := make([]Node, len(bs))
	out := make([]*Node, len(bs))
	for i, b := range bs {
		nodes[i] = Node{kind: KindNamespace, index: -1, local: b.Prefix, value: b.URI, parent: n, order: n.order, doc: n.doc}
		out[i] = &nodes[i]
	}
	return out
}

// Line returns the line of the node in the source it was read from, from 1; zero for a node that was not read
// from a source (Builder) and for the root.
func (n *Node) Line() int { return int(n.line) }

// Column returns the column, in characters from 1, of the node in the source it was read from; zero when Line
// is zero.
func (n *Node) Column() int { return int(n.column) }

// Source returns the node of the goxmlgo tree this node was made from by FromTree: for an element, comment or
// processing instruction that node, for a text node the first of the text nodes merged into it, for an
// attribute or namespace node the element that carries it, for the root the document node. It is nil for
// a document that was not made by FromTree.
func (n *Node) Source() *xmltree.Node {
	if n.doc == nil || n.order >= len(n.doc.sources) {
		return nil
	}
	if n.kind == KindAttribute {
		return n.doc.sources[n.parent.order]
	}
	return n.doc.sources[n.order]
}

// Document is one tree of the data model: a root node and everything under it. A Document is made by Parse,
// ReadDocument, FromTree or a Builder; once made it never changes.
type Document struct {
	root *Node
	uri  string
	// seq i id rozstrzygają kolejność węzłów z różnych dokumentów: seq nadaje wywołujący, id to licznik
	// utworzonych dokumentów (rozstrzyga remisy)
	seq int
	id  uint64
	// opaque: BuildOptions.Opaque
	opaque bool
	// ids: identyfikatory dla id()
	ids map[string]*Node
	// count: liczba ponumerowanych węzłów, zarazem następny numer kolejności
	count int
	// slab: węzły przydzielane blokami
	slab []Node
	// sources: dla FromTree węzeł źródłowy każdego numeru kolejności
	sources []*xmltree.Node
}

var documentCounter atomic.Uint64

func newDocument(uri string, seq int) *Document {
	d := &Document{uri: uri, seq: seq, id: documentCounter.Add(1)}
	d.root = d.alloc()
	d.root.kind = KindRoot
	d.root.index = -1
	d.root.doc = d
	d.count = 1
	return d
}

// alloc zwraca nowy węzeł z bloku; bloki rosną od 8 do 1024 węzłów, żeby małe drzewa (fragmenty) były tanie.
func (d *Document) alloc() *Node {
	if len(d.slab) == cap(d.slab) {
		size := 8
		if c := cap(d.slab); c > 0 {
			size = min(c*4, 1024)
		}
		d.slab = make([]Node, 0, size)
	}
	d.slab = d.slab[:len(d.slab)+1]
	return &d.slab[len(d.slab)-1]
}

// Root returns the root node.
func (d *Document) Root() *Node { return d.root }

// URI returns the address the document was given when it was made (ParseOptions.URI); the package never
// reads it.
func (d *Document) URI() string { return d.uri }

// Sequence returns the number that orders this document among other documents (ParseOptions.Sequence).
func (d *Document) Sequence() int { return d.seq }

// Opaque reports whether the document was built with BuildOptions.Opaque.
func (d *Document) Opaque() bool { return d.opaque }

// NumNodes returns the number of nodes in the document: the root, elements, attributes, text nodes, comments
// and processing instructions. Namespace nodes are not counted.
func (d *Document) NumNodes() int { return d.count }

// ElementByID returns the element with the unique identifier id, as the function id() finds it, or nil.
// Identifiers come from attributes of type ID declared in the DTD, from xml:id and from
// ParseOptions.IDAttributes; when two elements have the same identifier, the first in document order wins.
func (d *Document) ElementByID(id string) *Node { return d.ids[id] }

func (d *Document) setID(id string, el *Node) {
	if d.ids == nil {
		d.ids = map[string]*Node{}
	}
	if _, ok := d.ids[id]; !ok {
		d.ids[id] = el
	}
}

// Before reports whether a comes before b in document order (XPath 5): an element before its namespace nodes,
// those before its attributes, those before its children. Nodes of different documents are ordered by the
// Sequence of their documents, and for equal Sequence by the order in which the documents were made, so the
// order is total and stays the same for the life of the process.
func Before(a, b *Node) bool {
	if a.doc != b.doc {
		if a.doc.seq != b.doc.seq {
			return a.doc.seq < b.doc.seq
		}
		return a.doc.id < b.doc.id
	}
	if a.order != b.order {
		return a.order < b.order
	}
	// węzły przestrzeni nazw mają numer swojego elementu: są po nim (i przed atrybutami, które mają numery
	// większe), między sobą w kolejności prefiksów
	if a.kind == KindNamespace && b.kind == KindNamespace {
		return a.local < b.local
	}
	return a.kind != KindNamespace && b.kind == KindNamespace
}

// Same reports whether a and b are the same node. For namespace nodes, which are made on demand, that means
// the same element and the same prefix; for all other nodes it is pointer equality.
func Same(a, b *Node) bool {
	if a == b {
		return true
	}
	return a != nil && b != nil && a.kind == KindNamespace && b.kind == KindNamespace && a.parent == b.parent && a.local == b.local
}

func compareNodes(a, b *Node) int {
	switch {
	case Before(a, b):
		return -1
	case Before(b, a):
		return 1
	}
	return 0
}

// SortUnique puts nodes in document order and removes duplicates, which is what makes a slice of nodes
// a NodeSet. It works in place: the result shares the memory of nodes, and nodes must not be used afterwards.
// Nodes already in document order and without duplicates are returned as they are, after one pass.
func SortUnique(nodes []*Node) NodeSet {
	if len(nodes) < 2 {
		return nodes
	}
	ascending, descending := true, true
	for i := 1; i < len(nodes) && (ascending || descending); i++ {
		if !Before(nodes[i-1], nodes[i]) {
			ascending = false
		}
		if !Before(nodes[i], nodes[i-1]) {
			descending = false
		}
	}
	switch {
	case ascending:
		return nodes
	case descending: // oś wsteczna z jednego węzła kontekstu
		slices.Reverse(nodes)
		return nodes
	}
	slices.SortFunc(nodes, compareNodes)
	out := nodes[:1]
	for _, n := range nodes[1:] {
		if !Same(out[len(out)-1], n) {
			out = append(out, n)
		}
	}
	return out
}
