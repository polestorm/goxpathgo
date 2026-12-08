// Command compare runs goxpathgo and other XPath 1.0 libraries written in pure Go on the same input and
// writes the raw results to docs/results. The method is described in docs/methodology.md.
//
//	go run . -repo ../.. -runs 20
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"time"

	ours "github.com/polestorm/goxpathgo/xpath"
)

// isNil rozpoznaje także interfejs z pustym wskaźnikiem w środku.
func isNil(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Map, reflect.Slice, reflect.Func:
		return rv.IsNil()
	}
	return false
}

// guarded woła f z odzyskaniem po panice i z limitem czasu. Status: "", "panic" albo "timeout".
func guarded[T any](limit time.Duration, f func() (T, error)) (T, string, error) {
	type result struct {
		v      T
		status string
		err    error
	}
	ch := make(chan result, 1)
	go func() {
		var r result
		defer func() {
			if p := recover(); p != nil {
				r = result{status: "panic", err: fmt.Errorf("panic: %v", p)}
				if os.Getenv("COMPARE_STACK") != "" {
					fmt.Fprintf(os.Stderr, "panic: %v\n%s\n", p, debug.Stack())
				}
			}
			ch <- r
		}()
		r.v, r.err = f()
	}()
	select {
	case r := <-ch:
		return r.v, r.status, r.err
	case <-time.After(limit):
		var zero T
		return zero, "timeout", fmt.Errorf("no result after %v", limit)
	}
}

// show zapisuje wynik tak jak testdata/oracle/expected.tsv; węzły zbioru są posortowane, bo zbiór węzłów
// XPath 1.0 nie ma kolejności.
func show(c *candidate, v value) string {
	switch v.typ {
	case "node-set":
		paths := make([]string, len(v.nodes))
		for i, n := range v.nodes {
			paths[i] = c.path(n)
		}
		slices.Sort(paths)
		return strings.Join(append([]string{"node-set"}, paths...), " ")
	case "string":
		return "string " + strconv.Quote(v.s)
	case "number":
		return "number " + ours.NumberToString(v.f)
	case "boolean":
		return "boolean " + strconv.FormatBool(v.b)
	}
	return "unknown"
}

// env opisuje przebieg: trafia do nagłówka każdego pliku wyników.
type env struct {
	date, commit, goVersion, platform, cpu string
	versions                               []string
	runs                                   int
}

func command(dir, name string, args ...string) string {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func newEnv(repo string, runs int) env {
	e := env{date: time.Now().Format("2006-01-02"), goVersion: runtime.Version(),
		platform: runtime.GOOS + "/" + runtime.GOARCH, runs: runs}
	e.commit = command(repo, "git", "rev-parse", "--short", "HEAD")
	if command(repo, "git", "status", "--porcelain", "--", "xpath", "go.mod") != "" {
		e.commit += "+changes"
	}
	switch runtime.GOOS {
	case "darwin":
		e.cpu = command("", "sysctl", "-n", "machdep.cpu.brand_string")
	case "linux":
		for _, line := range strings.Split(command("", "cat", "/proc/cpuinfo"), "\n") {
			if k, v, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(k) == "model name" {
				e.cpu = strings.TrimSpace(v)
				break
			}
		}
	}
	if e.cpu == "" {
		e.cpu = "unknown"
	}
	e.cpu += ", " + strconv.Itoa(runtime.NumCPU()) + " logical CPUs"
	if bi, ok := debug.ReadBuildInfo(); ok {
		mods := map[string]string{}
		for _, m := range bi.Deps {
			v := m.Version
			if m.Replace != nil {
				v = "working tree at " + e.commit
			}
			mods[m.Path] = v
		}
		for _, m := range []string{"github.com/polestorm/goxpathgo", "github.com/polestorm/goxmlgo",
			"github.com/antchfx/xpath", "github.com/antchfx/xmlquery", "github.com/ChrisTrenkamp/goxpath",
			"github.com/santhosh-tekuri/xpath", "github.com/santhosh-tekuri/dom", "github.com/lestrrat-go/helium",
			"github.com/go-nokogiri/nokogiri"} {
			if v, ok := mods[m]; ok {
				e.versions = append(e.versions, m+" "+v)
			}
		}
	}
	return e
}

func (e env) header(w *strings.Builder) {
	fmt.Fprintf(w, "# goxpathgo tools/compare; date %s; commit %s; %s %s; %s\n", e.date, e.commit, e.goVersion,
		e.platform, e.cpu)
	for _, v := range e.versions {
		fmt.Fprintf(w, "# module %s\n", v)
	}
}

func run() error {
	repo := flag.String("repo", "../..", "root of the goxpathgo repository")
	runs := flag.Int("runs", 20, "timed runs of every measurement; the median is reported")
	only := flag.String("only", "", "comma-separated parts to run: agreement, speed, size (default: all)")
	flag.Parse()
	part := func(name string) bool {
		return *only == "" || slices.Contains(strings.Split(*only, ","), name)
	}
	out := filepath.Join(*repo, "docs", "results")
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	e := newEnv(*repo, *runs)
	if part("agreement") {
		a, err := measureAgreement(filepath.Join(*repo, "testdata", "oracle"))
		if err != nil {
			return err
		}
		if err := writeAgreement(out, e, a); err != nil {
			return err
		}
	}
	if part("speed") {
		s, err := measureSpeed(*runs)
		if err != nil {
			return err
		}
		if err := writeSpeed(filepath.Join(out, "compare-speed.tsv"), e, s); err != nil {
			return err
		}
	}
	if part("size") {
		s, err := measureSizes(*repo)
		if err != nil {
			return err
		}
		if err := writeSizes(filepath.Join(out, "compare-size.tsv"), e, s); err != nil {
			return err
		}
	}
	return writeSummary(out)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "compare:", err)
		os.Exit(1)
	}
}
