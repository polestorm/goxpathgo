// Command helium is the program whose size tools/compare measures: it reads an XML file, evaluates one
// XPath expression and prints the result as a string. The baseline program only reads the file.
//
//	helium file.xml expression
package main

import (
	"context"

	"fmt"
	"github.com/lestrrat-go/helium"
	"github.com/lestrrat-go/helium/xpath1"
	"os"
)

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: helium file.xml expression")
		os.Exit(2)
	}
	src, err := os.ReadFile(os.Args[1])
	check(err)
	ctx := context.Background()
	d, err := helium.NewParser().Parse(ctx, src)
	check(err)
	e, err := xpath1.Compile(os.Args[2])
	check(err)
	r, err := xpath1.NewEvaluator().Evaluate(ctx, e, d)
	check(err)
	switch r.Type {
	case xpath1.NodeSetResult:
		if len(r.NodeSet) > 0 {
			fmt.Println(string(r.NodeSet[0].Content()))
		}
	case xpath1.StringResult:
		fmt.Println(r.String)
	case xpath1.NumberResult:
		fmt.Println(r.Number)
	case xpath1.BooleanResult:
		fmt.Println(r.Bool)
	}
}
