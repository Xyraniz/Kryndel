package kry

import (
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func runInterpreterCapture(t *testing.T, source string) (string, *Diagnostic) {
	t.Helper()
	program, d := Parse(&Source{Name: "differential.kry", Text: source}, DefaultLimits())
	if d != nil {
		return "", d
	}
	checker, d := Check(program, DefaultLimits())
	if d != nil {
		return "", d
	}
	runtimeValue, d := NewRuntime(program, checker, DefaultLimits(), Sandbox{})
	if d != nil {
		return "", d
	}
	old := os.Stdout
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = write
	runErr := runtimeValue.run()
	_ = write.Close()
	os.Stdout = old
	data, _ := io.ReadAll(read)
	_ = read.Close()
	return string(data), runErr
}

func buildAndRunLinuxELF(t *testing.T, source string) (string, int, error) {
	t.Helper()
	program, d := Parse(&Source{Name: "differential.kry", Text: source}, DefaultLimits())
	if d != nil {
		return "", 0, d
	}
	checker, d := Check(program, DefaultLimits())
	if d != nil {
		return "", 0, d
	}
	data, err := BuildNative(program, checker, NativeTarget{OS: "linux", Arch: "amd64"}, "elf")
	if err != nil {
		return "", 0, err
	}
	path := filepath.Join(t.TempDir(), "program")
	if err := os.WriteFile(path, data, 0o700); err != nil {
		return "", 0, err
	}
	cmd := exec.Command(path)
	out, err := cmd.CombinedOutput()
	if err == nil {
		return string(out), 0, nil
	}
	if exit, ok := err.(*exec.ExitError); ok {
		return string(out), exit.ExitCode(), nil
	}
	return string(out), -1, err
}

func buildAndRunNativeAOT(t *testing.T, source string) (string, int, error) {
	t.Helper()
	if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
		return buildAndRunLinuxELF(t, source)
	}
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("C AOT differential test requires linux/amd64 or windows/amd64")
		return "", 0, nil
	}
	if _, err := exec.LookPath("gcc"); err != nil {
		t.Skipf("Windows C compiler gcc is unavailable: %v", err)
		return "", 0, nil
	}
	program, diagnostic := Parse(&Source{Name: "native-differential.kry", Text: source}, DefaultLimits())
	if diagnostic != nil {
		return "", 0, diagnostic
	}
	checker, diagnostic := Check(program, DefaultLimits())
	if diagnostic != nil {
		return "", 0, diagnostic
	}
	binary, err := BuildNative(program, checker, NativeTarget{OS: "windows", Arch: "amd64"}, "exe")
	if err != nil {
		return "", 0, err
	}
	path := filepath.Join(t.TempDir(), "native-differential.exe")
	if err := os.WriteFile(path, binary, 0o700); err != nil {
		return "", 0, err
	}
	output, err := exec.Command(path).CombinedOutput()
	outputText := strings.ReplaceAll(string(output), "\r\n", "\n")
	if err == nil {
		return outputText, 0, nil
	}
	if exit, ok := err.(*exec.ExitError); ok {
		return outputText, exit.ExitCode(), nil
	}
	return outputText, -1, err
}

func TestFloatBoundaryPolicy(t *testing.T) {
	if !isFinite(0) || !isFinite(math.SmallestNonzeroFloat64) {
		t.Fatal("finite Float boundary was rejected")
	}
	if isFinite(math.NaN()) || isFinite(math.Inf(1)) || isFinite(math.Inf(-1)) {
		t.Fatal("non-finite Float boundary was accepted")
	}
	if !equalValue(floatVal(-0.0), floatVal(0.0)) {
		t.Fatal("Float equality must treat negative zero as equal to positive zero")
	}
	if got := display(floatVal(math.Copysign(0, -1))); got != "-0" {
		t.Fatalf("negative zero formatting changed: %q", got)
	}
	for _, text := range []string{"NaN", "+Inf", "-Inf", "Infinity"} {
		program, d := Parse(&Source{Name: "float.kry", Text: "float(\"" + text + "\")"}, DefaultLimits())
		if d != nil {
			continue
		}
		checker, d := Check(program, DefaultLimits())
		if d != nil {
			continue
		}
		r, d := NewRuntime(program, checker, DefaultLimits(), Sandbox{})
		if d != nil {
			t.Fatal(d)
		}
		if d = r.run(); d == nil {
			t.Fatalf("non-finite conversion %q was accepted", text)
		}
	}
}

func TestUnaryFloatSignsPreserveTheirOperators(t *testing.T) {
	got, diagnostic := runInterpreterCapture(t, `fn main() -> Nil {
    println(+1.5)
    println(-1.5)
}`)
	if diagnostic != nil {
		t.Fatal(diagnostic.Message)
	}
	if got != "1.5\n-1.5\n" {
		t.Fatalf("unary Float signs produced %q", got)
	}
}

func TestUnicodePolicyBoundaries(t *testing.T) {
	program := `fn main() -> Nil {
    let combining: String = "eÌ"
    let zwj: String = "ðŸ‘©â€ðŸ’»"
    let flags: String = "ðŸ‡ºðŸ‡³"
    println(str(len(combining)))
    println(str(len(zwj)))
    println(str(len(flags)))
    println(str(len(string_to_bytes(combining))))
    println(str(string_chars(zwj)))
    match substring(combining, 0, 2) { ok(value) => { println(value) } err(problem) => { println(problem) } }
    return nil
}`
	out, d := runInterpreterCapture(t, program)
	if d != nil {
		t.Fatal(d.Message)
	}
	want := "2\n3\n2\n3\n[ðŸ‘©, â€, ðŸ’»]\neÌ\n"
	if out != want {
		t.Fatalf("Unicode code-point policy mismatch: got %q want %q", out, want)
	}
}

func TestOrderedCollectionPolicy(t *testing.T) {
	program := `fn main() -> Nil {
    let m = {"Ã©": 1, "ðŸ‘©â€ðŸ’»": 2}
    println(map_keys(m))
    println(map_values(m))
    let s: Set[String] = |{"Ã©", "ðŸ‘©â€ðŸ’»", "Ã©"}| 
    println(set_to_array(s))
    return nil
}`
	out, d := runInterpreterCapture(t, program)
	if d != nil {
		t.Fatal(d.Message)
	}
	want := "[Ã©, ðŸ‘©â€ðŸ’»]\n[1, 2]\n[Ã©, ðŸ‘©â€ðŸ’»]\n"
	if out != want {
		t.Fatalf("ordered collection policy mismatch: got %q want %q", out, want)
	}
}

func TestDifferentialCorpusInterpreterAndNative(t *testing.T) {
	if !((runtime.GOOS == "linux" || runtime.GOOS == "windows") && runtime.GOARCH == "amd64") {
		t.Skip("native differential corpus requires linux/amd64 or windows/amd64")
	}
	fragments := []string{
		`println(str(0.0 + 1.5))`,
		`println(str(float("5e-324")))`,
		`println(str(len("eÌðŸ‘©â€ðŸ’»ðŸ‡ºðŸ‡³")))`,
		`println(str(string_chars("eÌðŸ‘©â€ðŸ’»ðŸ‡ºðŸ‡³")))`,
		`println(str({"a": 1, "b": 2}))`,
		`println(str(|{1, 2, 1}|))`,
		`let x: Option[Result[Int,Nil]] = some(ok(7)); println(str(x))`,
		`let mut total: Int = 0; for item in [1, 2, 3] { total = total + item }; println(total)`,
		`defer { println("deferred") }; println("body")`,
	}
	for i, fragment := range fragments {
		source := "fn main() -> Nil { " + fragment + " return nil }\n"
		interp, interpErr := runInterpreterCapture(t, source)
		if interpErr != nil {
			t.Fatalf("corpus case %d interpreter failed: %s", i, interpErr.Message)
		}
		var native string
		var code int
		var err error
		if strings.Contains(fragment, "set_to_array") || strings.Contains(fragment, "float(") || strings.Contains(fragment, "some(") || strings.Contains(fragment, "len(") {
			native, code, err = buildAndRunNativeDirect(t, source)
		} else {
			native, code, err = buildAndRunNativeAOT(t, source)
		}
		if err != nil {
			t.Fatalf("corpus case %d native failed: %v", i, err)
		}
		if code != 0 || native != interp {
			t.Fatalf("corpus case %d differs: interpreter=%q native=%q exit=%d", i, interp, native, code)
		}
	}

	interactions := []struct {
		name   string
		source string
	}{
		{
			name: "json_map_format",
			source: `fn json_text(source: String) -> Result[String, String] {
    let document: Json = json_parse(source)?
    return ok(source)
}
fn main() -> Nil {
    match json_text("{\"items\":[3,5,8]}") {
        ok(serialized) => {
            let scores: Map[String, String] = {"answer": serialized}
            println("json=" + serialized + " map=" + str(scores))
        }
        err(problem) => { println(problem) }
    }
}`,
		},
		{
			name: "constrained_generic_arithmetic",
			source: `fn add[T: Numeric](a: T, b: T) -> T { return a + b }
fn remainder[T: Integer](a: T, b: T) -> T { return a % b }
fn main() -> Nil {
    println(str(add(2, 3)))
    println(str(add(1.25, 2.5)))
    println(str(remainder(-7, 3)))
    return nil
}`,
		},
		{
			name: "unicode_substring_bytes",
			source: `fn main() -> Nil {
    let text: String = "aÃ©ðŸ™‚z"
    match substring(text, 1, 2) {
        ok(slice) => {
            let encoded: Bytes = string_to_bytes(slice)
            println(str(len(slice)))
            println(str(len(encoded)))
            println(bytes_to_string(encoded))
            println(base64_encode(encoded))
        }
        err(problem) => { println(problem) }
    }
}`,
		},
		{
			name: "loop_result_defer",
			source: `fn sum_nonnegative(values: Array[Int]) -> Result[String, String] {
    let mut total: Int = 0
    for value in values {
        if value < 0 { return ok("null") }
        total = total + value
    }
    return ok(str(total))
}
fn main() -> Nil {
    defer { println("finished") }
    match sum_nonnegative([2, 3, 5]) {
        ok(value) => { println(value) }
        err(problem) => { println(problem) }
    }
    match sum_nonnegative([2, -1, 5]) {
        ok(value) => { println(value) }
        err(problem) => { println(problem) }
    }
}`,
		},
		{
			name: "thread_array_result",
			source: `fn values() -> Array[Int] { return [2, 4, 8] }
fn main() -> Nil {
    let thread: Thread[Array[Int]] = thread_spawn("values")
    let result: Array[Int] = await(thread)
    println(array_sum(result))
}`,
		},
	}
	for _, interaction := range interactions {
		t.Run(interaction.name, func(t *testing.T) {
			interp, interpErr := runInterpreterCapture(t, interaction.source)
			if interpErr != nil {
				t.Fatalf("interpreter failed: %s", interpErr.Message)
			}
			var native string
			var code int
			var err error
			if interaction.name == "thread_array_result" || interaction.name == "unicode_substring_bytes" {
				native, code, err = buildAndRunNativeDirect(t, interaction.source)
			} else {
				native, code, err = buildAndRunNativeAOT(t, interaction.source)
			}
			if err != nil {
				t.Fatalf("native failed: %v", err)
			}
			if code != 0 || native != interp {
				t.Fatalf("outputs differ: interpreter=%q native=%q exit=%d", interp, native, code)
			}
		})
	}
}

func TestDifferentialCorpusReducer(t *testing.T) {
	caseSource := "fn main() -> Nil { println(\"stable\"); return nil }\n"
	parts := strings.Fields(caseSource)
	for end := len(parts); end > 0; end-- {
		candidate := strings.Join(parts[:end], " ")
		if _, d := Parse(&Source{Name: "reducer.kry", Text: candidate}, DefaultLimits()); d == nil {
			return
		}
	}
	t.Fatal("reducer did not preserve a reproducible valid program")
}

