package xpath

type axis uint8

const (
	axisChild axis = iota + 1
	axisDescendant
	axisDescendantOrSelf
	axisParent
	axisAncestor
	axisAncestorOrSelf
	axisFollowingSibling
	axisPrecedingSibling
	axisFollowing
	axisPreceding
	axisAttribute
	axisNamespace
	axisSelf
)

var axisByName = map[string]axis{
	"child": axisChild, "descendant": axisDescendant, "descendant-or-self": axisDescendantOrSelf,
	"parent": axisParent, "ancestor": axisAncestor, "ancestor-or-self": axisAncestorOrSelf,
	"following-sibling": axisFollowingSibling, "preceding-sibling": axisPrecedingSibling,
	"following": axisFollowing, "preceding": axisPreceding, "attribute": axisAttribute,
	"namespace": axisNamespace, "self": axisSelf,
}

// principal zwraca główny rodzaj węzła osi (XPath 2.3).
func (a axis) principal() Kind {
	switch a {
	case axisAttribute:
		return KindAttribute
	case axisNamespace:
		return KindNamespace
	}
	return KindElement
}

// walker zbiera węzły jednej osi z jednego węzła kontekstu: te, które przechodzą test, trafiają do out;
// każdy odwiedzony węzeł liczy się jako krok wartościowania.
type walker struct {
	r         *run
	test      nodeTest
	principal Kind
	out       []*Node
}

// visit sprawdza jeden węzeł.
func (w *walker) visit(n *Node) {
	if w.test.matches(n, w.principal) {
		w.out = append(w.out, n)
	}
}

// each odwiedza węzły wycinka w kolejności dokumentu.
func (w *walker) each(nodes []*Node) error {
	for _, n := range nodes {
		w.visit(n)
	}
	return w.r.tick(len(nodes))
}

// descendants odwiedza potomków w kolejności dokumentu. Głębokość rekursji ogranicza limit zagnieżdżenia
// elementów dokumentu.
func (w *walker) descendants(n *Node) error {
	if len(n.children) == 0 {
		return nil
	}
	if err := w.r.tick(len(n.children)); err != nil {
		return err
	}
	for _, c := range n.children {
		w.visit(c)
		if err := w.descendants(c); err != nil {
			return err
		}
	}
	return nil
}

// descendantsReverse odwiedza n i jego potomków w odwrotnej kolejności dokumentu.
func (w *walker) descendantsReverse(n *Node) error {
	if err := w.r.tick(1); err != nil {
		return err
	}
	for i := len(n.children) - 1; i >= 0; i-- {
		if err := w.descendantsReverse(n.children[i]); err != nil {
			return err
		}
	}
	w.visit(n)
	return nil
}

// walk odwiedza węzły osi w kolejności osi: odwrotnej kolejności dokumentu dla osi wstecznych (XPath 2.4).
func (w *walker) walk(a axis, n *Node) error {
	switch a {
	case axisSelf:
		w.visit(n)
		return w.r.tick(1)
	case axisChild:
		return w.each(n.children)
	case axisDescendant:
		return w.descendants(n)
	case axisDescendantOrSelf:
		w.visit(n)
		if err := w.r.tick(1); err != nil {
			return err
		}
		return w.descendants(n)
	case axisParent:
		if n.parent != nil {
			w.visit(n.parent)
		}
		return w.r.tick(1)
	case axisAncestor, axisAncestorOrSelf:
		p := n
		if a == axisAncestor {
			p = n.parent
		}
		steps := 1
		for ; p != nil; p = p.parent {
			w.visit(p)
			steps++
		}
		return w.r.tick(steps)
	case axisAttribute:
		if n.kind == KindElement {
			return w.each(n.attrs)
		}
		return w.r.tick(1)
	case axisNamespace:
		if n.kind == KindElement {
			return w.each(n.namespaceNodes())
		}
		return w.r.tick(1)
	case axisFollowingSibling:
		if n.index >= 0 {
			return w.each(n.parent.children[n.index+1:])
		}
		return w.r.tick(1)
	case axisPrecedingSibling:
		if n.index > 0 {
			sib := n.parent.children[:n.index]
			for i := len(sib) - 1; i >= 0; i-- {
				w.visit(sib[i])
			}
			return w.r.tick(len(sib))
		}
		return w.r.tick(1)
	case axisFollowing:
		x := n
		if x.kind == KindAttribute || x.kind == KindNamespace {
			// za atrybutem są dzieci jego elementu, potem to, co za elementem
			if err := w.descendants(x.parent); err != nil {
				return err
			}
			x = x.parent
		}
		for ; x.parent != nil; x = x.parent {
			for _, s := range x.parent.children[x.index+1:] {
				w.visit(s)
				if err := w.descendants(s); err != nil {
					return err
				}
			}
			if err := w.r.tick(1); err != nil {
				return err
			}
		}
		return nil
	case axisPreceding:
		// wszystko przed n w kolejności dokumentu, bez przodków (i bez atrybutów, które nie są dziećmi):
		// od najbliższego, czyli rodzeństwo poprzedzające każdego z węzłów na ścieżce do korzenia, od końca
		x := n
		if x.kind == KindAttribute || x.kind == KindNamespace {
			x = x.parent
		}
		for ; x.parent != nil; x = x.parent {
			sib := x.parent.children[:x.index]
			for i := len(sib) - 1; i >= 0; i-- {
				if err := w.descendantsReverse(sib[i]); err != nil {
					return err
				}
			}
			if err := w.r.tick(1); err != nil {
				return err
			}
		}
		return nil
	}
	return nil
}

type testKind uint8

const (
	testName      testKind = iota + 1 // QName
	testNamespace                     // NCName:*
	testAny                           // *
	testNode                          // node()
	testText
	testComment
	testPI
)

type nodeTest struct {
	kind         testKind
	space, local string
	hasTarget    bool // processing-instruction('cel')
}

// matches sprawdza test węzła (XPath 2.3) dla głównego rodzaju węzła osi.
func (t nodeTest) matches(n *Node, principal Kind) bool {
	switch t.kind {
	case testNode:
		return true
	case testText:
		return n.kind == KindText
	case testComment:
		return n.kind == KindComment
	case testPI:
		return n.kind == KindProcInst && (!t.hasTarget || n.local == t.local)
	case testAny:
		return n.kind == principal
	case testNamespace:
		return n.kind == principal && principal != KindNamespace && n.space == t.space
	case testName:
		if n.kind != principal {
			return false
		}
		if principal == KindNamespace {
			return t.space == "" && n.local == t.local
		}
		return n.local == t.local && n.space == t.space
	}
	return false
}
