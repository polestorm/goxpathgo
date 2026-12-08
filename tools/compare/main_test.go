package main

import (
	"os"
	"path/filepath"
	"testing"
)

const results = "../../docs/results"

// Każdy kandydat czyta dokument korpusu, liczy proste wyrażenie i podaje ten sam węzeł.
func TestCandidates(t *testing.T) {
	src, err := os.ReadFile("../../testdata/oracle/docs/chapters.xml")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range candidates {
		root, err := c.parse(src)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		for expr, want := range map[string]string{
			"/doc/chapter[2]/title":    "node-set /doc[1]/chapter[2]/title[1]",
			"/doc/chapter[2]/@n":       "node-set /doc[1]/chapter[2]/@n",
			"count(/doc/chapter)":      "number 3",
			"string(/doc/chapter/@n)":  `string "1"`,
			"boolean(/doc/chapter[9])": "boolean false",
		} {
			compiled, err := c.compile(expr)
			if err != nil {
				t.Errorf("%s: %s: %v", c.name, expr, err)
				continue
			}
			v, err := c.eval(compiled, root, nil)
			if err != nil {
				t.Errorf("%s: %s: %v", c.name, expr, err)
				continue
			}
			if got := show(c, v); got != want {
				t.Errorf("%s: %s = %s, want %s", c.name, expr, got, want)
			}
		}
	}
}

func TestNormalize(t *testing.T) {
	for in, want := range map[string]string{
		"node-set /doc[1]/p:x[1]/@p:a /doc[1]":       "node-set /doc[1] /doc[1]/x[1]/@a",
		"node-set /doc[1]/q:y[2]/namespace::p":       "node-set /doc[1]/y[2]/namespace::p",
		`string "/p:x"`:                              `string "/p:x"`,
		"node-set":                                   "node-set",
		"node-set /doc[1]/text()[2] /doc[1]/b[1]":    "node-set /doc[1]/b[1] /doc[1]/text()[2]",
		"node-set /m[1]/processing-instruction()[1]": "node-set /m[1]/processing-instruction()[1]",
	} {
		if got := normalize(in); got != want {
			t.Errorf("normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMedals(t *testing.T) {
	nan := func() float64 { var z float64; return z / z }()
	got := medals([]float64{3, 1, nan, 1, 2, 5}, []string{"c", "a", "-", "a", "b", "e"}, true)
	want := []string{"c", "🥇 a", "-", "🥇 a", "🥉 b", "e"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("medals[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

// docs/results/compare.md powstaje z plików TSV: nikt nie poprawia w nim liczb ręcznie.
func TestSummaryInSync(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"compare-agreement.tsv", "compare-speed.tsv", "compare-size.tsv"} {
		b, err := os.ReadFile(filepath.Join(results, f))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := writeSummary(dir); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "compare.md"))
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join(results, "compare.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Error("docs/results/compare.md is not what tools/compare writes from the TSV files; run the tool again")
	}
}

// Wzorzec zgodności pochodzi z testdata/oracle: goxpathgo ma dawać go w każdym przypadku (to samo sprawdza
// TestOracle w pakiecie xpath, tu przez adapter narzędzia).
func TestAgreementOfGoxpathgo(t *testing.T) {
	a, err := measureAgreementOf("../../testdata/oracle", candidates[:1])
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range a.cases {
		if c.status[0] != statusEqual {
			t.Errorf("%s | %s | %s: %s %s, reference %s", c.doc, c.ctx, c.expr, c.status[0], c.got[0], c.reference)
		}
	}
}
