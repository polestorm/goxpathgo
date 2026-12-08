// Command goxpathgo is the program whose size tools/compare measures: it reads an XML file, evaluates one
// XPath expression and prints the result as a string. The baseline program only reads the file.
//
//	goxpathgo file.xml expression
package main

import (
	"bytes"
	"context"

	"fmt"
	"github.com/polestorm/goxpathgo/xpath"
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
		fmt.Fprintln(os.Stderr, "usage: goxpathgo file.xml expression")
		os.Exit(2)
	}
	src, err := os.ReadFile(os.Args[1])
	check(err)
	d, err := xpath.Parse(bytes.NewReader(src), xpath.ParseOptions{})
	check(err)
	e, err := xpath.Compile(os.Args[2], xpath.CompileOptions{})
	check(err)
	v, err := e.Evaluate(context.Background(), d.Root(), xpath.EvalOptions{})
	check(err)
	fmt.Println(xpath.ToString(v))
}
