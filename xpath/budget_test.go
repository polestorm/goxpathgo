package xpath

import (
	"bytes"
	"context"
	"os"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
	"time"
)

// Pomiar do wartości domyślnych limitów (ADR 0004): ile czasu i pamięci kosztuje jeden krok obliczenia dla
// wyrażeń dobranych tak, żeby krok był jak najdroższy. Uruchamiany ręcznie:
//
//	GOXPATHGO_BUDGET=1 go test -run TestLimitBudget -v ./xpath

// budgetExprs: wyrażenia wrogie, każde rośnie co najmniej kwadratowo z rozmiarem dokumentu.
var budgetExprs = []string{
	"count(//*[//*[//*]])",
	"count(//node()[//node()])",
	"count(//*[count(//*) > 0])",
	"count(//item[name = //name])",
	"count(//item[. = //item])",
	"//* = //*",
	"//name != //name",
	"//price < //price",
	"count(//*[. = /])",
	"count(//*[string(/)])",
	"count(//*[string-length(/) > 0])",
	"count(//*[normalize-space(/)])",
	"count(//*[contains(/, 'zzz')])",
	"count(//*[translate(/, 'abc', 'xyz')])",
	"count(//*[substring-after(/, 'zzz')])",
	"count(//*[sum(//price) > 0])",
	"count(//*[number(/)])",
	"count(//*[lang('en')])",
	"count(//*[id(//name)])",
	"count(//*[concat(/, /)])",
	"count(//*/ancestor::*)",
	"count(//*/following::*)",
	"count(//*/preceding::*)",
	"count(//*/following-sibling::*)",
	"count(//*/preceding-sibling::*/following-sibling::*)",
	"count(//*/descendant-or-self::node()/ancestor-or-self::node())",
	"count(//*[preceding::*[1]])",
	"count(//*[following::*[last()]])",
	"count(//*/namespace::*)",
	"count(//*[namespace::*[. = 'urn:p']])",
	"count(//item[position() = last()]/preceding-sibling::item[position() mod 2 = 1])",
	"count(//*[(//* | //@*)[last()]])",
	"count((//* | //@* | //text())[position() mod 2 = 0])",
	"count(//@*[../@* = //@*])",
	"count(//text()[starts-with(., //text())])",
	"count(//name[. = //name])",
	"count(//name[. != //name])",
	"count(//*[normalize-space(//name)])",
	"count(//name[translate(., 'lmn', 'xyz')])",
	"count(//name[translate(., 'żółw', 'zolw')])",
	"count(//name[contains(., 'zzz')])",
	"count(//name[substring(., 2)])",
	"count(//name[string-length() > 1])",
	"count(//name[concat(., ., ., .)])",
	"count(//name[number(.) > 1])",
	"count(//name[. > //name])",
	"count(//name[id(.)])",
}

func TestLimitBudget(t *testing.T) {
	if os.Getenv("GOXPATHGO_BUDGET") == "" {
		t.Skip("measurement, run with GOXPATHGO_BUDGET=1")
	}
	docs := map[string][]byte{
		"wide (5000 items)":      benchDocument(5000),
		"deep (500 nested)":      []byte(strings.Repeat(`<item id="1"><name>n</name><price>1</price>`, 500) + strings.Repeat("</item>", 500)),
		"long text (200 × 5 kB)": []byte("<catalog>" + strings.Repeat("<item><name>"+strings.Repeat("lorem ipsum ", 420)+"</name><price>1</price></item>", 200) + "</catalog>"),
	}
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	for name, src := range docs {
		d, err := Parse(bytes.NewReader(src), ParseOptions{})
		if err != nil {
			t.Fatal(err)
		}
		var m0, m1 runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&m0)
		d2, err := Parse(bytes.NewReader(src), ParseOptions{})
		if err != nil {
			t.Fatal(err)
		}
		runtime.GC()
		runtime.ReadMemStats(&m1)
		t.Logf("document %s: %d bytes, %d nodes, %.0f bytes of memory per node", name, len(src), d.NumNodes(),
			float64(m1.HeapAlloc-m0.HeapAlloc)/float64(d2.NumNodes()))
		runtime.KeepAlive(d2)
		for _, s := range budgetExprs {
			e, err := Compile(s, oracleNamespaces)
			if err != nil {
				t.Fatalf("%s: %v", s, err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			opts := EvalOptions{MaxSteps: 1 << 40, MaxNodeSet: 1 << 30, MaxStringLength: 1 << 30}
			r, err := newRun(ctx, &opts)
			if err != nil {
				t.Fatal(err)
			}
			runtime.GC()
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			start := time.Now()
			_, err = e.root.eval(&Context{node: d.Root(), pos: 1, size: 1, r: r})
			elapsed := time.Since(start)
			runtime.ReadMemStats(&after)
			cancel()
			end := "done"
			if err != nil {
				end = codeOf(err)
			}
			steps := max(r.steps, 1)
			t.Logf("  %-75s %12d steps %8.1f ms %6.1f ns/step %8.1f MB %7.1f B/step  %s", s, r.steps,
				float64(elapsed.Microseconds())/1000, float64(elapsed.Nanoseconds())/float64(steps),
				float64(after.TotalAlloc-before.TotalAlloc)/1e6, float64(after.TotalAlloc-before.TotalAlloc)/float64(steps), end)
		}
	}
}
