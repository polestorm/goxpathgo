package xpath_test

import (
	"context"
	"fmt"
	"strings"

	"github.com/polestorm/goxpathgo/xpath"
)

func Example() {
	const invoice = `<Faktura xmlns="urn:example:invoice">
  <Fa>
    <FaWiersz><P_7>Paper</P_7><P_11>120.00</P_11></FaWiersz>
    <FaWiersz><P_7>Toner</P_7><P_11>340.50</P_11></FaWiersz>
    <P_15>460.50</P_15>
  </Fa>
</Faktura>`
	doc, err := xpath.Parse(strings.NewReader(invoice), xpath.ParseOptions{})
	if err != nil {
		fmt.Println(err)
		return
	}
	// Names in an expression have no default namespace: bind a prefix to the namespace of the document.
	opts := xpath.CompileOptions{Namespaces: xpath.Namespaces{"f": "urn:example:invoice"}}

	rows, err := xpath.Compile("/f:Faktura/f:Fa/f:FaWiersz[f:P_11 > $min]/f:P_7", opts)
	if err != nil {
		fmt.Println(err)
		return
	}
	ctx := context.Background()
	v, err := rows.Evaluate(ctx, doc.Root(), xpath.EvalOptions{
		Variables: xpath.VariableMap{{Local: "min"}: 200.0},
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, n := range v.(xpath.NodeSet) {
		fmt.Println(n.StringValue(), "at line", n.Line())
	}

	total, _ := xpath.Compile("sum(//f:P_11) = //f:P_15", opts)
	v, _ = total.Evaluate(ctx, doc.Root(), xpath.EvalOptions{})
	fmt.Println("rows add up:", v)
	// Output:
	// Toner at line 4
	// rows add up: true
}

func ExampleCompilePattern() {
	doc, _ := xpath.Parse(strings.NewReader(`<doc><title>T</title><sec><title>S</title></sec></doc>`), xpath.ParseOptions{})
	alts, err := xpath.CompilePattern("sec/title | /doc", xpath.CompileOptions{})
	if err != nil {
		fmt.Println(err)
		return
	}
	title := doc.Root().Child(0).Child(1).Child(0) // the title inside sec
	for _, p := range alts {
		ok, _ := p.Matches(context.Background(), title, xpath.EvalOptions{})
		fmt.Println(ok, p.DefaultPriority())
	}
	// Output:
	// true 0.5
	// false 0.5
}

func ExampleBuilder() {
	b := xpath.NewBuilder(xpath.BuildOptions{})
	b.StartElement("", "p", "", nil)
	b.Attribute("", "class", "", "note")
	b.Text("Hello, ")
	b.Text("world")
	b.EndElement()
	doc, err := b.Document()
	if err != nil {
		fmt.Println(err)
		return
	}
	p := doc.Root().FirstChild()
	fmt.Println(p.NumChildren(), p.StringValue())
	// Output:
	// 1 Hello, world
}
