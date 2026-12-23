package kry

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func TestDirectELFEmitsRunnableMachineCodeForStaticOutput(t *testing.T) {
	p, c := testProgram(t, `let prefix: String = "direct "
println(prefix + str(40 + 2))
`)
	data, err := BuildDirectELF(p, c, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < elfCodeOffset || string(data[:4]) != "\x7fELF" {
		t.Fatal("direct backend did not emit ELF64 bytes")
	}
	if _, err := InspectNative(data); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return
	}
	path := filepath.Join(t.TempDir(), "direct-program")
	if err := os.WriteFile(path, data, 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(path).Output()
	if err != nil {
		t.Fatalf("direct ELF failed to execute: %v", err)
	}
	if string(out) != "direct 42\n" {
		t.Fatalf("unexpected direct ELF output %q", out)
	}
}

func TestDirectStaticOutputConsumesTypedKIR(t *testing.T) {
	p, c := testProgram(t, `let prefix: String = "typed "
println(prefix + str(40 + 2))
`)
	kir, err := EmitKIR(p, c, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	mir, err := DecodeMIR(kir, c.Env.Lim)
	if err != nil {
		t.Fatal(err)
	}
	if mir.hasSourceContext {
		t.Fatal("decoded MIR unexpectedly retained source context")
	}
	output, err := directStaticKIROutput(mir, c.Env.Lim.MaxOutputBytes)
	if err != nil {
		t.Fatal(err)
	}
	if string(output) != "typed 42\n" {
		t.Fatalf("KIR static output = %q", output)
	}
}

func TestDirectELFStaticLoweringRequiresAnEntryPoint(t *testing.T) {
	program, checker := testProgram(t, "fn helper() -> Int { return 42 }")
	encoded, err := EmitKIR(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	mir, err := DecodeMIR(encoded, checker.Env.Lim)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := buildDirectELFFromMIR(mir); err == nil {
		t.Fatal("direct ELF lowering accepted a program with no top-level statements or main function")
	}
}

func TestDirectELFStaticAndDynamicLoweringUsesDecodedMIR(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   string
		static bool
	}{
		{
			name:   "static output",
			source: "let prefix: String = \"typed \"\nprintln(prefix + str(40 + 2))\n",
			want:   "typed 42\n",
			static: true,
		},
		{
			name: "dynamic control flow",
			source: `let mut index: Int = 0
while index < 2 {
    println(index)
    index = index + 1
}
`,
			want: "0\n1\n",
		},
		{
			name: "struct values and array for loop",
			source: `struct Pair {
    left: Int,
    right: Int,
}
fn make_pair() -> Pair { return Pair{left: 20, right: 22} }
fn sum(values: Array[Int]) -> Int {
    let mut total: Int = 0
    for value in array_indices(values) { total = total + value }
    return total
}
fn main() -> Nil {
    let pair: Pair = make_pair()
    println(pair.left + pair.right + sum([1, 2, 3, 4]))
    return nil
}
`,
			want: "48\n",
		},
		{
			name: "empty map insertion lookup and removal",
			source: `fn main() -> Nil {
    let empty: Map[String, String] = {}
    assert_eq(map_contains_key(empty, "a"), false)
    let values: Map[String, String] = map_insert(empty, "a", "one")
    let changed: Map[String, String] = map_insert(values, "b", "two")
    let replaced: Map[String, String] = map_insert(changed, "a", "uno")
    let removed: Map[String, String] = map_remove(replaced, "b")
    println(unwrap_or(map_get(removed, "a"), "missing"))
    println(unwrap_or(map_get(removed, "b"), "gone"))
    return nil
}
`,
			want: "uno\ngone\n",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			program, checker := testProgram(t, test.source)
			compiled, err := CompileMIR(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := compiled.MarshalKIR()
			if err != nil {
				t.Fatal(err)
			}
			mir, err := DecodeMIR(encoded, checker.Env.Lim)
			if err != nil {
				t.Fatal(err)
			}
			if mir.hasSourceContext {
				t.Fatal("decoded MIR unexpectedly retained source context")
			}
			image, err := buildDirectELFFromMIR(mir)
			if err != nil {
				t.Fatalf("direct ELF MIR lowering failed: %v", err)
			}
			if _, err := InspectNative(image); err != nil {
				t.Fatalf("direct ELF output is invalid: %v", err)
			}
			if test.static && !bytes.Equal(image, emitELF64WriteExit([]byte(test.want))) {
				t.Fatal("static ELF path did not emit the output directly from decoded MIR")
			}
			if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
				return
			}
			path := filepath.Join(t.TempDir(), "decoded-mir-program")
			if err := os.WriteFile(path, image, 0o755); err != nil {
				t.Fatal(err)
			}
			output, err := exec.Command(path).CombinedOutput()
			if err != nil {
				t.Fatalf("decoded MIR ELF failed to execute: %v; output=%q", err, output)
			}
			if string(output) != test.want {
				t.Fatalf("decoded MIR ELF output = %q, want %q", output, test.want)
			}
		})
	}
}

func TestDirectELFRejectsDynamicConstructs(t *testing.T) {
	p, c := testProgram(t, "let value = http_request(\"GET\", \"http://localhost\", \"\")\n")
	if _, err := BuildDirectELF(p, c, NativeTarget{OS: "linux", Arch: "amd64"}); err == nil || !strings.Contains(err.Error(), `builtin "http_request" is not listed as supported by the elf-direct backend`) {
		t.Fatalf("expected direct backend subset diagnostic, got %v", err)
	}
}

func TestDirectELFLowersAssignmentsAndControlFlow(t *testing.T) {
	p, c := testProgram(t, `
let mut index: Int = 0
let message: String = "loop"
while index < 3 {
    println(message)
    println(index)
    index = index + 1
}

if index == 3 {
    println("done")
} else {
    println("wrong")
}
println("after")
`)
	data, err := BuildDirectELF(p, c, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := InspectNative(data); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return
	}
	path := filepath.Join(t.TempDir(), "control-flow-program")
	if err := os.WriteFile(path, data, 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(path).Output()
	if err != nil {
		t.Fatalf("dynamic direct ELF failed to execute: %v", err)
	}
	if string(out) != "loop\n0\nloop\n1\nloop\n2\ndone\nafter\n" {
		t.Fatalf("unexpected dynamic direct ELF output %q", out)
	}
}

func TestDirectELFUnsignedShiftOutOfRangeExitsWithFailure(t *testing.T) {
	p, c := testProgram(t, "let count: Int = 8\nprintln(u8(1) << count)\n")
	data, err := BuildDirectELF(p, c, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return
	}
	path := filepath.Join(t.TempDir(), "invalid-shift")
	if err := os.WriteFile(path, data, 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(path).CombinedOutput()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 || len(out) != 0 {
		t.Fatalf("out-of-range shift result: err=%v output=%q", err, out)
	}
}

func TestDirectELFReadTextRejectsSymlinkFinalComponent(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("direct ELF filesystem runtime requires linux-amd64")
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "target.txt")
	link := filepath.Join(dir, "link.txt")
	if err := os.WriteFile(target, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	source := "fn main() -> Nil {\n" +
		"    let original: Result[String, String] = fs_read_text(" + strconv.Quote(target) + ")\n" +
		"    println(is_err(original))\n" +
		"    let linked: Result[String, String] = fs_read_text(" + strconv.Quote(link) + ")\n" +
		"    println(is_err(linked))\n" +
		"}\n"
	p, c := testProgram(t, source)
	data, err := BuildDirectELF(p, c, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "symlink-check")
	if err := os.WriteFile(path, data, 0o700); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(path).CombinedOutput()
	if err != nil || string(out) != "false\ntrue\n" {
		t.Fatalf("direct ELF fs_read_text followed final symlink: err=%v output=%q", err, out)
	}
}

func TestDirectELFLowersImmutableArrayRuntime(t *testing.T) {
	p, c := testProgram(t, `
fn make_values(start: Int, count: Int) -> Array[Int] {
    let mut values: Array[Int] = []
    let mut index: Int = 0
    while index < count {
        values = array_push(values, start + index)
        index = index + 1
    }
    return values
}
fn main() -> Nil {
    let left: Array[Int] = [10, 20]
    let right: Array[Int] = [30]
    let joined: Array[Int] = left + right
    println(len(joined))
    println(joined[1])
    println(array_push(joined, 40)[3])
    println(make_values(5, 3)[2])
    return nil
}
`)
	data, err := BuildDirectELF(p, c, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := InspectNative(data); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return
	}
	path := filepath.Join(t.TempDir(), "array-runtime-program")
	if err := os.WriteFile(path, data, 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(path).Output()
	if err != nil {
		t.Fatalf("array runtime direct ELF failed to execute: %v", err)
	}
	if string(out) != "3\n20\n40\n7\n" {
		t.Fatalf("unexpected array runtime output %q", out)
	}
}

func TestDirectELFLowersTopLevelArrayRuntime(t *testing.T) {
	p, c := testProgram(t, `
let values: Array[Int] = [1, 2]
println(len(values))
println(values[0])
`)
	assertKIRDirectSubsetUnsupported(t, p, c, `does not lower values of type "Array[Int]"`)
	data, err := BuildDirectELF(p, c, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return
	}
	path := filepath.Join(t.TempDir(), "top-level-array-program")
	if err := os.WriteFile(path, data, 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(path).Output()
	if err != nil {
		t.Fatalf("top-level array direct ELF failed to execute: %v", err)
	}
	if string(out) != "2\n1\n" {
		t.Fatalf("unexpected top-level array output %q", out)
	}
}

func TestDirectELFLowersOptionAndResultRuntime(t *testing.T) {
	p, c := testProgram(t, `
let empty: Option[Int] = none()
let present: Option[Int] = some(41)
println(is_none(empty))
println(is_some(present))
println(unwrap_or(empty, 7))
println(unwrap_or(present, 7))
let success: Result[Int, String] = ok(42)
let failure: Result[Int, String] = err("bad")
println(is_ok(success))
println(is_err(failure))
println(result_unwrap(success))
println(unwrap_or(result_error(failure), "fallback"))
println(unwrap_or(array_get([7, 8], 4), 99))
`)
	assertKIRDirectSubsetUnsupported(t, p, c, `does not lower builtin or function call "none"`)
	data, err := BuildDirectELF(p, c, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return
	}
	path := filepath.Join(t.TempDir(), "option-result-program")
	if err := os.WriteFile(path, data, 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(path).Output()
	if err != nil {
		t.Fatalf("option/result direct ELF failed to execute: %v", err)
	}
	if string(out) != "true\ntrue\n7\n41\ntrue\ntrue\n42\nbad\n99\n" {
		t.Fatalf("unexpected option/result output %q", out)
	}
}

func assertKIRDirectSubsetUnsupported(t *testing.T, program *Program, checker *Checker, wantMessage string) {
	t.Helper()
	kirBytes, err := EmitKIR(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	mir, err := DecodeMIR(kirBytes, checker.Env.Lim)
	if err != nil {
		t.Fatal(err)
	}
	err = validateKIRDirectELFSubset(mir)
	if !errors.Is(err, errKIRSubsetUnsupported) || !strings.Contains(err.Error(), wantMessage) {
		t.Fatalf("direct KIR preflight error = %v, want unsupported sentinel containing %q", err, wantMessage)
	}
}

func TestRuntimeReceivesExplicitProgramArguments(t *testing.T) {
	p, c := testProgram(t, `let args: Array[String] = process_args()
assert_eq(args[0], "input.kir")
assert_eq(args[1], "output")
`)
	r, d := NewRuntimeWithArgs(p, c, DefaultLimits(), Sandbox{}, []string{"input.kir", "output"})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("process_args failed: %s", d.Message)
	}
}
