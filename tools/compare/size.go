package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// Rozmiar: dla każdego kandydata ten sam mały program (size/<katalog>: czyta plik XML, liczy jedno wyrażenie,
// wypisuje wynik), budowany jak do wydania. Od rozmiaru odejmujemy program bazowy, który tylko czyta plik.

type sizeResult struct {
	cand   string
	bytes  int64
	added  int64    // bytes minus program bazowy
	deps   []string // moduły spoza biblioteki standardowej inne niż moduł kandydata
	output string   // wynik programu na dokumencie chapters.xml (sprawdzenie, że działa)
}

// sizePrograms: kandydat -> katalog programu w size/.
var sizePrograms = map[string]string{
	"goxpathgo":             "goxpathgo",
	"antchfx/xpath":         "antchfx",
	"ChrisTrenkamp/goxpath": "trenkamp",
	"santhosh-tekuri/xpath": "santhosh",
	"lestrrat-go/helium":    "helium",
	"go-nokogiri/nokogiri":  "nokogiri",
}

const sizeExpr = "string(/doc/chapter[2]/title)"

// moduleDir to katalog tego modułu (tools/compare); go build i go list biegną w nim.
func moduleDir() (string, error) {
	b, err := exec.Command("go", "env", "GOMOD").Output()
	if err != nil {
		return "", err
	}
	gomod := strings.TrimSpace(string(b))
	if filepath.Base(filepath.Dir(gomod)) != "compare" {
		return "", fmt.Errorf("run from tools/compare (go.mod here is %q)", gomod)
	}
	return filepath.Dir(gomod), nil
}

// build buduje program tak jak do wydania (bez cgo, -trimpath, bez tablic symboli i DWARF), uruchamia go
// i zwraca rozmiar oraz to, co program wypisał.
func build(dir, pkg, doc string) (int64, string, error) {
	tmp, err := os.MkdirTemp("", "goxpathgo-compare-size-")
	if err != nil {
		return 0, "", err
	}
	defer os.RemoveAll(tmp)
	bin := filepath.Join(tmp, "prog")
	cmd := exec.Command("go", "build", "-trimpath", "-ldflags=-s -w", "-o", bin, "./size/"+pkg)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		return 0, "", fmt.Errorf("build %s: %v\n%s", pkg, err, out)
	}
	fi, err := os.Stat(bin)
	if err != nil {
		return 0, "", err
	}
	out, err := exec.Command(bin, doc, sizeExpr).Output()
	if err != nil {
		return 0, "", fmt.Errorf("run %s: %v", pkg, err)
	}
	return fi.Size(), strings.TrimSpace(string(out)), nil
}

func deps(dir, pkg, own string) ([]string, error) {
	cmd := exec.Command("go", "list", "-deps", "-f", "{{with .Module}}{{.Path}}{{end}}", "./size/"+pkg)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list %s: %v", pkg, err)
	}
	seen := map[string]bool{}
	for _, m := range strings.Fields(string(out)) {
		if m == "github.com/polestorm/goxpathgo/tools/compare" || m == own {
			continue
		}
		seen[m] = true
	}
	var ms []string
	for m := range seen {
		ms = append(ms, m)
	}
	sort.Strings(ms)
	return ms, nil
}

func measureSizes(repo string) ([]sizeResult, error) {
	dir, err := moduleDir()
	if err != nil {
		return nil, err
	}
	doc, err := filepath.Abs(filepath.Join(repo, "testdata", "oracle", "docs", "chapters.xml"))
	if err != nil {
		return nil, err
	}
	base, _, err := build(dir, "baseline", doc)
	if err != nil {
		return nil, err
	}
	var rs []sizeResult
	for _, c := range candidates {
		pkg := sizePrograms[c.name]
		n, out, err := build(dir, pkg, doc)
		if err != nil {
			return nil, err
		}
		ds, err := deps(dir, pkg, c.module)
		if err != nil {
			return nil, err
		}
		rs = append(rs, sizeResult{cand: c.name, bytes: n, added: n - base, deps: ds, output: out})
	}
	return rs, nil
}

func writeSizes(path string, e env, rs []sizeResult) error {
	var w strings.Builder
	e.header(&w)
	w.WriteString("# size: go build -trimpath -ldflags=\"-s -w\" with CGO_ENABLED=0 of tools/compare/size/<program>;\n")
	w.WriteString("# added = size minus size/baseline (reads the same file, no XML and no XPath);\n")
	w.WriteString("# modules: modules outside the standard library other than the candidate's own module;\n")
	fmt.Fprintf(&w, "# output: what the program prints for %s on testdata/oracle/docs/chapters.xml\n", sizeExpr)
	w.WriteString("candidate\tbytes\tadded_bytes\tmodules\tmodule_list\toutput\n")
	for _, r := range rs {
		fmt.Fprintf(&w, "%s\t%d\t%d\t%d\t%s\t%s\n", r.cand, r.bytes, r.added, len(r.deps), strings.Join(r.deps, " "), r.output)
	}
	return os.WriteFile(path, []byte(w.String()), 0o644)
}
