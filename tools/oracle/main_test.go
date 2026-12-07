package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestExpectedInSync: expected.tsv has exactly the cases of cases.txt, in the same order, so a case added
// to the corpus without running the tool fails here.
func TestExpectedInSync(t *testing.T) {
	root := filepath.Join("..", "..", "testdata", "oracle")
	cases, err := ReadCases(filepath.Join(root, "cases.txt"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root, "expected.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	if len(lines) != len(cases) {
		t.Fatalf("expected.tsv has %d lines, cases.txt %d cases: run the tool", len(lines), len(cases))
	}
	for i, c := range cases {
		if !strings.HasPrefix(lines[i], c.Doc+"\t"+c.Ctx+"\t"+c.Expr+"\t") {
			t.Fatalf("line %d of expected.tsv is not the case %q of cases.txt: run the tool", i+1, c.Expr)
		}
	}
}

// TestRun runs a few cases through xsltproc, when it is installed.
func TestRun(t *testing.T) {
	if _, err := exec.LookPath("xsltproc"); err != nil {
		t.Skip("xsltproc is not installed")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "d.xml"), []byte(`<a x="1"><b/>t<!--c--></a>`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range [][3]string{
		{"/", "1 + 1", "number 2"},
		{"/", "concat('a', \"b\")", `string "ab"`},
		{"/", "1 < 2", "boolean true"},
		{"/a", "node() | @x | /", "node-set / /a[1]/@x /a[1]/b[1] /a[1]/text()[1] /a[1]/comment()[1]"},
		{"/a", "namespace::*", "node-set /a[1]/namespace::xml"},
		{"/", "//none", "node-set"},
		{"/", "1 +", "error"},
		{"/", "count(1)", "error"},
	} {
		got, err := Run(dir, Case{"d.xml", c[0], c[1]}, 0)
		if err != nil {
			t.Fatal(err)
		}
		if got != c[2] {
			t.Errorf("%s: got %s, want %s", c[1], got, c[2])
		}
	}
}
