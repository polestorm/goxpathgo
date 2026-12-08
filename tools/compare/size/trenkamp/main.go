// Command trenkamp is the program whose size tools/compare measures: it reads an XML file, evaluates one
// XPath expression and prints the result as a string. The baseline program only reads the file.
//
//	trenkamp file.xml expression
package main

import (
	"bytes"

	"fmt"
	"github.com/ChrisTrenkamp/goxpath"
	"github.com/ChrisTrenkamp/goxpath/tree/xmltree"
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
		fmt.Fprintln(os.Stderr, "usage: trenkamp file.xml expression")
		os.Exit(2)
	}
	src, err := os.ReadFile(os.Args[1])
	check(err)
	d, err := xmltree.ParseXML(bytes.NewReader(src))
	check(err)
	e, err := goxpath.Parse(os.Args[2])
	check(err)
	v, err := e.Exec(d)
	check(err)
	fmt.Println(v.String())
}
