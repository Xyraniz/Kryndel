package kry

import "testing"

const mapProjectionProgram = `
fn inspect(m: Map[String, Int]) -> Nil {
    let keys = map_keys(m)
    let values = map_values(m)
    println(len(m))
    println(len(keys))
    println(len(values))
    let mut i = 0
    while i < len(keys) {
        println(keys[i])
        println(values[i])
        i = i + 1
    }
}
let empty: Map[String, Int] = {}
let original = {"é": 1, "b": 2}
let changed = map_insert(original, "é", 9)
let added = map_insert(changed, "c", 3)
inspect(empty)
inspect(original)
inspect(changed)
inspect(added)
inspect(map_remove(added, "b"))
inspect(map_remove(added, "é"))
inspect(map_remove(added, "c"))
inspect(map_remove(added, "missing"))
inspect(map_remove(empty, "missing"))
inspect(added)
`

func TestDirectELFMapProjectionMatchesInterpreter(t *testing.T) {
	assertDirectKIRMatchesInterpreter(t, mapProjectionProgram, "map-projection")
}

func TestDirectELFMapLiteralDuplicateKey(t *testing.T) {
	source := `fn key() -> String { return "é" }
let m = {"é": 1, key(): 2}
println(len(map_keys(m)))`
	assertDirectKIRMatchesInterpreter(t, source, "map-duplicate-key")
}

func TestDirectPEMapProjectionMatchesInterpreter(t *testing.T) {
	source := `
fn inspect(m: Map[String, Int]) -> Nil {
    let keys = map_keys(m)
    let values = map_values(m)
    println(len(m))
    println(len(keys))
    println(len(values))
    let mut i = 0
    while i < len(keys) {
        println(keys[i])
        println(values[i])
        i = i + 1
    }
}
let empty: Map[String, Int] = {}
inspect(empty)
inspect({"é": 1, "b": 2, "👩": 3})
`
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, source, DefaultLimits())
	if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
		t.Fatalf("PE map projection = %q/%q/%d, want %q (%v)", nativeOut, nativeErr, status, out, diagnostic)
	}
}

func TestDirectPEMapLiteralDuplicateKey(t *testing.T) {
	source := `fn key() -> String { return "é" }
let m = {"é": 1, key(): 2}
println(len(map_keys(m)))`
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, source, DefaultLimits())
	if diagnostic == nil || nativeOut != out || nativeErr != "kryndel: duplicate map key\n" || status != 1 {
		t.Fatalf("PE duplicate key = %q/%q/%d, want %q (%v)", nativeOut, nativeErr, status, out, diagnostic)
	}
}

func TestDirectPEMapOperationsMatchInterpreter(t *testing.T) {
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, mapProjectionProgram, DefaultLimits())
	if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
		t.Fatalf("PE map operations = %q/%q/%d, want %q (%v)", nativeOut, nativeErr, status, out, diagnostic)
	}
}

func TestDirectPEMapLookupScalarKeys(t *testing.T) {
	source := `
let original = {1: "one", 2: "two"}
let updated = map_insert(original, 2, "deux")
println(unwrap_or(map_get(updated, 2), "missing"))
println(unwrap_or(map_get(original, 2), "missing"))
println(map_contains_key(updated, 1))
println(map_contains_key(map_remove(updated, 1), 1))
println(unwrap_or(map_get(updated, 9), "missing"))
let flags = {true: 1, false: 2}
println(unwrap_or(map_get(flags, false), -1))
`
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, source, DefaultLimits())
	if diagnostic != nil || nativeOut != out || nativeErr != "" || status != 0 {
		t.Fatalf("PE scalar map keys = %q/%q/%d, want %q (%v)", nativeOut, nativeErr, status, out, diagnostic)
	}
}
