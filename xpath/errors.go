package xpath

import "strconv"

// Error codes. A code never changes its meaning; the catalogue with the conditions is docs/errors.md.
const (
	// CodeSyntax: the text is not an XPath 1.0 expression.
	CodeSyntax = "xpath-syntax"
	// CodeUnknownFunction: the expression calls a function that is neither in the core library nor in
	// CompileOptions.Functions.
	CodeUnknownFunction = "xpath-unknown-function"
	// CodeArity: a function is called with the wrong number of arguments.
	CodeArity = "xpath-arity"
	// CodeUnknownPrefix: a name in the expression has a prefix that CompileOptions.Namespaces does not bind.
	CodeUnknownPrefix = "xpath-unknown-prefix"
	// CodeUnknownVariable: the expression refers to a variable that EvalOptions.Variables does not have.
	CodeUnknownVariable = "xpath-unknown-variable"
	// CodeNotNodeSet: a node-set is required (a path step, a predicate, a union, count(), sum()) and the
	// value is not one.
	CodeNotNodeSet = "xpath-not-node-set"
	// CodePattern: the text is an expression but not an XSLT 1.0 pattern.
	CodePattern = "xpath-pattern"
	// CodeFunction: a function of the caller returned an error; Err holds it.
	CodeFunction = "xpath-function"
	// CodeVariable: EvalOptions.Variables returned an error; Err holds it.
	CodeVariable = "xpath-variable"
	// CodeValue: a variable or a function of the caller gave a value that is not a NodeSet, string, float64
	// or bool.
	CodeValue = "xpath-value"
	// CodeDocument: Parse or ReadDocument could not read the document; Err holds the error of the reader.
	CodeDocument = "xpath-document"
	// CodeBuild: a Builder was asked for something that does not give a tree of the data model, such as an
	// attribute after the children of its element.
	CodeBuild = "xpath-build"
	// CodeUsage: a call that the API does not allow, such as evaluating without a context node.
	CodeUsage = "xpath-usage"
	// CodeCanceled: the context passed to Evaluate or Matches was canceled or its deadline passed; Err holds
	// the error of the context.
	CodeCanceled = "xpath-canceled"
	// CodeLimitExprDepth: the expression is nested deeper than CompileOptions.MaxDepth.
	CodeLimitExprDepth = "xpath-limit-expr-depth"
	// CodeLimitSteps: an evaluation took more steps than EvalOptions.MaxSteps.
	CodeLimitSteps = "xpath-limit-steps"
	// CodeLimitNodeSet: a node-set grew beyond EvalOptions.MaxNodeSet.
	CodeLimitNodeSet = "xpath-limit-node-set"
	// CodeLimitString: a string built by the expression is longer than EvalOptions.MaxStringLength.
	CodeLimitString = "xpath-limit-string"
	// CodeLimitNodes: a document has more nodes than MaxNodes.
	CodeLimitNodes = "xpath-limit-nodes"
	// CodeLimitTreeDepth: the elements of a document are nested deeper than MaxDepth.
	CodeLimitTreeDepth = "xpath-limit-tree-depth"
)

// Error is every error this package returns.
type Error struct {
	// Code is one of the Code constants.
	Code string
	// Expr is the whole expression or pattern the error is about; empty for errors about a document.
	Expr string
	// Offset is the place in Expr, in bytes from 0; -1 when it is not known or there is no expression.
	Offset int
	// Message describes the error in English; it may change between versions.
	Message string
	// Err is the underlying error, if any: of the XML reader (CodeDocument), of the context (CodeCanceled),
	// or of a function or variable of the caller (CodeFunction, CodeVariable).
	Err error
}

// Unwrap returns the underlying error, so errors.Is and errors.As see it.
func (e *Error) Unwrap() error { return e.Err }

// Error returns the code, the message and, when known, the expression with the offset.
func (e *Error) Error() string {
	s := e.Code + ": " + e.Message
	if e.Expr != "" {
		s += " in " + strconv.Quote(e.Expr)
		if e.Offset >= 0 {
			s += " at offset " + strconv.Itoa(e.Offset)
		}
	}
	return s
}

func syntaxErr(expr string, off int, msg string) *Error {
	return &Error{Code: CodeSyntax, Expr: expr, Offset: off, Message: msg}
}

func evalErr(code, msg string) *Error {
	return &Error{Code: code, Offset: -1, Message: msg}
}
