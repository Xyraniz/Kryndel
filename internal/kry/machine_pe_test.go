package kry

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDirectPEWindowsExecutable(t *testing.T) {
	p, c := testProgram(t, `fn main() -> Nil {
    let prefix: String = "Kryndel "
    println(prefix + str(40 + 2))
    return nil
}
`)
	called := false
	previous := nativeExecCommand
	t.Cleanup(func() { nativeExecCommand = previous })
	nativeExecCommand = func(name string, args ...string) *exec.Cmd {
		called = true
		return exec.Command(name, args...)
	}
	data, err := BuildNativeWithPolicyOpts(p, c, NativeTarget{OS: "windows", Arch: "amd64"}, "pe-direct", false, true)
	if err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("direct PE invoked an external toolchain")
	}
	if len(data) < 512 || string(data[:2]) != "MZ" {
		t.Fatal("direct PE did not emit a DOS/PE header")
	}
	image, err := pe.NewFile(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("Go PE parser rejected image: %v", err)
	}
	defer image.Close()
	if image.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || len(image.Sections) != 4 {
		t.Fatalf("unexpected machine/sections: machine=%#x sections=%d", image.Machine, len(image.Sections))
	}
	opt, ok := image.OptionalHeader.(*pe.OptionalHeader64)
	if !ok || opt.Magic != 0x20b || opt.Subsystem != 3 || opt.AddressOfEntryPoint != peTextRVA {
		t.Fatalf("invalid PE32+ console entrypoint: %#v", image.OptionalHeader)
	}
	if opt.DataDirectory[3].VirtualAddress != image.Sections[3].VirtualAddress || opt.DataDirectory[3].Size != 12 {
		t.Fatalf("missing x64 exception directory: %#v", opt.DataDirectory[3])
	}
	unwind, err := image.Sections[3].Data()
	if err != nil || len(unwind) < 24 || !bytes.Equal(unwind[12:24], []byte{1, 11, 3, 0x50, 11, 0x72, 4, 3, 1, 0x50, 0, 0}) {
		t.Fatalf("missing Win64 stack allocation unwind information: err=%v data=%x", err, unwind)
	}
	imports, err := image.ImportedSymbols()
	if err != nil {
		t.Fatalf("could not parse PE imports: %v", err)
	}
	for _, name := range []string{"GetStdHandle:KERNEL32.dll", "WriteFile:KERNEL32.dll", "ExitProcess:KERNEL32.dll"} {
		found := false
		for _, imported := range imports {
			if strings.EqualFold(imported, name) {
				found = true
			}
		}
		if !found {
			t.Fatalf("missing import %q from %v", name, imports)
		}
	}
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return
	}
	path := filepath.Join(t.TempDir(), "direct-program.exe")
	if err := os.WriteFile(path, data, 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(path).CombinedOutput()
	if err != nil {
		t.Fatalf("direct PE failed to run: %v; output: %q", err, out)
	}
	if string(out) != "Kryndel 42\n" {
		t.Fatalf("direct PE output %q", out)
	}
}

func TestDirectPEGUITargetUsesWindowsSubsystem(t *testing.T) {
	for _, tc := range []struct {
		name   string
		source string
	}{
		{name: "static", source: `println("GUI static")`},
		{name: "dynamic", source: "let mut value: Int = 41\nvalue = value + 1\nprintln(value)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, c := testProgram(t, tc.source)
			data, err := BuildDirectPE(p, c, NativeTarget{OS: "windows", Arch: "amd64", GUI: true})
			if err != nil {
				t.Fatal(err)
			}
			image, err := pe.NewFile(bytes.NewReader(data))
			if err != nil {
				t.Fatalf("Go PE parser rejected GUI image: %v", err)
			}
			defer image.Close()
			opt, ok := image.OptionalHeader.(*pe.OptionalHeader64)
			if !ok || opt.Subsystem != 2 {
				t.Fatalf("GUI PE subsystem = %#v, want Windows GUI (2)", image.OptionalHeader)
			}
		})
	}
}

func TestDirectPERejectsUnsupportedProgramsAndTargets(t *testing.T) {
	p, c := testProgram(t, "println([1, 2, 3])\n")
	if _, err := BuildDirectPE(p, c, NativeTarget{OS: "windows", Arch: "amd64"}); err == nil || !strings.Contains(err.Error(), "direct PE print supports scalar and String values only") {
		t.Fatalf("expected direct PE to reject printing an array, got %v", err)
	}
	if _, err := BuildDirectPE(p, c, NativeTarget{OS: "linux", Arch: "amd64"}); err == nil || !strings.Contains(err.Error(), "windows-amd64") {
		t.Fatalf("expected target rejection, got %v", err)
	}
}

func TestDirectPEBuiltinDifferentialConformance(t *testing.T) {
	successCases := []struct {
		name   string
		source string
	}{
		{name: "static float output", source: "println(1.5)"},
		{name: "static nil output", source: "println(nil)"},
		{name: "print", source: `print("text")`},
		{name: "println", source: "println(\"text\")\nprintln(-7)\nprintln(true)\nprintln(false)\nprintln(u8(255))"},
		{name: "u8", source: "println(u8(0))\nprintln(u8(255))"},
		{name: "u16", source: "println(u16(0))\nprintln(u16(65535))"},
		{name: "u32", source: "println(u32(0))\nprintln(u32(4294967295))"},
		{name: "u64", source: "println(u64(9223372036854775807))\nlet high: UInt64 = u64(9223372036854775807) + u64(1)\nprintln(high)"},
		{name: "str dynamic Int, UInt, Bool, and String", source: `let mut signed: Int = -9223372036854775807
signed = signed - 1
let signedText: String = str(signed)
let mut small8: UInt8 = u8(254)
small8 = small8 + u8(1)
let mut small16: UInt16 = u16(65534)
small16 = small16 + u16(1)
let mut small32: UInt32 = u32(4294967294)
small32 = small32 + u32(1)
let mut high: UInt64 = u64(9223372036854775807) + u64(1)
high = high + u64(1)
let highText: String = str(high)
let mut flag: Bool = true
let trueText: String = str(flag)
flag = false
let falseText: String = str(flag)
let mut original: String = "first"
let sameText: String = str(original)
original = "second"
println(signedText)
println(str(small8))
println(str(small16))
println(str(small32))
println(highText)
println(trueText)
println(falseText)
println(sameText)
println(original)`},
		{name: "str dynamic result survives function return and another conversion", source: `fn describe(value: Int) -> String { return str(value) }
let mut value: Int = 8
let saved: String = describe(value)
value = value + 1
println(saved)
println(describe(value))
let mut alias: String = ""
let mut index: Int = 0
while index < 2 {
    let current: String = str(index)
    if index == 0 { alias = current }
    index = index + 1
}
println(alias)`},
		{name: "dynamic string concatenation and aliases", source: `fn surround(value: String) -> String { return "[" + value + "]" }
let mut name: String = "Kryndel"
let saved: String = "Hola, " + name
name = "mundo"
println(saved)
println(surround(name + "!"))
println("" + "")
println("á\x00" + "👩‍💻")
println(str(42) + ":" + str(-7))`},
		{name: "long and unaligned string concatenation", source: `fn join(a: String, b: String) -> String { return a + b }
println(join("12345678901234567", "abcdefghijklmno"))
println(join("", "0123456789abcdef"))
println(join("0123456789abcdef", ""))`},
		{name: "string equality and Unicode length", source: `fn compare(a: String, b: String) -> Bool { return a == b }
fn size(value: String) -> Int { return len(value) }
let mut text: String = "á👩‍💻é\x00"
println(size(text))
println(len(text + "中"))
println(len(""))
println(compare("", ""))
println(compare("a", "ab"))
println(compare("12345678901234567", "12345678901234567"))
println(compare("12345678901234567", "12345678901234568"))
println(compare("12345678901234567", "12345678901234568") == false)
println(text != "á👩‍💻é\x00")
text = "12345678x"
println(text != "12345678y")
println(text != "12345679x")`},
		{name: "concatenation results survive later allocations", source: `fn join(a: String, b: String) -> String { return a + b }
let mut previous: String = ""
let mut i: Int = 0
while i < 3 {
    let current: String = join("value=", str(i))
    if i == 0 { previous = current }
    println(current)
    i = i + 1
}
println(previous)`},
		{name: "default arguments use earlier parameters", source: `fn twice(value: Int) -> Int { return value * 2 }
fn choose(first: Int, second: Int = twice(first), third: Int = second + 1) -> Int {
    return first + second + third
}
println(choose(4))
println(choose(4, 10))
println(choose(4, 10, 20))`},
		{name: "string defaults and nested calls", source: `fn greet(name: String = "mundo", prefix: String = "Hola, ") -> String {
    return prefix + name
}
println(greet())
println(greet("Kryndel"))
println(greet(greet("Ana"), "Mensaje: "))`},
		{name: "defaults evaluate only when omitted and in order", source: `fn mark(value: Int) -> Int {
    println(value)
    return value
}
fn choose(a: Int = mark(1), b: Int = mark(a + 1), c: Int = mark(b + 1), d: Int = 4, e: Int = 5) -> Int {
    return a + b + c + d + e
}
println(choose())
println(choose(mark(10), mark(20), 30, 40, 50))
println(choose(10, 20, 30, 40))`},
		{name: "defaults calling other defaults", source: `fn inner(a: Int = 7) -> Int { return a }
fn outer(a: Int = inner()) -> Int { return a + 1 }
println(outer())
println(outer(inner(10)))`},
		{name: "unused unsupported default is not lowered", source: `fn value(flag: Bool = 1.5 == 2.5) -> Bool { return flag }
println(value(true))`},
	}
	for _, test := range successCases {
		t.Run("success/"+test.name, func(t *testing.T) {
			out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, test.source, DefaultLimits())
			if diagnostic != nil || status != 0 || nativeOut != out || nativeErr != "" {
				t.Fatalf("PE outcome differs: interpreter=%q / %#v; PE=%q / %q / %d", out, diagnostic, nativeOut, nativeErr, status)
			}
		})
	}

	errorCases := []struct {
		name, source, message string
	}{
		{name: "u8 negative", source: "let value: UInt8 = u8(-1)", message: "Int is outside unsigned range"},
		{name: "u8 overflow", source: "let value: UInt8 = u8(256)", message: "value is outside unsigned range"},
		{name: "u8 narrowed UInt", source: "let value: UInt8 = u8(u16(256))", message: "value is outside unsigned range"},
		{name: "u16 overflow", source: "let value: UInt16 = u16(65536)", message: "value is outside unsigned range"},
		{name: "u16 narrowed UInt", source: "let value: UInt16 = u16(u32(65536))", message: "value is outside unsigned range"},
		{name: "u32 overflow", source: "let value: UInt32 = u32(4294967296)", message: "value is outside unsigned range"},
		{name: "u32 narrowed UInt", source: "let value: UInt32 = u32(u64(4294967296))", message: "value is outside unsigned range"},
		{name: "u64 negative", source: "let value: UInt64 = u64(-1)", message: "Int is outside unsigned range"},
	}
	for _, test := range errorCases {
		t.Run("error/"+test.name, func(t *testing.T) {
			source := "print(\"before:\")\n" + test.source
			out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, source, DefaultLimits())
			if diagnostic == nil || diagnostic.Category != CatRuntime || diagnostic.Message != test.message || diagnostic.Source != "direct-pe-conformance.kry" {
				t.Fatalf("interpreter diagnostic = %#v, want runtime %q at the conformance source", diagnostic, test.message)
			}
			wantStderr := "kryndel: " + diagnostic.Message + "\n"
			if status != 1 || nativeOut != out || nativeErr != wantStderr {
				t.Fatalf("PE error outcome differs: interpreter output=%q diagnostic=%#v; PE output=%q stderr=%q want stderr=%q status=%d", out, diagnostic, nativeOut, nativeErr, wantStderr, status)
			}
		})
	}

	for _, test := range []struct {
		name, source string
		limit        int64
	}{
		{name: "print output limit", source: `print("x")`, limit: 0},
		{name: "println newline limit", source: `println("x")`, limit: 1},
	} {
		t.Run("error/"+test.name, func(t *testing.T) {
			limits := DefaultLimits()
			limits.MaxOutputBytes = test.limit
			out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, test.source, limits)
			if diagnostic == nil || diagnostic.Category != CatResource || diagnostic.Message != "output limit exceeded" {
				t.Fatalf("interpreter output diagnostic = %#v, want resource output limit exceeded", diagnostic)
			}
			wantStderr := "kryndel: " + diagnostic.Message + "\n"
			if status != 1 || nativeOut != out || nativeErr != wantStderr {
				t.Fatalf("PE output error differs: interpreter output=%q diagnostic=%#v; PE output=%q stderr=%q want stderr=%q status=%d", out, diagnostic, nativeOut, nativeErr, wantStderr, status)
			}
		})
	}
}

func TestDirectPEIntArraysMatchInterpreter(t *testing.T) {
	for _, test := range []struct{ name, source string }{
		{"values and calls", `fn mark(value: Int) -> Int { println(value); return value }
fn sum(values: Array[Int]) -> Int { return array_sum(values) }
fn values() -> Array[Int] { return [mark(4), mark(-2), mark(7)] }
let mut items: Array[Int] = values()
println(len(items))
println(items[0])
println(items[2])
println(sum(items))
items = [10, 20]
println(sum(items))
let empty: Array[Int] = []
println(array_sum(empty))
println(len(empty))`},
		{"constant", `const values: Array[Int] = [1, 2, 3]
println(array_sum(values))
println(values[1])`},
		{"reverse", `fn values() -> Array[Int] { println(9); return [4, -2, 7] }
let original: Array[Int] = values()
let reversed: Array[Int] = array_reverse(original)
println(reversed[0])
println(reversed[2])
println(original[0])
println(array_reverse(array_reverse(original))[1])
let empty: Array[Int] = []
println(len(array_reverse(empty)))
println(array_reverse([5])[0])`},
		{"overflow", `let values: Array[Int] = [9223372036854775807, 1, -1]
println(array_sum(values))`},
		{"negative index", `let values: Array[Int] = [1]
println(values[-1])`},
		{"out of bounds", `let values: Array[Int] = [1]
println(values[1])`},
	} {
		t.Run(test.name, func(t *testing.T) {
			out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, test.source, DefaultLimits())
			wantStatus, wantErr := 0, ""
			if diagnostic != nil {
				wantStatus, wantErr = 1, "kryndel: "+diagnostic.Message+"\n"
			}
			if nativeOut != out || nativeErr != wantErr || status != wantStatus {
				t.Fatalf("PE output/stderr/status = %q/%q/%d, want %q/%q/%d", nativeOut, nativeErr, status, out, wantErr, wantStatus)
			}
		})
	}
}

func TestDirectPEScalarArraysMatchInterpreter(t *testing.T) {
	for _, test := range []struct{ name, source string }{
		{"strings and calls", `fn mark(value: String) -> String { println(value); return value }
fn values() -> Array[String] { return [mark("uno"), mark("dos") + "!", mark("ñ")] }
fn first(values: Array[String]) -> String { return values[0] }
let mut items: Array[String] = values()
let reversed: Array[String] = array_reverse(items)
println(first(reversed))
println(items[1])
println(len(reversed))
items = ["nuevo"]
println(items[0])
let empty: Array[String] = []
println(len(array_reverse(empty)))`},
		{"constants", `const words: Array[String] = ["hola", "mundo"]
const flags: Array[Bool] = [true, false]
println(words[1])
println(array_reverse(flags)[0])
println(flags[0])`},
		{"unsigned", `let small: Array[UInt8] = [u8(0), u8(255)]
let wide: Array[UInt64] = [u64(1), u64(9223372036854775807) + u64(1)]
let medium: Array[UInt16] = [u16(65535)]
let large: Array[UInt32] = [u32(4294967295)]
println(array_reverse(small)[0])
println(wide[1])
println(len(wide))
println(medium[0])
println(large[0])`},
		{"string values", `let values: Array[String] = ["", "áéí", "a" + "b"]
println(array_reverse(values)[0])
println(values[1])
println(len(values[0]))
println(len(values[1]))`},
		{"negative index", `let values: Array[String] = ["x"]
println(values[-1])`},
		{"out of bounds", `let values: Array[Bool] = [true]
println(values[1])`},
	} {
		t.Run(test.name, func(t *testing.T) {
			out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, test.source, DefaultLimits())
			wantStatus, wantErr := 0, ""
			if diagnostic != nil {
				wantStatus, wantErr = 1, "kryndel: "+diagnostic.Message+"\n"
			}
			if nativeOut != out || nativeErr != wantErr || status != wantStatus {
				t.Fatalf("PE output/stderr/status = %q/%q/%d, want %q/%q/%d", nativeOut, nativeErr, status, out, wantErr, wantStatus)
			}
		})
	}
}

func TestDirectPEArrayCompositionMatchesInterpreter(t *testing.T) {
	for _, test := range []struct{ name, source string }{
		{"push and concat", `fn mark(value: String) -> String { println(value); return value }
let original: Array[String] = ["a", "b"]
let grown: Array[String] = array_push(original, mark("c"))
let joined: Array[String] = array_concat(grown, [mark("d"), mark("e")])
println(len(original))
println(joined[0])
println(joined[2])
println(joined[4])`},
		{"empty inputs", `let empty: Array[Bool] = []
let one: Array[Bool] = array_push(empty, true)
let left: Array[Bool] = array_concat(empty, one)
let right: Array[Bool] = array_concat(one, empty)
println(left[0])
println(right[0])
println(len(array_concat(empty, empty)))`},
		{"indices", `let values: Array[UInt8] = [u8(8), u8(9), u8(10)]
let indices: Array[Int] = array_indices(values)
println(len(indices))
println(indices[0])
println(indices[2])
let empty: Array[String] = []
println(len(array_indices(empty)))`},
		{"nested calls", `fn values() -> Array[Int] { println(1); return [2, 3] }
fn item() -> Int { println(4); return 5 }
let result: Array[Int] = array_concat(array_push(values(), item()), array_reverse(values()))
println(array_sum(result))
println(result[3])`},
	} {
		t.Run(test.name, func(t *testing.T) {
			out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, test.source, DefaultLimits())
			wantStatus, wantErr := 0, ""
			if diagnostic != nil {
				wantStatus, wantErr = 1, "kryndel: "+diagnostic.Message+"\n"
			}
			if nativeOut != out || nativeErr != wantErr || status != wantStatus {
				t.Fatalf("PE output/stderr/status = %q/%q/%d, want %q/%q/%d", nativeOut, nativeErr, status, out, wantErr, wantStatus)
			}
		})
	}
}

func TestDirectPEArrayCompositionCorpus(t *testing.T) {
	var source strings.Builder
	for size := 0; size <= 32; size++ {
		fmt.Fprintf(&source, "let a%d: Array[Int] = [", size)
		for i := 0; i < size; i++ {
			if i != 0 {
				source.WriteString(", ")
			}
			fmt.Fprintf(&source, "%d", i*17-size)
		}
		fmt.Fprintf(&source, "]\nlet b%d: Array[Int] = array_push(a%d, %d)\n", size, size, -size)
		fmt.Fprintf(&source, "let c%d: Array[Int] = array_concat(b%d, a%d)\n", size, size, size)
		fmt.Fprintf(&source, "let i%d: Array[Int] = array_indices(c%d)\n", size, size)
		for i := 0; i < 2*size+1; i++ {
			fmt.Fprintf(&source, "println(c%d[i%d[%d]])\n", size, size, i)
		}
	}
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, source.String(), DefaultLimits())
	if diagnostic != nil || nativeErr != "" || status != 0 || nativeOut != out {
		t.Fatalf("composition corpus differs: diagnostic=%v, stderr=%q, status=%d, output lengths=%d/%d", diagnostic, nativeErr, status, len(nativeOut), len(out))
	}
}

func TestDirectPEArraySlicesMatchInterpreter(t *testing.T) {
	for _, test := range []struct{ name, source string }{
		{"slices", `fn mark(value: Int) -> Int { println(value); return value }
let words: Array[String] = ["a", "b", "c", "d"]
let middle: Array[String] = array_slice(words, mark(1), mark(2))
println(middle[0])
println(middle[1])
println(len(array_slice(words, 4, 0)))
println(words[0])`},
		{"take and drop", `let flags: Array[Bool] = [true, false, true]
println(len(array_take(flags, 0)))
println(array_take(flags, 3)[1])
println(array_drop(flags, 1)[0])
println(len(array_drop(flags, 3)))
println(len(array_drop(flags, 0)))`},
		{"empty", `let empty: Array[UInt8] = []
println(len(array_slice(empty, 0, 0)))
println(len(array_take(empty, 0)))
println(len(array_drop(empty, 0)))`},
		{"negative start", `println(len(array_slice([1, 2], -1, 1)))`},
		{"negative length", `println(len(array_slice([1, 2], 0, -1)))`},
		{"start past end", `println(len(array_slice([1, 2], 3, 0)))`},
		{"length past end", `println(len(array_slice([1, 2], 1, 9223372036854775807)))`},
		{"take negative", `println(len(array_take([1, 2], -1)))`},
		{"take past end", `println(len(array_take([1, 2], 3)))`},
		{"drop negative", `println(len(array_drop([1, 2], -1)))`},
		{"drop past end", `println(len(array_drop([1, 2], 3)))`},
	} {
		t.Run(test.name, func(t *testing.T) {
			out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, test.source, DefaultLimits())
			wantStatus, wantErr := 0, ""
			if diagnostic != nil {
				wantStatus, wantErr = 1, "kryndel: "+diagnostic.Message+"\n"
			}
			if nativeOut != out || nativeErr != wantErr || status != wantStatus {
				t.Fatalf("PE output/stderr/status = %q/%q/%d, want %q/%q/%d", nativeOut, nativeErr, status, out, wantErr, wantStatus)
			}
		})
	}
}

func TestDirectPEArraySliceCorpus(t *testing.T) {
	var source strings.Builder
	for size := 0; size <= 8; size++ {
		fmt.Fprintf(&source, "let values%d: Array[Int] = [", size)
		for i := 0; i < size; i++ {
			if i > 0 {
				source.WriteString(", ")
			}
			fmt.Fprintf(&source, "%d", i*11-size)
		}
		source.WriteString("]\n")
		for start := 0; start <= size; start++ {
			fmt.Fprintf(&source, "println(array_sum(array_take(values%d, %d)))\n", size, start)
			fmt.Fprintf(&source, "println(array_sum(array_drop(values%d, %d)))\n", size, start)
			for count := 0; count <= size-start; count++ {
				fmt.Fprintf(&source, "println(array_sum(array_slice(values%d, %d, %d)))\n", size, start, count)
			}
		}
	}
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, source.String(), DefaultLimits())
	if diagnostic != nil || nativeErr != "" || status != 0 || nativeOut != out {
		t.Fatalf("slice corpus differs: diagnostic=%v, stderr=%q, status=%d, output lengths=%d/%d", diagnostic, nativeErr, status, len(nativeOut), len(out))
	}
}

func TestDirectPEArrayCompositionSizeLimit(t *testing.T) {
	for _, source := range []string{
		`println(len(array_push([1, 2, 3, 4], 5)))`,
		`println(len(array_concat([1, 2, 3], [4, 5])))`,
	} {
		limits := DefaultLimits()
		limits.MaxArrayElements = 4
		out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, source, limits)
		if diagnostic == nil || diagnostic.Message != "array size limit exceeded" {
			t.Fatalf("interpreter diagnostic = %#v, want array size limit exceeded", diagnostic)
		}
		if nativeOut != out || nativeErr != "kryndel: array size limit exceeded\n" || status != 1 {
			t.Fatalf("PE output/stderr/status = %q/%q/%d, want %q/limit error/1", nativeOut, nativeErr, status, out)
		}
	}
}

func TestDirectPERejectsPrintingScalarArrays(t *testing.T) {
	for _, source := range []string{
		`let values: Array[String] = ["x"]
println(values)`,
		`let values: Array[Bool] = [true]
println(values)`,
		`let values: Array[UInt8] = [u8(1)]
println(values)`,
	} {
		program, checker := testProgram(t, source)
		if _, err := BuildDirectPE(program, checker, NativeTarget{OS: "windows", Arch: "amd64"}); err == nil || !strings.Contains(err.Error(), "direct PE print supports scalar and String values only") {
			t.Fatalf("expected array output rejection for %q, got %v", source, err)
		}
	}
}

func TestDirectPEArrayReverseCorpusMatchesInterpreter(t *testing.T) {
	var source strings.Builder
	for size := 0; size <= 64; size += 4 {
		fmt.Fprintf(&source, "let a%d: Array[Int] = [", size)
		for i := 0; i < size; i++ {
			if i != 0 {
				source.WriteString(", ")
			}
			fmt.Fprintf(&source, "%d", (i*7919+size*101)%20001-10000)
		}
		fmt.Fprintf(&source, "]\nlet b%d: Array[Int] = array_reverse(a%d)\n", size, size)
		for i := 0; i < size; i++ {
			fmt.Fprintf(&source, "println(b%d[%d])\n", size, i)
		}
	}
	out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, source.String(), DefaultLimits())
	if diagnostic != nil || nativeErr != "" || status != 0 || nativeOut != out {
		t.Fatalf("reverse corpus differs: diagnostic=%v, stderr=%q, status=%d, output lengths=%d/%d", diagnostic, nativeErr, status, len(nativeOut), len(out))
	}
}

func runDirectPEBuiltinOutcome(t *testing.T, source string, limits Limits) (string, *Diagnostic, string, string, int) {
	t.Helper()
	program, diagnostic := Parse(&Source{Name: "direct-pe-conformance.kry", Text: source}, limits)
	if diagnostic != nil {
		t.Fatal(diagnostic)
	}
	checker, diagnostic := Check(program, limits)
	if diagnostic != nil {
		t.Fatal(diagnostic)
	}
	interpreter, diagnostic := NewRuntime(program, checker, limits, Sandbox{})
	if diagnostic != nil {
		t.Fatal(diagnostic)
	}
	var interpretedOutput bytes.Buffer
	interpreter.output = &interpretedOutput
	interpreterDiagnostic := interpreter.run()
	image, err := BuildDirectPE(program, checker, NativeTarget{OS: "windows", Arch: "amd64"})
	if err != nil {
		t.Fatalf("PE-direct build failed: %v", err)
	}
	if _, err := pe.NewFile(bytes.NewReader(image)); err != nil {
		t.Fatalf("Go PE parser rejected builtin fixture: %v", err)
	}
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("PE-direct execution conformance requires Windows amd64")
	}
	path := filepath.Join(t.TempDir(), "builtin-conformance.exe")
	if err := os.WriteFile(path, image, 0o755); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(path)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	status := 0
	if err := command.Run(); err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("PE-direct execution failed: %v", err)
		}
		status = exitErr.ExitCode()
	}
	return interpretedOutput.String(), interpreterDiagnostic, stdout.String(), stderr.String(), status
}

func TestDirectPEUnsignedShiftOutOfRangeExitsWithFailure(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("generated PE execution requires native windows-amd64")
	}
	for _, count := range []string{"8", "-1"} {
		t.Run("count_"+strings.ReplaceAll(count, "-", "negative_"), func(t *testing.T) {
			p, c := testProgram(t, fmt.Sprintf("let count: Int = %s\nprintln(u8(1) << count)\n", count))
			data, err := BuildDirectPE(p, c, NativeTarget{OS: "windows", Arch: "amd64"})
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "invalid-shift.exe")
			if err := os.WriteFile(path, data, 0o755); err != nil {
				t.Fatal(err)
			}
			out, err := exec.Command(path).CombinedOutput()
			var exitErr *exec.ExitError
			wantDiagnostic := "kryndel: shift count must be between 0 and UInt width minus one\n"
			if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 || string(out) != wantDiagnostic {
				t.Fatalf("out-of-range shift result: err=%v output=%q", err, out)
			}
		})
	}
}

func TestDirectPEDynamicFunctionsAndControlFlow(t *testing.T) {
	source := strings.Join([]string{
		"fn add(a: Int, b: Int) -> Int {",
		"    return a + b",
		"}",
		"fn mix(a: Int, b: Int, c: Int, d: Int) -> Int {",
		"    return a + b * 10 + c * 100 + d * 1000",
		"}",
		"fn choose(value: Int) -> Int {",
		"    if value >= 0 {",
		"        return value",
		"    }",
		"    return -value",
		"}",
		"fn calc(value: Int) -> Int {",
		"    return value + add(value, 2)",
		"}",
		"fn large_frame() -> Int {",
		"    let a0: Int = 1",
		"    let a1: Int = 2",
		"    let a2: Int = 3",
		"    let a3: Int = 4",
		"    let a4: Int = 5",
		"    let a5: Int = 6",
		"    let a6: Int = 7",
		"    let a7: Int = 8",
		"    let a8: Int = 9",
		"    let a9: Int = 10",
		"    let a10: Int = 11",
		"    let a11: Int = 12",
		"    return a0",
		"}",
		"fn main() -> Nil {",
		"    let mut i: Int = 0",
		"    let mut message: String = \"runtime string\"",
		"    println(message)",
		"    message = \"updated string\"",
		"    println(message)",
		"    if i == 0 {",
		"        println(\"start\")",
		"    } else {",
		"        println(\"wrong branch\")",
		"    }",
		"    while i < 3 {",
		"        println(mix(i, add(i, 1), add(i, 2), add(i, 3)))",
		"        i = i + 1",
		"    }",
		"    println(choose(-123))",
		"    println(calc(5))",
		"    println(large_frame())",
		"    println(u8(255))",
		"    println(u16(65535))",
		"    println(u32(4294967295))",
		"    let mut wide: UInt64 = u64(9223372036854775807)",
		"    wide = wide + u64(1)",
		"    println(wide)",
		"    println(i < 3)",
		"    let mut j: Int = 0",
		"    while j < 5 {",
		"        j = j + 1",
		"        if j == 2 {",
		"            continue",
		"        }",
		"        if j == 4 {",
		"            break",
		"        }",
		"        println(j)",
		"    }",
		"    return nil",
		"}",
	}, "\n")
	p, c := testProgram(t, source)
	called := false
	previous := nativeExecCommand
	t.Cleanup(func() { nativeExecCommand = previous })
	nativeExecCommand = func(name string, args ...string) *exec.Cmd {
		called = true
		return exec.Command(name, args...)
	}
	data, err := BuildDirectPE(p, c, NativeTarget{OS: "windows", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("dynamic direct PE invoked an external toolchain")
	}
	image, err := pe.NewFile(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("Go PE parser rejected dynamic image: %v", err)
	}
	defer image.Close()
	if image.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || len(image.Sections) != 4 {
		t.Fatalf("unexpected dynamic PE machine/sections: %#x/%d", image.Machine, len(image.Sections))
	}
	opt, ok := image.OptionalHeader.(*pe.OptionalHeader64)
	if !ok || opt.AddressOfEntryPoint != peTextRVA || opt.DataDirectory[3].Size != 6*12 {
		t.Fatalf("dynamic PE header or unwind table is incomplete: %#v", image.OptionalHeader)
	}
	for i := 1; i < len(image.Sections); i++ {
		previous := image.Sections[i-1]
		minimumRVA := previous.VirtualAddress + peAlign(previous.VirtualSize, peSectionAlignment)
		if image.Sections[i].VirtualAddress < minimumRVA {
			t.Fatalf("dynamic PE section %s overlaps %s: rva=%#x, minimum=%#x", image.Sections[i].Name, previous.Name, image.Sections[i].VirtualAddress, minimumRVA)
		}
	}
	pdata, err := image.Sections[3].Data()
	if err != nil || len(pdata) < 6*24 {
		t.Fatalf("dynamic PE unwind records are truncated: err=%v bytes=%d", err, len(pdata))
	}
	sawLargeFrame := false
	for i := 0; i < 6; i++ {
		begin := binary.LittleEndian.Uint32(pdata[i*12:])
		end := binary.LittleEndian.Uint32(pdata[i*12+4:])
		unwind := binary.LittleEndian.Uint32(pdata[i*12+8:])
		if begin >= end || unwind < image.Sections[3].VirtualAddress || unwind >= image.Sections[3].VirtualAddress+uint32(len(pdata)) {
			t.Fatalf("invalid dynamic PE RUNTIME_FUNCTION[%d]: begin=%#x end=%#x unwind=%#x", i, begin, end, unwind)
		}
		unwindOffset := int(unwind - image.Sections[3].VirtualAddress)
		info := pdata[unwindOffset:]
		if len(info) < 12 || info[0] != 1 || info[1] != 11 || info[3] != 0x50 || (info[2] != 3 && info[2] != 4) {
			t.Fatalf("invalid dynamic PE UNWIND_INFO[%d]: %x", i, info)
		}
		if info[5]&0x0f == 2 { // UWOP_ALLOC_SMALL
			if info[2] != 3 || info[4] != 11 || info[6] != 4 || info[7] != 3 || info[8] != 1 || info[9] != 0x50 {
				t.Fatalf("invalid small-frame unwind codes[%d]: %x", i, info)
			}
		} else if info[5]&0x0f == 1 { // UWOP_ALLOC_LARGE, OpInfo 0
			if info[2] != 4 || info[5]>>4 != 0 || info[4] != 11 || info[8] != 4 || info[9] != 3 || info[10] != 1 || info[11] != 0x50 {
				t.Fatalf("invalid large-frame unwind codes[%d]: %x", i, info)
			}
			if binary.LittleEndian.Uint16(info[6:8]) <= 16 {
				t.Fatalf("large-frame unwind code[%d] encodes no allocation above 128 bytes: %x", i, info)
			}
			sawLargeFrame = true
		} else {
			t.Fatalf("unsupported Win64 stack allocation opcode in unwind codes[%d]: %x", i, info)
		}
	}
	if !sawLargeFrame {
		t.Fatal("large-frame unwind encoding was not exercised")
	}
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return
	}
	path := filepath.Join(t.TempDir(), "dynamic-program.exe")
	if err := os.WriteFile(path, data, 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(path).CombinedOutput()
	if err != nil {
		t.Fatalf("dynamic direct PE failed to run: %v; output: %q", err, out)
	}
	want := "runtime string\nupdated string\nstart\n3210\n4321\n5432\n123\n12\n1\n255\n65535\n4294967295\n9223372036854775808\nfalse\n1\n3\n"
	if string(out) != want {
		t.Fatalf("dynamic direct PE output %q, want %q", out, want)
	}
}

func TestDirectPELargeStaticOutputKeepsSectionsDistinct(t *testing.T) {
	want := strings.Repeat("x", 8192) + "\n"
	p, c := testProgram(t, fmt.Sprintf("println(%q)\n", strings.TrimSuffix(want, "\n")))
	data, err := BuildDirectPE(p, c, NativeTarget{OS: "windows", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	image, err := pe.NewFile(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer image.Close()
	if image.Sections[2].VirtualAddress < image.Sections[1].VirtualAddress+peAlign(image.Sections[1].VirtualSize, peSectionAlignment) {
		t.Fatal("import section overlaps output data")
	}
	if runtime.GOOS == "windows" && runtime.GOARCH == "amd64" {
		path := filepath.Join(t.TempDir(), "large-output.exe")
		if err := os.WriteFile(path, data, 0o755); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(path).Output()
		if err != nil || string(out) != want {
			t.Fatalf("large direct PE output failed: err=%v bytes=%d", err, len(out))
		}
	}
}

func TestDirectPEWallClockLimitMatchesInterpreter(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("PE-direct wall-clock execution requires native Windows amd64")
	}

	t.Run("static output honors an expired limit", func(t *testing.T) {
		limits := DefaultLimits()
		limits.MaxWallTimeMS = -1
		interpreted, diagnostic, native, stderr, status := runDirectPEBuiltinOutcome(t, `println("after")`, limits)
		if diagnostic == nil || diagnostic.Category != CatResource || diagnostic.Message != "wall-clock execution limit exceeded" || interpreted != "" {
			t.Fatalf("interpreter outcome = output %q, diagnostic %#v", interpreted, diagnostic)
		}
		if native != "" || strings.ReplaceAll(stderr, "\r\n", "\n") != "kryndel: wall-clock execution limit exceeded\n" || status != 1 {
			t.Fatalf("PE static outcome = stdout %q stderr %q status %d", native, stderr, status)
		}
	})

	t.Run("dynamic loop stops at the deadline", func(t *testing.T) {
		const source = `fn next(value: Int) -> Int { return value + 1 }
fn main() -> Nil {
    print("before:")
    let mut index: Int = 0
    while index < 50000000 {
        index = next(index)
    }
    println(index)
    return nil
}`
		limits := DefaultLimits()
		limits.MaxWallTimeMS = 100
		interpreted, diagnostic, native, stderr, status := runDirectPEBuiltinOutcome(t, source, limits)
		if diagnostic == nil || diagnostic.Category != CatResource || diagnostic.Message != "wall-clock execution limit exceeded" || interpreted != "before:" {
			t.Fatalf("interpreter outcome = output %q, diagnostic %#v", interpreted, diagnostic)
		}
		if native != "before:" || strings.ReplaceAll(stderr, "\r\n", "\n") != "kryndel: wall-clock execution limit exceeded\n" || status != 1 {
			t.Fatalf("PE dynamic outcome = stdout %q stderr %q status %d", native, stderr, status)
		}
	})
}
