package xpath

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/polestorm/goxmlgo/xmlreader"
)

// REQ: SAFE-001
func TestExpressionDepthLimit(t *testing.T) {
	deep := func(n int) []string {
		return []string{
			strings.Repeat("(", n) + "1" + strings.Repeat(")", n),
			strings.Repeat("-", n) + "1",
			strings.Repeat("a[", n) + "1" + strings.Repeat("]", n),
			strings.Repeat("not(", n) + "1" + strings.Repeat(")", n),
			"1" + strings.Repeat("+1", n),
			"a" + strings.Repeat("|a", n),
			"1" + strings.Repeat(" or 1", n),
		}
	}
	// wyrażenia w granicach limitu domyślnego kompilują się i liczą
	d := doc(t, `<a>1</a>`)
	for _, src := range deep(200) {
		e, err := Compile(src, CompileOptions{})
		if err != nil {
			t.Errorf("depth 200: %v", codeOf(err))
			continue
		}
		if _, err := e.Evaluate(context.Background(), d.Root(), EvalOptions{}); err != nil {
			t.Errorf("depth 200: %v", codeOf(err))
		}
	}
	// złośliwe: milion poziomów kończy się błędem limitu, nie przepełnieniem stosu
	for _, src := range deep(1_000_000) {
		if _, err := Compile(src, CompileOptions{}); codeOf(err) != CodeLimitExprDepth {
			t.Errorf("%.20s…: %v", src, codeOf(err))
		}
		if _, err := CompilePattern(src, CompileOptions{}); codeOf(err) != CodeLimitExprDepth {
			t.Errorf("pattern %.20s…: %v", src, codeOf(err))
		}
	}
	// limit można podnieść i obniżyć; zero i wartość ujemna to limit domyślny
	src := "1" + strings.Repeat("+1", 2000)
	if _, err := Compile(src, CompileOptions{MaxDepth: 3000}); err != nil {
		t.Errorf("raised limit: %v", err)
	}
	if _, err := Compile("((1))", CompileOptions{MaxDepth: 2}); codeOf(err) != CodeLimitExprDepth {
		t.Errorf("lowered limit: %v", err)
	}
	if _, err := Compile(src, CompileOptions{MaxDepth: -1}); codeOf(err) != CodeLimitExprDepth {
		t.Errorf("a negative limit must mean the default: %v", err)
	}
	// wzorzec: liczba kroków
	if _, err := CompilePattern("a"+strings.Repeat("/a", 5000), CompileOptions{}); codeOf(err) != CodeLimitExprDepth {
		t.Errorf("pattern steps: %v", err)
	}
	if _, err := CompilePattern("a"+strings.Repeat("//a", 200), CompileOptions{}); err != nil {
		t.Errorf("pattern with 200 steps: %v", err)
	}
}

// wide zwraca dokument z n elementami <i/> pod jednym rodzicem.
func wide(t testing.TB, n int) *Document {
	t.Helper()
	return doc(t, "<r>"+strings.Repeat("<i/>", n)+"</r>")
}

// REQ: SAFE-002
func TestStepLimit(t *testing.T) {
	d := wide(t, 2000)
	// kwadratowe i sześcienne wyrażenia na małym dokumencie
	for _, src := range []string{
		"count(//i[count(preceding-sibling::i) > count(following-sibling::i[count(preceding::i) > 3])])",
		"//i[//i[//i]]",
		"count(//i/preceding::i/following::i)",
		"//i = //i/@none or //i != //i",
		"//i[. = //i[. != //i]]",
		"sum(//i[sum(//i) > 0])",
		"count(//i[string(/) = string(..)])",
	} {
		e, err := Compile(src, CompileOptions{})
		if err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		_, err = e.Evaluate(context.Background(), d.Root(), EvalOptions{MaxSteps: 1_000_000})
		if codeOf(err) != CodeLimitSteps {
			t.Errorf("%s: %v", src, codeOf(err))
		}
		if el := time.Since(start); el > 5*time.Second {
			t.Errorf("%s: stopped only after %v", src, el)
		}
		var xe *Error
		if errors.As(err, &xe) && xe.Expr != src {
			t.Errorf("the error does not name the expression: %v", err)
		}
	}
	// wzorzec z wieloma // na głębokim drzewie
	deepDoc := doc(t, strings.Repeat("<a>", 300)+strings.Repeat("</a>", 300))
	leaf := deepDoc.Root()
	for leaf.FirstChild() != nil {
		leaf = leaf.FirstChild()
	}
	alts, err := CompilePattern("b"+strings.Repeat("//a", 12), CompileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := alts[0].Matches(context.Background(), leaf, EvalOptions{MaxSteps: 1_000_000}); codeOf(err) != CodeLimitSteps {
		t.Errorf("pattern: %v", codeOf(err))
	}
	// zwykłe wyrażenie mieści się w limicie domyślnym, a limit ujemny znaczy domyślny
	e, _ := Compile("count(//i)", CompileOptions{})
	if v, err := e.Evaluate(context.Background(), d.Root(), EvalOptions{MaxSteps: -5}); err != nil || v != 2000.0 {
		t.Errorf("count(//i) = %v, %v", v, err)
	}
	if _, err := e.Evaluate(context.Background(), d.Root(), EvalOptions{MaxSteps: 100}); codeOf(err) != CodeLimitSteps {
		t.Errorf("limit of 100 steps: %v", err)
	}
}

// REQ: SAFE-002
func TestCancellation(t *testing.T) {
	d := wide(t, 3000)
	e, err := Compile("count(//i[count(//i[count(//i) > 0]) > 0])", CompileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err = e.Evaluate(ctx, d.Root(), EvalOptions{MaxSteps: 1 << 50})
	if codeOf(err) != CodeCanceled || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v", err)
	}
	if el := time.Since(start); el > 2*time.Second {
		t.Errorf("stopped only after %v", el)
	}
	// kontekst anulowany przed startem
	done, stop := context.WithCancel(context.Background())
	stop()
	if _, err := e.Evaluate(done, d.Root(), EvalOptions{}); codeOf(err) != CodeCanceled || !errors.Is(err, context.Canceled) {
		t.Errorf("canceled before the start: %v", err)
	}
	alts, _ := CompilePattern("i", CompileOptions{})
	if _, err := alts[0].Matches(done, d.Root(), EvalOptions{}); codeOf(err) != CodeCanceled {
		t.Errorf("Matches with a canceled context: %v", err)
	}
	// brak kontekstu i brak węzła
	var none context.Context
	cheap, _ := Compile("count(../i)", CompileOptions{})
	if v, err := cheap.Evaluate(none, d.Root().Child(0).Child(0), EvalOptions{}); err != nil || v != 3000.0 {
		t.Errorf("nil context: %v, %v", v, err)
	}
	if _, err := e.Evaluate(context.Background(), nil, EvalOptions{}); codeOf(err) != CodeUsage {
		t.Errorf("nil node: %v", err)
	}
	if _, err := alts[0].Matches(context.Background(), nil, EvalOptions{}); codeOf(err) != CodeUsage {
		t.Errorf("Matches with a nil node: %v", err)
	}
}

// REQ: SAFE-003
func TestNodeSetAndStringLimits(t *testing.T) {
	d := wide(t, 5000)
	for _, tt := range []struct {
		src   string
		limit int
		want  string
	}{
		{"//i", 1000, CodeLimitNodeSet},
		{"//i", 5000, ""},
		{"//i | //r", 5000, CodeLimitNodeSet},
		{"count(//i/..)", 1000, CodeLimitNodeSet}, // zbiór pośredni //i przekracza limit
		{"count(/r/i[1])", 1000, ""},              // predykat liczy się przed złożeniem zbioru kroku
		// 10 000 węzłów zebranych z 5000 węzłów kontekstu to po usunięciu powtórzeń dwa węzły
		{"count(//i/ancestor::node())", 6000, ""},
		{"count(//i/ancestor-or-self::node())", 6000, ""},
		{"count(//i/ancestor-or-self::node())", 5001, CodeLimitNodeSet},
	} {
		e, err := Compile(tt.src, CompileOptions{})
		if err != nil {
			t.Fatal(err)
		}
		_, err = e.Evaluate(context.Background(), d.Root(), EvalOptions{MaxNodeSet: tt.limit})
		if codeOf(err) != tt.want {
			t.Errorf("%s with limit %d: %q, want %q", tt.src, tt.limit, codeOf(err), tt.want)
		}
	}
	e, err := Compile("concat($s, $s, $s, $s)", CompileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	big := VariableMap{{Local: "s"}: strings.Repeat("x", 300)}
	if _, err := e.Evaluate(context.Background(), d.Root(), EvalOptions{Variables: big, MaxStringLength: 1000}); codeOf(err) != CodeLimitString {
		t.Errorf("concat over the limit: %v", err)
	}
	if v, err := e.Evaluate(context.Background(), d.Root(), EvalOptions{Variables: big, MaxStringLength: 1200}); err != nil || len(v.(string)) != 1200 {
		t.Errorf("concat at the limit: %v", err)
	}
	// zagnieżdżone concat() w granicach limitu
	dbl, err := Compile(strings.Repeat("concat(", 30)+"'0123456789'"+strings.Repeat(",'')", 30), CompileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if v, err := dbl.Evaluate(context.Background(), d.Root(), EvalOptions{}); err != nil || v != "0123456789" {
		t.Errorf("nested concat: %v, %v", v, err)
	}
}

// REQ: SAFE-004
func TestDocumentLimits(t *testing.T) {
	src := "<r>" + strings.Repeat("<i a='1'>t</i>", 100) + "</r>" // 1 + 1 + 300 węzłów
	if _, err := Parse(strings.NewReader(src), ParseOptions{MaxNodes: 302}); err != nil {
		t.Errorf("at the limit: %v", err)
	}
	if _, err := Parse(strings.NewReader(src), ParseOptions{MaxNodes: 301}); codeOf(err) != CodeLimitNodes {
		t.Errorf("over the limit: %v", err)
	}
	x := fromTree(t, src, ParseOptions{})
	if x.NumNodes() != 302 {
		t.Errorf("NumNodes = %d", x.NumNodes())
	}
	// głębokość: limit własny i limit czytnika (opakowany)
	deep := strings.Repeat("<a>", 600) + strings.Repeat("</a>", 600)
	_, err := Parse(strings.NewReader(deep), ParseOptions{})
	var re *xmlreader.Error
	if codeOf(err) != CodeDocument || !errors.As(err, &re) || re.Code != "limit-depth" {
		t.Errorf("reader depth limit: %v", err)
	}
	if _, err := Parse(strings.NewReader(deep), ParseOptions{Reader: xmlreader.Limits{MaxDepth: 1000}, MaxDepth: 1000}); err != nil {
		t.Errorf("raised reader limit: %v", err)
	}
	if _, err := Parse(strings.NewReader(deep), ParseOptions{Reader: xmlreader.Limits{MaxDepth: 1000}}); codeOf(err) != CodeLimitTreeDepth {
		t.Errorf("default tree depth limit: %v", err)
	}
	if _, err := Parse(strings.NewReader(deep), ParseOptions{Reader: xmlreader.Limits{MaxDepth: 1000}, MaxDepth: 599}); codeOf(err) != CodeLimitTreeDepth {
		t.Errorf("tree depth limit: %v", err)
	}
	// limitu czytnika nie da się wyłączyć wartością ujemną
	if _, err := Parse(strings.NewReader(deep), ParseOptions{Reader: xmlreader.Limits{MaxDepth: -1}}); codeOf(err) != CodeDocument {
		t.Errorf("a negative reader limit must mean the default: %v", err)
	}
	// rozwinięcie encji ogranicza czytnik
	bomb := `<!DOCTYPE a [<!ENTITY a "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa">` +
		`<!ENTITY b "&a;&a;&a;&a;&a;&a;&a;&a;&a;&a;"><!ENTITY c "&b;&b;&b;&b;&b;&b;&b;&b;&b;&b;">` +
		`<!ENTITY d "&c;&c;&c;&c;&c;&c;&c;&c;&c;&c;"><!ENTITY e "&d;&d;&d;&d;&d;&d;&d;&d;&d;&d;">` +
		`<!ENTITY f "&e;&e;&e;&e;&e;&e;&e;&e;&e;&e;">]><a>&f;&f;&f;</a>`
	if _, err := Parse(strings.NewReader(bomb), ParseOptions{}); codeOf(err) != CodeDocument {
		t.Errorf("entity expansion: %v", err)
	}
	// Builder: te same limity; po przekroczeniu dokument jest nie do użycia
	b := NewBuilder(BuildOptions{MaxNodes: 3, MaxDepth: 1})
	if err := b.StartElement("", "a", "", nil); err != nil {
		t.Fatal(err)
	}
	if err := b.StartElement("", "b", "", nil); codeOf(err) != CodeLimitTreeDepth {
		t.Errorf("Builder depth: %v", err)
	}
	if _, err := b.Document(); codeOf(err) != CodeLimitTreeDepth {
		t.Errorf("Document after a limit error: %v", err)
	}
	b = NewBuilder(BuildOptions{MaxNodes: 3})
	b.StartElement("", "a", "", nil)
	b.Attribute("", "x", "", "1")
	if err := b.Attribute("", "y", "", "2"); codeOf(err) != CodeLimitNodes {
		t.Errorf("Builder nodes (attribute): %v", err)
	}
	b = NewBuilder(BuildOptions{MaxNodes: 2})
	b.StartElement("", "a", "", nil)
	b.Text("t") // węzeł tekstowy powstaje przy zamknięciu elementu
	if err := b.EndElement(); codeOf(err) != CodeLimitNodes {
		t.Errorf("Builder nodes (text): %v", err)
	}
	if err := b.Comment("c"); codeOf(err) != CodeLimitNodes {
		t.Errorf("Builder after a limit error: %v", err)
	}
}

// TestStepsCountText: długość tekstu, który wyrażenie czyta albo buduje, liczy się do kroków (8 bajtów na
// krok), więc limit kroków ogranicza czas także na dokumencie z długim tekstem (ADR 0004).
// REQ: SAFE-002
func TestStepsCountText(t *testing.T) {
	long := strings.Repeat("lorem ipsum ", 8000) // 96 kB
	d := doc(t, "<r><a>"+long+"</a><a>"+long+"</a></r>")
	vars := VariableMap{{Local: "s"}: long}
	for _, expr := range []string{
		"string(/)",
		"string(/r/a)",
		"translate(/r/a, 'l', 'L')",
		"normalize-space(/r/a)",
		"contains(/r/a, 'zzz')",
		"string-length(/r/a)",
		"/r/a[1] = /r/a[2]",
		"/r/a = $s",
		"$s = /r/a",
		"$s = $s",
		"$s < 1",
		"number($s)",
		"translate($s, 'l', 'L')",
		"concat($s, 'x')",
		"id($s)",
		"/r/a/text() = $s",
	} {
		e, err := Compile(expr, CompileOptions{})
		if err != nil {
			t.Fatalf("%s: %v", expr, err)
		}
		// 96 kB to 12 000 kroków: limit 10 000 musi zadziałać, 100 000 wystarcza
		if _, err := e.Evaluate(context.Background(), d.Root(), EvalOptions{Variables: vars, MaxSteps: 10_000}); codeOf(err) != CodeLimitSteps {
			t.Errorf("%s with 10 000 steps: %v, want %s", expr, err, CodeLimitSteps)
		}
		if _, err := e.Evaluate(context.Background(), d.Root(), EvalOptions{Variables: vars, MaxSteps: 100_000}); err != nil {
			t.Errorf("%s with 100 000 steps: %v", expr, err)
		}
	}
}
