package main

import (
	"bytes"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Szybkość: ten sam dokument (generowany, 5000 pozycji) i te same wyrażenia co w benchmarkach biblioteki
// (xpath/bench_test.go). Mierzymy czytanie dokumentu, kompilację wyrażeń i wartościowanie każdego wyrażenia.
// Czas wartościowania liczy się tylko wtedy, gdy kandydat daje ten sam wynik co goxpathgo.

// benchDocument buduje ten sam dokument co benchDocument w xpath/bench_test.go: katalog z n pozycjami, każda
// z atrybutami, czterema elementami i tekstem (ok. 190 bajtów i 14 węzłów na pozycję).
func benchDocument(n int) []byte {
	var b bytes.Buffer
	b.WriteString(`<catalog xmlns:p="urn:p">` + "\n")
	for i := 1; i <= n; i++ {
		id := strconv.Itoa(i)
		b.WriteString(`<item id="` + id + `" kind="k` + strconv.Itoa(i%7) + `"><name>Item ` + id + `</name><price>` +
			strconv.Itoa(i%100) + `.` + strconv.Itoa(i%10) + `0</price><p:tag p:w="` + strconv.Itoa(i%3) + `">t` +
			strconv.Itoa(i%13) + `</p:tag><note>Some text of item ` + id + `.</note></item>` + "\n")
	}
	b.WriteString(`</catalog>`)
	return b.Bytes()
}

const benchItems = 5000

var benchExprs = []struct{ name, expr string }{
	{"child-path", "/catalog/item/name"},
	{"descendant", "//name"},
	{"count-descendant", "count(//item)"},
	{"attribute-equals", "/catalog/item[@id = '2500']"},
	{"descendant-attribute-equals", "//item[@id = '2500']/name"},
	{"position", "/catalog/item[2500]/name"},
	{"last", "/catalog/item[last()]/name"},
	{"number-compare", "/catalog/item[price > 90]"},
	{"sum", "sum(/catalog/item/price)"},
	{"string-function", "/catalog/item[contains(note, 'item 49')]"},
	{"prefixed", "//p:tag[@p:w = '1']"},
	{"union", "/catalog/item[@kind = 'k1'] | /catalog/item[@kind = 'k2']"},
	{"preceding-sibling", "/catalog/item[4000]/preceding-sibling::item[1]/name"},
	{"following", "count(/catalog/item[4000]/following::name)"},
	{"ancestor", "//note[. = 'Some text of item 4000.']/ancestor::item/@id"},
	{"string-value", "string(/catalog)"},
}

type speedResult struct {
	cand, op, expr string
	result         string // "same", "different", "error", "panic", "timeout", albo "" dla parse i compile
	note           string
	iterations     int
	median, min    float64 // ns na operację
	bytes          float64 // bajty przydzielone na operację
}

// task to jedna mierzona operacja.
type task struct {
	res  *speedResult
	f    func() error
	iter int
}

const (
	batchTime  = 40 * time.Millisecond // tyle ma trwać jedna mierzona seria
	verifyTime = 2 * time.Minute       // limit na jedno wartościowanie przy sprawdzaniu wyniku
)

func measureSpeed(runs int) ([]*speedResult, error) {
	src := benchDocument(benchItems)
	var results []*speedResult
	var tasks []*task
	add := func(r *speedResult, f func() error) {
		results = append(results, r)
		if f != nil {
			tasks = append(tasks, &task{res: r, f: f})
		}
	}
	var reference []string
	for ci, cand := range candidates {
		root, status, err := guarded(verifyTime, func() (any, error) { return cand.parse(src) })
		if err != nil {
			return nil, fmt.Errorf("%s: parse (%s): %v", cand.name, status, err)
		}
		add(&speedResult{cand: cand.name, op: "parse"}, func() error { _, err := cand.parse(src); return err })
		if cand.separate {
			add(&speedResult{cand: cand.name, op: "compile", note: "all expressions that the candidate compiles; time per expression"}, nil)
		} else {
			add(&speedResult{cand: cand.name, op: "compile", result: "n/a", note: "no separate compilation"}, nil)
		}
		compileResult := results[len(results)-1]
		var compilable []string
		for ei, be := range benchExprs {
			r := &speedResult{cand: cand.name, op: "eval:" + be.name, expr: be.expr}
			compiled, err := cand.compile(be.expr)
			if err != nil {
				r.result, r.note = "error", oneLine(err.Error())
				add(r, nil)
				continue
			}
			compilable = append(compilable, be.expr)
			got, status, err := guarded(verifyTime, func() (string, error) {
				v, err := cand.eval(compiled, root, nil)
				if err != nil {
					return "", err
				}
				return show(cand, v), nil
			})
			if ci == 0 {
				if err != nil {
					return nil, fmt.Errorf("goxpathgo: %s: %v", be.expr, err)
				}
				reference = append(reference, got)
			}
			switch {
			case status != "":
				r.result, r.note = status, oneLine(err.Error())
			case err != nil:
				r.result, r.note = "error", oneLine(err.Error())
			case got != reference[ei]:
				r.result = "different"
				if len(got) < 80 {
					r.note = "result: " + got
				} else {
					r.note = fmt.Sprintf("result: %d nodes, reference: %d nodes", strings.Count(got, " "),
						strings.Count(reference[ei], " "))
				}
			default:
				r.result = "same"
			}
			if r.result == "timeout" || r.result == "panic" || r.result == "error" {
				add(r, nil)
				continue
			}
			// czas mierzymy także przy innym wyniku (kolumna result mówi, że nie jest porównywalny)
			if cand.timed != nil {
				add(r, func() error { return cand.timed(compiled, root) })
			} else {
				add(r, func() error { _, err := cand.eval(compiled, root, nil); return err })
			}
		}
		if cand.separate && len(compilable) > 0 {
			compileResult.note = fmt.Sprintf("%d of %d expressions compile; time per expression", len(compilable), len(benchExprs))
			tasks = append(tasks, &task{res: compileResult, f: func() error {
				for _, e := range compilable {
					if _, err := cand.compile(e); err != nil {
						return err
					}
				}
				return nil
			}})
			compileResult.iterations = -len(compilable) // dzielnik, ustawiany niżej
		}
	}
	// kalibracja: ile powtórzeń mieści się w jednej serii
	for _, t := range tasks {
		start := time.Now()
		if err := t.f(); err != nil {
			return nil, fmt.Errorf("%s %s: %v", t.res.cand, t.res.op, err)
		}
		one := time.Since(start)
		t.iter = 1
		if one < batchTime {
			t.iter = int(batchTime/max(one, time.Microsecond)) + 1
		}
	}
	// serie na przemian po wszystkich operacjach, żeby zakłócenia rozłożyły się równo
	samples := make([][]float64, len(tasks))
	var ms runtime.MemStats
	for run := 0; run < runs; run++ {
		for ti, t := range tasks {
			runtime.GC()
			var before uint64
			if run == 0 {
				runtime.ReadMemStats(&ms)
				before = ms.TotalAlloc
			}
			start := time.Now()
			for i := 0; i < t.iter; i++ {
				if err := t.f(); err != nil {
					return nil, fmt.Errorf("%s %s: %v", t.res.cand, t.res.op, err)
				}
			}
			elapsed := time.Since(start)
			if run == 0 {
				runtime.ReadMemStats(&ms)
				t.res.bytes = float64(ms.TotalAlloc-before) / float64(t.iter)
			}
			samples[ti] = append(samples[ti], float64(elapsed.Nanoseconds())/float64(t.iter))
		}
		fmt.Fprintf(os.Stderr, "speed: run %d of %d\n", run+1, runs)
	}
	for ti, t := range tasks {
		s := samples[ti]
		slices.Sort(s)
		div := 1.0
		if t.res.iterations < 0 {
			div = float64(-t.res.iterations)
		}
		t.res.iterations = t.iter
		t.res.min = s[0] / div
		t.res.median = (s[(len(s)-1)/2] + s[len(s)/2]) / 2 / div
		t.res.bytes /= div
	}
	return results, nil
}

func writeSpeed(path string, e env, rs []*speedResult) error {
	var w strings.Builder
	e.header(&w)
	fmt.Fprintf(&w, "# document: generated catalog with %d items (%d bytes); expressions as in xpath/bench_test.go\n",
		benchItems, len(benchDocument(benchItems)))
	fmt.Fprintf(&w, "# %d timed runs of every operation, taken in turn; a run repeats the operation `iterations` times\n", e.runs)
	w.WriteString("# median_ns, min_ns: time of one operation; bytes: memory allocated by one operation (first run)\n")
	w.WriteString("# result: same = the result equals that of goxpathgo; a time with another result is not comparable\n")
	w.WriteString("candidate\toperation\texpression\tresult\tmedian_ns\tmin_ns\tbytes\titerations\tnote\n")
	for _, r := range rs {
		if r.iterations == 0 {
			fmt.Fprintf(&w, "%s\t%s\t%s\t%s\t\t\t\t\t%s\n", r.cand, r.op, r.expr, r.result, r.note)
			continue
		}
		fmt.Fprintf(&w, "%s\t%s\t%s\t%s\t%.0f\t%.0f\t%.0f\t%d\t%s\n", r.cand, r.op, r.expr, r.result, r.median, r.min,
			r.bytes, r.iterations, r.note)
	}
	return os.WriteFile(path, []byte(w.String()), 0o644)
}
