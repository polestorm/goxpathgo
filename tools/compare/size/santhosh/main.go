// Command santhosh is the program whose size tools/compare measures: it reads an XML file, evaluates one
// XPath expression and prints the result as a string. The baseline program only reads the file.
//
//	santhosh file.xml expression
package main

import (
	"bytes"
	"encoding/xml"

	"fmt"
	"github.com/santhosh-tekuri/dom"
	"github.com/santhosh-tekuri/xpath"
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
		fmt.Fprintln(os.Stderr, "usage: santhosh file.xml expression")
		os.Exit(2)
	}
	src, err := os.ReadFile(os.Args[1])
	check(err)
	d, err := dom.Unmarshal(xml.NewDecoder(bytes.NewReader(src)))
	check(err)
	e, err := new(xpath.Compiler).Compile(os.Args[2])
	check(err)
	v, err := e.Eval(d, nil)
	check(err)
	fmt.Println(xpath.Value2String(v))
}
