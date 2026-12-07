// Package xpath is XPath 1.0 in pure Go: the data model, a compiler and an evaluator of expressions, and
// the patterns of XSLT 1.0, which are defined on the same grammar. It is written from the W3C
// recommendations (XPath 1.0 with its errata; XSLT 1.0, section 5) and depends only on the XML reader of
// goxmlgo.
//
// # The data model
//
// A Document is a tree of the XPath data model (section 5): the root, elements, attributes, text, comments,
// processing instructions and namespace nodes, in document order. It differs from an XML tree made for
// editing where XPath requires it: adjacent text and CDATA sections are one text node, an attribute is
// a node with a parent, and every node knows its place in document order. A Document is made in one of three
// ways and never changes afterwards, so it can be read from several goroutines at once:
//
//   - Parse reads XML and builds the model directly from the tokens of the goxmlgo reader;
//   - a Builder adds node after node, for a tree that does not come from XML text (the result tree of an
//     XSLT transformation);
//   - FromTree takes a goxmlgo tree that the caller already has, and every node leads back to the node of
//     that tree it was made from (Node.Source).
//
// A Node is read through methods only, so the links between nodes cannot be broken by a caller.
//
// # Expressions
//
// Compile turns the text of an expression into an Expr, with the namespaces of its prefixes and any
// functions beyond the core library from CompileOptions. Evaluate computes it for a context node; variables,
// the context position and size and the limits come from EvalOptions. The result is a NodeSet, a string,
// a float64 or a bool.
//
//	doc, err := xpath.Parse(r, xpath.ParseOptions{})
//	e, err := xpath.Compile("//Faktura/Fa/P_15", xpath.CompileOptions{})
//	v, err := e.Evaluate(ctx, doc.Root(), xpath.EvalOptions{})
//
// A compiled Expr and a Pattern never change: one value can be used by any number of goroutines.
//
// CompilePattern compiles an XSLT pattern ("chapter/title", "@*", "id('x')//para") into its alternatives;
// Pattern.Matches tells whether a node matches, and Pattern.DefaultPriority gives the default priority of
// a template rule.
//
// # Limits
//
// Expressions and documents may come from someone the caller does not trust, so every resource has a limit
// that is on by default: the nesting of an expression (CompileOptions.MaxDepth), the steps of an evaluation,
// the size of a node-set and of a string built by concat() (EvalOptions), the nodes and the depth of
// a document (ParseOptions, BuildOptions), and the limits of the XML reader. A limit can be raised but not
// turned off: zero and negative values mean the default. The defaults keep one evaluation within about one
// second and 64 MB on a current machine. The context.Context passed to Evaluate and Matches
// stops a running evaluation.
//
// The package opens no files and makes no network connections. Other documents reach an expression only
// through a function of the caller.
//
// # Errors
//
// Every error is an *Error with a Code that never changes its meaning (the Code constants, docs/errors.md);
// an error about an expression carries the expression and, when known, the offset in it. Messages are in
// English and are not part of the contract.
package xpath
