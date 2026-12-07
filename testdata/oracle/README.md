# Oracle results

Made by `tools/oracle` from `cases.txt` and `docs/`; do not edit by hand. The oracle is xsltproc, used as
a black box:

```
Using libxml 20913, libxslt 10135 and libexslt 820
xsltproc was compiled against libxml 20913, libxslt 10135 and libexslt 820
libxslt 10135 was compiled against libxml 20913
libexslt 820 was compiled against libxml 20913
```

Cases: 1489 (node-set 582, string 237, number 318, boolean 214, error 138).

`expected.tsv` has one line per case: document, context, expression, result. `differences.tsv` lists the cases
where goxpathgo gives another result on purpose, with the reason (docs/adr/0003).
