// Command antchfx is the program whose size tools/compare measures: it reads an XML file, evaluates one
// XPath expression and prints the result as a string. The baseline program only reads the file.
//
//	antchfx file.xml expression
package main

import (
	"bytes"

	"fmt"
	"github.com/antchfx/xmlquery"
	"github.com/antchfx/xpath"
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
		fmt.Fprintln(os.Stderr, "usage: antchfx file.xml expression")
		os.Exit(2)
	}
	src, err := os.ReadFile(os.Args[1])
	check(err)
	d, err := xmlquery.Parse(bytes.NewReader(src))
	check(err)
	e, err := xpath.Compile(os.Args[2])
	check(err)
	v := e.Evaluate(xmlquery.CreateXPathNavigator(d))
	if it, ok := v.(*xpath.NodeIterator); ok {
		if it.MoveNext() {
			v = it.Current().Value()
		} else {
			v = ""
		}
	}
	fmt.Println(v)
}
