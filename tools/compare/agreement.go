package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Zgodność wyników: każde wyrażenie korpusu testdata/oracle (dokument, węzeł kontekstu, wyrażenie) idzie do
// każdego kandydata, a wynik porównujemy z odpowiedzią wzorcową. Wzorzec to wynik xsltproc (expected.tsv);
// w przypadkach z differences.tsv, gdzie xsltproc odchodzi od XPath 1.0 (ADR 0003), wzorcem jest odpowiedź
// według rekomendacji. Te przypadki liczymy osobno („disputed”).

type agreementCase struct {
	doc, ctx, expr string
	reference      string // odpowiedź wzorcowa z nazwami lokalnymi i posortowanym zbiorem węzłów
	disputed       string // powód z differences.tsv albo ""
	status         []string
	got            []string
}

type agreement struct {
	cases []*agreementCase
}

// Statusy jednego przypadku.
const (
	statusEqual     = "equal"      // ten sam wynik
	statusDifferent = "different"  // inna wartość
	statusError     = "error"      // błąd tam, gdzie wzorzec ma wartość
	statusAccepted  = "accepted"   // wartość tam, gdzie wzorzec ma błąd
	statusPanic     = "panic"      // panika biblioteki
	statusTimeout   = "timeout"    // brak wyniku w limicie czasu
	statusNoContext = "no-context" // biblioteka nie wybrała węzła kontekstu
)

var prefixInPath = regexp.MustCompile(`/(@?)[A-Za-z_][\w.-]*:`)

// normalize sprowadza wynik z expected.tsv do postaci wspólnej: nazwy lokalne w ścieżkach węzłów i zbiór
// posortowany.
func normalize(s string) string {
	if !strings.HasPrefix(s, "node-set") {
		return s
	}
	f := strings.Fields(s)
	for i := 1; i < len(f); i++ {
		// prefiks węzła przestrzeni nazw (po "/namespace::") zostaje, bo jest jego nazwą
		head, tail, isNS := strings.Cut(f[i], "/namespace::")
		f[i] = prefixInPath.ReplaceAllString(head, "/$1")
		if isNS {
			f[i] += "/namespace::" + tail
		}
	}
	paths := f[1:]
	sortStrings(paths)
	return strings.Join(f, " ")
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

func readTSV(path string, fields int) ([][]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out [][]string
	for i, line := range strings.Split(string(b), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != fields {
			return nil, fmt.Errorf("%s:%d: %d fields, want %d", path, i+1, len(f), fields)
		}
		out = append(out, f)
	}
	return out, nil
}

const caseLimit = 10 * time.Second

func measureAgreement(root string) (*agreement, error) { return measureAgreementOf(root, candidates) }

func measureAgreementOf(root string, candidates []*candidate) (*agreement, error) {
	expected, err := readTSV(filepath.Join(root, "expected.tsv"), 4)
	if err != nil {
		return nil, err
	}
	diffs, err := readTSV(filepath.Join(root, "differences.tsv"), 5)
	if err != nil {
		return nil, err
	}
	type key struct{ doc, ctx, expr string }
	byKey := map[key][]string{}
	for _, d := range diffs {
		byKey[key{d[0], d[1], d[2]}] = d
	}
	a := &agreement{}
	for _, f := range expected {
		c := &agreementCase{doc: f[0], ctx: f[1], expr: f[2], reference: normalize(f[3]),
			status: make([]string, len(candidates)), got: make([]string, len(candidates))}
		if d := byKey[key{f[0], f[1], f[2]}]; d != nil {
			c.reference, c.disputed = normalize(d[3]), d[4]
		}
		a.cases = append(a.cases, c)
	}
	sources := map[string][]byte{}
	for ci, cand := range candidates {
		type docState struct {
			root, first any
			contexts    map[string]any
		}
		docs := map[string]*docState{}
		for _, c := range a.cases {
			ds := docs[c.doc]
			if ds == nil {
				src := sources[c.doc]
				if src == nil {
					if src, err = os.ReadFile(filepath.Join(root, "docs", c.doc)); err != nil {
						return nil, err
					}
					sources[c.doc] = src
				}
				r, _, err := guarded(caseLimit, func() (any, error) { return cand.parse(src) })
				if err != nil {
					return nil, fmt.Errorf("%s: parse %s: %v", cand.name, c.doc, err)
				}
				ds = &docState{root: r, contexts: map[string]any{}}
				// $first to element dokumentu, wybrany przez samego kandydata
				first, _, err := guarded(caseLimit, func() (any, error) { return selectOne(cand, r, "/*") })
				if err != nil {
					// kandydat nie wybiera elementu dokumentu przez "/*": przypadki ze zmiennymi skończą się
					// u niego błędem albo paniką i tak zostaną policzone
					first = struct{}{}
				}
				ds.first = first
				docs[c.doc] = ds
			}
			node, seen := ds.contexts[c.ctx]
			if !seen {
				node, _, _ = guarded(caseLimit, func() (any, error) { return selectOne(cand, ds.root, c.ctx) })
				ds.contexts[c.ctx] = node
			}
			if node == nil {
				c.status[ci] = statusNoContext
				continue
			}
			got, status, err := guarded(caseLimit, func() (string, error) {
				compiled, err := cand.compile(c.expr)
				if err != nil {
					return "", err
				}
				v, err := cand.eval(compiled, node, ds.first)
				if err != nil {
					return "", err
				}
				return show(cand, v), nil
			})
			switch {
			case status != "":
				c.status[ci], c.got[ci] = status, err.Error()
			case err != nil && c.reference == "error":
				c.status[ci] = statusEqual
			case err != nil:
				c.status[ci], c.got[ci] = statusError, err.Error()
			case c.reference == "error":
				c.status[ci], c.got[ci] = statusAccepted, got
			case got == c.reference:
				c.status[ci] = statusEqual
			default:
				c.status[ci], c.got[ci] = statusDifferent, got
			}
		}
	}
	return a, nil
}

// selectOne wybiera wyrażeniem dokładnie jeden węzeł, licząc od korzenia.
func selectOne(c *candidate, root any, expr string) (any, error) {
	compiled, err := c.compile(expr)
	if err != nil {
		return nil, err
	}
	v, err := c.eval(compiled, root, nil)
	if err != nil {
		return nil, err
	}
	if v.typ != "node-set" || len(v.nodes) != 1 {
		return nil, fmt.Errorf("%q selects %d nodes", expr, len(v.nodes))
	}
	return v.nodes[0], nil
}

func oneLine(s string) string {
	s = strings.NewReplacer("\t", " ", "\n", " ", "\r", " ").Replace(s)
	if len(s) > 300 {
		s = s[:300] + "…"
	}
	return s
}

func writeAgreement(out string, e env, a *agreement) error {
	var w strings.Builder
	e.header(&w)
	w.WriteString("# one row per case of testdata/oracle/expected.tsv; reference = xsltproc, or the answer of XPath 1.0 where\n")
	w.WriteString("# testdata/oracle/differences.tsv lists the case (column disputed gives the reason, docs/adr/0003)\n")
	w.WriteString("# status: equal, different, error (error where the reference has a value), accepted (value where the\n")
	w.WriteString("# reference is an error), panic, timeout, no-context (the library did not select the context node)\n")
	w.WriteString("doc\tcontext\texpression\tdisputed\treference")
	for _, c := range candidates {
		w.WriteString("\t" + c.name)
	}
	w.WriteString("\n")
	for _, c := range a.cases {
		fmt.Fprintf(&w, "%s\t%s\t%s\t%s\t%s\t%s\n", c.doc, c.ctx, c.expr, c.disputed, oneLine(c.reference),
			strings.Join(c.status, "\t"))
	}
	if err := os.WriteFile(filepath.Join(out, "compare-agreement.tsv"), []byte(w.String()), 0o644); err != nil {
		return err
	}
	w.Reset()
	e.header(&w)
	w.WriteString("# every case where a candidate does not give the reference answer; see compare-agreement.tsv\n")
	w.WriteString("candidate\tdoc\tcontext\texpression\tdisputed\tstatus\tresult\treference\n")
	for ci, cand := range candidates {
		for _, c := range a.cases {
			if c.status[ci] != statusEqual {
				fmt.Fprintf(&w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", cand.name, c.doc, c.ctx, c.expr, c.disputed,
					c.status[ci], oneLine(c.got[ci]), oneLine(c.reference))
			}
		}
	}
	return os.WriteFile(filepath.Join(out, "compare-differences.tsv"), []byte(w.String()), 0o644)
}
