package xpath

import (
	"io"
	"math"
	"strconv"

	"github.com/polestorm/goxmlgo/xmlreader"
	"github.com/polestorm/goxmlgo/xmltree"
)

// Default limits of a document. A document takes about 200 bytes of memory per node plus its text
// (docs/adr/0004-limits-from-budget.md).
const (
	// DefaultMaxNodes is the default limit on the number of nodes of one document.
	DefaultMaxNodes = 2_000_000
	// DefaultMaxTreeDepth is the default limit on the nesting of elements in one document.
	DefaultMaxTreeDepth = 512
)

// BuildOptions configure a Builder. The zero value is the default.
type BuildOptions struct {
	// URI is the address of the document, returned by Document.URI. The package never reads it.
	URI string
	// Sequence orders the document among other documents (see Before): nodes of a document with a smaller
	// Sequence come first. A caller that works with several documents numbers them in the order it makes
	// them, so that results do not depend on anything else.
	Sequence int
	// MaxNodes limits the number of nodes (the root, elements, attributes, text nodes, comments, processing
	// instructions); zero or a negative value means DefaultMaxNodes. Exceeding it is CodeLimitNodes.
	MaxNodes int
	// MaxDepth limits the nesting of elements; zero or a negative value means DefaultMaxTreeDepth. Exceeding
	// it is CodeLimitTreeDepth.
	MaxDepth int
	// Opaque makes a document that expressions may use as a whole but not look into: a node-set that holds
	// its nodes converts to a string, a number and a boolean and can be compared, but a path step, a predicate,
	// a union and the functions that require a node-set refuse it with CodeNotNodeSet. This is what XSLT 1.0
	// (section 11.1) requires of a result tree fragment, which the caller passes as a node-set of the one
	// root node of such a document.
	Opaque bool
}

// Builder makes a Document node by node, in document order: every call adds at the end, so the document
// order of the nodes is the order in which they were added and no node ever moves. The zero Builder is not
// usable; make one with NewBuilder. A Builder must not be used from several goroutines at once.
//
// After the first error the document is not usable: Document returns that error.
type Builder struct {
	doc      *Document
	cur      *Node
	depth    int
	maxNodes int
	maxDepth int
	// tekst oczekujący na dopisanie do cur: sąsiednie kawałki łączą się w jeden węzeł (XPath 5.7). Jeden
	// kawałek leży w text, kolejne w buf, żeby łączenie wielu kawałków nie było kwadratowe.
	text        string
	buf         []byte
	hasText     bool // jest tekst oczekujący
	joined      bool // tekst oczekujący leży w buf, nie w text
	textLine    int
	textColumn  int
	textSource  *xmltree.Node
	withSources bool
	err         error
	done        bool
}

// NewBuilder returns a Builder of a new document that holds only its root node.
func NewBuilder(opts BuildOptions) *Builder {
	b := &Builder{doc: newDocument(opts.URI, opts.Sequence), maxNodes: opts.MaxNodes, maxDepth: opts.MaxDepth}
	b.doc.opaque = opts.Opaque
	if b.maxNodes <= 0 {
		b.maxNodes = DefaultMaxNodes
	}
	// numery kolejności i pozycje wśród rodzeństwa mieszczą się w int32
	b.maxNodes = min(b.maxNodes, math.MaxInt32)
	if b.maxDepth <= 0 {
		b.maxDepth = DefaultMaxTreeDepth
	}
	b.cur = b.doc.root
	return b
}

func buildErr(code, msg string) *Error { return &Error{Code: code, Offset: -1, Message: msg} }

func (b *Builder) fail(err error) error {
	if b.err == nil {
		b.err = err
	}
	return err
}

func (b *Builder) usable() error {
	if b.err != nil {
		return b.err
	}
	if b.done {
		return buildErr(CodeBuild, "the document is finished")
	}
	return nil
}

// newNode przydziela węzeł z kolejnym numerem kolejności i pilnuje limitu węzłów.
func (b *Builder) newNode(kind Kind, line, column int) (*Node, error) {
	d := b.doc
	if d.count >= b.maxNodes {
		return nil, b.fail(buildErr(CodeLimitNodes, "the document has more than "+strconv.Itoa(b.maxNodes)+" nodes"))
	}
	n := d.alloc()
	n.kind = kind
	n.index = -1
	n.order = d.count
	n.doc = d
	n.line, n.column = int32(min(line, math.MaxInt32)), int32(min(column, math.MaxInt32))
	d.count++
	return n, nil
}

func (b *Builder) appendChild(n *Node) {
	n.parent = b.cur
	n.index = int32(len(b.cur.children))
	b.cur.children = append(b.cur.children, n)
}

func (b *Builder) setSource(n *Node, src *xmltree.Node) {
	if !b.withSources {
		return
	}
	for len(b.doc.sources) <= n.order {
		b.doc.sources = append(b.doc.sources, nil)
	}
	b.doc.sources[n.order] = src
}

// flush zamienia tekst oczekujący na węzeł tekstowy bieżącego rodzica.
func (b *Builder) flush() error {
	if !b.hasText {
		return nil
	}
	n, err := b.newNode(KindText, b.textLine, b.textColumn)
	if err != nil {
		return err
	}
	if b.joined {
		n.value = string(b.buf)
		if cap(b.buf) > 1<<16 {
			b.buf = nil
		}
	} else {
		n.value = b.text
	}
	b.text, b.hasText, b.joined = "", false, false
	b.appendChild(n)
	b.setSource(n, b.textSource)
	b.textSource = nil
	return nil
}

// reopen zdejmuje ostatnie dziecko tekstowe z powrotem do tekstu oczekującego, żeby następny kawałek tekstu
// połączył się z nim (po Current, które musiało pokazać gotowe dzieci).
func (b *Builder) reopen() {
	k := len(b.cur.children)
	if b.hasText || k == 0 || b.cur.children[k-1].kind != KindText {
		return
	}
	last := b.cur.children[k-1]
	b.text, b.hasText, b.joined = last.value, true, false
	b.textLine, b.textColumn = int(last.line), int(last.column)
	if b.withSources {
		b.textSource = b.doc.sources[last.order]
	}
	b.cur.children[k-1] = nil
	b.cur.children = b.cur.children[:k-1]
	// był ostatnim ponumerowanym węzłem, więc numer i miejsce w bloku wracają do puli
	b.doc.count--
	b.doc.slab = b.doc.slab[:len(b.doc.slab)-1]
}

// StartElement adds an element and makes it the current one: what is added next becomes its content, until
// EndElement. space is the namespace name, prefix the prefix to write the name with; decls are the namespace
// declarations of the element (the Builder keeps the slice; do not change it afterwards). The Builder does not
// check that prefix is bound to space in decls or in an outer element: a caller that serializes the document
// decides what to declare.
func (b *Builder) StartElement(space, local, prefix string, decls []Binding) error {
	_, err := b.startElement(space, local, prefix, decls, 0, 0)
	return err
}

func (b *Builder) startElement(space, local, prefix string, decls []Binding, line, column int) (*Node, error) {
	if err := b.usable(); err != nil {
		return nil, err
	}
	if b.depth >= b.maxDepth {
		return nil, b.fail(buildErr(CodeLimitTreeDepth, "elements are nested deeper than "+strconv.Itoa(b.maxDepth)))
	}
	if err := b.flush(); err != nil {
		return nil, err
	}
	el, err := b.newNode(KindElement, line, column)
	if err != nil {
		return nil, err
	}
	el.space, el.local, el.prefix, el.decls = space, local, prefix, decls
	b.appendChild(el)
	b.cur = el
	b.depth++
	return el, nil
}

// EndElement closes the current element; its parent becomes the current node again.
func (b *Builder) EndElement() error {
	if err := b.usable(); err != nil {
		return err
	}
	if b.depth == 0 {
		return buildErr(CodeBuild, "EndElement without an open element")
	}
	if err := b.flush(); err != nil {
		return err
	}
	b.cur = b.cur.parent
	b.depth--
	return nil
}

// canDecorate: atrybut albo deklaracja przestrzeni nazw wolno dodać tylko elementowi bez dzieci.
func (b *Builder) canDecorate(what string) error {
	if err := b.usable(); err != nil {
		return err
	}
	if b.depth == 0 {
		return buildErr(CodeBuild, what+" is not inside an element")
	}
	if b.hasText || len(b.cur.children) > 0 {
		return buildErr(CodeBuild, what+" is added after children of element "+b.cur.QName())
	}
	return nil
}

// Attribute adds an attribute to the current element. An attribute with the same namespace name and local
// name that the element already has is replaced: it keeps its place and takes the new prefix and value.
// Adding an attribute outside an element, or to an element that already has children, is an error with the
// code CodeBuild that leaves the Builder usable.
func (b *Builder) Attribute(space, local, prefix, value string) error {
	if err := b.canDecorate("attribute " + local); err != nil {
		return err
	}
	for _, a := range b.cur.attrs {
		if a.local == local && a.space == space {
			a.prefix, a.value = prefix, value
			return nil
		}
	}
	_, err := b.addAttribute(space, local, prefix, value, 0, 0)
	return err
}

// addAttribute dopisuje atrybut bez szukania powtórzeń (czytnik XML gwarantuje ich brak).
func (b *Builder) addAttribute(space, local, prefix, value string, line, column int) (*Node, error) {
	a, err := b.newNode(KindAttribute, line, column)
	if err != nil {
		return nil, err
	}
	a.space, a.local, a.prefix, a.value = space, local, prefix, value
	a.parent = b.cur
	b.cur.attrs = append(b.cur.attrs, a)
	return a, nil
}

// Namespace adds a namespace declaration to the current element, after those it already has; a later
// declaration of the same prefix wins. Like Attribute it must come before the children of the element.
func (b *Builder) Namespace(prefix, uri string) error {
	if err := b.canDecorate("namespace declaration"); err != nil {
		return err
	}
	// kopia przy dopisaniu: wycinek dany w StartElement należy do wywołującego i może być wspólny
	b.cur.decls = append(b.cur.decls[:len(b.cur.decls):len(b.cur.decls)], Binding{prefix, uri})
	return nil
}

// Text adds text to the current node. Text added in pieces becomes one text node, and empty text adds
// nothing (XPath 5.7). Text directly under the root is kept: the tree of an XSLT result may have it.
func (b *Builder) Text(s string) error {
	if err := b.usable(); err != nil {
		return err
	}
	if s == "" {
		return nil
	}
	b.reopen()
	switch {
	case !b.hasText:
		b.text, b.hasText = s, true
		b.textLine, b.textColumn = 0, 0
	default:
		b.join()
		b.buf = append(b.buf, s...)
	}
	return nil
}

// textBytes to Text dla kawałka z czytnika: bez pośredniego napisu, gdy kawałek dokleja się do poprzedniego.
func (b *Builder) textBytes(data []byte, line, column int, src *xmltree.Node) {
	if len(data) == 0 {
		return
	}
	switch {
	case !b.hasText:
		b.text, b.hasText = string(data), true
		b.textLine, b.textColumn, b.textSource = line, column, src
	default:
		b.join()
		b.buf = append(b.buf, data...)
	}
}

// join przenosi tekst oczekujący do bufora przed doklejeniem następnego kawałka.
func (b *Builder) join() {
	if !b.joined {
		b.buf = append(b.buf[:0], b.text...)
		b.text, b.joined = "", true
	}
}

// Comment adds a comment node. The Builder does not check that the text can be written as an XML comment.
func (b *Builder) Comment(text string) error {
	_, err := b.leaf(KindComment, "", text, 0, 0)
	return err
}

// ProcInst adds a processing instruction with the given target and data.
func (b *Builder) ProcInst(target, data string) error {
	_, err := b.leaf(KindProcInst, target, data, 0, 0)
	return err
}

func (b *Builder) leaf(kind Kind, local, value string, line, column int) (*Node, error) {
	if err := b.usable(); err != nil {
		return nil, err
	}
	if err := b.flush(); err != nil {
		return nil, err
	}
	n, err := b.newNode(kind, line, column)
	if err != nil {
		return nil, err
	}
	n.local, n.value = local, value
	b.appendChild(n)
	return n, nil
}

// Copy adds a deep copy of n, a node of any document, at the end of the current node: an element with its
// attributes, its content and the namespaces in scope on it (declared on the copy, without the prefix xml);
// the root as its children; a text node as Text does; an attribute as Attribute does; a namespace node as
// Namespace does. Identifiers (ElementByID) are not copied.
func (b *Builder) Copy(n *Node) error {
	switch n.kind {
	case KindRoot:
		for _, c := range n.children {
			if err := b.Copy(c); err != nil {
				return err
			}
		}
	case KindElement:
		scope := n.InScopeNamespaces()
		decls := scope[:0]
		for _, d := range scope {
			if d.Prefix != "xml" {
				decls = append(decls, d)
			}
		}
		if err := b.copyElement(n, decls); err != nil {
			return err
		}
	case KindAttribute:
		return b.Attribute(n.space, n.local, n.prefix, n.value)
	case KindText:
		return b.Text(n.value)
	case KindComment:
		return b.Comment(n.value)
	case KindProcInst:
		return b.ProcInst(n.local, n.value)
	case KindNamespace:
		return b.Namespace(n.local, n.value)
	}
	return nil
}

// copyElement kopiuje element z podanymi deklaracjami; potomkowie dostają już tylko własne deklaracje, bo
// zasięg odtwarza się z kopii przodka.
func (b *Builder) copyElement(n *Node, decls []Binding) error {
	if len(decls) == 0 {
		decls = nil
	}
	if _, err := b.startElement(n.space, n.local, n.prefix, decls, 0, 0); err != nil {
		return err
	}
	for _, a := range n.attrs {
		if _, err := b.addAttribute(a.space, a.local, a.prefix, a.value, 0, 0); err != nil {
			return err
		}
	}
	for _, c := range n.children {
		var err error
		if c.kind == KindElement {
			err = b.copyElement(c, c.decls)
		} else {
			err = b.Copy(c)
		}
		if err != nil {
			return err
		}
	}
	return b.EndElement()
}

// Current returns the node that the next call adds to: the innermost open element, or the root. It is for
// reading (its kind, name, attributes and the children added so far) while the document is being built, on
// the goroutine of the Builder.
func (b *Builder) Current() *Node {
	if b.err == nil && !b.done {
		// tekst oczekujący staje się węzłem, żeby dzieci były kompletne; limit węzłów zgłosi następne wywołanie
		_ = b.flush()
	}
	return b.cur
}

// Document finishes the document and returns it. It is an error (CodeBuild) to finish with an element still
// open. After Document the Builder adds nothing more; calling Document again returns the same document.
func (b *Builder) Document() (*Document, error) {
	if b.err != nil {
		return nil, b.err
	}
	if b.done {
		return b.doc, nil
	}
	if b.depth != 0 {
		return nil, buildErr(CodeBuild, "element "+b.cur.QName()+" is still open")
	}
	if err := b.flush(); err != nil {
		return nil, err
	}
	b.done = true
	return b.doc, nil
}

// ParseOptions configure Parse, ReadDocument and FromTree. The zero value is the default.
type ParseOptions struct {
	// URI is the address of the document, returned by Document.URI. The package never reads it.
	URI string
	// Sequence orders the document among other documents; see BuildOptions.Sequence.
	Sequence int
	// MaxNodes limits the number of nodes; see BuildOptions.MaxNodes.
	MaxNodes int
	// MaxDepth limits the nesting of elements; see BuildOptions.MaxDepth. The reader has its own limit
	// with the same default (Reader.MaxDepth, 512), which Parse meets first: to read a deeper document, raise
	// both.
	MaxDepth int
	// Reader are the limits of the XML reader that Parse creates (depth, names, attributes, text size, entity
	// expansion). Zero fields mean the defaults of goxmlgo; a limit can be raised but not turned off, so
	// a negative value also means the default. ReadDocument and FromTree do not use it.
	Reader xmlreader.Limits
	// IDAttributes are local names of attributes in no namespace that are identifiers for id() and
	// ElementByID, such as "Id", in addition to attributes of type ID declared in the DTD and to xml:id.
	IDAttributes []string
}

func (o ParseOptions) builder() *Builder {
	return NewBuilder(BuildOptions{URI: o.URI, Sequence: o.Sequence, MaxNodes: o.MaxNodes, MaxDepth: o.MaxDepth})
}

func (o ParseOptions) isID(space, local, typ string) bool {
	if typ == xmlreader.AttrTypeID || (space == NamespaceXML && local == "id") {
		return true
	}
	if space != "" {
		return false
	}
	for _, name := range o.IDAttributes {
		if name == local {
			return true
		}
	}
	return false
}

// positive zamienia wartość ujemną („bez limitu” w goxmlgo) na zero, czyli limit domyślny.
func positive(v int) int { return max(v, 0) }

// Parse reads an XML document from r and builds its data model directly from the tokens of the goxmlgo
// reader, without a tree in between: adjacent text and CDATA sections become one text node, attributes become
// nodes, and every node gets its place in document order as it is added. White space is kept as it is.
//
// The reader checks well-formedness and namespaces, reads no external entities and applies its limits
// (ParseOptions.Reader). An error of the reader, or of r, is returned as an *Error with the code CodeDocument
// that wraps it (errors.As finds the *xmlreader.Error with its line and column).
func Parse(r io.Reader, opts ParseOptions) (*Document, error) {
	l := opts.Reader
	limits := xmlreader.Limits{
		MaxDepth: positive(l.MaxDepth), MaxNameLength: positive(l.MaxNameLength), MaxAttributes: positive(l.MaxAttributes),
		MaxTextSize: positive(l.MaxTextSize), MaxEntityExpansion: positive(l.MaxEntityExpansion),
		MaxEntityDepth: positive(l.MaxEntityDepth), MaxDTDSize: positive(l.MaxDTDSize),
		MaxElements: positive(l.MaxElements), MaxNamespaces: positive(l.MaxNamespaces),
	}
	return ReadDocument(xmlreader.New(r, xmlreader.Options{Limits: limits}), opts)
}

// ReadDocument builds a document from any source of the tokens of a whole document, as Parse does from
// a reader: a filter, a validating reader, a tree. The limits that apply are those of the source and
// MaxNodes and MaxDepth of opts. The source must resolve namespaces.
func ReadDocument(src xmlreader.TokenReader, opts ParseOptions) (*Document, error) {
	b := opts.builder()
	for {
		t, err := src.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, &Error{Code: CodeDocument, Offset: -1, Message: "cannot read the document: " + err.Error(), Err: err}
		}
		switch t.Kind {
		case xmlreader.KindStartElement:
			var decls []Binding
			if len(t.Namespaces) > 0 {
				decls = make([]Binding, len(t.Namespaces))
				for i, d := range t.Namespaces {
					decls[i] = Binding{d.Prefix, d.URI}
				}
			}
			el, err := b.startElement(t.Name.Space, t.Name.Local, t.Name.Prefix, decls, t.Line, t.Column)
			if err != nil {
				return nil, err
			}
			if len(t.Attrs) > 0 {
				el.attrs = make([]*Node, 0, len(t.Attrs))
			}
			for i := range t.Attrs {
				a := &t.Attrs[i]
				if _, err := b.addAttribute(a.Name.Space, a.Name.Local, a.Name.Prefix, a.Value, a.Line, a.Column); err != nil {
					return nil, err
				}
				if opts.isID(a.Name.Space, a.Name.Local, a.Type) {
					b.doc.setID(a.Value, el)
				}
			}
		case xmlreader.KindEndElement:
			if b.depth == 0 {
				return nil, &Error{Code: CodeDocument, Offset: -1, Message: "the token source gave an end tag without a start tag"}
			}
			if err := b.EndElement(); err != nil {
				return nil, err
			}
		case xmlreader.KindText:
			// korzeń ma tylko element, komentarze i instrukcje (XPath 5.1): białe znaki poza elementem pomijamy
			if b.depth > 0 {
				b.textBytes(t.Data, t.Line, t.Column, nil)
			}
		case xmlreader.KindComment:
			if _, err := b.leaf(KindComment, "", string(t.Data), t.Line, t.Column); err != nil {
				return nil, err
			}
		case xmlreader.KindProcInst:
			if _, err := b.leaf(KindProcInst, t.Name.Local, string(t.Data), t.Line, t.Column); err != nil {
				return nil, err
			}
		}
	}
	if b.depth != 0 {
		return nil, &Error{Code: CodeDocument, Offset: -1, Message: "the token source ended inside element " + b.cur.QName()}
	}
	return b.Document()
}

// FromTree builds the data model of a goxmlgo tree, for callers that already hold one. The tree is only
// read; every node of the result leads back to the node it was made from (Node.Source), so a result of an
// expression can be found in the tree, and changed there. A change of the tree is not seen by the Document:
// build a new one.
func FromTree(src *xmltree.Document, opts ParseOptions) (*Document, error) {
	b := opts.builder()
	b.withSources = true
	b.setSource(b.doc.root, src.Node())
	if err := b.fromTree(src.Node(), &opts); err != nil {
		return nil, err
	}
	return b.Document()
}

func (b *Builder) fromTree(from *xmltree.Node, opts *ParseOptions) error {
	for c := from.FirstChild(); c != nil; c = c.NextSibling() {
		switch c.Kind() {
		case xmltree.KindElement:
			name := c.Name()
			var decls []Binding
			if ns := c.Namespaces(); len(ns) > 0 {
				decls = make([]Binding, len(ns))
				for i, d := range ns {
					decls[i] = Binding{d.Prefix, d.URI}
				}
			}
			el, err := b.startElement(name.Space, name.Local, name.Prefix, decls, c.Line(), c.Column())
			if err != nil {
				return err
			}
			b.setSource(el, c)
			for i := 0; i < c.NumAttrs(); i++ {
				a := c.AttrAt(i)
				if _, err := b.addAttribute(a.Name.Space, a.Name.Local, a.Name.Prefix, a.Value, a.Line, a.Column); err != nil {
					return err
				}
				if opts.isID(a.Name.Space, a.Name.Local, a.Type) {
					b.doc.setID(a.Value, el)
				}
			}
			if err := b.fromTree(c, opts); err != nil {
				return err
			}
			if err := b.EndElement(); err != nil {
				return err
			}
		case xmltree.KindText:
			if b.depth > 0 {
				if s := c.Data(); s != "" {
					if !b.hasText {
						b.textLine, b.textColumn, b.textSource = c.Line(), c.Column(), c
						b.text, b.hasText = s, true
					} else if err := b.Text(s); err != nil {
						return err
					}
				}
			}
		case xmltree.KindComment:
			n, err := b.leaf(KindComment, "", c.Data(), c.Line(), c.Column())
			if err != nil {
				return err
			}
			b.setSource(n, c)
		case xmltree.KindProcInst:
			n, err := b.leaf(KindProcInst, c.Name().Local, c.Data(), c.Line(), c.Column())
			if err != nil {
				return err
			}
			b.setSource(n, c)
		}
	}
	return nil
}
