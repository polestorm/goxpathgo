// Command oracle runs xsltproc (libxslt with the XPath of libxml2, used as a black box) on every expression of
// testdata/oracle/cases.txt and stores the results as the expected values for the test TestOracle of the
// package xpath.
//
//	go run . -repo ../..
//
// For every case the tool writes a small stylesheet that evaluates the expression with the context node of the
// case and prints the type of the result (exsl:object-type) and its value: the string form of a string, number
// or boolean, and for a node-set a path that identifies every node, in the order of xsl:for-each (document
// order). A case that xsltproc refuses, or that makes it print a message, is recorded as "error".
//
// The results go to testdata/oracle/expected.tsv, one line per case: document, context, expression, result,
// separated by tabs. A summary with the version of xsltproc is written to testdata/oracle/README.md.
package main

import (
	"bytes"
	"encoding/xml"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

// Case is one line of the corpus.
type Case struct {
	Doc, Ctx, Expr string
}

// ReadCases reads cases.txt: "@doc file" and "@ctx expr" set the document and the context for the lines that
// follow; "#" starts a comment; a repeated case is kept once.
func ReadCases(path string) ([]Case, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out []Case
	seen := map[Case]bool{}
	doc, ctx := "", "/"
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "" || strings.HasPrefix(line, "#"):
		case strings.HasPrefix(line, "@doc "):
			doc, ctx = strings.TrimSpace(line[5:]), "/"
		case strings.HasPrefix(line, "@ctx "):
			ctx = strings.TrimSpace(line[5:])
		default:
			if doc == "" {
				return nil, fmt.Errorf("%s: expression %q before any @doc", path, line)
			}
			c := Case{doc, ctx, line}
			if !seen[c] {
				seen[c] = true
				out = append(out, c)
			}
		}
	}
	return out, nil
}

func escapeAttr(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '"':
			b.WriteString("&quot;")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// The namespaces and variables every expression can use; the test of the package xpath declares the same.
const sheetHead = `<xsl:stylesheet version="1.0" xmlns:xsl="http://www.w3.org/1999/XSL/Transform"
 xmlns:exsl="http://exslt.org/common" xmlns:p="urn:p" xmlns:q="urn:q" xmlns:d="urn:d" exclude-result-prefixes="exsl p q d">
<xsl:output method="xml" encoding="UTF-8" omit-xml-declaration="yes"/>
<xsl:variable name="n" select="2"/>
<xsl:variable name="s" select="'b1'"/>
<xsl:variable name="t" select="true()"/>
<xsl:variable name="e" select="''"/>
<xsl:variable name="first" select="/*"/>
<xsl:template name="path">
<xsl:for-each select="ancestor-or-self::*">/<xsl:value-of select="name()"/>[<xsl:value-of select="count(preceding-sibling::*) + 1"/>]</xsl:for-each>
<xsl:choose>
<xsl:when test="self::*"/>
<xsl:when test="self::text()">/text()[<xsl:value-of select="count(preceding-sibling::text()) + 1"/>]</xsl:when>
<xsl:when test="self::comment()">/comment()[<xsl:value-of select="count(preceding-sibling::comment()) + 1"/>]</xsl:when>
<xsl:when test="self::processing-instruction()">/processing-instruction()[<xsl:value-of select="count(preceding-sibling::processing-instruction()) + 1"/>]</xsl:when>
<xsl:when test="not(..)">/</xsl:when>
<xsl:when test="count(. | ../@*) = count(../@*)">/@<xsl:value-of select="name()"/></xsl:when>
<xsl:otherwise>/namespace::<xsl:value-of select="name()"/></xsl:otherwise>
</xsl:choose>
</xsl:template>
<xsl:template match="/">
`

const sheetTail = `</xsl:template>
</xsl:stylesheet>
`

func stylesheet(c Case) string {
	return sheetHead +
		`<xsl:for-each select="` + escapeAttr(c.Ctx) + `">` +
		`<xsl:variable name="v" select="` + escapeAttr(c.Expr) + `"/>` +
		`<r t="{exsl:object-type($v)}"><xsl:choose>` +
		`<xsl:when test="exsl:object-type($v) = 'node-set'"><xsl:for-each select="$v"><n><xsl:call-template name="path"/></n></xsl:for-each></xsl:when>` +
		`<xsl:otherwise><xsl:value-of select="$v"/></xsl:otherwise>` +
		`</xsl:choose></r></xsl:for-each>` + sheetTail
}

type result struct {
	Type  string   `xml:"t,attr"`
	Text  string   `xml:",chardata"`
	Nodes []string `xml:"n"`
}

// Run evaluates one case with xsltproc and returns the result in the form of expected.tsv.
func Run(dir string, c Case, worker int) (string, error) {
	sheet := filepath.Join(dir, "case"+strconv.Itoa(worker)+".xsl")
	if err := os.WriteFile(sheet, []byte(stylesheet(c)), 0o644); err != nil {
		return "", err
	}
	cmd := exec.Command("xsltproc", "--nonet", sheet, c.Doc)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if _, isExit := err.(*exec.ExitError); err != nil && !isExit {
		return "", err
	}
	if err != nil || stderr.Len() > 0 {
		return "error", nil
	}
	var r result
	if err := xml.Unmarshal(stdout.Bytes(), &r); err != nil {
		return "", fmt.Errorf("%s | %s | %s: output %q: %v", c.Doc, c.Ctx, c.Expr, stdout.String(), err)
	}
	switch r.Type {
	case "node-set":
		return strings.TrimSpace("node-set " + strings.Join(r.Nodes, " ")), nil
	case "string":
		return "string " + strconv.Quote(r.Text), nil
	case "number", "boolean":
		return r.Type + " " + r.Text, nil
	}
	return "", fmt.Errorf("%s | %s | %s: unexpected type %q", c.Doc, c.Ctx, c.Expr, r.Type)
}

func run(repo string) error {
	root := filepath.Join(repo, "testdata", "oracle")
	cases, err := ReadCases(filepath.Join(root, "cases.txt"))
	if err != nil {
		return err
	}
	version, err := exec.Command("xsltproc", "--version").CombinedOutput()
	if err != nil {
		return fmt.Errorf("xsltproc: %v", err)
	}
	tmp, err := os.MkdirTemp("", "goxpathgo-oracle")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	docs, _ := filepath.Glob(filepath.Join(root, "docs", "*.xml"))
	for _, d := range docs {
		b, err := os.ReadFile(d)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(tmp, filepath.Base(d)), b, 0o644); err != nil {
			return err
		}
	}
	results := make([]string, len(cases))
	errs := make([]error, len(cases))
	workers := max(runtime.NumCPU()/2, 1)
	next := make(chan int)
	var wg sync.WaitGroup
	for w := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				results[i], errs[i] = Run(tmp, cases[i], w)
			}
		}()
	}
	for i := range cases {
		next <- i
	}
	close(next)
	wg.Wait()
	var out strings.Builder
	counts := map[string]int{}
	for i, c := range cases {
		if errs[i] != nil {
			return errs[i]
		}
		kind, _, _ := strings.Cut(results[i], " ")
		counts[kind]++
		out.WriteString(c.Doc + "\t" + c.Ctx + "\t" + c.Expr + "\t" + results[i] + "\n")
	}
	if err := os.WriteFile(filepath.Join(root, "expected.tsv"), []byte(out.String()), 0o644); err != nil {
		return err
	}
	var readme strings.Builder
	readme.WriteString("# Oracle results\n\nMade by `tools/oracle` from `cases.txt` and `docs/`; do not edit by hand. The oracle is xsltproc, used as\na black box:\n\n```\n")
	readme.WriteString(strings.TrimSpace(string(version)) + "\n```\n\n")
	fmt.Fprintf(&readme, "Cases: %d (node-set %d, string %d, number %d, boolean %d, error %d).\n\n", len(cases),
		counts["node-set"], counts["string"], counts["number"], counts["boolean"], counts["error"])
	readme.WriteString("`expected.tsv` has one line per case: document, context, expression, result. `differences.tsv` lists the cases\nwhere goxpathgo gives another result on purpose, with the reason (docs/adr/0003).\n")
	return os.WriteFile(filepath.Join(root, "README.md"), []byte(readme.String()), 0o644)
}

func main() {
	repo := flag.String("repo", ".", "repository root")
	flag.Parse()
	if err := run(*repo); err != nil {
		fmt.Fprintln(os.Stderr, "oracle:", err)
		os.Exit(1)
	}
}
