package kry

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

const optionResultConformanceSourceName = "option_result_conformance.kry"

type optionResultObservedOutcome struct {
	stdout     string
	stderr     string
	exitStatus int
	diagnostic *Diagnostic
}

type optionResultConformanceCase struct {
	name       string
	statement  string
	wantOutput string
}

var optionResultCommonCases = []optionResultConformanceCase{
	{name: "some construction and predicate", statement: `let present: Option[Int] = some(42); println(is_some(present))`, wantOutput: "true\n"},
	{name: "none construction and predicate", statement: `let empty: Option[Int] = none(); println(is_none(empty))`, wantOutput: "true\n"},
	{name: "ok construction and predicate", statement: `let success: Result[Int, String] = ok(42); println(is_ok(success))`, wantOutput: "true\n"},
	{name: "err construction and predicate", statement: `let failure: Result[Int, String] = err("bad"); println(is_err(failure))`, wantOutput: "true\n"},
	{name: "is_some false branch", statement: `let emptyFalse: Option[Int] = none(); println(is_some(emptyFalse))`, wantOutput: "false\n"},
	{name: "is_none false branch", statement: `let presentFalse: Option[Int] = some(42); println(is_none(presentFalse))`, wantOutput: "false\n"},
	{name: "is_ok false branch", statement: `let failureFalse: Result[Int, String] = err("bad"); println(is_ok(failureFalse))`, wantOutput: "false\n"},
	{name: "is_err false branch", statement: `let successFalse: Result[Int, String] = ok(42); println(is_err(successFalse))`, wantOutput: "false\n"},
	{name: "unwrap_or present", statement: `let fallbackPresent: Option[Int] = some(42); println(unwrap_or(fallbackPresent, 7))`, wantOutput: "42\n"},
	{name: "unwrap_or empty", statement: `let fallbackEmpty: Option[Int] = none(); println(unwrap_or(fallbackEmpty, 7))`, wantOutput: "7\n"},
}

var optionResultDirectOnlyCases = []optionResultConformanceCase{
	{name: "result_error on success", statement: `let resultErrorSuccess: Result[Int, String] = ok(42); println(is_none(result_error(resultErrorSuccess)))`, wantOutput: "true\n"},
	{name: "result_error on error", statement: `let resultErrorFailure: Result[Int, String] = err("bad"); println(unwrap_or(result_error(resultErrorFailure), "no error"))`, wantOutput: "bad\n"},
	{name: "result_unwrap success", statement: `let resultUnwrapSuccess: Result[Int, String] = ok(42); println(result_unwrap(resultUnwrapSuccess))`, wantOutput: "42\n"},
}

func TestOptionResultBuiltinDifferentialConformance(t *testing.T) {
	commonSource := optionResultConformanceProgram(optionResultCommonCases, "")
	commonWant := optionResultExpectedOutput(optionResultCommonCases)
	commonInterpreter := runOptionResultInterpreter(t, commonSource)
	assertOptionResultOutcome(t, "interpreter common family", commonInterpreter, optionResultObservedOutcome{
		stdout: commonWant,
	})
	assertOptionResultCaseOutputs(t, "interpreter", optionResultCommonCases, commonInterpreter.stdout)

	if target, format, targetName, ok := nativeHostCAOTTarget(); ok {
		t.Run("C AOT retired Option/Result accessors", func(t *testing.T) {
			for _, builtin := range []string{"is_some", "is_none", "is_ok", "is_err", "unwrap_or"} {
				if status := optionResultBuiltinStatus(builtin, targetName, "c_aot"); status != "unsupported" {
					t.Fatalf("retired Option/Result builtin %q has C AOT status %q on %s", builtin, status, targetName)
				}
				source := optionResultUnsupportedProgram(builtin)
				program, checker := parseCheckOptionResult(t, source)
				_, err := BuildNative(program, checker, target, format)
				want := fmt.Sprintf("builtin %q is not listed as supported by the %s backend for %s-%s; use the interpreter for this feature", builtin, format, target.OS, target.Arch)
				if err == nil || err.Error() != want {
					t.Errorf("retired %s must be rejected before C codegen: got %v, want %q", builtin, err, want)
				}
			}
		})

		t.Run("C AOT rejects unsupported Result extractors", func(t *testing.T) {
			for _, builtin := range []string{"result_error", "result_unwrap"} {
				if status := optionResultBuiltinStatus(builtin, targetName, "c_aot"); status != "unsupported" {
					t.Fatalf("expected %s C AOT capability to be unsupported on %s, got %q", builtin, targetName, status)
				}
				source := optionResultUnsupportedProgram(builtin)
				program, checker := parseCheckOptionResult(t, source)
				_, err := BuildNative(program, checker, target, format)
				want := fmt.Sprintf("builtin %q is not listed as supported by the %s backend for %s-%s; use the interpreter for this feature", builtin, format, target.OS, target.Arch)
				if err == nil || err.Error() != want {
					t.Errorf("unsupported %s must be rejected with its precise preflight diagnostic: got %v, want %q", builtin, err, want)
				}
			}
		})
	}

	if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
		t.Run("ELF-direct common and extended family", func(t *testing.T) {
			allCases := append(append([]optionResultConformanceCase(nil), optionResultCommonCases...), optionResultDirectOnlyCases...)
			source := optionResultConformanceProgram(allCases, "")
			want := optionResultExpectedOutput(allCases)
			interpreter := runOptionResultInterpreter(t, source)
			assertOptionResultOutcome(t, "interpreter full successful family", interpreter, optionResultObservedOutcome{stdout: want})
			assertOptionResultCaseOutputs(t, "interpreter", allCases, interpreter.stdout)

			for _, builtin := range []string{"some", "none", "ok", "err", "is_some", "is_none", "is_ok", "is_err", "unwrap_or", "result_error", "result_unwrap"} {
				if status := optionResultBuiltinStatus(builtin, "linux-x64", "elf_direct"); status != "supported" {
					t.Fatalf("expected %s ELF-direct capability to be supported on Linux x64, got %q", builtin, status)
				}
			}
			native := buildAndRunOptionResultDirectELF(t, source)
			assertOptionResultOutcome(t, "ELF-direct full successful family", native, interpreter)
			assertOptionResultCaseOutputs(t, "ELF-direct", allCases, native.stdout)
		})

		t.Run("ELF-direct runtime diagnostic parity", func(t *testing.T) {
			failures := []struct {
				name       string
				errorType  string
				errorValue string
				message    string
			}{
				{name: "String", errorType: "String", errorValue: `"bad"`, message: "bad"},
				{name: "Int", errorType: "Int", errorValue: "-17", message: "-17"},
				{name: "Int minimum", errorType: "Int", errorValue: "-9223372036854775808", message: "-9223372036854775808"},
				{name: "UInt", errorType: "UInt64", errorValue: "u64(42)", message: "42"},
				{name: "Bool", errorType: "Bool", errorValue: "false", message: "false"},
				{name: "Bool true", errorType: "Bool", errorValue: "true", message: "true"},
			}
			for _, failure := range failures {
				t.Run(failure.name, func(t *testing.T) {
					source := optionResultFailureSource(failure.errorType, failure.errorValue)
					interpreter := runOptionResultInterpreter(t, source)
					wantDiagnostic := &Diagnostic{
						Code: "KRY004", Category: CatRuntime, Severity: "error",
						Source: optionResultConformanceSourceName, Line: 4, Column: 26,
						Message: "cannot unwrap error Result: " + failure.message,
						Stack:   []StackFrame{{Function: "main", Source: optionResultConformanceSourceName, Line: 1, Column: 1}},
					}
					assertOptionResultInterpreterDiagnostic(t, interpreter, wantDiagnostic)
					interpreter.stderr = interpreter.diagnostic.Format(false)
					interpreter.exitStatus = 1

					native := buildAndRunOptionResultDirectELF(t, source)
					assertOptionResultProcessOutcome(t, "ELF-direct result_unwrap "+failure.name, native, interpreter)
				})
			}

			t.Run("source location and stack inside function", func(t *testing.T) {
				source := `fn unwrap(value: Result[Int, Int]) -> Int {
    return result_unwrap(value)
}
fn main() -> Nil {
    let failure: Result[Int, Int] = err(-19)
    println("before")
    println(unwrap(failure))
    return nil
}`
				interpreter := runOptionResultInterpreter(t, source)
				wantDiagnostic := &Diagnostic{
					Code: "KRY004", Category: CatRuntime, Severity: "error",
					Source: optionResultConformanceSourceName, Line: 2, Column: 25,
					Message: "cannot unwrap error Result: -19",
					Stack: []StackFrame{
						{Function: "unwrap", Source: optionResultConformanceSourceName, Line: 7, Column: 19},
						{Function: "main", Source: optionResultConformanceSourceName, Line: 4, Column: 1},
					},
				}
				assertOptionResultInterpreterDiagnostic(t, interpreter, wantDiagnostic)
				interpreter.stderr = interpreter.diagnostic.Format(false)
				interpreter.exitStatus = 1

				native := buildAndRunOptionResultDirectELF(t, source)
				assertOptionResultProcessOutcome(t, "ELF-direct result_unwrap from function", native, interpreter)
			})

			t.Run("reject unsupported error payload", func(t *testing.T) {
				source := optionResultFailureSource("Array[Int]", "[1]")
				program, checker := parseCheckOptionResult(t, source)
				_, err := BuildDirectELF(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
				const want = "direct ELF backend cannot report result_unwrap error payload type Array[Int]; supported error payload types are String, Int, UInt, and Bool"
				if err == nil || err.Error() != want {
					t.Fatalf("unsupported error payload must be rejected explicitly: got %v, want %q", err, want)
				}
			})

			t.Run("multiple helper callsites preserve diagnostic stack", func(t *testing.T) {
				source := `fn unwrap(value: Result[Int, String]) -> Int {
    return result_unwrap(value)
}
fn main() -> Nil {
    let failure: Result[Int, String] = err("nested")
    println(unwrap(failure))
    println(unwrap(failure))
    return nil
}`
				interpreter := runOptionResultInterpreter(t, source)
				native := buildAndRunOptionResultDirectELF(t, source)
				assertOptionResultProcessOutcome(t, "ELF-direct repeated helper result_unwrap", native, interpreter)
			})
		})
	}
}

func optionResultFailureSource(errorType, errorValue string) string {
	return "fn main() -> Nil {\n" +
		"    let failure: Result[Int, " + errorType + "] = err(" + errorValue + ")\n" +
		"    println(\"before\")\n" +
		"    println(result_unwrap(failure))\n" +
		"    return nil\n" +
		"}\n"
}

func assertOptionResultInterpreterDiagnostic(t *testing.T, interpreter optionResultObservedOutcome, want *Diagnostic) {
	t.Helper()
	if interpreter.diagnostic == nil {
		t.Fatal("interpreter accepted result_unwrap on an error Result")
	}
	if !sameOptionResultDiagnostic(interpreter.diagnostic, want) {
		t.Fatalf("interpreter diagnostic changed:\n got: %#v\nwant: %#v", interpreter.diagnostic, want)
	}
}

func assertOptionResultProcessOutcome(t *testing.T, label string, got, want optionResultObservedOutcome) {
	t.Helper()
	if got.stdout != want.stdout || got.stderr != want.stderr || got.exitStatus != want.exitStatus {
		t.Errorf("%s diverged from interpreter:\n  stdout: got %q; want %q\n  stderr: got %q; want %q\n  exit status: got %d; want %d", label, got.stdout, want.stdout, got.stderr, want.stderr, got.exitStatus, want.exitStatus)
	}
	if got.diagnostic != nil {
		t.Errorf("%s unexpectedly reported an in-process Diagnostic from a native executable: %#v", label, got.diagnostic)
	}
}

func optionResultConformanceProgram(cases []optionResultConformanceCase, suffix string) string {
	statements := make([]string, 0, len(cases)+1)
	for _, testCase := range cases {
		statements = append(statements, "    "+testCase.statement)
	}
	if suffix != "" {
		statements = append(statements, "    "+suffix)
	}
	statements = append(statements, "    return nil")
	return "fn main() -> Nil {\n" + strings.Join(statements, "\n") + "\n}\n"
}

func optionResultProgram(statements []string, suffix string) string {
	cases := make([]optionResultConformanceCase, 0, len(statements))
	for i, statement := range statements {
		cases = append(cases, optionResultConformanceCase{name: fmt.Sprintf("statement %d", i), statement: statement})
	}
	return optionResultConformanceProgram(cases, suffix)
}

func optionResultUnsupportedProgram(builtin string) string {
	switch builtin {
	case "is_some", "is_none":
		return fmt.Sprintf("fn subject(value: Option[Int]) -> Bool { return %s(value) }\nfn main() -> Nil { return nil }\n", builtin)
	case "is_ok", "is_err":
		return fmt.Sprintf("fn subject(value: Result[Int, String]) -> Bool { return %s(value) }\nfn main() -> Nil { return nil }\n", builtin)
	case "unwrap_or":
		return "fn subject(value: Option[Int]) -> Int { return unwrap_or(value, 1) }\nfn main() -> Nil { return nil }\n"
	case "result_error":
		return "fn subject(value: Result[Int, String]) -> Option[String] { return result_error(value) }\nfn main() -> Nil { return nil }\n"
	case "result_unwrap":
		return "fn subject(value: Result[Int, String]) -> Int { return result_unwrap(value) }\nfn main() -> Nil { return nil }\n"
	default:
		panic("missing unsupported program for " + builtin)
	}
}

func optionResultExpectedOutput(cases []optionResultConformanceCase) string {
	var out strings.Builder
	for _, testCase := range cases {
		out.WriteString(testCase.wantOutput)
	}
	return out.String()
}

func assertOptionResultCaseOutputs(t *testing.T, backend string, cases []optionResultConformanceCase, output string) {
	t.Helper()
	lines := strings.SplitAfter(normalizeOptionResultNewlines(output), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	for i, testCase := range cases {
		t.Run(backend+"/"+testCase.name, func(t *testing.T) {
			if i >= len(lines) {
				t.Fatalf("missing output for case %q: got %q", testCase.name, output)
			}
			got := lines[i]
			if got != testCase.wantOutput {
				t.Errorf("case %q produced %q; want %q", testCase.name, got, testCase.wantOutput)
			}
		})
	}
	if len(lines) > len(cases) {
		t.Errorf("%s emitted %d unexpected output line(s): %q", backend, len(lines)-len(cases), lines[len(cases):])
	}
}

func optionResultBuiltinStatus(builtin, target, backend string) string {
	for _, row := range BuiltinCapabilityMatrix() {
		if row.Target != target || row.Builtin != builtin {
			continue
		}
		switch backend {
		case "c_aot":
			return row.CAOT
		case "elf_direct":
			return row.ELFDirect
		}
	}
	return ""
}

func parseCheckOptionResult(t *testing.T, source string, limits ...Limits) (*Program, *Checker) {
	t.Helper()
	limit := DefaultLimits()
	if len(limits) > 0 {
		limit = limits[0]
	}
	program, diagnostic := Parse(&Source{Name: optionResultConformanceSourceName, Text: source}, limit)
	if diagnostic != nil {
		t.Fatalf("parse failed: %s", diagnostic.Format(false))
	}
	checker, diagnostic := Check(program, limit)
	if diagnostic != nil {
		t.Fatalf("check failed: %s", diagnostic.Format(false))
	}
	return program, checker
}

func runOptionResultInterpreter(t *testing.T, source string, limits ...Limits) optionResultObservedOutcome {
	t.Helper()
	limit := DefaultLimits()
	if len(limits) > 0 {
		limit = limits[0]
	}
	program, checker := parseCheckOptionResult(t, source, limit)
	runtimeValue, diagnostic := NewRuntime(program, checker, limit, Sandbox{})
	if diagnostic != nil {
		t.Fatalf("runtime creation failed: %s", diagnostic.Format(false))
	}
	oldStdout, oldStderr := os.Stdout, os.Stderr
	stdoutRead, stdoutWrite, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stderrRead, stderrWrite, err := os.Pipe()
	if err != nil {
		_ = stdoutRead.Close()
		_ = stdoutWrite.Close()
		t.Fatal(err)
	}
	os.Stdout, os.Stderr = stdoutWrite, stderrWrite
	diagnostic = runtimeValue.run()
	_ = stdoutWrite.Close()
	_ = stderrWrite.Close()
	os.Stdout, os.Stderr = oldStdout, oldStderr
	stdout, stdoutErr := ioReadAllAndClose(stdoutRead)
	stderr, stderrErr := ioReadAllAndClose(stderrRead)
	if stdoutErr != nil {
		t.Fatal(stdoutErr)
	}
	if stderrErr != nil {
		t.Fatal(stderrErr)
	}
	outcome := optionResultObservedOutcome{stdout: normalizeOptionResultNewlines(stdout), stderr: normalizeOptionResultNewlines(stderr)}
	if diagnostic != nil {
		outcome.diagnostic = diagnostic
		outcome.exitStatus = 1
		// Runtime.run returns structured diagnostics; the CLI writes this stable
		// rendering to stderr after the call returns.
		outcome.stderr = normalizeOptionResultNewlines(diagnostic.Format(false))
	}
	return outcome
}

func ioReadAllAndClose(file *os.File) (string, error) {
	data, err := io.ReadAll(file)
	closeErr := file.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	return string(data), nil
}

func buildAndRunOptionResultNative(t *testing.T, source string, target NativeTarget, format string, limits ...Limits) optionResultObservedOutcome {
	t.Helper()
	program, checker := parseCheckOptionResult(t, source, limits...)
	data, err := BuildNative(program, checker, target, format)
	if err != nil {
		t.Fatalf("C AOT build failed: %v", err)
	}
	if format == "macho" {
		if info, err := InspectNative(data); err != nil || !strings.HasPrefix(info, "Mach-O\narchitecture: ") {
			t.Fatalf("Mach-O output inspection = %q, %v", info, err)
		}
	}
	extension := ""
	if target.OS == "windows" {
		extension = ".exe"
	}
	path := filepath.Join(t.TempDir(), "option-result"+extension)
	if err := os.WriteFile(path, data, 0o700); err != nil {
		t.Fatal(err)
	}
	return runOptionResultExecutable(t, path)
}

func buildAndRunOptionResultDirectELF(t *testing.T, source string) optionResultObservedOutcome {
	t.Helper()
	program, checker := parseCheckOptionResult(t, source)
	data, err := BuildDirectELF(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatalf("direct ELF build failed: %v", err)
	}
	path := filepath.Join(t.TempDir(), "option-result-elf")
	if err := os.WriteFile(path, data, 0o700); err != nil {
		t.Fatal(err)
	}
	return runOptionResultExecutable(t, path)
}

func runOptionResultExecutable(t *testing.T, path string) optionResultObservedOutcome {
	t.Helper()
	command := exec.Command(path)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	err := command.Run()
	outcome := optionResultObservedOutcome{
		stdout: normalizeOptionResultNewlines(stdout.String()),
		stderr: normalizeOptionResultNewlines(stderr.String()),
	}
	if err == nil {
		return outcome
	}
	var exitError *exec.ExitError
	if errors.As(err, &exitError) {
		outcome.exitStatus = exitError.ExitCode()
		return outcome
	}
	t.Fatalf("cannot run native artifact %q: %v", path, err)
	return outcome
}

func optionResultCompilerAvailable(target NativeTarget) bool {
	compiler, err := compilerFor(target)
	if err != nil {
		return false
	}
	_, err = exec.LookPath(compiler.program)
	return err == nil
}

func normalizeOptionResultNewlines(value string) string {
	return strings.ReplaceAll(value, "\r\n", "\n")
}

func sameOptionResultDiagnostic(got, want *Diagnostic) bool {
	if got == nil || want == nil {
		return got == want
	}
	return got.Code == want.Code && got.Category == want.Category && got.Severity == want.Severity && got.Source == want.Source && got.Line == want.Line && got.Column == want.Column && got.Message == want.Message && reflect.DeepEqual(got.Stack, want.Stack)
}

func assertOptionResultOutcome(t *testing.T, label string, got, want optionResultObservedOutcome) {
	t.Helper()
	if got.stdout != want.stdout || got.stderr != want.stderr || got.exitStatus != want.exitStatus || !sameOptionResultDiagnostic(got.diagnostic, want.diagnostic) {
		t.Errorf("%s diverged from the reference:\n  stdout: got %q; want %q\n  stderr: got %q; want %q\n  exit status: got %d; want %d\n  Diagnostic: got %#v; want %#v", label, got.stdout, want.stdout, got.stderr, want.stderr, got.exitStatus, want.exitStatus, got.diagnostic, want.diagnostic)
	}
}

func TestNativeRuntimeFailureParityFixture(t *testing.T) {
	const source = `print("before:")
let zero: Int = 0
let invalid: Int = 1 / zero
`
	interpreter := runOptionResultInterpreter(t, source)
	if interpreter.diagnostic == nil || interpreter.diagnostic.Category != CatRuntime || interpreter.diagnostic.Message != "division by zero" {
		t.Fatalf("unexpected interpreter failure: %#v", interpreter.diagnostic)
	}
	interpreter.exitStatus = 1
	const wantOutput = "before:"
	if interpreter.stdout != wantOutput {
		t.Fatalf("interpreter stdout = %q, want %q", interpreter.stdout, wantOutput)
	}

	if target, format, _, ok := nativeHostCAOTTarget(); ok {
		t.Run("C AOT", func(t *testing.T) {
			if !optionResultCompilerAvailable(target) {
				t.Skipf("C AOT failure parity needs the compiler for %s-%s", target.OS, target.Arch)
			}
			native := buildAndRunOptionResultNative(t, source, target, format)
			assertNativeRuntimeFailureOutcome(t, format, native, interpreter, "division by zero")
		})
	}

	if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
		t.Run("ELF direct", func(t *testing.T) {
			native := buildAndRunOptionResultDirectELF(t, source)
			assertOptionResultProcessOutcome(t, "ELF-direct runtime failure", native, interpreter)
		})
	}

	if runtime.GOOS == "windows" && runtime.GOARCH == "amd64" {
		t.Run("PE direct", func(t *testing.T) {
			stdout, diagnostic, nativeOutput, nativeStderr, status := runDirectPEBuiltinOutcome(t, source, DefaultLimits())
			if diagnostic == nil || diagnostic.Category != CatRuntime || diagnostic.Message != "division by zero" || stdout != wantOutput {
				t.Fatalf("interpreter failure differs: stdout=%q diagnostic=%#v", stdout, diagnostic)
			}
			wantStderr := "kryndel: " + diagnostic.Message + "\n"
			if nativeOutput != stdout || nativeStderr != wantStderr || status != 1 {
				t.Fatalf("PE-direct failure differs: interpreter stdout=%q error=%q; PE stdout=%q stderr=%q status=%d", stdout, diagnostic.Message, nativeOutput, nativeStderr, status)
			}
		})
	}
}

func TestCAOTCheckedIntegerOverflowMatchesInterpreter(t *testing.T) {
	for _, test := range []struct{ name, source string }{
		{name: "addition", source: "print(\"before:\")\nprintln(9223372036854775807 + 1)\n"},
		{name: "multiplication", source: "print(\"before:\")\nprintln(3037000500 * 3037000500)\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			interpreter := runOptionResultInterpreter(t, test.source)
			if interpreter.diagnostic == nil || interpreter.diagnostic.Category != CatRuntime || interpreter.diagnostic.Message != "checked integer arithmetic overflow" {
				t.Fatalf("unexpected interpreter failure: %#v", interpreter.diagnostic)
			}
			interpreter.exitStatus = 1

			target, format, _, ok := nativeHostCAOTTarget()
			if !ok {
				t.Skip("C AOT overflow parity requires a supported native host")
			}
			if !optionResultCompilerAvailable(target) {
				t.Skipf("C AOT overflow parity needs the compiler for %s-%s", target.OS, target.Arch)
			}
			native := buildAndRunOptionResultNative(t, test.source, target, format)
			assertNativeRuntimeFailureOutcome(t, format, native, interpreter, "checked integer arithmetic overflow")
		})
	}
}

func TestCAOTInstructionLimitMatchesInterpreter(t *testing.T) {
	const source = `print("before:")
let mut index: Int = 0
while index < 500 {
    index = index + 1
}
println(index)
`
	limits := DefaultLimits()
	limits.MaxInstructions = 100
	interpreter := runOptionResultInterpreter(t, source, limits)
	if interpreter.diagnostic == nil || interpreter.diagnostic.Category != CatResource || interpreter.diagnostic.Message != "instruction limit exceeded" || interpreter.stdout != "before:" {
		t.Fatalf("interpreter instruction-limit outcome = %#v, want resource failure after partial output", interpreter)
	}
	target, format, _, ok := nativeHostCAOTTarget()
	if !ok {
		t.Skip("C AOT instruction-limit parity requires a supported native host")
	}
	if !optionResultCompilerAvailable(target) {
		t.Skipf("C AOT instruction-limit parity needs the compiler for %s-%s", target.OS, target.Arch)
	}
	native := buildAndRunOptionResultNative(t, source, target, format, limits)
	assertNativeRuntimeFailureOutcome(t, format, native, interpreter, "instruction limit exceeded")
}

func TestCAOTWallClockLimitMatchesInterpreter(t *testing.T) {
	const source = `print("before:")
let mut index: Int = 0
while index < 5000000 {
    index = index + 1
}
println(index)
`
	limits := DefaultLimits()
	limits.MaxWallTimeMS = 20
	interpreter := runOptionResultInterpreter(t, source, limits)
	if interpreter.diagnostic == nil || interpreter.diagnostic.Category != CatResource || interpreter.diagnostic.Message != "wall-clock execution limit exceeded" || interpreter.stdout != "before:" {
		t.Fatalf("interpreter wall-time outcome = %#v, want resource failure after partial output", interpreter)
	}
	target, format, _, ok := nativeHostCAOTTarget()
	if !ok {
		t.Skip("C AOT wall-time parity requires a supported native host")
	}
	if !optionResultCompilerAvailable(target) {
		t.Skipf("C AOT wall-time parity needs the compiler for %s-%s", target.OS, target.Arch)
	}
	native := buildAndRunOptionResultNative(t, source, target, format, limits)
	assertNativeRuntimeFailureOutcome(t, format, native, interpreter, "wall-clock execution limit exceeded")
}

func TestNativeDirectZeroWallClockLimitDisablesExecutionDeadline(t *testing.T) {
	const source = `let waited: Result[Nil, String] = sleep_ms(30)
println(is_ok(waited))
`
	limits := DefaultLimits()
	limits.MaxWallTimeMS = 0
	interpreter := runOptionResultInterpreter(t, source, limits)
	if interpreter.diagnostic != nil || interpreter.stdout != "true\n" {
		t.Fatalf("interpreter disabled-wall-time outcome = %#v, want true", interpreter)
	}
	native, status, err := buildAndRunNativeDirectWithLimits(t, source, limits)
	if err != nil || status != 0 || native != interpreter.stdout {
		t.Fatalf("direct disabled-wall-time outcome = %q, status=%d, err=%v; want %q", native, status, err, interpreter.stdout)
	}
}

func TestCAOTCallDepthLimitMatchesInterpreter(t *testing.T) {
	const source = `fn descend(value: Int) -> Int {
    if value == 0 { return 0 }
    let next: Int = descend(value - 1)
    return next + 1
}
fn descend_impl() -> Int { return 123 }
let unused: Int = descend_impl()
print("before:")
println(descend(8))
`
	limits := DefaultLimits()
	limits.MaxCallDepth = 4
	interpreter := runOptionResultInterpreter(t, source, limits)
	if interpreter.diagnostic == nil || interpreter.diagnostic.Category != CatResource || interpreter.diagnostic.Message != "call depth limit exceeded" || interpreter.stdout != "before:" {
		t.Fatalf("interpreter call-depth outcome = %#v, want resource failure after partial output", interpreter)
	}
	target, format, _, ok := nativeHostCAOTTarget()
	if !ok {
		t.Skip("C AOT call-depth parity requires a supported native host")
	}
	if !optionResultCompilerAvailable(target) {
		t.Skipf("C AOT call-depth parity needs the compiler for %s-%s", target.OS, target.Arch)
	}
	native := buildAndRunOptionResultNative(t, source, target, format, limits)
	assertNativeRuntimeFailureOutcome(t, format, native, interpreter, "call depth limit exceeded")
}

func TestCAOTTailRecursionMatchesInterpreterCallDepth(t *testing.T) {
	const source = `fn accumulate(remaining: Int, total: Int) -> Int {
    if remaining == 0 { return total }
    return accumulate(remaining - 1, total + remaining)
}
println(accumulate(5000, 0))
`
	interpreter := runOptionResultInterpreter(t, source)
	if interpreter.diagnostic != nil || interpreter.stdout != "12502500\n" {
		t.Fatalf("interpreter tail-recursion outcome = %#v, want 12502500", interpreter)
	}
	target, format, _, ok := nativeHostCAOTTarget()
	if !ok {
		t.Skip("C AOT tail-recursion parity requires a supported native host")
	}
	if !optionResultCompilerAvailable(target) {
		t.Skipf("C AOT tail-recursion parity needs the compiler for %s-%s", target.OS, target.Arch)
	}
	native := buildAndRunOptionResultNative(t, source, target, format)
	assertOptionResultOutcome(t, "C AOT tail recursion", native, interpreter)
}

func assertNativeRuntimeFailureOutcome(t *testing.T, label string, got, want optionResultObservedOutcome, message string) {
	t.Helper()
	if got.stdout != want.stdout || got.exitStatus != 1 || !strings.Contains(got.stderr, message) {
		t.Fatalf("%s failure differs from interpreter: stdout=%q (want %q), stderr=%q (must contain %q), status=%d (want 1)", label, got.stdout, want.stdout, got.stderr, message, got.exitStatus)
	}
}
