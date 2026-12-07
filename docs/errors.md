# Error codes

Every error returned by the package is an `*xpath.Error`. Its `Code` is one of the codes below and never
changes its meaning; `Message` is English text for people and may change between versions. `Expr` and `Offset`
point at the expression and the place in it, when the error is about an expression; `Err` holds the underlying
error (of the XML reader, of the context, of a function or variable of the caller), which `errors.Is` and
`errors.As` find.

| Code | Constant | When |
|---|---|---|
| `xpath-syntax` | `CodeSyntax` | the text is not an XPath 1.0 expression |
| `xpath-unknown-function` | `CodeUnknownFunction` | the expression calls a function that is neither in the core library nor in `CompileOptions.Functions` |
| `xpath-arity` | `CodeArity` | a function is called with the wrong number of arguments |
| `xpath-unknown-prefix` | `CodeUnknownPrefix` | a name in the expression has a prefix that `CompileOptions.Namespaces` does not bind |
| `xpath-unknown-variable` | `CodeUnknownVariable` | the expression refers to a variable that `EvalOptions.Variables` does not have |
| `xpath-not-node-set` | `CodeNotNodeSet` | a node-set is required (a path step, a predicate, a union, `count()`, `sum()`) and the value is not one, or is a node-set of a document built with `BuildOptions.Opaque` (an XSLT result tree fragment) |
| `xpath-pattern` | `CodePattern` | the text is an expression but not an XSLT 1.0 pattern |
| `xpath-function` | `CodeFunction` | a function of the caller returned an error; `Err` holds it |
| `xpath-variable` | `CodeVariable` | `EvalOptions.Variables` returned an error; `Err` holds it |
| `xpath-value` | `CodeValue` | a variable or a function of the caller gave a value that is not a `NodeSet`, `string`, `float64` or `bool` |
| `xpath-document` | `CodeDocument` | `Parse` or `ReadDocument` could not read the document: it is not well-formed, breaks a namespace constraint, exceeds a limit of the reader, or the source failed; `Err` holds the error of the reader |
| `xpath-build` | `CodeBuild` | a `Builder` was asked for something that does not give a tree of the data model: an attribute or namespace declaration outside an element or after its children, an unbalanced `EndElement`, a call after `Document` |
| `xpath-usage` | `CodeUsage` | a call the API does not allow: `Evaluate` or `Matches` without a node |
| `xpath-canceled` | `CodeCanceled` | the context passed to `Evaluate` or `Matches` was canceled or its deadline passed; `Err` holds the error of the context |
| `xpath-limit-expr-depth` | `CodeLimitExprDepth` | the expression is nested deeper than `CompileOptions.MaxDepth` (default 256), or a pattern has more steps |
| `xpath-limit-steps` | `CodeLimitSteps` | an evaluation took more steps than `EvalOptions.MaxSteps` (default 20 000 000; every 8 bytes of text read or built count as a step) |
| `xpath-limit-node-set` | `CodeLimitNodeSet` | a node-set grew beyond `EvalOptions.MaxNodeSet` (default 1 000 000) |
| `xpath-limit-string` | `CodeLimitString` | `concat()` gives a string longer than `EvalOptions.MaxStringLength` (default 16 MiB) |
| `xpath-limit-nodes` | `CodeLimitNodes` | a document has more nodes than `MaxNodes` (default 2 000 000) |
| `xpath-limit-tree-depth` | `CodeLimitTreeDepth` | the elements of a document are nested deeper than `MaxDepth` (default 512, the same as the reader used by `Parse`) |

The default limits keep one evaluation within about one second and 64 MB on a current machine
(docs/adr/0004-limits-from-budget.md).
