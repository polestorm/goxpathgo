package xpath

import (
	"math"
	"strconv"
	"strings"
)

// Value is the value of an expression: a NodeSet, a string, a float64 or a bool (XPath 1.0, section 1).
// Variables and functions of the caller must give one of these four types; anything else is an error with the
// code CodeValue.
type Value any

// NodeSet is a set of nodes: in document order and without duplicates. A NodeSet returned by this package
// has both properties; a caller that makes one from nodes in any order uses SortUnique.
type NodeSet []*Node

// asNodeSet zwraca zbiór węzłów tam, gdzie wyrażenie wymaga zbioru; zbiór z węzłami dokumentu nieprzejrzystego
// (BuildOptions.Opaque) nie jest nim.
func asNodeSet(v Value) (NodeSet, bool) {
	ns, ok := v.(NodeSet)
	if ok && len(ns) > 0 && (ns[0].doc.opaque || ns[len(ns)-1].doc.opaque) {
		return nil, false
	}
	return ns, ok
}

func validValue(v Value) bool {
	switch v.(type) {
	case NodeSet, string, float64, bool:
		return true
	}
	return false
}

// ToString converts a value to a string as the function string() does (XPath 4.2): a node-set gives the
// string-value of its first node in document order, or the empty string when it is empty.
func ToString(v Value) string {
	switch x := v.(type) {
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	case float64:
		return NumberToString(x)
	case NodeSet:
		if len(x) == 0 {
			return ""
		}
		return x[0].StringValue()
	}
	return ""
}

// NumberToString writes a number as the function string() does (XPath 4.2): no exponent, an integer without
// a decimal point and with its exact value, a fraction with as many digits as it takes to tell the number from
// its neighbours, NaN, Infinity,
// -Infinity, and both zeros as 0.
func NumberToString(f float64) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	case f == 0:
		return "0"
	}
	if f == math.Trunc(f) {
		// liczba całkowita: dokładna wartość w zapisie dziesiętnym (XPath 4.2), także powyżej 2^53, gdzie
		// najkrótszy jednoznaczny zapis miałby zera w miejscu cyfr
		return strconv.FormatFloat(f, 'f', 0, 64)
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// ToNumber converts a value to a number as the function number() does (XPath 4.4).
func ToNumber(v Value) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case bool:
		if x {
			return 1
		}
		return 0
	default:
		return StringToNumber(ToString(v))
	}
}

// StringToNumber reads a string as the function number() does (XPath 4.4): optional white space, an optional
// minus sign, digits with at most one decimal point, optional white space. Anything else, an exponent or
// a plus sign included, gives NaN.
func StringToNumber(s string) float64 {
	s = strings.Trim(s, " \t\r\n")
	t := strings.TrimPrefix(s, "-")
	if t == "" || t == "." {
		return math.NaN()
	}
	dot := false
	for i := 0; i < len(t); i++ {
		c := t[i]
		switch {
		case c >= '0' && c <= '9':
		case c == '.' && !dot:
			dot = true
		default:
			return math.NaN()
		}
	}
	// ParseFloat zgłasza zakres dla bardzo długich ciągów cyfr, ale zwraca wtedy ±Inf, czyli wynik IEEE 754
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

// ToBool converts a value to a boolean as the function boolean() does (XPath 4.3): a number is true unless it
// is zero or NaN, a node-set and a string unless they are empty.
func ToBool(v Value) bool {
	switch x := v.(type) {
	case bool:
		return x
	case float64:
		return x != 0 && !math.IsNaN(x)
	case string:
		return x != ""
	case NodeSet:
		return len(x) > 0
	}
	return false
}

// Round rounds as the function round() does (XPath 4.4): to the closest integer, halves towards positive
// infinity; NaN and the infinities are returned as they are, and a number from -0.5 up to but not including
// zero gives negative zero.
func Round(f float64) float64 {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return f
	}
	if f < 0 && f >= -0.5 {
		return math.Copysign(0, -1)
	}
	if r := math.Floor(f); f-r < 0.5 {
		return r
	} else {
		return r + 1
	}
}
