package main

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"runtime"
	"strconv"
	"strings"

	"github.com/ChrisTrenkamp/goxpath"
	gptree "github.com/ChrisTrenkamp/goxpath/tree"
	"github.com/ChrisTrenkamp/goxpath/tree/xmltree"
	"github.com/antchfx/xmlquery"
	axpath "github.com/antchfx/xpath"
	"github.com/go-nokogiri/nokogiri"
	"github.com/lestrrat-go/helium"
	"github.com/lestrrat-go/helium/xpath1"
	"github.com/santhosh-tekuri/dom"
	sxpath "github.com/santhosh-tekuri/xpath"

	ours "github.com/polestorm/goxpathgo/xpath"
)

// Kandydatów uruchamiamy wyłącznie przez publiczne API opisane w ich README i w go doc (czarna skrzynka,
// docs/provenance.md). Każdy dostaje ten sam dokument, węzeł kontekstu, przestrzenie nazw i zmienne.

// namespaces i zmienne korpusu (testdata/oracle/cases.txt).
var namespaces = map[string]string{"p": "urn:p", "q": "urn:q", "d": "urn:d"}

// kind to rodzaj węzła XPath 1.0.
type kind int

const (
	kOther kind = iota
	kRoot
	kElement
	kText
	kComment
	kProcInst
	kAttribute
	kNamespace
)

// value to wynik wyrażenia w postaci wspólnej dla kandydatów: typ XPath 1.0 i wartość; nodes to węzły kandydata.
type value struct {
	typ   string // "node-set", "string", "number", "boolean"
	nodes []any
	s     string
	f     float64
	b     bool
}

// candidate to jedna biblioteka. Węzeł i skompilowane wyrażenie są dla narzędzia nieprzezroczyste (any).
type candidate struct {
	name   string // nazwa w tabelach
	module string // ścieżka modułu, z której bierzemy wersję
	// parse czyta dokument i zwraca jego węzeł korzenia.
	parse func(src []byte) (any, error)
	// compile kompiluje wyrażenie; kandydat bez osobnej kompilacji zwraca tekst wyrażenia.
	compile func(expr string) (any, error)
	// eval wartościuje skompilowane wyrażenie w węźle; first to wartość zmiennej $first (element dokumentu),
	// nil, gdy wyrażenie nie używa zmiennych (pomiar szybkości).
	eval func(compiled, node any, first any) (value, error)
	// opis węzła do zapisania jego tożsamości tak jak w testdata/oracle
	kind   func(n any) kind
	name_  func(n any) string // nazwa lokalna elementu albo atrybutu, prefiks węzła przestrzeni nazw
	parent func(n any) any    // nil dla korzenia
	// position: ile jest poprzedzających braci będących elementami i ile tego samego rodzaju co n
	position func(n any) (elements, same int)
	separate bool // czy compile jest osobnym krokiem
	// timed, gdy ustawione, zastępuje eval w pomiarze czasu (wynik nie jest potrzebny, ale ma być policzony
	// do końca)
	timed func(compiled, node any) error
}

// path zapisuje tożsamość węzła: jak szablon „path” w tools/oracle, ale z nazwami lokalnymi (nie każdy
// kandydat podaje prefiks); pozycje w nawiasach i tak wyznaczają węzeł jednoznacznie.
func (c *candidate) path(n any) string {
	var elems []any
	for e := n; e != nil; e = c.parent(e) {
		if c.kind(e) == kElement {
			elems = append(elems, e)
		}
	}
	var b strings.Builder
	for i := len(elems) - 1; i >= 0; i-- {
		before, _ := c.position(elems[i])
		b.WriteString("/" + c.name_(elems[i]) + "[" + strconv.Itoa(before+1) + "]")
	}
	same := func() string {
		_, k := c.position(n)
		return "[" + strconv.Itoa(k+1) + "]"
	}
	switch c.kind(n) {
	case kRoot:
		b.WriteString("/")
	case kText:
		b.WriteString("/text()" + same())
	case kComment:
		b.WriteString("/comment()" + same())
	case kProcInst:
		b.WriteString("/processing-instruction()" + same())
	case kAttribute:
		b.WriteString("/@" + c.name_(n))
	case kNamespace:
		b.WriteString("/namespace::" + c.name_(n))
	case kOther:
		b.WriteString("/unknown-node")
	}
	return b.String()
}

var candidates = []*candidate{oursCandidate(), antchfxCandidate(), trenkampCandidate(), santhoshCandidate(),
	heliumCandidate(), nokogiriCandidate()}

// ---- goxpathgo

func oursCandidate() *candidate {
	opts := ours.CompileOptions{Namespaces: ours.Namespaces(namespaces)}
	ctx := context.Background()
	kinds := map[ours.Kind]kind{ours.KindRoot: kRoot, ours.KindElement: kElement, ours.KindText: kText,
		ours.KindComment: kComment, ours.KindProcInst: kProcInst, ours.KindAttribute: kAttribute,
		ours.KindNamespace: kNamespace}
	return &candidate{
		name: "goxpathgo", module: "github.com/polestorm/goxpathgo", separate: true,
		parse: func(src []byte) (any, error) {
			d, err := ours.Parse(bytes.NewReader(src), ours.ParseOptions{})
			if err != nil {
				return nil, err
			}
			return d.Root(), nil
		},
		compile: func(expr string) (any, error) { return ours.Compile(expr, opts) },
		eval: func(compiled, node, first any) (value, error) {
			var eo ours.EvalOptions
			if first != nil {
				eo.Variables = ours.VariableMap{{Local: "n"}: 2.0, {Local: "s"}: "b1", {Local: "t"}: true,
					{Local: "e"}: "", {Local: "first"}: ours.NodeSet{first.(*ours.Node)}}
			}
			v, err := compiled.(*ours.Expr).Evaluate(ctx, node.(*ours.Node), eo)
			if err != nil {
				return value{}, err
			}
			switch x := v.(type) {
			case ours.NodeSet:
				out := value{typ: "node-set", nodes: make([]any, len(x))}
				for i, n := range x {
					out.nodes[i] = n
				}
				return out, nil
			case string:
				return value{typ: "string", s: x}, nil
			case float64:
				return value{typ: "number", f: x}, nil
			case bool:
				return value{typ: "boolean", b: x}, nil
			}
			return value{}, fmt.Errorf("unexpected result %T", v)
		},
		kind:  func(n any) kind { return kinds[n.(*ours.Node).Kind()] },
		name_: func(n any) string { return n.(*ours.Node).Local() },
		parent: func(n any) any {
			if p := n.(*ours.Node).Parent(); p != nil {
				return p
			}
			return nil
		},
		position: func(n any) (elements, same int) {
			x := n.(*ours.Node)
			for s := x.PrevSibling(); s != nil; s = s.PrevSibling() {
				if s.Kind() == ours.KindElement {
					elements++
				}
				if s.Kind() == x.Kind() {
					same++
				}
			}
			return elements, same
		},
	}
}

// ---- antchfx/xpath z antchfx/xmlquery

// Węzłem jest nawigator (xpath.NodeNavigator): tylko on wskazuje także atrybut. Zmiennych biblioteka nie ma.
func antchfxCandidate() *candidate {
	kindOf := func(n any) kind {
		nav := n.(axpath.NodeNavigator)
		switch nav.NodeType() {
		case axpath.RootNode:
			return kRoot
		case axpath.ElementNode:
			// instrukcję przetwarzania i deklarację XML nawigator podaje jako element; rodzaj bierzemy z drzewa
			if x, ok := nav.(*xmlquery.NodeNavigator); ok {
				switch x.Current().Type {
				case xmlquery.ProcessingInstruction:
					return kProcInst
				case xmlquery.ElementNode:
					return kElement
				default:
					return kOther
				}
			}
			return kElement
		case axpath.AttributeNode:
			return kAttribute
		case axpath.TextNode:
			return kText
		case axpath.CommentNode:
			return kComment
		}
		if x, ok := nav.(*xmlquery.NodeNavigator); ok && x.Current().Type == xmlquery.ProcessingInstruction {
			return kProcInst
		}
		return kOther
	}
	return &candidate{
		name: "antchfx/xpath", module: "github.com/antchfx/xpath", separate: true,
		parse: func(src []byte) (any, error) {
			d, err := xmlquery.Parse(bytes.NewReader(src))
			if err != nil {
				return nil, err
			}
			return axpath.NodeNavigator(xmlquery.CreateXPathNavigator(d)), nil
		},
		compile: func(expr string) (any, error) { return axpath.CompileWithNS(expr, namespaces) },
		eval: func(compiled, node, _ any) (out value, err error) {
			// Evaluate nie zwraca błędu: błąd wartościowania biblioteka zgłasza paniką z komunikatem. Taką
			// panikę liczymy jako błąd; panika środowiska uruchomieniowego (runtime.Error) zostaje paniką.
			defer func() {
				if p := recover(); p != nil {
					if _, isRuntime := p.(runtime.Error); isRuntime {
						panic(p)
					}
					err = fmt.Errorf("%v", p)
				}
			}()
			v := compiled.(*axpath.Expr).Evaluate(node.(axpath.NodeNavigator).Copy())
			switch x := v.(type) {
			case *axpath.NodeIterator:
				out = value{typ: "node-set"}
				for x.MoveNext() {
					out.nodes = append(out.nodes, x.Current().Copy())
				}
				return out, nil
			case string:
				return value{typ: "string", s: x}, nil
			case float64:
				return value{typ: "number", f: x}, nil
			case bool:
				return value{typ: "boolean", b: x}, nil
			}
			return value{}, fmt.Errorf("unexpected result %T", v)
		},
		// W pomiarze czasu iterator przechodzimy do końca bez kopiowania nawigatora dla każdego węzła: tak
		// czyta wynik użytkownik, który bierze węzły po kolei.
		timed: func(compiled, node any) error {
			if it, ok := compiled.(*axpath.Expr).Evaluate(node.(axpath.NodeNavigator).Copy()).(*axpath.NodeIterator); ok {
				for it.MoveNext() {
					_ = it.Current()
				}
			}
			return nil
		},
		kind:  kindOf,
		name_: func(n any) string { return n.(axpath.NodeNavigator).LocalName() },
		parent: func(n any) any {
			c := n.(axpath.NodeNavigator).Copy()
			if kindOf(c) == kRoot || !c.MoveToParent() {
				return nil
			}
			return c
		},
		position: func(n any) (elements, same int) {
			k := kindOf(n)
			if k == kAttribute || k == kRoot {
				return 0, 0
			}
			c := n.(axpath.NodeNavigator).Copy()
			for c.MoveToPrevious() {
				switch kindOf(c) {
				case kElement:
					elements++
					if k == kElement {
						same++
					}
				case k:
					same++
				}
			}
			return elements, same
		},
	}
}

// ---- ChrisTrenkamp/goxpath

func trenkampCandidate() *candidate {
	kindOf := func(n any) kind {
		switch n.(gptree.Node).GetNodeType() {
		case gptree.NtRoot:
			return kRoot
		case gptree.NtElem:
			return kElement
		case gptree.NtChd:
			return kText
		case gptree.NtComm:
			return kComment
		case gptree.NtPi:
			return kProcInst
		case gptree.NtAttr:
			return kAttribute
		case gptree.NtNs:
			return kNamespace
		}
		return kOther
	}
	return &candidate{
		name: "ChrisTrenkamp/goxpath", module: "github.com/ChrisTrenkamp/goxpath", separate: true,
		parse: func(src []byte) (any, error) {
			return xmltree.ParseXML(bytes.NewReader(src))
		},
		compile: func(expr string) (any, error) { return goxpath.Parse(expr) },
		eval: func(compiled, node, first any) (value, error) {
			res, err := compiled.(goxpath.XPathExec).Exec(node.(gptree.Node), func(o *goxpath.Opts) {
				o.NS = namespaces
				if first != nil {
					o.Vars = map[string]gptree.Result{"n": gptree.Num(2), "s": gptree.String("b1"),
						"t": gptree.Bool(true), "e": gptree.String(""), "first": gptree.NodeSet{first.(gptree.Node)}}
				}
			})
			if err != nil {
				return value{}, err
			}
			switch x := res.(type) {
			case gptree.NodeSet:
				out := value{typ: "node-set", nodes: make([]any, len(x))}
				for i, n := range x {
					out.nodes[i] = n
				}
				return out, nil
			case gptree.String:
				return value{typ: "string", s: string(x)}, nil
			case gptree.Num:
				return value{typ: "number", f: float64(x)}, nil
			case gptree.Bool:
				return value{typ: "boolean", b: bool(x)}, nil
			}
			return value{}, fmt.Errorf("unexpected result %T", res)
		},
		kind: kindOf,
		name_: func(n any) string {
			switch t := n.(gptree.Node).GetToken().(type) {
			case xml.StartElement:
				return t.Name.Local
			case xml.Attr:
				return t.Name.Local
			}
			return ""
		},
		parent: func(n any) any {
			if kindOf(n) == kRoot {
				return nil
			}
			p := n.(gptree.Node).GetParent()
			if p == nil {
				return nil
			}
			return gptree.Node(p)
		},
		position: func(n any) (elements, same int) {
			k := kindOf(n)
			if k == kAttribute || k == kNamespace || k == kRoot {
				return 0, 0
			}
			x := n.(gptree.Node)
			p := x.GetParent()
			if p == nil {
				return 0, 0
			}
			for _, s := range p.GetChildren() {
				if s.Pos() == x.Pos() {
					break
				}
				sk := kindOf(s)
				if sk == kElement {
					elements++
				}
				if sk == k {
					same++
				}
			}
			return elements, same
		},
	}
}

// ---- santhosh-tekuri/xpath z santhosh-tekuri/dom

func santhoshCandidate() *candidate {
	compiler := &sxpath.Compiler{Namespaces: namespaces}
	kindOf := func(n any) kind {
		switch n.(type) {
		case *dom.Document:
			return kRoot
		case *dom.Element:
			return kElement
		case *dom.Text:
			return kText
		case *dom.Comment:
			return kComment
		case *dom.ProcInst:
			return kProcInst
		case *dom.Attr:
			return kAttribute
		case *dom.NameSpace:
			return kNamespace
		}
		return kOther
	}
	return &candidate{
		name: "santhosh-tekuri/xpath", module: "github.com/santhosh-tekuri/xpath", separate: true,
		parse: func(src []byte) (any, error) {
			return dom.Unmarshal(xml.NewDecoder(bytes.NewReader(src)))
		},
		compile: func(expr string) (any, error) { return compiler.Compile(expr) },
		eval: func(compiled, node, first any) (value, error) {
			var vars sxpath.Variables
			if first != nil {
				vars = sxpath.VariableMap{"n": 2.0, "s": "b1", "t": true, "e": "", "first": []dom.Node{first.(dom.Node)}}
			}
			v, err := compiled.(*sxpath.XPath).Eval(node.(dom.Node), vars)
			if err != nil {
				return value{}, err
			}
			switch x := v.(type) {
			case []dom.Node:
				out := value{typ: "node-set", nodes: make([]any, len(x))}
				for i, n := range x {
					out.nodes[i] = n
				}
				return out, nil
			case string:
				return value{typ: "string", s: x}, nil
			case float64:
				return value{typ: "number", f: x}, nil
			case bool:
				return value{typ: "boolean", b: x}, nil
			}
			return value{}, fmt.Errorf("unexpected result %T", v)
		},
		kind: kindOf,
		name_: func(n any) string {
			switch x := n.(type) {
			case *dom.Element:
				return x.Local
			case *dom.Attr:
				return x.Local
			case *dom.NameSpace:
				return x.Prefix
			}
			return ""
		},
		parent: func(n any) any {
			switch x := n.(type) {
			case *dom.Document:
				return nil
			case *dom.Attr:
				return x.Owner
			case *dom.NameSpace:
				return x.Owner
			}
			p := n.(dom.Node).Parent()
			if isNil(p) {
				return nil
			}
			return p
		},
		position: func(n any) (elements, same int) {
			k := kindOf(n)
			if k == kAttribute || k == kNamespace || k == kRoot {
				return 0, 0
			}
			p := n.(dom.Node).Parent()
			if isNil(p) {
				return 0, 0
			}
			for _, s := range p.Children() {
				if s == n {
					break
				}
				sk := kindOf(s)
				if sk == kElement {
					elements++
				}
				if sk == k {
					same++
				}
			}
			return elements, same
		},
	}
}

// ---- lestrrat-go/helium (pakiet xpath1)

func heliumCandidate() *candidate {
	ctx := context.Background()
	kindOf := func(n any) kind {
		switch n.(helium.Node).Type() {
		case helium.DocumentNode:
			return kRoot
		case helium.ElementNode:
			return kElement
		case helium.TextNode, helium.CDATASectionNode:
			return kText
		case helium.CommentNode:
			return kComment
		case helium.ProcessingInstructionNode:
			return kProcInst
		case helium.AttributeNode:
			return kAttribute
		case helium.NamespaceNode, helium.NamespaceDeclNode:
			return kNamespace
		}
		return kOther
	}
	return &candidate{
		name: "lestrrat-go/helium", module: "github.com/lestrrat-go/helium", separate: true,
		parse: func(src []byte) (any, error) {
			// ustawienia, z którymi drzewo odpowiada modelowi danych XPath: sekcje CDATA scalone z tekstem,
			// odwołania do encji rozwinięte (tak samo czyta dokument xsltproc)
			d, err := helium.NewParser().MergeCDATA(true).SubstituteEntities(true).Parse(ctx, src)
			if err != nil {
				return nil, err
			}
			return helium.Node(d), nil
		},
		compile: func(expr string) (any, error) { return xpath1.Compile(expr) },
		eval: func(compiled, node, first any) (value, error) {
			ev := xpath1.NewEvaluator().Namespaces(namespaces)
			if first != nil {
				ev = ev.Variables(map[string]any{"n": 2.0, "s": "b1", "t": true, "e": "",
					"first": []helium.Node{first.(helium.Node)}})
			}
			r, err := ev.Evaluate(ctx, compiled.(*xpath1.Expression), node.(helium.Node))
			if err != nil {
				return value{}, err
			}
			switch r.Type {
			case xpath1.NodeSetResult:
				out := value{typ: "node-set", nodes: make([]any, len(r.NodeSet))}
				for i, n := range r.NodeSet {
					out.nodes[i] = n
				}
				return out, nil
			case xpath1.StringResult:
				return value{typ: "string", s: r.String}, nil
			case xpath1.NumberResult:
				return value{typ: "number", f: r.Number}, nil
			case xpath1.BooleanResult:
				return value{typ: "boolean", b: r.Bool}, nil
			}
			return value{}, fmt.Errorf("unexpected result type %v", r.Type)
		},
		kind: kindOf,
		name_: func(n any) string {
			if l, ok := n.(interface{ LocalName() string }); ok {
				return l.LocalName()
			}
			return n.(helium.Node).Name()
		},
		parent: func(n any) any {
			if kindOf(n) == kRoot {
				return nil
			}
			p := n.(helium.Node).Parent()
			if isNil(p) {
				return nil
			}
			return p
		},
		position: func(n any) (elements, same int) {
			k := kindOf(n)
			if k == kAttribute || k == kNamespace || k == kRoot {
				return 0, 0
			}
			for s := n.(helium.Node).PrevSibling(); !isNil(s); s = s.PrevSibling() {
				sk := kindOf(s)
				if sk == kElement {
					elements++
				}
				if sk == k {
					same++
				}
			}
			return elements, same
		},
	}
}

// ---- go-nokogiri/nokogiri

// Biblioteka nie ma osobnej kompilacji: wyrażenie jest czytane przy każdym wartościowaniu.
func nokogiriCandidate() *candidate {
	kindOf := func(n any) kind {
		switch n.(*nokogiri.Node).Type {
		case nokogiri.DocumentNode:
			return kRoot
		case nokogiri.ElementNode:
			return kElement
		case nokogiri.TextNode, nokogiri.CDATANode:
			return kText
		case nokogiri.CommentNode:
			return kComment
		case nokogiri.ProcessingInstructionNode:
			return kProcInst
		case nokogiri.AttributeNode:
			return kAttribute
		}
		return kOther
	}
	return &candidate{
		name: "go-nokogiri/nokogiri", module: "github.com/go-nokogiri/nokogiri",
		parse: func(src []byte) (any, error) {
			d, err := nokogiri.XML(string(src))
			if err != nil {
				return nil, err
			}
			return &d.Node, nil
		},
		compile: func(expr string) (any, error) { return expr, nil },
		eval: func(compiled, node, first any) (value, error) {
			var xc *nokogiri.XPathContext
			if first != nil {
				xc = &nokogiri.XPathContext{Vars: map[string]any{"n": 2.0, "s": "b1", "t": true, "e": "",
					"first": nokogiri.NewNodeSet([]*nokogiri.Node{first.(*nokogiri.Node)})}}
			}
			v, err := node.(*nokogiri.Node).EvalXPathCtx(compiled.(string), namespaces, xc)
			if err != nil {
				return value{}, err
			}
			switch x := v.(type) {
			case *nokogiri.NodeSet:
				ns := x.Nodes()
				out := value{typ: "node-set", nodes: make([]any, len(ns))}
				for i, n := range ns {
					out.nodes[i] = n
				}
				return out, nil
			case string:
				return value{typ: "string", s: x}, nil
			case float64:
				return value{typ: "number", f: x}, nil
			case bool:
				return value{typ: "boolean", b: x}, nil
			}
			return value{}, fmt.Errorf("unexpected result %T", v)
		},
		kind:  kindOf,
		name_: func(n any) string { return n.(*nokogiri.Node).Name },
		parent: func(n any) any {
			if p := n.(*nokogiri.Node).Parent(); p != nil {
				return p
			}
			return nil
		},
		position: func(n any) (elements, same int) {
			k := kindOf(n)
			if k == kAttribute || k == kRoot {
				return 0, 0
			}
			for s := n.(*nokogiri.Node).Previous(); s != nil; s = s.Previous() {
				sk := kindOf(s)
				if sk == kElement {
					elements++
				}
				if sk == k {
					same++
				}
			}
			return elements, same
		},
	}
}
