// Command nokogiri is the program whose size tools/compare measures: it reads an XML file, evaluates one
// XPath expression and prints the result as a string. The baseline program only reads the file.
//
//	nokogiri file.xml expression
package main

import (
	"fmt"
	"github.com/go-nokogiri/nokogiri"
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
		fmt.Fprintln(os.Stderr, "usage: nokogiri file.xml expression")
		os.Exit(2)
	}
	src, err := os.ReadFile(os.Args[1])
	check(err)
	d, err := nokogiri.XML(string(src))
	check(err)
	v, err := d.EvalXPath(os.Args[2], nil)
	check(err)
	if ns, ok := v.(*nokogiri.NodeSet); ok {
		v = ns.Text()
	}
	fmt.Println(v)
}
