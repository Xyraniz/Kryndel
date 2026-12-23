package kry

import (
	"fmt"
	"math/rand"
	"strconv"
	"strings"
	"testing"
)

const nativePolyProgram = `
fn alpha(value: String) -> String { return "alpha:" + value }
fn beta(value: String) -> String { return value + ":beta" }
fn gamma(value: String) -> String { return "gamma:" + value }
let slot = "for" + "mat"
let first = "al" + "pha"
let missing = "missing"
println(is_ok(poly_register(slot, first, 10)))
println(is_ok(poly_register(slot, "beta", 5)))
println(result_unwrap(poly_dispatch(slot, "x")))
println(is_ok(poly_reorder(slot, "beta", first)))
println(result_unwrap(poly_dispatch(slot, "x")))
println(unwrap_or(result_error(poly_register(slot, first, 99)), "unexpected"))
println(unwrap_or(result_error(poly_register(slot, missing, 1)), "unexpected"))
println(unwrap_or(result_error(poly_reorder(slot, first, first)), "unexpected"))
println(unwrap_or(result_error(poly_dispatch("absent", "x")), "unexpected"))
println(is_ok(poly_register("other", first, 100)))
println(result_unwrap(poly_dispatch("other", "y")))
println(is_ok(poly_register(slot, "gamma", 7)))
println(result_unwrap(poly_dispatch(slot, "z")))
println(is_ok(poly_reorder(slot, first, "beta")))
println(result_unwrap(poly_dispatch(slot, "z")))
`

func TestDirectPolyDispatch(t *testing.T) {
	want := "true\ntrue\nalpha:x\ntrue\nx:beta\nhandler already registered in slot\nhandler must be a top-level fn(String) -> String\nboth handlers must already be registered and distinct\ndispatch slot has no registered handlers\ntrue\nalpha:y\ntrue\nz:beta\ntrue\nalpha:z\n"
	out, err := runDirectFloatProgram(t, nativePolyProgram)
	if err != nil || string(out) != want {
		t.Fatalf("native dispatch: %v\ngot %q\nwant %q", err, out, want)
	}
}

func TestDirectELFPolyDispatchMatchesInterpreter(t *testing.T) {
	assertDirectKIRMatchesInterpreter(t, nativePolyProgram, "poly-dispatch")
}

func TestDirectPolyDispatchRandomized(t *testing.T) {
	var source strings.Builder
	source.WriteString(`fn alpha(v: String) -> String { return "a:" + v }
fn beta(v: String) -> String { return "b:" + v }
fn gamma(v: String) -> String { return "g:" + v }
let h0 = "alpha"
let h1 = "beta"
let h2 = "gamma"
let h3 = "unknown"
`)
	slots := []string{"", "format", "é中", strings.Repeat("long", 20)}
	rng := rand.New(rand.NewSource(287))
	for i := 0; i < 100; i++ {
		slot, a, b := strconv.Quote(slots[rng.Intn(len(slots))]), rng.Intn(4), rng.Intn(4)
		switch rng.Intn(3) {
		case 0:
			fmt.Fprintf(&source, "println(is_ok(poly_register(%s, h%d, %d)))\n", slot, a, rng.Intn(11)-5)
		case 1:
			fmt.Fprintf(&source, "println(is_ok(poly_reorder(%s, h%d, h%d)))\n", slot, a, b)
		case 2:
			fmt.Fprintf(&source, "let r%d = poly_dispatch(%s, \"value\")\nif is_ok(r%d) { println(result_unwrap(r%d)) } else { println(unwrap_or(result_error(r%d), \"error\")) }\n", i, slot, i, i, i)
		}
	}
	want := runInterpUnrestricted(t, source.String())
	out, err := runDirectFloatProgram(t, source.String())
	if err != nil || string(out) != want {
		t.Fatalf("randomized native dispatch: %v\ngot %q\nwant %q", err, out, want)
	}
}

func TestDirectNestedPolyDispatch(t *testing.T) {
	source := `fn inner(value: String) -> String { return "inner:" + value }
fn outer(value: String) -> String { return result_unwrap(poly_dispatch("inner", value)) }
println(is_ok(poly_register("inner", "inner", 1)))
println(is_ok(poly_register("outer", "outer", 1)))
println(result_unwrap(poly_dispatch("outer", "value")))
println(result_unwrap(poly_dispatch("outer", "again")))
`
	want := runInterpUnrestricted(t, source)
	out, err := runDirectFloatProgram(t, source)
	if err != nil || string(out) != want {
		t.Fatalf("nested native dispatch: %v\ngot %q\nwant %q", err, out, want)
	}
	assertDirectKIRMatchesInterpreter(t, source, "nested-poly-dispatch")
}
