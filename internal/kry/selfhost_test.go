package kry

import (
	"bytes"
	"crypto/sha256"
	"debug/pe"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"testing"
)

func assertNativeArtifact(t *testing.T, data []byte, label string) {
	t.Helper()
	if _, err := InspectNative(data); err != nil {
		t.Fatalf("%s is not a valid native artifact: %v", label, err)
	}
}

func assertLinuxAMD64ELF(t *testing.T, data []byte, label string) {
	t.Helper()
	assertNativeArtifact(t, data, label)
	if len(data) < 20 || !bytes.Equal(data[:4], []byte{0x7f, 'E', 'L', 'F'}) {
		t.Fatalf("%s is not an ELF executable", label)
	}
	if data[4] != 2 || data[5] != 1 {
		t.Fatalf("%s is not little-endian ELF64: class=%d data=%d", label, data[4], data[5])
	}
	if machine := binary.LittleEndian.Uint16(data[18:20]); machine != 62 {
		t.Fatalf("%s has ELF machine %#x, want x86-64 (62)", label, machine)
	}
}

func assertHistoricalSourceCompilerOutput(t *testing.T, program *Program, checker *Checker, imagePath string) {
	t.Helper()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Log("native historical source compiler output requires Linux amd64; generated ELF structure was validated")
		return
	}
	r, diagnostic := NewRuntimeWithArgs(program, checker, DefaultLimits(), Sandbox{}, nil)
	if diagnostic != nil {
		t.Fatal(diagnostic.Message)
	}
	var expected bytes.Buffer
	r.output = &expected
	if diagnostic := r.run(); diagnostic != nil {
		t.Fatal(diagnostic.Message)
	}
	if err := os.Chmod(imagePath, 0o700); err != nil {
		t.Fatal(err)
	}
	actual, err := exec.Command(imagePath).CombinedOutput()
	if err != nil {
		t.Fatalf("run historical source compiler ELF: %v; output=%q", err, actual)
	}
	if !bytes.Equal(actual, expected.Bytes()) {
		t.Fatalf("historical source compiler output %q differs from typed Go interpreter output %q", actual, expected.Bytes())
	}
}

func runStage37ModuleTypeFixture(t *testing.T, compiler, label string) {
	t.Helper()
	dir := t.TempDir()
	mainPath := filepath.Join(dir, "main.kry")
	geometryDir := filepath.Join(dir, "geometry")
	geometryPath := filepath.Join(geometryDir, "point.kry")
	scalingPath := filepath.Join(geometryDir, "scaling.kry")
	modesPath := filepath.Join(dir, "modes.kry")
	outputPath := filepath.Join(dir, "module-types")
	files := map[string]string{
		mainPath: `import "geometry/point"
import "modes"

fn main() -> Nil {
    let point: Point = translate(Point{x: 40, y: 1})
    println(Mode::Ready)
    println(score(Mode::Ready, point.x + point.y))
}
`,
		geometryPath: `import "scaling"
pub struct Point { x: Int, y: Int }

pub fn translate(point: Point) -> Point {
    return Point{x: scale_x(point.x), y: point.y}
}
`,
		scalingPath: `pub fn scale_x(value: Int) -> Int {
    return value + 1
}
`,
		modesPath: `pub enum Mode { Idle, Ready }

pub fn score(mode: Mode, value: Int) -> Int {
    if mode == Mode::Ready { return value }
    return 0
}
`,
	}
	if err := os.MkdirAll(geometryDir, 0o700); err != nil {
		t.Fatal(err)
	}
	for path, source := range files {
		if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	compiledOutput, err := exec.Command(compiler, mainPath, outputPath).CombinedOutput()
	if err != nil {
		t.Fatalf("%s compiler rejected imported struct/enum fixture: %v; output: %s", label, err, compiledOutput)
	}
	if err := os.Chmod(outputPath, 0o700); err != nil {
		t.Fatalf("make %s compiler's imported struct/enum program executable: %v", label, err)
	}
	programOutput, err := exec.Command(outputPath).CombinedOutput()
	if err != nil {
		t.Fatalf("%s compiler's imported struct/enum program failed: %v; output: %s", label, err, programOutput)
	}
	if string(programOutput) != "Mode::Ready\n42\n" {
		t.Fatalf("%s compiler's imported struct/enum output = %q, want %q", label, programOutput, "Mode::Ready\n42\n")
	}
	for _, importPath := range []string{"../escape", "geometry/../escape", "geometry//escape", "/absolute"} {
		invalidPath := filepath.Join(dir, "invalid.kry")
		invalidSource := "import \"" + importPath + "\"\nfn main() -> Nil {}\n"
		if err := os.WriteFile(invalidPath, []byte(invalidSource), 0o600); err != nil {
			t.Fatal(err)
		}
		output, err := exec.Command(compiler, invalidPath, outputPath).CombinedOutput()
		if err == nil || !strings.Contains(string(output), "unsafe module path") {
			t.Fatalf("%s compiler accepted unsafe module path %q or returned an unexpected error: %v; output: %s", label, importPath, err, output)
		}
	}
}

func runStage38EnumMatchFixture(t *testing.T, compiler, fixturePath, label string) {
	t.Helper()
	dir := t.TempDir()
	outputPath := filepath.Join(dir, "enum-match")
	compileOutput, err := exec.Command(compiler, fixturePath, outputPath).CombinedOutput()
	if err != nil {
		t.Fatalf("%s compiler rejected the exhaustive enum match fixture: %v; output: %s", label, err, compileOutput)
	}
	artifact, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("%s compiler did not write the enum match fixture: %v", label, err)
	}
	assertLinuxAMD64ELF(t, artifact, label+" enum match fixture")
	if err := os.Chmod(outputPath, 0o700); err != nil {
		t.Fatalf("make %s enum match fixture executable: %v", label, err)
	}
	programOutput, err := exec.Command(outputPath).CombinedOutput()
	if err != nil {
		t.Fatalf("%s enum match fixture failed: %v; output: %s", label, err, programOutput)
	}
	const want = "red\nyellow\ngreen\nwildcard\n"
	if string(programOutput) != want {
		t.Fatalf("%s enum match fixture output = %q, want %q", label, programOutput, want)
	}
}

type bootstrapLock struct {
	SchemaVersion                     int               `json:"schema_version"`
	SourceRevision                    string            `json:"source_revision"`
	Target                            string            `json:"target"`
	HostGo                            string            `json:"host_go"`
	Stage1SeedPath                    string            `json:"stage1_seed_path"`
	Stage0Build                       string            `json:"stage0_build"`
	SourceCompilerKIRBytes            int               `json:"source_compiler_kir_bytes"`
	SourceCompilerKIRMaxBytes         int               `json:"source_compiler_kir_max_bytes"`
	SourceCompilerKIRMaxArrayElements int               `json:"source_compiler_kir_max_array_elements"`
	BootstrapMemoryBytes              int64             `json:"bootstrap_memory_bytes"`
	BootstrapInstructionLimit         int64             `json:"bootstrap_instruction_limit"`
	BootstrapWallMS                   int64             `json:"bootstrap_wall_ms"`
	Command                           string            `json:"command"`
	SHA256                            map[string]string `json:"sha256"`
}

func loadBootstrapLock(t *testing.T, path string) bootstrapLock {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read bootstrap lock %q: %v", path, err)
	}
	var lock bootstrapLock
	if err := json.Unmarshal(data, &lock); err != nil {
		t.Fatalf("decode bootstrap lock %q: %v", path, err)
	}
	if lock.SchemaVersion != 3 || lock.Target != "linux-amd64" || lock.HostGo != "go1.27.1" || lock.Stage1SeedPath == "" || lock.SourceRevision == "" || lock.Stage0Build == "" || lock.SourceCompilerKIRBytes <= 0 || lock.SourceCompilerKIRMaxBytes <= lock.SourceCompilerKIRBytes || lock.SourceCompilerKIRMaxArrayElements < 2_000_000 || lock.BootstrapMemoryBytes <= 0 || lock.BootstrapInstructionLimit <= 0 || lock.BootstrapWallMS <= 0 || lock.Command == "" {
		t.Fatalf("invalid bootstrap lock metadata: %#v", lock)
	}
	return lock
}

func verifyBootstrapHash(t *testing.T, lock bootstrapLock, seen map[string]bool, name string, data []byte) {
	t.Helper()
	actual := fmt.Sprintf("%x", sha256.Sum256(data))
	expected, ok := lock.SHA256[name]
	if !ok {
		t.Fatalf("bootstrap lock has no SHA-256 for %q", name)
	}
	if actual != expected {
		t.Fatalf("bootstrap lock mismatch for %s: got %s, want %s", name, actual, expected)
	}
	seen[name] = true
	t.Logf("bootstrap sha256 %s=%s", name, actual)
}

func verifyBootstrapSourceRevision(t *testing.T, root string, lock bootstrapLock) {
	t.Helper()
	cmd := exec.Command("git", "-C", root, "merge-base", "--is-ancestor", lock.SourceRevision, "HEAD")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("bootstrap source revision %q is not an ancestor of the checkout: %v; %s", lock.SourceRevision, err, output)
	}
}

func buildLockedLinuxAMD64Stage0(t *testing.T, projectRoot string) (string, []byte) {
	t.Helper()
	stage0Path := filepath.Join(t.TempDir(), "kry")
	build := exec.Command("go", "build", "-buildvcs=false", "-trimpath", "-ldflags=-s -w", "-o", stage0Path, "./cmd/kry")
	build.Dir = projectRoot
	build.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build Linux amd64 Stage 0 host compiler: %v; output: %s", err, output)
	}
	binary, err := os.ReadFile(stage0Path)
	if err != nil {
		t.Fatalf("read Linux amd64 Stage 0 host compiler: %v", err)
	}
	return stage0Path, binary
}

func TestStage0LinuxAMD64BuildMatchesBootstrapLockOnEveryHost(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	projectRoot := filepath.Clean(filepath.Join(root, "..", ".."))
	lock := loadBootstrapLock(t, filepath.Join(projectRoot, "selfhost", "bootstrap.lock.json"))
	if runtime.Version() != lock.HostGo {
		t.Skipf("locked Stage 0 hash requires %s; this compatibility run uses %s", lock.HostGo, runtime.Version())
	}
	_, binary := buildLockedLinuxAMD64Stage0(t, projectRoot)
	verifyBootstrapHash(t, lock, make(map[string]bool), "stage0-host-kry-linux-amd64", binary)
}

func TestSelfhostArenaModulesAreCoveredByBootstrapLock(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	projectRoot := filepath.Clean(filepath.Join(root, "..", ".."))
	selfhost := filepath.Join(projectRoot, "selfhost")
	lock := loadBootstrapLock(t, filepath.Join(selfhost, "bootstrap.lock.json"))
	for _, name := range []string{"kir_arena.kry", "kir_typed_arena.kry"} {
		arenaSource, err := os.ReadFile(filepath.Join(selfhost, name))
		if err != nil {
			t.Fatal(err)
		}
		verifyBootstrapHash(t, lock, make(map[string]bool), name, []byte(strings.ReplaceAll(string(arenaSource), "\r\n", "\n")))
	}
}

func TestStage1KryndelBackendMatchesDirectELFOracle(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "static_output.kry")
	backend := filepath.Join(root, "..", "..", "selfhost", "kir_backend.kry")
	fixtureProgram, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	fixtureChecker, d := Check(fixtureProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	backendProgram, d := LoadProgram(backend, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	backendChecker, d := Check(backendProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	kir, err := EmitKIR(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	kirPath := filepath.Join(dir, "input.kir")
	outputPath := filepath.Join(dir, "stage1")
	if err := os.WriteFile(kirPath, kir, 0o600); err != nil {
		t.Fatal(err)
	}
	r, d := NewRuntimeWithArgs(backendProgram, backendChecker, DefaultLimits(), Sandbox{}, []string{kirPath, outputPath})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("stage1 backend failed: %s", d.Message)
	}
	stage1, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	oracle, err := BuildDirectELF(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	assertNativeArtifact(t, stage1, "stage1 self-hosted backend output")
	assertNativeArtifact(t, oracle, "stage1 direct ELF oracle")
	if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
		if _, err := InspectNative(stage1); err != nil {
			t.Fatal(err)
		}
		oraclePath := filepath.Join(dir, "direct-elf-oracle")
		if err := os.WriteFile(oraclePath, oracle, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(outputPath, 0o700); err != nil {
			t.Fatal(err)
		}
		got, err := exec.Command(outputPath).CombinedOutput()
		if err != nil {
			t.Fatalf("stage1 ELF failed to execute: %v; output=%q", err, got)
		}
		want, err := exec.Command(oraclePath).CombinedOutput()
		if err != nil {
			t.Fatalf("direct ELF oracle failed to execute: %v; output=%q", err, want)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("stage1 ELF output %q does not match direct ELF oracle %q", got, want)
		}
	}
}

func TestStage1KryndelBackendRestoresWhileLocalScope(t *testing.T) {
	program, checker := testProgram(t, `fn main() -> Nil {
    let mut total: Int = 0
    let mut first: Int = 0
    while first < 1 {
        let checked: Int = 7
        total = total + checked
        first = first + 1
    }
    let mut second: Int = 0
    while second < 1 {
        let checked: Int = 8
        total = total + checked
        second = second + 1
    }
    println(total)
}
`)
	kir, err := EmitKIR(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	backendPath := filepath.Join(root, "..", "..", "selfhost", "kir_backend.kry")
	backendProgram, diagnostic := LoadProgram(backendPath, DefaultLimits(), "")
	if diagnostic != nil {
		t.Fatal(diagnostic.Message)
	}
	backendChecker, diagnostic := Check(backendProgram, DefaultLimits())
	if diagnostic != nil {
		t.Fatal(diagnostic.Message)
	}
	dir := t.TempDir()
	kirPath := filepath.Join(dir, "while-scope.kir")
	outputPath := filepath.Join(dir, "while-scope")
	if err := os.WriteFile(kirPath, kir, 0o600); err != nil {
		t.Fatal(err)
	}
	backendRuntime, diagnostic := NewRuntimeWithArgs(backendProgram, backendChecker, DefaultLimits(), Sandbox{}, []string{kirPath, outputPath})
	if diagnostic != nil {
		t.Fatal(diagnostic.Message)
	}
	if diagnostic = backendRuntime.run(); diagnostic != nil {
		t.Fatalf("Stage 1 backend rejected sequential while-local scopes: %s", diagnostic.Message)
	}
	image, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	assertNativeArtifact(t, image, "Stage 1 while-scope output")
	interpreterOutput := &bytes.Buffer{}
	interpreter, diagnostic := NewRuntime(program, checker, DefaultLimits(), Sandbox{})
	if diagnostic != nil {
		t.Fatal(diagnostic.Message)
	}
	interpreter.output = interpreterOutput
	if diagnostic = interpreter.run(); diagnostic != nil {
		t.Fatalf("interpreter rejected sequential while-local scopes: %s", diagnostic.Message)
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("Stage 1 emits Linux amd64 ELF; execution is verified on Linux amd64")
	}
	if err := os.Chmod(outputPath, 0o700); err != nil {
		t.Fatal(err)
	}
	actual, err := exec.Command(outputPath).CombinedOutput()
	if err != nil {
		t.Fatalf("Stage 1 while-scope ELF failed: %v; output=%q", err, actual)
	}
	if string(actual) != "15\n" {
		t.Fatalf("Stage 1 while-scope output = %q, want %q", actual, "15\n")
	}
	if !bytes.Equal(actual, interpreterOutput.Bytes()) {
		t.Fatalf("Stage 1 output %q differs from interpreter output %q", actual, interpreterOutput.Bytes())
	}
}

func TestStage1KryndelBackendFormatsStaticFloat(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("self-hosted Stage 1 emits Linux amd64 ELF")
	}
	program, checker := testProgram(t, "println(1.25)\n")
	kir, err := EmitKIR(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	backend := filepath.Join(root, "..", "..", "selfhost", "kir_backend.kry")
	backendProgram, diagnostic := LoadProgram(backend, DefaultLimits(), "")
	if diagnostic != nil {
		t.Fatal(diagnostic.Message)
	}
	backendChecker, diagnostic := Check(backendProgram, DefaultLimits())
	if diagnostic != nil {
		t.Fatal(diagnostic.Message)
	}
	dir := t.TempDir()
	kirPath := filepath.Join(dir, "input.kir")
	outputPath := filepath.Join(dir, "static-float")
	if err := os.WriteFile(kirPath, kir, 0o600); err != nil {
		t.Fatal(err)
	}
	runtime, diagnostic := NewRuntimeWithArgs(backendProgram, backendChecker, DefaultLimits(), Sandbox{}, []string{kirPath, outputPath})
	if diagnostic != nil {
		t.Fatal(diagnostic.Message)
	}
	if diagnostic = runtime.run(); diagnostic != nil {
		t.Fatalf("stage1 backend failed: %s", diagnostic.Message)
	}
	if err := os.Chmod(outputPath, 0o700); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(outputPath).CombinedOutput()
	if err != nil {
		t.Fatalf("stage1 float ELF failed to execute: %v; output=%q", err, output)
	}
	if string(output) != "1.25\n" {
		t.Fatalf("stage1 float ELF output %q, want %q", output, "1.25\n")
	}
}

func TestStage1SourceCompilerMatchesDirectELFOracle(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "source_stage1.kry")
	compiler := filepath.Join(root, "..", "..", "selfhost", "source_compiler.kry")
	fixtureProgram, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	fixtureChecker, d := Check(fixtureProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	compilerProgram, d := LoadProgram(compiler, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	compilerChecker, d := Check(compilerProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	dir := t.TempDir()
	outputPath := filepath.Join(dir, "source-stage1")
	r, d := NewRuntimeWithArgs(compilerProgram, compilerChecker, DefaultLimits(), Sandbox{}, []string{fixture, outputPath})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("source stage1 compiler failed: %s", d.Message)
	}
	stage1, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	oracle, err := BuildDirectELF(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	assertNativeArtifact(t, stage1, "source stage1 self-hosted output")
	assertNativeArtifact(t, oracle, "source stage1 direct ELF oracle")
	assertHistoricalSourceCompilerOutput(t, fixtureProgram, fixtureChecker, outputPath)
}

func TestStage2SourceCompilerParsesExpressionsAndEscapes(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "source_stage2.kry")
	compiler := filepath.Join(root, "..", "..", "selfhost", "source_compiler.kry")
	fixtureProgram, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	fixtureChecker, d := Check(fixtureProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	compilerProgram, d := LoadProgram(compiler, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	compilerChecker, d := Check(compilerProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	dir := t.TempDir()
	outputPath := filepath.Join(dir, "source-stage2")
	r, d := NewRuntimeWithArgs(compilerProgram, compilerChecker, DefaultLimits(), Sandbox{}, []string{fixture, outputPath})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("stage2 source compiler failed: %s", d.Message)
	}
	stage2, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	oracle, err := BuildDirectELF(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	assertNativeArtifact(t, stage2, "source stage2 self-hosted output")
	assertNativeArtifact(t, oracle, "source stage2 direct ELF oracle")
	assertHistoricalSourceCompilerOutput(t, fixtureProgram, fixtureChecker, outputPath)
}

func TestStage2SourceCompilerRejectsUnsupportedSyntax(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	compiler := filepath.Join(root, "..", "..", "selfhost", "source_compiler.kry")
	compilerProgram, d := LoadProgram(compiler, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	compilerChecker, d := Check(compilerProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	dir := t.TempDir()
	inputPath := filepath.Join(dir, "unsupported.kry")
	outputPath := filepath.Join(dir, "unsupported-output")
	if err := os.WriteFile(inputPath, []byte("while true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r, d := NewRuntimeWithArgs(compilerProgram, compilerChecker, DefaultLimits(), Sandbox{}, []string{inputPath, outputPath})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d == nil {
		t.Fatal("unsupported source syntax was accepted")
	} else if !strings.Contains(d.Message, "expected '{'") {
		t.Fatalf("unexpected unsupported-syntax diagnostic: %s", d.Message)
	}
}

func TestStage2KryndelDynamicBackendMatchesDirectELFOracle(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "dynamic_output.kry")
	backend := filepath.Join(root, "..", "..", "selfhost", "kir_backend.kry")
	fixtureProgram, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	fixtureChecker, d := Check(fixtureProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	backendProgram, d := LoadProgram(backend, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	backendChecker, d := Check(backendProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	kir, err := EmitKIR(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	kirPath := filepath.Join(dir, "dynamic.kir")
	outputPath := filepath.Join(dir, "dynamic-stage2")
	if err := os.WriteFile(kirPath, kir, 0o600); err != nil {
		t.Fatal(err)
	}
	r, d := NewRuntimeWithArgs(backendProgram, backendChecker, DefaultLimits(), Sandbox{}, []string{kirPath, outputPath})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("dynamic Kryndel backend failed: %s", d.Message)
	}
	got, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	want, err := BuildDirectELF(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	assertNativeArtifact(t, got, "stage2 dynamic self-hosted output")
	assertNativeArtifact(t, want, "stage2 dynamic direct ELF oracle")
}

func TestStage29KryndelDynamicBackendU8Array(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "dynamic_u8_array_stage29.kry")
	backend := filepath.Join(root, "..", "..", "selfhost", "kir_backend.kry")
	fixtureProgram, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	fixtureChecker, d := Check(fixtureProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	backendProgram, d := LoadProgram(backend, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	backendChecker, d := Check(backendProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	kir, err := EmitKIR(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("dynamic backend ELF execution requires linux-amd64")
	}
	dir := t.TempDir()
	kirPath := filepath.Join(dir, "dynamic-u8-array.kir")
	outputPath := filepath.Join(dir, "dynamic-u8-array")
	if err := os.WriteFile(kirPath, kir, 0o600); err != nil {
		t.Fatal(err)
	}
	backendLimits := DefaultLimits()
	backendLimits.MaxWallTimeMS = 60_000
	r, d := NewRuntimeWithArgs(backendProgram, backendChecker, backendLimits, Sandbox{}, []string{kirPath, outputPath})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("stage29 dynamic backend failed: %s", d.Message)
	}
	data, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	assertNativeArtifact(t, data, "stage29 dynamic u8_array output")
	runnable := filepath.Join(dir, "dynamic-u8-array-runnable")
	if err := os.WriteFile(runnable, data, 0o700); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(runnable).Output()
	if err != nil {
		t.Fatalf("stage29 dynamic u8_array ELF failed to execute: %v", err)
	}
	if string(output) != "3\n65\n67\n3\n68\n70\n" {
		t.Fatalf("unexpected stage29 dynamic u8_array output %q", output)
	}
}

func TestStage30KryndelDynamicBackendMapRuntime(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "dynamic_map_stage30.kry")
	backend := filepath.Join(root, "..", "..", "selfhost", "kir_backend.kry")
	fixtureProgram, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	fixtureChecker, d := Check(fixtureProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	backendProgram, d := LoadProgram(backend, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	backendChecker, d := Check(backendProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	kir, err := EmitKIR(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("dynamic backend ELF execution requires linux-amd64")
	}
	dir := t.TempDir()
	kirPath := filepath.Join(dir, "dynamic-map.kir")
	outputPath := filepath.Join(dir, "dynamic-map")
	if err := os.WriteFile(kirPath, kir, 0o600); err != nil {
		t.Fatal(err)
	}
	backendLimits := DefaultLimits()
	backendLimits.MaxWallTimeMS = 180_000
	r, d := NewRuntimeWithArgs(backendProgram, backendChecker, backendLimits, Sandbox{}, []string{kirPath, outputPath})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("stage30 dynamic map backend failed: %s", d.Message)
	}
	data, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	assertNativeArtifact(t, data, "stage30 dynamic map output")
	runnable := filepath.Join(dir, "dynamic-map-runnable")
	if err := os.WriteFile(runnable, data, 0o700); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(runnable).Output()
	if err != nil {
		t.Fatalf("stage30 dynamic map ELF failed to execute: %v", err)
	}
	if string(output) != "42\ntrue\nfalse\nfalse\ntrue\n" {
		t.Fatalf("unexpected stage30 dynamic map output %q", output)
	}
}

func TestStage31KryndelDynamicBackendArrayMutation(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "dynamic_array_mutation_stage31.kry")
	backend := filepath.Join(root, "..", "..", "selfhost", "kir_backend.kry")
	fixtureProgram, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	fixtureChecker, d := Check(fixtureProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	backendProgram, d := LoadProgram(backend, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	backendChecker, d := Check(backendProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	kir, err := EmitKIR(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("dynamic backend ELF execution requires linux-amd64")
	}
	dir := t.TempDir()
	kirPath := filepath.Join(dir, "dynamic-array-mutation.kir")
	outputPath := filepath.Join(dir, "dynamic-array-mutation")
	if err := os.WriteFile(kirPath, kir, 0o600); err != nil {
		t.Fatal(err)
	}
	backendLimits := DefaultLimits()
	backendLimits.MaxWallTimeMS = 60_000
	r, d := NewRuntimeWithArgs(backendProgram, backendChecker, backendLimits, Sandbox{}, []string{kirPath, outputPath})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("stage31 dynamic backend failed: %s", d.Message)
	}
	data, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	assertNativeArtifact(t, data, "stage31 dynamic array mutation output")
	runnable := filepath.Join(dir, "dynamic-array-mutation-runnable")
	if err := os.WriteFile(runnable, data, 0o700); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(runnable).Output()
	if err != nil {
		t.Fatalf("stage31 dynamic array mutation ELF failed to execute: %v", err)
	}
	if string(output) != "20\n99\n2\n99\n30\n" {
		t.Fatalf("unexpected stage31 dynamic array mutation output %q", output)
	}
}

func TestStage32KryndelDynamicBackendJSONParseKind(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "dynamic_json_stage32.kry")
	backend := filepath.Join(root, "..", "..", "selfhost", "kir_backend.kry")
	fixtureProgram, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	fixtureChecker, d := Check(fixtureProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	backendProgram, d := LoadProgram(backend, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	backendChecker, d := Check(backendProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	kir, err := EmitKIR(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("dynamic backend ELF execution requires linux-amd64")
	}
	dir := t.TempDir()
	kirPath := filepath.Join(dir, "dynamic-json.kir")
	outputPath := filepath.Join(dir, "dynamic-json")
	if err := os.WriteFile(kirPath, kir, 0o600); err != nil {
		t.Fatal(err)
	}
	backendLimits := DefaultLimits()
	backendLimits.MaxWallTimeMS = 180_000
	r, d := NewRuntimeWithArgs(backendProgram, backendChecker, backendLimits, Sandbox{}, []string{kirPath, outputPath})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("stage32 dynamic backend failed: %s", d.Message)
	}
	data, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	assertNativeArtifact(t, data, "stage32 dynamic JSON output")
	runnable := filepath.Join(dir, "dynamic-json-runnable")
	if err := os.WriteFile(runnable, data, 0o700); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(runnable).Output()
	if err != nil {
		t.Fatalf("stage32 dynamic JSON ELF failed to execute: %v", err)
	}
	if string(output) != "true\nobject\ntrue\nnumber\ntrue\ntrue\ntrue\n3\ntrue\nbool\ntrue\n" {
		t.Fatalf("unexpected stage32 dynamic JSON output %q", output)
	}
}

func TestStage33KryndelDynamicBackendJSONScalarAccessors(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "dynamic_json_scalars_stage33.kry")
	backend := filepath.Join(root, "..", "..", "selfhost", "kir_backend.kry")
	fixtureProgram, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	fixtureChecker, d := Check(fixtureProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	backendProgram, d := LoadProgram(backend, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	backendChecker, d := Check(backendProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	kir, err := EmitKIR(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("dynamic backend ELF execution requires linux-amd64")
	}
	dir := t.TempDir()
	kirPath := filepath.Join(dir, "dynamic-json-scalars.kir")
	outputPath := filepath.Join(dir, "dynamic-json-scalars")
	if err := os.WriteFile(kirPath, kir, 0o600); err != nil {
		t.Fatal(err)
	}
	backendLimits := DefaultLimits()
	backendLimits.MaxWallTimeMS = 180_000
	r, d := NewRuntimeWithArgs(backendProgram, backendChecker, backendLimits, Sandbox{}, []string{kirPath, outputPath})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("stage33 dynamic JSON scalar backend failed: %s", d.Message)
	}
	data, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	assertNativeArtifact(t, data, "stage33 dynamic JSON scalar output")
	runnable := filepath.Join(dir, "dynamic-json-scalars-runnable")
	if err := os.WriteFile(runnable, data, 0o700); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(runnable).Output()
	if err != nil {
		t.Fatalf("stage33 dynamic JSON scalar ELF failed to execute: %v", err)
	}
	if string(output) != "hello\ntrue\n-42\n42\ntrue\ntrue\né🙂\ntrue\ntrue\ntrue\nfalse\n" {
		t.Fatalf("unexpected stage33 dynamic JSON scalar output %q", output)
	}
}

func TestStage34KryndelDynamicBackendUnaryNot(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	source := &Source{Name: "dynamic-unary-not-stage34.kry", Text: "fn negate(value: Bool) -> Bool { return !value }\nfn main() -> Nil { println(negate(false)); println(negate(true)) }\n"}
	program, d := Parse(source, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	checker, d := Check(program, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	kir, err := EmitKIR(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	backendPath := filepath.Join(root, "..", "..", "selfhost", "kir_backend.kry")
	backendProgram, d := LoadProgram(backendPath, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	backendChecker, d := Check(backendProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	dir := t.TempDir()
	kirPath := filepath.Join(dir, "dynamic-unary-not.kir")
	outputPath := filepath.Join(dir, "dynamic-unary-not")
	if err := os.WriteFile(kirPath, kir, 0o600); err != nil {
		t.Fatal(err)
	}
	r, d := NewRuntimeWithArgs(backendProgram, backendChecker, DefaultLimits(), Sandbox{}, []string{kirPath, outputPath})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("stage34 dynamic unary-not backend failed: %s", d.Message)
	}
	got, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	oracle, err := BuildDirectELF(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	assertNativeArtifact(t, got, "stage34 dynamic unary-not output")
	assertNativeArtifact(t, oracle, "direct dynamic unary-not output")
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("dynamic backend ELF execution requires linux-amd64")
	}
	for _, candidate := range []struct {
		name string
		data []byte
	}{
		{name: "stage34 dynamic unary-not", data: got},
		{name: "direct dynamic unary-not", data: oracle},
	} {
		runnable := filepath.Join(dir, strings.ReplaceAll(candidate.name, " ", "-")+"-runnable")
		if err := os.WriteFile(runnable, candidate.data, 0o700); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(runnable)
		output, err := cmd.CombinedOutput()
		if err != nil {
			status := -1
			if cmd.ProcessState != nil {
				status = cmd.ProcessState.ExitCode()
			}
			t.Fatalf("%s ELF failed with status %d: %v; output: %s", candidate.name, status, err, output)
		}
		if cmd.ProcessState.ExitCode() != 0 {
			t.Fatalf("%s ELF exited with status %d", candidate.name, cmd.ProcessState.ExitCode())
		}
		if string(output) != "true\nfalse\n" {
			t.Fatalf("%s ELF output %q, want %q", candidate.name, output, "true\nfalse\n")
		}
	}
}

func TestStage36KryndelSecondCompilerBootstrap(t *testing.T) {
	t.Logf("bootstrap host Go version=%s target=linux-amd64", runtime.Version())
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("Stage 3 bootstrap hashes are target-specific; run the locked bootstrap on linux-amd64")
	}
	if os.Getenv("KRY_SKIP_STAGE36_BOOTSTRAP") == "1" && os.Getenv("KRY_REQUIRE_LOCKED_BOOTSTRAP") != "1" {
		t.Skip("locked Stage 0-to-Stage 3 bootstrap runs in the dedicated bootstrap job")
	}
	if available, ok := linuxAvailableMemoryAndSwapBytes(); ok && available < 14<<30 {
		message := fmt.Sprintf("Stage 3 source graph bootstrap needs at least 14 GiB of available memory and swap; host reports %d MiB", available>>20)
		if os.Getenv("KRY_REQUIRE_LOCKED_BOOTSTRAP") == "1" {
			t.Fatal(message)
		}
		t.Skip(message)
	}
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	selfhost := filepath.Join(root, "..", "..", "selfhost")
	lock := loadBootstrapLock(t, filepath.Join(selfhost, "bootstrap.lock.json"))
	if runtime.Version() != lock.HostGo {
		if os.Getenv("KRY_REQUIRE_LOCKED_BOOTSTRAP") == "1" {
			t.Fatalf("bootstrap lock requires host %s, got %s", lock.HostGo, runtime.Version())
		}
		t.Skipf("locked bootstrap requires %s; this compatibility run uses %s", lock.HostGo, runtime.Version())
	}
	verifiedHashes := make(map[string]bool, len(lock.SHA256))
	verifyBootstrapSourceRevision(t, root, lock)
	const stage0Build = "CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags='-s -w' -o <tmp>/kry ./cmd/kry"
	if lock.Stage0Build != stage0Build {
		t.Fatalf("bootstrap lock stage0_build=%q, want %q", lock.Stage0Build, stage0Build)
	}
	stage0Path, stage0Binary := buildLockedLinuxAMD64Stage0(t, filepath.Clean(filepath.Join(root, "..", "..")))
	verifyBootstrapHash(t, lock, verifiedHashes, "stage0-host-kry-linux-amd64", stage0Binary)
	if err := os.Chmod(stage0Path, 0o700); err != nil {
		t.Fatal(err)
	}
	compilerPath := filepath.Join(selfhost, "source_kir_compiler.kry")
	backendPath := filepath.Join(selfhost, "kir_backend.kry")
	fixturePath := filepath.Join(selfhost, "fixtures", "bootstrap_hello_stage27.kry")
	enumMatchFixturePath := filepath.Join(selfhost, "fixtures", "source_enum_match_stage38.kry")
	invalidPath := filepath.Join(t.TempDir(), "invalid-source.kry")
	kirBackendSource, err := os.ReadFile(backendPath)
	if err != nil {
		t.Fatal(err)
	}
	kirBackendText := strings.ReplaceAll(string(kirBackendSource), "\r\n", "\n")
	verifyBootstrapHash(t, lock, verifiedHashes, "kir_backend.kry", []byte(kirBackendText))

	dir := t.TempDir()
	kirFile := filepath.Join(dir, "source-compiler.kir")
	bootstrapMemoryLimit := fmt.Sprint(lock.BootstrapMemoryBytes)
	emitKIR := exec.Command(stage0Path, "--max-memory", bootstrapMemoryLimit, "emit", compilerPath, "--target=linux-x64", "--format=kry-ir", "-o", kirFile)
	if output, err := emitKIR.CombinedOutput(); err != nil {
		t.Fatalf("Stage 0 failed to emit source compiler KIR: %v; output: %s", err, output)
	}
	kir, err := os.ReadFile(kirFile)
	if err != nil {
		t.Fatalf("Stage 0 did not write source compiler KIR: %v", err)
	}
	var header struct {
		Format          string `json:"format"`
		Version         int    `json:"version"`
		LanguageVersion string `json:"language_version"`
		Target          struct {
			OS   string `json:"os"`
			Arch string `json:"arch"`
		} `json:"target"`
	}
	if err := json.Unmarshal(kir, &header); err != nil {
		t.Fatalf("source compiler KIR is not valid JSON: %v", err)
	}
	kirSize := len(kir)
	if header.Format != KIRFormat || header.Version != KIRVersion || header.LanguageVersion != LanguageVersion || header.Target.OS != "linux" || header.Target.Arch != "amd64" {
		t.Fatalf("unexpected source compiler KIR header: %#v", header)
	}
	if len(kir) > lock.SourceCompilerKIRMaxBytes {
		t.Fatalf("source compiler KIR is %d bytes, exceeding locked bootstrap limit=%d", len(kir), lock.SourceCompilerKIRMaxBytes)
	}
	if len(kir) != lock.SourceCompilerKIRBytes {
		t.Fatalf("source compiler KIR is %d bytes, bootstrap lock records %d", len(kir), lock.SourceCompilerKIRBytes)
	}
	t.Logf("source compiler KIR size=%d bytes; bootstrap input limit=%d bytes; headroom=%d bytes", len(kir), lock.SourceCompilerKIRMaxBytes, lock.SourceCompilerKIRMaxBytes-len(kir))
	verifyBootstrapHash(t, lock, verifiedHashes, "source-compiler.kir", kir)
	// The next bootstrap stage can require nearly all available RAM while it
	// compiles the complete selfhost module graph. Drop the large Stage 0 KIR
	// payload before launching it so this test process does not retain it.
	kir = nil
	runtime.GC()
	debug.FreeOSMemory()

	generatedCompiler := filepath.Join(dir, "source-kir-compiler")
	maxWallMS := fmt.Sprint(lock.BootstrapWallMS)
	maxInstructions := fmt.Sprint(lock.BootstrapInstructionLimit)
	bootstrapKIRLimit := fmt.Sprint(lock.SourceCompilerKIRMaxBytes)
	bootstrapArrayLimit := fmt.Sprint(lock.SourceCompilerKIRMaxArrayElements)
	runSourceCompiler := exec.Command(stage0Path, "--max-memory", bootstrapMemoryLimit, "--max-artifact", bootstrapKIRLimit, "--max-array-elements", bootstrapArrayLimit, "--max-instructions", maxInstructions, "--max-wall-ms", maxWallMS, "run", compilerPath, compilerPath, generatedCompiler, "linux-amd64")
	if output, err := runSourceCompiler.CombinedOutput(); err != nil {
		t.Fatalf("Stage 0 failed to compile the source compiler through its typed source path: %v; output: %s", err, output)
	}
	if err := os.Remove(kirFile); err != nil {
		t.Fatalf("release the separately emitted source compiler KIR payload: %v", err)
	}
	runtime.GC()
	debug.FreeOSMemory()
	t.Logf("Stage 0 rebuilt Stage 1 through the typed source path after separately emitting %d-byte portable KIR", kirSize)
	compilerELF, err := os.ReadFile(generatedCompiler)
	if err != nil {
		t.Fatalf("stage35 dynamic backend did not write compiler ELF: %v", err)
	}
	assertLinuxAMD64ELF(t, compilerELF, "stage35 generated source compiler")
	verifyBootstrapHash(t, lock, verifiedHashes, "stage1-source-kir-compiler.elf", compilerELF)
	stage1Seed, err := os.ReadFile(filepath.Join(root, "..", "..", filepath.FromSlash(lock.Stage1SeedPath)))
	if err != nil {
		t.Fatalf("read checked-in Stage 1 seed %q: %v", lock.Stage1SeedPath, err)
	}
	if !bytes.Equal(compilerELF, stage1Seed) {
		t.Fatalf("Stage 0 rebuilt Stage 1 compiler differs from checked-in seed %q", lock.Stage1SeedPath)
	}
	if err := os.Chmod(generatedCompiler, 0o700); err != nil {
		t.Fatal(err)
	}
	generatedProgram := filepath.Join(dir, "bootstrap-program")
	compilerOutput, err := exec.Command(generatedCompiler, fixturePath, generatedProgram).CombinedOutput()
	if err != nil {
		t.Fatalf("stage35 generated compiler failed to compile fixture: %v; output: %s", err, compilerOutput)
	}
	programELF, err := os.ReadFile(generatedProgram)
	if err != nil {
		t.Fatalf("stage35 generated compiler did not write fixture ELF: %v", err)
	}
	assertLinuxAMD64ELF(t, programELF, "stage35 generated fixture")
	if err := os.Chmod(generatedProgram, 0o700); err != nil {
		t.Fatal(err)
	}
	programOutput, err := exec.Command(generatedProgram).CombinedOutput()
	if err != nil {
		t.Fatalf("stage35 generated fixture ELF failed: %v; output: %s", err, programOutput)
	}
	if string(programOutput) != "hello from bootstrap\n" {
		t.Fatalf("unexpected stage35 generated fixture output %q", programOutput)
	}
	t.Log("stage35 generated compiler compiled and ran the fixture")
	runStage38EnumMatchFixture(t, generatedCompiler, enumMatchFixturePath, "stage1")
	runStage37ModuleTypeFixture(t, generatedCompiler, "stage1")

	frontendSource, err := os.ReadFile(compilerPath)
	if err != nil {
		t.Fatal(err)
	}
	frontendText := strings.ReplaceAll(string(frontendSource), "\r\n", "\n")
	verifyBootstrapHash(t, lock, verifiedHashes, "source_kir_compiler.kry", []byte(frontendText))
	const backendImport = "import \"dynamic_backend\"\n"
	if !strings.HasPrefix(frontendText, backendImport) {
		t.Fatalf("source compiler no longer starts with expected backend import %q", backendImport)
	}
	backendSource, err := os.ReadFile(filepath.Join(selfhost, "dynamic_backend.kry"))
	if err != nil {
		t.Fatal(err)
	}
	backendText := strings.ReplaceAll(string(backendSource), "\r\n", "\n")
	verifyBootstrapHash(t, lock, verifiedHashes, "dynamic_backend.kry", []byte(backendText))
	validatorSource, err := os.ReadFile(filepath.Join(selfhost, "validated_kir.kry"))
	if err != nil {
		t.Fatal(err)
	}
	validatorText := strings.ReplaceAll(string(validatorSource), "\r\n", "\n")
	verifyBootstrapHash(t, lock, verifiedHashes, "validated_kir.kry", []byte(validatorText))
	kirArenaSource, err := os.ReadFile(filepath.Join(selfhost, "kir_arena.kry"))
	if err != nil {
		t.Fatal(err)
	}
	kirArenaText := strings.ReplaceAll(string(kirArenaSource), "\r\n", "\n")
	verifyBootstrapHash(t, lock, verifiedHashes, "kir_arena.kry", []byte(kirArenaText))
	typedArenaSource, err := os.ReadFile(filepath.Join(selfhost, "kir_typed_arena.kry"))
	if err != nil {
		t.Fatal(err)
	}
	typedArenaText := strings.ReplaceAll(string(typedArenaSource), "\r\n", "\n")
	verifyBootstrapHash(t, lock, verifiedHashes, "kir_typed_arena.kry", []byte(typedArenaText))
	if !strings.Contains(validatorText, "import \"kir_typed_arena\"") {
		t.Fatal("validated KIR no longer imports its locked typed arena module")
	}
	const backendImports = "import \"elf_backend\"\nimport \"native_image\"\nimport \"validated_kir\"\n"
	if !strings.HasPrefix(backendText, backendImports) {
		t.Fatalf("dynamic backend no longer starts with expected backend imports %q", backendImports)
	}
	elfSource, err := os.ReadFile(filepath.Join(selfhost, "elf_backend.kry"))
	if err != nil {
		t.Fatal(err)
	}
	elfText := strings.ReplaceAll(string(elfSource), "\r\n", "\n")
	verifyBootstrapHash(t, lock, verifiedHashes, "elf_backend.kry", []byte(elfText))
	nativeImageSource, err := os.ReadFile(filepath.Join(selfhost, "native_image.kry"))
	if err != nil {
		t.Fatal(err)
	}
	nativeImageText := strings.ReplaceAll(string(nativeImageSource), "\r\n", "\n")
	verifyBootstrapHash(t, lock, verifiedHashes, "native_image.kry", []byte(nativeImageText))
	peSource, err := os.ReadFile(filepath.Join(selfhost, "pe_backend.kry"))
	if err != nil {
		t.Fatal(err)
	}
	peText := strings.ReplaceAll(string(peSource), "\r\n", "\n")
	verifyBootstrapHash(t, lock, verifiedHashes, "pe_backend.kry", []byte(peText))
	fixtureSource, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatal(err)
	}
	fixtureText := strings.ReplaceAll(string(fixtureSource), "\r\n", "\n")
	verifyBootstrapHash(t, lock, verifiedHashes, "bootstrap-fixture.kry", []byte(fixtureText))
	enumMatchFixtureSource, err := os.ReadFile(enumMatchFixturePath)
	if err != nil {
		t.Fatalf("read Stage 38 enum match fixture: %v", err)
	}
	enumMatchFixtureText := strings.ReplaceAll(string(enumMatchFixtureSource), "\r\n", "\n")
	verifyBootstrapHash(t, lock, verifiedHashes, "enum-match-fixture.kry", []byte(enumMatchFixtureText))
	ffiFixturePath := filepath.Join(selfhost, "fixtures", "windows_ffi_propagation_stage39.kry")
	ffiFixtureSource, err := os.ReadFile(ffiFixturePath)
	if err != nil {
		t.Fatalf("read Stage 39 Windows FFI fixture: %v", err)
	}
	ffiFixtureText := strings.ReplaceAll(string(ffiFixtureSource), "\r\n", "\n")
	verifyBootstrapHash(t, lock, verifiedHashes, "windows-ffi-propagation-fixture.kry", []byte(ffiFixtureText))
	t.Log("stage36 compiling the checked-in compiler module graph through its import resolver")
	secondCompiler := filepath.Join(dir, "second-source-kir-compiler")
	secondCompilerOutput, err := exec.Command(generatedCompiler, compilerPath, secondCompiler).CombinedOutput()
	if err != nil {
		t.Fatalf("stage36 generated compiler failed to compile the bundled frontend/backend source: %v; output: %s", err, secondCompilerOutput)
	}
	t.Log("stage36 generated second-level compiler ELF")
	secondCompilerELF, err := os.ReadFile(secondCompiler)
	if err != nil {
		t.Fatalf("stage36 generated compiler did not write second-level compiler ELF: %v", err)
	}
	assertLinuxAMD64ELF(t, secondCompilerELF, "stage36 second-level source compiler")
	verifyBootstrapHash(t, lock, verifiedHashes, "stage2-source-kir-compiler.elf", secondCompilerELF)
	if err := os.Chmod(secondCompiler, 0o700); err != nil {
		t.Fatal(err)
	}
	secondProgram := filepath.Join(dir, "second-bootstrap-program")
	secondOutput, err := exec.Command(secondCompiler, fixturePath, secondProgram).CombinedOutput()
	if err != nil {
		t.Fatalf("stage36 second-level compiler failed to compile fixture: %v; output: %s", err, secondOutput)
	}
	secondProgramELF, err := os.ReadFile(secondProgram)
	if err != nil {
		t.Fatalf("stage36 second-level compiler did not write fixture ELF: %v", err)
	}
	assertLinuxAMD64ELF(t, secondProgramELF, "stage36 second-level generated fixture")
	if err := os.Chmod(secondProgram, 0o700); err != nil {
		t.Fatal(err)
	}
	secondProgramOutput, err := exec.Command(secondProgram).CombinedOutput()
	if err != nil {
		t.Fatalf("stage36 second-level generated fixture failed: %v; output: %s", err, secondProgramOutput)
	}
	if string(secondProgramOutput) != "hello from bootstrap\n" {
		t.Fatalf("unexpected stage36 second-level fixture output %q", secondProgramOutput)
	}
	t.Log("stage36 second-level compiler compiled and ran the fixture")
	runStage38EnumMatchFixture(t, secondCompiler, enumMatchFixturePath, "stage2")
	runStage37ModuleTypeFixture(t, secondCompiler, "stage2")

	invalidMatch := "enum Mode { Idle, Ready }\nfn main() -> Nil { match Mode::Ready { Mode::Ready => {} } }\n"
	if err := os.WriteFile(invalidPath, []byte(invalidMatch), 0o600); err != nil {
		t.Fatal(err)
	}
	invalidOutput, invalidErr := exec.Command(secondCompiler, invalidPath, filepath.Join(dir, "invalid-output")).CombinedOutput()
	if invalidErr == nil {
		t.Fatalf("stage36 second-level compiler accepted invalid source: %s", invalidOutput)
	}
	if !strings.Contains(string(invalidOutput), "non-exhaustive match") {
		t.Fatalf("stage36 second-level compiler returned an unexpected invalid-source diagnostic (exit %v): %s", invalidErr, invalidOutput)
	}

	geometrySource := filepath.Join(dir, "geometry.kry")
	geometry := `pub struct Point { x: Int, y: Int }
pub fn translate(point: Point, delta: Int) -> Point {
    return Point { x: point.x + delta, y: point.y - delta }
}
`
	if err := os.WriteFile(geometrySource, []byte(geometry), 0o600); err != nil {
		t.Fatal(err)
	}
	modesSource := filepath.Join(dir, "modes.kry")
	if err := os.WriteFile(modesSource, []byte("pub enum Mode { Idle, Ready }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	windowsSource := filepath.Join(dir, "windows-program.kry")
	program := `import "geometry"
import "modes"
fn main() -> Nil {
    let point = translate(Point { x: 40, y: 2 }, 2)
    println(mode_name(Mode::Ready))
    println(point.x + point.y)
}
fn mode_name(mode: Mode) -> String {
    match mode {
        Mode::Idle => { return "Mode::Idle" }
        Mode::Ready => { return "Mode::Ready" }
    }
}
`
	if err := os.WriteFile(windowsSource, []byte(program), 0o600); err != nil {
		t.Fatal(err)
	}
	windowsPEPath := filepath.Join(dir, "windows-program.exe")
	// The generated compiler serializes PE directly. Give it a PATH containing
	// no executables so it cannot resolve Go, C, an assembler, or a linker by name.
	emptyToolPath := filepath.Join(dir, "empty-tool-path")
	if err := os.Mkdir(emptyToolPath, 0o700); err != nil {
		t.Fatalf("create empty tool PATH: %v", err)
	}
	compileEnv := make([]string, 0, len(os.Environ())+1)
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "PATH=") {
			compileEnv = append(compileEnv, entry)
		}
	}
	compileEnv = append(compileEnv, "PATH="+emptyToolPath)
	compilePE := exec.Command(secondCompiler, windowsSource, windowsPEPath, "windows-amd64")
	compilePE.Env = compileEnv
	windowsPEOutput, err := compilePE.CombinedOutput()
	if err != nil {
		t.Fatalf("stage36 second-level compiler failed to emit Windows PE: %v; output: %s", err, windowsPEOutput)
	}
	t.Log("stage36 Stage 2 compiler emitted PE with PATH pointing to an empty directory")
	windowsPEBytes, err := os.ReadFile(windowsPEPath)
	if err != nil {
		t.Fatalf("stage36 second-level compiler did not write Windows PE: %v", err)
	}
	windowsPE, err := pe.NewFile(bytes.NewReader(windowsPEBytes))
	if err != nil {
		t.Fatalf("stage36 second-level compiler emitted invalid PE: %v", err)
	}
	if windowsPE.Machine != pe.IMAGE_FILE_MACHINE_AMD64 {
		t.Fatalf("stage36 second-level compiler emitted PE machine %#x, want amd64", windowsPE.Machine)
	}
	if _, ok := windowsPE.OptionalHeader.(*pe.OptionalHeader64); !ok {
		t.Fatal("stage36 second-level compiler emitted PE32, want PE32+")
	}
	t.Log("stage36 second-level compiler emitted a valid Windows amd64 PE32+ executable with imported struct and exhaustive enum match")
	if artifactPath := os.Getenv("KRY_STAGE36_WINDOWS_PE_OUTPUT"); artifactPath != "" {
		if err := os.MkdirAll(filepath.Dir(artifactPath), 0o700); err != nil {
			t.Fatalf("create Stage36 Windows PE artifact directory: %v", err)
		}
		if err := os.WriteFile(artifactPath, windowsPEBytes, 0o700); err != nil {
			t.Fatalf("write Stage36 Windows PE artifact: %v", err)
		}
		t.Logf("saved Stage2-generated Windows PE for native execution: %s", artifactPath)
	}

	thirdCompiler := filepath.Join(dir, "third-source-kir-compiler")
	thirdCompilerOutput, err := exec.Command(secondCompiler, compilerPath, thirdCompiler).CombinedOutput()
	if err != nil {
		t.Fatalf("stage3 second-level compiler failed to rebuild itself from the bundled sources: %v; output: %s", err, thirdCompilerOutput)
	}
	thirdCompilerELF, err := os.ReadFile(thirdCompiler)
	if err != nil {
		t.Fatalf("stage3 compiler did not write its rebuilt ELF: %v", err)
	}
	assertLinuxAMD64ELF(t, thirdCompilerELF, "stage3 self-rebuilt source compiler")
	verifyBootstrapHash(t, lock, verifiedHashes, "stage3-source-kir-compiler.elf", thirdCompilerELF)
	if !bytes.Equal(secondCompilerELF, thirdCompilerELF) {
		t.Fatalf("stage3 self-rebuild was not byte-reproducible: Stage 2 sha256=%x Stage 3 sha256=%x", sha256.Sum256(secondCompilerELF), sha256.Sum256(thirdCompilerELF))
	}
	if err := os.Chmod(thirdCompiler, 0o700); err != nil {
		t.Fatalf("make Stage 3 compiler executable: %v", err)
	}
	runStage38EnumMatchFixture(t, thirdCompiler, enumMatchFixturePath, "stage3")
	if len(verifiedHashes) != len(lock.SHA256) {
		t.Fatalf("verified %d bootstrap hashes, but lock contains %d", len(verifiedHashes), len(lock.SHA256))
	}
	t.Logf("stage3 second-level compiler rebuilt itself byte-for-byte; sha256=%x", sha256.Sum256(thirdCompilerELF))
}

func linuxAvailableMemoryAndSwapBytes() (uint64, bool) {
	meminfo, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, false
	}
	var availableMemory, freeSwap uint64
	foundMemory, foundSwap := false, false
	for _, line := range strings.Split(string(meminfo), "\n") {
		if !strings.HasPrefix(line, "MemAvailable:") && !strings.HasPrefix(line, "SwapFree:") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 3 || fields[2] != "kB" {
			return 0, false
		}
		kib, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil || kib > ^uint64(0)/1024 {
			return 0, false
		}
		if fields[0] == "MemAvailable:" {
			availableMemory, foundMemory = kib*1024, true
		} else {
			freeSwap, foundSwap = kib*1024, true
		}
	}
	if !foundMemory || !foundSwap || availableMemory > ^uint64(0)-freeSwap {
		return 0, false
	}
	return availableMemory + freeSwap, true
}

func TestLinuxAvailableMemoryAndSwapBytes(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux memory information is only available on Linux")
	}
	available, ok := linuxAvailableMemoryAndSwapBytes()
	if !ok || available == 0 {
		t.Fatal("could not read positive MemAvailable and SwapFree values from /proc/meminfo")
	}
}

func TestSelfhostSourceCompilerEmitsKIRv6AcceptedByDecodeMIR(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	compilerPath := filepath.Join(root, "..", "..", "selfhost", "source_kir_compiler.kry")
	compiler, diagnostic := LoadProgram(compilerPath, DefaultLimits(), "")
	if diagnostic != nil {
		t.Fatalf("load self-hosted compiler: %s", diagnostic.Message)
	}
	checker, diagnostic := Check(compiler, DefaultLimits())
	if diagnostic != nil {
		t.Fatalf("check self-hosted compiler: %s", diagnostic.Message)
	}
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "main.kry")
	const source = "fn increment(value: Int) -> Int { // π🙂 byte offsets\n" +
		"  let mut next = value\n" +
		"  next = next + 1\n" +
		"  return next\n" +
		"}\n" +
		"fn fail() -> Result[Json, String] { return err(\"failure\") }\n" +
		"fn empty_text() -> Option[String] { return none() }\n" +
		"fn json_success() -> Result[Int, Json] { return ok(1) }\n" +
		"fn main() -> Nil {\n" +
		"  let text_count: Int = len(\"π\")\n" +
		"  let byte_count: Int = len(string_to_bytes(\"π\"))\n" +
		"  println(text_count)\n" +
		"  println(byte_count)\n" +
		"  for item in [increment(2)] {\n" +
		"    println(item)\n" +
		"  }\n" +
		"}\n"
	if err := os.WriteFile(sourcePath, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	kirPath := filepath.Join(dir, "main.kir")
	r, diagnostic := NewRuntimeWithArgs(compiler, checker, DefaultLimits(), Sandbox{}, []string{"--emit-kir", sourcePath, kirPath})
	if diagnostic != nil {
		t.Fatalf("create self-hosted compiler runtime: %s", diagnostic.Message)
	}
	if diagnostic := r.run(); diagnostic != nil {
		t.Fatalf("self-hosted compiler KIR emission failed: %s", diagnostic.Message)
	}
	data, err := os.ReadFile(kirPath)
	if err != nil {
		t.Fatalf("read self-hosted KIR: %v", err)
	}
	if got := strings.Count(string(data), `"call_target":"builtin:len"`); got != 2 {
		t.Fatalf("KIR has %d resolved len calls, want 2", got)
	}
	mir, err := DecodeMIR(data, DefaultLimits())
	if err != nil {
		t.Fatalf("DecodeMIR rejected self-hosted KIR: %v", err)
	}
	document, err := mir.documentView()
	if err != nil {
		t.Fatal(err)
	}
	if document.Version != KIRVersion {
		t.Fatalf("self-hosted KIR version = %d, want %d", document.Version, KIRVersion)
	}
	goProgram, diagnostic := Parse(&Source{Name: "main.kry", Text: source}, DefaultLimits())
	if diagnostic != nil {
		t.Fatalf("parse parity source with Go frontend: %s", diagnostic.Message)
	}
	goChecker, diagnostic := Check(goProgram, DefaultLimits())
	if diagnostic != nil {
		t.Fatalf("check parity source with Go frontend: %s", diagnostic.Message)
	}
	goMIR, err := CompileMIR(goProgram, goChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatalf("compile parity source directly to Go MIR: %v", err)
	}
	for index, expression := range goMIR.arena.Expressions {
		if expression.Value.Kind != "unary" && expression.Value.Kind != "binary" && expression.Value.Operator != "" {
			t.Errorf("Go KIR expression %d of kind %q has unexpected operator %q", index, expression.Value.Kind, expression.Value.Operator)
		}
	}
	goDocument, err := goMIR.documentView()
	if err != nil {
		t.Fatal(err)
	}
	normalizeKIRCrossCompilerView(reflect.ValueOf(goDocument))
	normalizeKIRCrossCompilerView(reflect.ValueOf(document))
	if !reflect.DeepEqual(goDocument, document) {
		goJSON, _ := json.Marshal(goDocument)
		selfhostJSON, _ := json.Marshal(document)
		index := 0
		for index < len(goJSON) && index < len(selfhostJSON) && goJSON[index] == selfhostJSON[index] {
			index++
		}
		start := index - 80
		if start < 0 {
			start = 0
		}
		goEnd, selfhostEnd := index+160, index+160
		if goEnd > len(goJSON) {
			goEnd = len(goJSON)
		}
		if selfhostEnd > len(selfhostJSON) {
			selfhostEnd = len(selfhostJSON)
		}
		t.Fatalf("Go checked-source lowering and self-hosted KIR decoding differ in the normalized KIR view (Go len %d, selfhost len %d, byte %d): Go %s; selfhost %s", len(goJSON), len(selfhostJSON), index, goJSON[start:goEnd], selfhostJSON[start:selfhostEnd])
	}
	if len(document.Functions) != 5 {
		t.Fatalf("self-hosted KIR has %d functions, want 5", len(document.Functions))
	}
	var increment, fail, emptyText, jsonSuccess, main *KIRFunction
	for _, function := range document.Functions {
		if strings.HasSuffix(function.Name, "increment") {
			increment = function
		}
		if strings.HasSuffix(function.Name, "fail") {
			fail = function
		}
		if strings.HasSuffix(function.Name, "empty_text") {
			emptyText = function
		}
		if strings.HasSuffix(function.Name, "json_success") {
			jsonSuccess = function
		}
		if function.Name == "main" {
			main = function
		}
	}
	if increment == nil || fail == nil || emptyText == nil || jsonSuccess == nil || main == nil {
		t.Fatalf("self-hosted KIR is missing expected functions: %#v", document.Functions)
	}
	if fail.Return != "Result[Json,String]" || len(fail.Body) != 1 || fail.Body[0].Return == nil || fail.Body[0].Return.Type != fail.Return {
		t.Fatalf("self-hosted return err(...) type = %#v, want %s", fail, "Result[Json,String]")
	}
	if emptyText.Return != "Option[String]" || len(emptyText.Body) != 1 || emptyText.Body[0].Return == nil || emptyText.Body[0].Return.Type != emptyText.Return {
		t.Fatalf("self-hosted return none() type = %#v, want Option[String]", emptyText)
	}
	if jsonSuccess.Return != "Result[Int,Json]" || len(jsonSuccess.Body) != 1 || jsonSuccess.Body[0].Return == nil || jsonSuccess.Body[0].Return.Type != jsonSuccess.Return {
		t.Fatalf("self-hosted return ok(...) type = %#v, want Result[Int,Json]", jsonSuccess)
	}
	badSourcePath := filepath.Join(dir, "bad-return.kry")
	if err := os.WriteFile(badSourcePath, []byte("fn bad() -> Result[Json, String] { return err(1) }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	badKIRPath := filepath.Join(dir, "bad-return.kir")
	badRuntime, diagnostic := NewRuntimeWithArgs(compiler, checker, DefaultLimits(), Sandbox{}, []string{"--emit-kir", badSourcePath, badKIRPath})
	if diagnostic != nil {
		t.Fatalf("create self-hosted compiler runtime for mismatched err payload: %s", diagnostic.Message)
	}
	if diagnostic := badRuntime.run(); diagnostic == nil {
		badKIR, err := os.ReadFile(badKIRPath)
		if err != nil {
			t.Fatalf("read KIR with mismatched err payload: %v", err)
		}
		if _, err := DecodeMIR(badKIR, DefaultLimits()); err == nil {
			t.Fatal("DecodeMIR accepted err payload with a type incompatible with the declared return")
		}
	}
	if increment.Source != "main.kry" || increment.Line != 1 || increment.Column != 1 {
		t.Fatalf("increment source location = %s:%d:%d, want main.kry:1:1", increment.Source, increment.Line, increment.Column)
	}
	if increment.Span == nil || increment.Span.Start != 0 || increment.Span.End <= increment.Span.Start {
		t.Fatalf("self-hosted function is missing its full byte span: %#v", increment.Span)
	}
	if len(increment.Params) != 1 || increment.Params[0].Binding == nil {
		t.Fatalf("increment parameter has no resolved binding: %#v", increment.Params)
	}
	parameterBinding := increment.Params[0].Binding
	if parameterBinding.Name != "value" || parameterBinding.Type != "Int" || parameterBinding.Mutable || parameterBinding.Source != "main.kry" || parameterBinding.Line != 1 || parameterBinding.Column != 14 {
		t.Fatalf("increment parameter binding metadata is incorrect: %#v", parameterBinding)
	}
	if parameterBinding.Span == nil || parameterBinding.ID != kirBindingIDFromParts(parameterBinding.Name, parameterBinding.Source, parameterBinding.Span.Start, parameterBinding.Line, parameterBinding.Column) {
		t.Fatalf("self-hosted parameter binding is missing its canonical v6 identity: %#v", parameterBinding)
	}
	letStatement := increment.Body[0]
	wantBindingStart := strings.Index(source, "next")
	if letStatement.Span == nil || letStatement.Span.Start != strings.Index(source, "let mut next") || letStatement.Span.End <= letStatement.Span.Start || letStatement.Binding.Span == nil || letStatement.Binding.Span.Start != wantBindingStart {
		t.Fatalf("self-hosted binding or statement byte spans are incorrect: statement=%#v binding=%#v", letStatement.Span, letStatement.Binding)
	}
	if main.Source != "main.kry" || main.Line != 9 || main.Column != 1 {
		t.Fatalf("main source location = %s:%d:%d, want main.kry:9:1", main.Source, main.Line, main.Column)
	}
	if len(main.Body) != 5 || main.Body[4].Kind != "for" || main.Body[4].Binding == nil {
		t.Fatalf("main loop has no resolved declaration binding: %#v", main.Body)
	}
	loopBinding := main.Body[4].Binding
	if loopBinding.Name != "item" || loopBinding.Type != "Int" || loopBinding.Mutable || loopBinding.Source != "main.kry" || loopBinding.Line != 14 || loopBinding.Column != 7 {
		t.Fatalf("loop binding metadata is incorrect: %#v", loopBinding)
	}
	fixtures := []string{
		"source_dynamic_stage3.kry",
		"source_scalar_functions_stage5.kry",
		"source_option_result_stage8.kry",
		"source_nested_generics_stage10.kry",
		"source_loop_control_stage11.kry",
		"source_public_function_stage12.kry",
		"source_opaque_abi_stage13.kry",
		"source_enum_match_stage38.kry",
		"windows_ffi_propagation_stage39.kry",
	}
	for _, fixtureName := range fixtures {
		t.Run(fixtureName, func(t *testing.T) {
			fixturePath := filepath.Join(root, "..", "..", "selfhost", "fixtures", fixtureName)
			fixtureKIRPath := filepath.Join(t.TempDir(), "fixture.kir")
			runtime, diagnostic := NewRuntimeWithArgs(compiler, checker, DefaultLimits(), Sandbox{}, []string{"--emit-kir", fixturePath, fixtureKIRPath})
			if diagnostic != nil {
				t.Fatalf("create self-hosted compiler runtime: %s", diagnostic.Message)
			}
			if diagnostic := runtime.run(); diagnostic != nil {
				t.Fatalf("self-hosted KIR emission failed: %s", diagnostic.Message)
			}
			fixtureKIR, err := os.ReadFile(fixtureKIRPath)
			if err != nil {
				t.Fatalf("read self-hosted KIR: %v", err)
			}
			decoded, err := DecodeMIR(fixtureKIR, DefaultLimits())
			if err != nil {
				t.Fatalf("DecodeMIR rejected self-hosted KIR: %v", err)
			}
			decodedDocument, err := decoded.documentView()
			if err != nil {
				t.Fatal(err)
			}
			if decodedDocument.Version != KIRVersion {
				t.Fatalf("self-hosted KIR version = %d, want %d", decodedDocument.Version, KIRVersion)
			}
		})
	}
}

func normalizeKIRCrossCompilerView(value reflect.Value) {
	if !value.IsValid() {
		return
	}
	switch value.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !value.IsNil() {
			normalizeKIRCrossCompilerView(value.Elem())
		}
	case reflect.Struct:
		structureName := value.Type().Name()
		for index := 0; index < value.NumField(); index++ {
			field := value.Field(index)
			if !field.CanSet() {
				continue
			}
			fieldName := value.Type().Field(index).Name
			if field.Kind() == reflect.String {
				text := field.String()
				switch fieldName {
				case "Module":
					text = ""
				case "Name":
					if structureName == "KIRFunction" {
						text = strings.TrimPrefix(text, "kry_module_root_")
					} else if structureName == "KIRExpr" && value.FieldByName("Kind").String() == "call" && strings.HasPrefix(value.FieldByName("CallTarget").String(), "function:kry_module_root_") {
						text = strings.TrimPrefix(text, "kry_module_root_")
					} else {
						text = normalizeKIRTypeName(text)
					}
				case "CallTarget":
					if strings.HasPrefix(text, "function:kry_module_root_") {
						text = "function:" + strings.TrimPrefix(text, "function:kry_module_root_")
					}
				case "Type", "Return", "StructName", "StructType", "EnumType", "Trait":
					text = normalizeKIRTypeName(text)
				}
				field.SetString(text)
				continue
			}
			normalizeKIRCrossCompilerView(field)
		}
	case reflect.Slice:
		if value.Len() == 0 {
			value.Set(reflect.Zero(value.Type()))
			return
		}
		for index := 0; index < value.Len(); index++ {
			normalizeKIRCrossCompilerView(value.Index(index))
		}
	}
}

func normalizeKIRTypeName(value string) string {
	value = strings.TrimPrefix(value, "@kry_type_module_root_")
	value = strings.TrimPrefix(value, "@kry_enum_module_root_")
	return strings.ReplaceAll(value, " ", "")
}

func TestSelfhostValidatorRejectsMalformedKIRFromGeneratedAPI(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "validated_kir_malformed_test.kry")
	program, diagnostic := LoadProgram(fixture, DefaultLimits(), "")
	if diagnostic != nil {
		t.Fatalf("load malformed KIR validator fixture: %s", diagnostic.Message)
	}
	checker, diagnostic := Check(program, DefaultLimits())
	if diagnostic != nil {
		t.Fatalf("check malformed KIR validator fixture: %s", diagnostic.Message)
	}
	runtime, diagnostic := NewRuntime(program, checker, DefaultLimits(), Sandbox{})
	if diagnostic != nil {
		t.Fatalf("create malformed KIR validator runtime: %s", diagnostic.Message)
	}
	if diagnostic := runtime.run(); diagnostic != nil {
		t.Fatalf("malformed KIR validator fixture failed at %s:%d:%d: %s", diagnostic.Source, diagnostic.Line, diagnostic.Column, diagnostic.Message)
	}
}

func TestStage3SourceKIRCompilerMatchesDirectELFOracle(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "source_dynamic_stage3.kry")
	compiler := filepath.Join(root, "..", "..", "selfhost", "source_kir_compiler.kry")
	fixtureProgram, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	fixtureChecker, d := Check(fixtureProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	compilerProgram, d := LoadProgram(compiler, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	compilerChecker, d := Check(compilerProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	dir := t.TempDir()
	outputPath := filepath.Join(dir, "source-stage3")
	r, d := NewRuntimeWithArgs(compilerProgram, compilerChecker, DefaultLimits(), Sandbox{}, []string{fixture, outputPath})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("stage3 source KIR compiler failed: %s", d.Message)
	}
	got, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	want, err := BuildDirectELF(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	assertNativeArtifact(t, got, "stage3 source KIR self-hosted output")
	assertNativeArtifact(t, want, "stage3 source KIR direct ELF oracle")
}

func TestStage3SourceKIRCompilerTextRangeBoundaries(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "source_text_ranges_stage4.kry")
	compiler := filepath.Join(root, "..", "..", "selfhost", "source_kir_compiler.kry")
	fixtureProgram, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	fixtureChecker, d := Check(fixtureProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	compilerProgram, d := LoadProgram(compiler, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	compilerChecker, d := Check(compilerProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	dir := t.TempDir()
	outputPath := filepath.Join(dir, "source-text-ranges-stage4")
	r, d := NewRuntimeWithArgs(compilerProgram, compilerChecker, DefaultLimits(), Sandbox{}, []string{fixture, outputPath})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("stage4 source text-range compiler failed: %s", d.Message)
	}
	got, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	want, err := BuildDirectELF(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	assertLinuxAMD64ELF(t, got, "stage4 source text-range self-hosted output")
	assertLinuxAMD64ELF(t, want, "stage4 source text-range direct ELF oracle")
	if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
		selfhostPath := filepath.Join(dir, "source-text-ranges-selfhost.run")
		oraclePath := filepath.Join(dir, "source-text-ranges-oracle.run")
		if err := os.WriteFile(selfhostPath, got, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(oraclePath, want, 0o700); err != nil {
			t.Fatal(err)
		}
		gotOutput, err := exec.Command(selfhostPath).Output()
		if err != nil {
			t.Fatalf("self-hosted text-range ELF failed: %v", err)
		}
		wantOutput, err := exec.Command(oraclePath).Output()
		if err != nil {
			t.Fatalf("direct text-range ELF failed: %v", err)
		}
		wantText := "\nx\nabc\na\nb\nquote: \"\nslash: \\\ncr:\r\nlf:\n\ntab:\t\n"
		if string(gotOutput) != wantText || !bytes.Equal(gotOutput, wantOutput) {
			t.Fatalf("text-range output = %q, direct ELF = %q; want %q", gotOutput, wantOutput, wantText)
		}
	}
}

func TestStage3SourceKIRCompilerRejectsUnsupportedSyntax(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	compiler := filepath.Join(root, "..", "..", "selfhost", "source_kir_compiler.kry")
	compilerProgram, d := LoadProgram(compiler, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	compilerChecker, d := Check(compilerProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	dir := t.TempDir()
	inputPath := filepath.Join(dir, "unsupported.kry")
	outputPath := filepath.Join(dir, "unsupported-output")
	if err := os.WriteFile(inputPath, []byte("defer { println(\"later\") }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r, d := NewRuntimeWithArgs(compilerProgram, compilerChecker, DefaultLimits(), Sandbox{}, []string{inputPath, outputPath})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d == nil {
		t.Fatal("unsupported source syntax was accepted")
	} else if !strings.Contains(d.Message, "unsupported statement") {
		t.Fatalf("unexpected unsupported-syntax diagnostic: %s", d.Message)
	}
}

func TestStage5SourceFunctionFrontendMatchesDirectELFOracle(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "source_scalar_functions_stage5.kry")
	compiler := filepath.Join(root, "..", "..", "selfhost", "source_kir_compiler.kry")
	fixtureProgram, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	fixtureChecker, d := Check(fixtureProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	compilerProgram, d := LoadProgram(compiler, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	compilerChecker, d := Check(compilerProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	dir := t.TempDir()
	outputPath := filepath.Join(dir, "source-stage5")
	r, d := NewRuntimeWithArgs(compilerProgram, compilerChecker, DefaultLimits(), Sandbox{}, []string{fixture, outputPath})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("stage5 source function compiler failed: %s", d.Message)
	}
	got, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	want, err := BuildDirectELF(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	assertNativeArtifact(t, got, "stage5 source function self-hosted output")
	assertNativeArtifact(t, want, "stage5 source function direct ELF oracle")
}

func TestStage4KryndelFunctionBackendMatchesDirectELFOracle(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "function_output.kry")
	backend := filepath.Join(root, "..", "..", "selfhost", "kir_backend.kry")
	fixtureProgram, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	fixtureChecker, d := Check(fixtureProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	backendProgram, d := LoadProgram(backend, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	backendChecker, d := Check(backendProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	kir, err := EmitKIR(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	kirPath := filepath.Join(dir, "functions.kir")
	outputPath := filepath.Join(dir, "functions-stage4")
	if err := os.WriteFile(kirPath, kir, 0o600); err != nil {
		t.Fatal(err)
	}
	r, d := NewRuntimeWithArgs(backendProgram, backendChecker, DefaultLimits(), Sandbox{}, []string{kirPath, outputPath})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("function backend failed: %s", d.Message)
	}
	got, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	want, err := BuildDirectELF(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	assertNativeArtifact(t, got, "stage4 function self-hosted output")
	assertNativeArtifact(t, want, "stage4 function direct ELF oracle")
}

func TestStage4ScalarFunctionABIParities(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "scalar_function_output.kry")
	backend := filepath.Join(root, "..", "..", "selfhost", "kir_backend.kry")
	fixtureProgram, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	fixtureChecker, d := Check(fixtureProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	backendProgram, d := LoadProgram(backend, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	backendChecker, d := Check(backendProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	kir, err := EmitKIR(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	kirPath := filepath.Join(dir, "scalar-functions.kir")
	outputPath := filepath.Join(dir, "scalar-functions-stage4")
	if err := os.WriteFile(kirPath, kir, 0o600); err != nil {
		t.Fatal(err)
	}
	r, d := NewRuntimeWithArgs(backendProgram, backendChecker, DefaultLimits(), Sandbox{}, []string{kirPath, outputPath})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("scalar function backend failed: %s", d.Message)
	}
	got, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	want, err := BuildDirectELF(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	assertNativeArtifact(t, got, "stage4 scalar-function self-hosted output")
	assertNativeArtifact(t, want, "stage4 scalar-function direct ELF oracle")
}

func TestStage6ArrayRuntimeParities(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "array_runtime_stage6.kry")
	backend := filepath.Join(root, "..", "..", "selfhost", "kir_backend.kry")
	fixtureProgram, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	fixtureChecker, d := Check(fixtureProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	backendProgram, d := LoadProgram(backend, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	backendChecker, d := Check(backendProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	kir, err := EmitKIR(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	kirPath := filepath.Join(dir, "arrays.kir")
	outputPath := filepath.Join(dir, "arrays-stage6")
	if err := os.WriteFile(kirPath, kir, 0o600); err != nil {
		t.Fatal(err)
	}
	r, d := NewRuntimeWithArgs(backendProgram, backendChecker, DefaultLimits(), Sandbox{}, []string{kirPath, outputPath})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("array runtime backend failed: %s", d.Message)
	}
	got, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	want, err := BuildDirectELF(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	assertNativeArtifact(t, got, "stage6 array self-hosted output")
	assertNativeArtifact(t, want, "stage6 array direct ELF oracle")
}

func TestStage7OptionResultRuntimeParities(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "option_result_runtime_stage7.kry")
	backend := filepath.Join(root, "..", "..", "selfhost", "kir_backend.kry")
	fixtureProgram, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	fixtureChecker, d := Check(fixtureProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	backendProgram, d := LoadProgram(backend, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	backendChecker, d := Check(backendProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	kir, err := EmitKIR(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	kirPath := filepath.Join(dir, "option-result.kir")
	outputPath := filepath.Join(dir, "option-result-stage7")
	if err := os.WriteFile(kirPath, kir, 0o600); err != nil {
		t.Fatal(err)
	}
	r, d := NewRuntimeWithArgs(backendProgram, backendChecker, DefaultLimits(), Sandbox{}, []string{kirPath, outputPath})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("Option/Result runtime backend failed: %s", d.Message)
	}
	got, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	want, err := BuildDirectELF(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	assertNativeArtifact(t, got, "stage7 Option/Result self-hosted output")
	assertNativeArtifact(t, want, "stage7 Option/Result direct ELF oracle")
	if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
		runnable := filepath.Join(dir, "option-result-stage7.run")
		if err := os.WriteFile(runnable, got, 0o700); err != nil {
			t.Fatal(err)
		}
		output, err := exec.Command(runnable).Output()
		if err != nil {
			t.Fatalf("self-hosted Option/Result ELF failed to execute: %v", err)
		}
		if string(output) != "true\ntrue\n7\n41\ntrue\ntrue\n42\nbad\n99\n" {
			t.Fatalf("unexpected self-hosted Option/Result output %q", output)
		}
	}
}

func TestStage8SourceOptionResultFrontendParities(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "source_option_result_stage8.kry")
	compiler := filepath.Join(root, "..", "..", "selfhost", "source_kir_compiler.kry")
	fixtureProgram, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	fixtureChecker, d := Check(fixtureProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	compilerProgram, d := LoadProgram(compiler, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	compilerChecker, d := Check(compilerProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	dir := t.TempDir()
	outputPath := filepath.Join(dir, "source-option-result-stage8")
	r, d := NewRuntimeWithArgs(compilerProgram, compilerChecker, DefaultLimits(), Sandbox{}, []string{fixture, outputPath})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("stage8 source Option/Result compiler failed: %s", d.Message)
	}
	got, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	want, err := BuildDirectELF(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	assertNativeArtifact(t, got, "stage8 source Option/Result self-hosted output")
	assertNativeArtifact(t, want, "stage8 source Option/Result direct ELF oracle")
	if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
		runnable := filepath.Join(dir, "source-option-result-stage8.run")
		if err := os.WriteFile(runnable, got, 0o700); err != nil {
			t.Fatal(err)
		}
		output, err := exec.Command(runnable).Output()
		if err != nil {
			t.Fatalf("self-hosted source Option/Result ELF failed to execute: %v", err)
		}
		if string(output) != "true\ntrue\n7\n41\ntrue\ntrue\n42\nbad\n" {
			t.Fatalf("unexpected self-hosted source Option/Result output %q", output)
		}
	}
}

func TestStage9SourceArrayFrontendParities(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "array_runtime_stage6.kry")
	compiler := filepath.Join(root, "..", "..", "selfhost", "source_kir_compiler.kry")
	fixtureProgram, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	fixtureChecker, d := Check(fixtureProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	compilerProgram, d := LoadProgram(compiler, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	compilerChecker, d := Check(compilerProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	dir := t.TempDir()
	outputPath := filepath.Join(dir, "source-array-stage9")
	r, d := NewRuntimeWithArgs(compilerProgram, compilerChecker, DefaultLimits(), Sandbox{}, []string{fixture, outputPath})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("stage9 source Array compiler failed: %s", d.Message)
	}
	got, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	want, err := BuildDirectELF(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	assertNativeArtifact(t, got, "stage9 source Array self-hosted output")
	assertNativeArtifact(t, want, "stage9 source Array direct ELF oracle")
	if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
		runnable := filepath.Join(dir, "source-array-stage9.run")
		if err := os.WriteFile(runnable, got, 0o700); err != nil {
			t.Fatal(err)
		}
		output, err := exec.Command(runnable).Output()
		if err != nil {
			t.Fatalf("self-hosted source Array ELF failed to execute: %v", err)
		}
		if string(output) != "3\n20\n40\n7\n" {
			t.Fatalf("unexpected self-hosted source Array output %q", output)
		}
	}
}

func TestStage10SourceNestedGenericFrontendParities(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "source_nested_generics_stage10.kry")
	compiler := filepath.Join(root, "..", "..", "selfhost", "source_kir_compiler.kry")
	fixtureProgram, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	fixtureChecker, d := Check(fixtureProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	compilerProgram, d := LoadProgram(compiler, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	compilerChecker, d := Check(compilerProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	dir := t.TempDir()
	outputPath := filepath.Join(dir, "source-nested-generics-stage10")
	r, d := NewRuntimeWithArgs(compilerProgram, compilerChecker, DefaultLimits(), Sandbox{}, []string{fixture, outputPath})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("stage10 source nested generic compiler failed: %s", d.Message)
	}
	got, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	want, err := BuildDirectELF(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	assertNativeArtifact(t, got, "stage10 source nested-generic self-hosted output")
	assertNativeArtifact(t, want, "stage10 source nested-generic direct ELF oracle")
	if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
		runnable := filepath.Join(dir, "source-nested-generics-stage10.run")
		if err := os.WriteFile(runnable, got, 0o700); err != nil {
			t.Fatal(err)
		}
		output, err := exec.Command(runnable).Output()
		if err != nil {
			t.Fatalf("self-hosted source nested generic ELF failed to execute: %v", err)
		}
		if string(output) != "true\n8\ntrue\ntrue\n5\n" {
			t.Fatalf("unexpected self-hosted source nested generic output %q", output)
		}
	}
}

func TestStage11SourceLoopControlFrontendParities(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "source_loop_control_stage11.kry")
	compiler := filepath.Join(root, "..", "..", "selfhost", "source_kir_compiler.kry")
	fixtureProgram, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	fixtureChecker, d := Check(fixtureProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	compilerProgram, d := LoadProgram(compiler, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	compilerChecker, d := Check(compilerProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	dir := t.TempDir()
	outputPath := filepath.Join(dir, "source-loop-control-stage11")
	r, d := NewRuntimeWithArgs(compilerProgram, compilerChecker, DefaultLimits(), Sandbox{}, []string{fixture, outputPath})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("stage11 source loop-control compiler failed: %s", d.Message)
	}
	got, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	want, err := BuildDirectELF(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	assertNativeArtifact(t, got, "stage11 source loop-control self-hosted output")
	assertNativeArtifact(t, want, "stage11 source loop-control direct ELF oracle")
	if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
		runnable := filepath.Join(dir, "source-loop-control-stage11.run")
		if err := os.WriteFile(runnable, got, 0o700); err != nil {
			t.Fatal(err)
		}
		output, err := exec.Command(runnable).Output()
		if err != nil {
			t.Fatalf("self-hosted source loop-control ELF failed to execute: %v", err)
		}
		if string(output) != "1\n3\n" {
			t.Fatalf("unexpected self-hosted source loop-control output %q", output)
		}
	}
}

func TestStage12SourcePublicFunctionFrontendParities(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "source_public_function_stage12.kry")
	compiler := filepath.Join(root, "..", "..", "selfhost", "source_kir_compiler.kry")
	fixtureProgram, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	fixtureChecker, d := Check(fixtureProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	compilerProgram, d := LoadProgram(compiler, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	compilerChecker, d := Check(compilerProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	dir := t.TempDir()
	outputPath := filepath.Join(dir, "source-public-function-stage12")
	r, d := NewRuntimeWithArgs(compilerProgram, compilerChecker, DefaultLimits(), Sandbox{}, []string{fixture, outputPath})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("stage12 source public-function compiler failed: %s", d.Message)
	}
	got, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	want, err := BuildDirectELF(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	assertNativeArtifact(t, got, "stage12 source public-function self-hosted output")
	assertNativeArtifact(t, want, "stage12 source public-function direct ELF oracle")
	if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
		runnable := filepath.Join(dir, "source-public-function-stage12.run")
		if err := os.WriteFile(runnable, got, 0o700); err != nil {
			t.Fatal(err)
		}
		output, err := exec.Command(runnable).Output()
		if err != nil {
			t.Fatalf("self-hosted source public-function ELF failed to execute: %v", err)
		}
		if string(output) != "5\n" {
			t.Fatalf("unexpected self-hosted source public-function output %q", output)
		}
	}
}

func TestStage13SourceOpaqueABIFunctionParities(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "source_opaque_abi_stage13.kry")
	compiler := filepath.Join(root, "..", "..", "selfhost", "source_kir_compiler.kry")
	fixtureProgram, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	fixtureChecker, d := Check(fixtureProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	compilerProgram, d := LoadProgram(compiler, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	compilerChecker, d := Check(compilerProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	dir := t.TempDir()
	outputPath := filepath.Join(dir, "source-opaque-abi-stage13")
	r, d := NewRuntimeWithArgs(compilerProgram, compilerChecker, DefaultLimits(), Sandbox{}, []string{fixture, outputPath})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("stage13 source opaque ABI compiler failed: %s", d.Message)
	}
	got, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	want, err := BuildDirectELF(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	assertNativeArtifact(t, got, "stage13 source opaque-ABI self-hosted output")
	assertNativeArtifact(t, want, "stage13 source opaque-ABI direct ELF oracle")
	if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
		runnable := filepath.Join(dir, "source-opaque-abi-stage13.run")
		if err := os.WriteFile(runnable, got, 0o700); err != nil {
			t.Fatal(err)
		}
		output, err := exec.Command(runnable).Output()
		if err != nil {
			t.Fatalf("self-hosted source opaque ABI ELF failed to execute: %v", err)
		}
		if len(output) != 0 {
			t.Fatalf("unexpected self-hosted source opaque ABI output %q", output)
		}
	}
}

func TestStage14DirectStructAndForParity(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "direct_struct_loop_stage14.kry")
	program, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	checker, d := Check(program, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	data, err := BuildDirectELF(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("direct ELF execution requires linux-amd64")
	}
	dir := t.TempDir()
	runnable := filepath.Join(dir, "direct-struct-loop-stage14")
	if err := os.WriteFile(runnable, data, 0o700); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(runnable).Output()
	if err != nil {
		t.Fatalf("stage14 direct ELF failed to execute: %v", err)
	}
	if string(output) != "48\n" {
		t.Fatalf("unexpected stage14 direct ELF output %q", output)
	}
}

func TestStage15DirectHostIO(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "direct_host_io_stage15.kry")
	program, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	checker, d := Check(program, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	data, err := BuildDirectELF(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("direct ELF execution requires linux-amd64")
	}
	dir := t.TempDir()
	input := filepath.Join(dir, "input.txt")
	output := filepath.Join(dir, "output.bin")
	blocked := filepath.Join(dir, "not-a-directory")
	rejected := filepath.Join(blocked, "output.bin")
	if err := os.WriteFile(blocked, []byte("blocked"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(input, []byte("host-io"), 0o600); err != nil {
		t.Fatal(err)
	}
	runnable := filepath.Join(dir, "direct-host-io-stage15")
	if err := os.WriteFile(runnable, data, 0o700); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(runnable, input, output, rejected)
	outputText, err := command.Output()
	if err != nil {
		t.Fatalf("stage15 direct host I/O ELF failed to execute: %v", err)
	}
	if string(outputText) != "3\nhost-io\ntrue\nfalse\n" {
		t.Fatalf("unexpected stage15 direct host I/O output %q", outputText)
	}
	written, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if string(written) != "ABC" {
		t.Fatalf("unexpected stage15 written bytes %q", written)
	}
	if _, err := os.Stat(rejected); err == nil {
		t.Fatalf("rejected path was unexpectedly created: %v", err)
	}
}

func TestStage16KryndelBackendHostIOParity(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "direct_host_io_stage15.kry")
	backend := filepath.Join(root, "..", "..", "selfhost", "kir_backend.kry")
	fixtureProgram, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	fixtureChecker, d := Check(fixtureProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	backendProgram, d := LoadProgram(backend, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	backendChecker, d := Check(backendProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	kir, err := EmitKIR(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	kirPath := filepath.Join(dir, "host-io-stage15.kir")
	outputPath := filepath.Join(dir, "host-io-stage16")
	if err := os.WriteFile(kirPath, kir, 0o600); err != nil {
		t.Fatal(err)
	}
	r, d := NewRuntimeWithArgs(backendProgram, backendChecker, DefaultLimits(), Sandbox{}, []string{kirPath, outputPath})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("stage16 Kryndel backend failed: %s", d.Message)
	}
	got, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	want, err := BuildDirectELF(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	assertNativeArtifact(t, got, "stage16 host I/O self-hosted output")
	assertNativeArtifact(t, want, "stage16 host I/O direct ELF oracle")
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("self-hosted ELF execution requires linux-amd64")
	}
	input := filepath.Join(dir, "input.txt")
	output := filepath.Join(dir, "output.bin")
	rejected := filepath.Join(dir, "missing", "output.bin")
	if err := os.WriteFile(input, []byte("host-io"), 0o600); err != nil {
		t.Fatal(err)
	}
	runnable := filepath.Join(dir, "kryndel-host-io-stage16")
	if err := os.WriteFile(runnable, got, 0o700); err != nil {
		t.Fatal(err)
	}
	outputText, err := exec.Command(runnable, input, output, rejected).Output()
	if err != nil {
		t.Fatalf("stage16 self-hosted ELF failed to execute: %v", err)
	}
	if string(outputText) != "3\nhost-io\ntrue\nfalse\n" {
		t.Fatalf("unexpected stage16 self-hosted ELF output %q", outputText)
	}
	written, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if string(written) != "ABC" {
		t.Fatalf("unexpected stage16 self-hosted written bytes %q", written)
	}
	if _, err := os.Stat(rejected); !os.IsNotExist(err) {
		t.Fatalf("stage16 rejected path was unexpectedly created: %v", err)
	}
}

func TestStage17KryndelBackendStructForParity(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "direct_struct_loop_stage14.kry")
	backend := filepath.Join(root, "..", "..", "selfhost", "kir_backend.kry")
	fixtureProgram, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	fixtureChecker, d := Check(fixtureProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	backendProgram, d := LoadProgram(backend, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	backendChecker, d := Check(backendProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	kir, err := EmitKIR(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	kirPath := filepath.Join(dir, "struct-stage14.kir")
	outputPath := filepath.Join(dir, "struct-stage17")
	if err := os.WriteFile(kirPath, kir, 0o600); err != nil {
		t.Fatal(err)
	}
	r, d := NewRuntimeWithArgs(backendProgram, backendChecker, DefaultLimits(), Sandbox{}, []string{kirPath, outputPath})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("stage17 Kryndel backend failed: %s", d.Message)
	}
	got, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	want, err := BuildDirectELF(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	assertNativeArtifact(t, got, "stage17 struct/for self-hosted output")
	assertNativeArtifact(t, want, "stage17 struct/for direct ELF oracle")
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("self-hosted ELF execution requires linux-amd64")
	}
	runnable := filepath.Join(dir, "kryndel-struct-stage17")
	if err := os.WriteFile(runnable, got, 0o700); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(runnable).Output()
	if err != nil {
		t.Fatalf("stage17 self-hosted ELF failed to execute: %v", err)
	}
	if string(output) != "48\n" {
		t.Fatalf("unexpected stage17 self-hosted ELF output %q", output)
	}
}

func TestStage18SourceFrontendStructForParity(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "direct_struct_loop_stage14.kry")
	compiler := filepath.Join(root, "..", "..", "selfhost", "source_kir_compiler.kry")
	fixtureProgram, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	fixtureChecker, d := Check(fixtureProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	compilerProgram, d := LoadProgram(compiler, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	compilerChecker, d := Check(compilerProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	dir := t.TempDir()
	outputPath := filepath.Join(dir, "source-frontend-stage18")
	r, d := NewRuntimeWithArgs(compilerProgram, compilerChecker, DefaultLimits(), Sandbox{}, []string{fixture, outputPath})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("stage18 source frontend failed: %s", d.Message)
	}
	got, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	want, err := BuildDirectELF(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	assertNativeArtifact(t, got, "stage18 source frontend self-hosted output")
	assertNativeArtifact(t, want, "stage18 source frontend direct ELF oracle")
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("self-hosted ELF execution requires linux-amd64")
	}
	runnable := filepath.Join(dir, "source-frontend-stage18.run")
	if err := os.WriteFile(runnable, got, 0o700); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(runnable).Output()
	if err != nil {
		t.Fatalf("stage18 source frontend ELF failed to execute: %v", err)
	}
	if string(output) != "48\n" {
		t.Fatalf("unexpected stage18 source frontend output %q", output)
	}
}

func TestStage19DirectStringPredicates(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "direct_string_predicates_stage19.kry")
	program, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	checker, d := Check(program, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	data, err := BuildDirectELF(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("direct ELF execution requires linux-amd64")
	}
	dir := t.TempDir()
	runnable := filepath.Join(dir, "direct-string-predicates-stage19")
	if err := os.WriteFile(runnable, data, 0o700); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(runnable).Output()
	if err != nil {
		t.Fatalf("stage19 direct string predicate ELF failed: %v", err)
	}
	if string(output) != "string-predicates\n" {
		t.Fatalf("unexpected stage19 string predicate output %q", output)
	}
}

func TestStage20DirectStringChars(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "direct_string_chars_stage20.kry")
	program, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	checker, d := Check(program, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	data, err := BuildDirectELF(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("direct ELF execution requires linux-amd64")
	}
	dir := t.TempDir()
	runnable := filepath.Join(dir, "direct-string-chars-stage20")
	if err := os.WriteFile(runnable, data, 0o700); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(runnable).Output()
	if err != nil {
		t.Fatalf("stage20 direct string_chars ELF failed: %v", err)
	}
	if string(output) != "3\na\né\n🙂\n" {
		t.Fatalf("unexpected stage20 string_chars output %q", output)
	}
}

func TestStage20DynamicStringCharsArena(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	selfhost := filepath.Join(root, "..", "..", "selfhost")
	fixture := filepath.Join(selfhost, "fixtures", "direct_string_chars_stage20.kry")
	backend := filepath.Join(selfhost, "kir_backend.kry")
	program, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	checker, d := Check(program, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	kir, err := EmitKIR(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	backendProgram, d := LoadProgram(backend, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	backendChecker, d := Check(backendProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	dir := t.TempDir()
	kirPath := filepath.Join(dir, "string-chars.kir")
	outputPath := filepath.Join(dir, "dynamic-string-chars")
	if err := os.WriteFile(kirPath, kir, 0o600); err != nil {
		t.Fatal(err)
	}
	r, d := NewRuntimeWithArgs(backendProgram, backendChecker, DefaultLimits(), Sandbox{}, []string{kirPath, outputPath})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("dynamic string_chars backend failed: %s", d.Message)
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("dynamic string_chars execution requires linux-amd64")
	}
	if err := os.Chmod(outputPath, 0o700); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(outputPath).CombinedOutput()
	if err != nil {
		t.Fatalf("dynamic string_chars ELF failed: %v; output: %s", err, output)
	}
	if string(output) != "3\na\né\n🙂\n" {
		t.Fatalf("unexpected dynamic string_chars output %q", output)
	}
}

func TestStage21DirectMapRuntime(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "direct_map_stage21.kry")
	program, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	checker, d := Check(program, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	data, err := BuildDirectELF(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("direct ELF execution requires linux-amd64")
	}
	dir := t.TempDir()
	runnable := filepath.Join(dir, "direct-map-stage21")
	if err := os.WriteFile(runnable, data, 0o700); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(runnable).Output()
	if err != nil {
		t.Fatalf("stage21 direct map ELF failed: %v", err)
	}
	if string(output) != "dos\nfallback\n" {
		t.Fatalf("unexpected stage21 map output %q", output)
	}
}

func TestStage22DirectSubstring(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "direct_substring_stage22.kry")
	program, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	checker, d := Check(program, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	data, err := BuildDirectELF(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("direct ELF execution requires linux-amd64")
	}
	dir := t.TempDir()
	runnable := filepath.Join(dir, "direct-substring-stage22")
	if err := os.WriteFile(runnable, data, 0o700); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(runnable).Output()
	if err != nil {
		t.Fatalf("stage22 direct substring ELF failed: %v", err)
	}
	if string(output) != "true\né🙂\n" {
		t.Fatalf("unexpected stage22 substring output %q", output)
	}
}

func TestStage23DirectStr(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "direct_str_stage23.kry")
	program, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	checker, d := Check(program, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	data, err := BuildDirectELF(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("direct ELF execution requires linux-amd64")
	}
	dir := t.TempDir()
	runnable := filepath.Join(dir, "direct-str-stage23")
	if err := os.WriteFile(runnable, data, 0o700); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(runnable).Output()
	if err != nil {
		t.Fatalf("stage23 direct str ELF failed: %v", err)
	}
	if string(output) != "-42\n0\n255\ntrue\nfalse\nhé\n" {
		t.Fatalf("unexpected stage23 str output %q", output)
	}
}

func TestStage23KryndelDynamicStrParity(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "direct_str_stage23.kry")
	backend := filepath.Join(root, "..", "..", "selfhost", "kir_backend.kry")
	fixtureProgram, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	fixtureChecker, d := Check(fixtureProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	backendProgram, d := LoadProgram(backend, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	backendChecker, d := Check(backendProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	dir := t.TempDir()
	kirPath := filepath.Join(dir, "direct-str-stage23.kir")
	outputPath := filepath.Join(dir, "direct-str-stage23-selfhost")
	kir, err := EmitKIR(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(kirPath, kir, 0o600); err != nil {
		t.Fatal(err)
	}
	r, d := NewRuntimeWithArgs(backendProgram, backendChecker, DefaultLimits(), Sandbox{}, []string{kirPath, outputPath})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("stage23 Kryndel dynamic backend failed: %s", d.Message)
	}
	got, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	want, err := BuildDirectELF(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	assertNativeArtifact(t, got, "stage23 dynamic self-hosted output")
	assertNativeArtifact(t, want, "stage23 dynamic direct ELF oracle")
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("self-hosted ELF execution requires linux-amd64")
	}
	runnable := filepath.Join(dir, "direct-str-stage23-selfhost.run")
	if err := os.WriteFile(runnable, got, 0o700); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(runnable).Output()
	if err != nil {
		t.Fatalf("stage23 self-hosted ELF failed to execute: %v", err)
	}
	if string(output) != "-42\n0\n255\ntrue\nfalse\nhé\n" {
		t.Fatalf("unexpected stage23 self-hosted ELF output %q", output)
	}
}

func TestStage24DirectInt(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "direct_int_stage24.kry")
	program, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	checker, d := Check(program, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	data, err := BuildDirectELF(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("direct ELF execution requires linux-amd64")
	}
	dir := t.TempDir()
	runnable := filepath.Join(dir, "direct-int-stage24")
	if err := os.WriteFile(runnable, data, 0o700); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(runnable).Output()
	if err != nil {
		t.Fatalf("stage24 direct int ELF failed to execute: %v", err)
	}
	want := "-42\n17\n0\n9223372036854775807\n-9223372036854775808\n255\n1\n0\n"
	if string(output) != want {
		t.Fatalf("unexpected stage24 direct int output %q", output)
	}
}

func TestStage24KryndelDynamicIntParity(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "direct_int_stage24.kry")
	backend := filepath.Join(root, "..", "..", "selfhost", "kir_backend.kry")
	fixtureProgram, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	fixtureChecker, d := Check(fixtureProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	backendProgram, d := LoadProgram(backend, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	backendChecker, d := Check(backendProgram, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	dir := t.TempDir()
	kirPath := filepath.Join(dir, "direct-int-stage24.kir")
	outputPath := filepath.Join(dir, "direct-int-stage24-selfhost")
	kir, err := EmitKIR(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(kirPath, kir, 0o600); err != nil {
		t.Fatal(err)
	}
	backendLimits := DefaultLimits()
	// Stage 24 emits a complete decimal parser as Kryndel source. Its
	// interpreter bootstrap is intentionally bounded, but needs more than the
	// ordinary 10-second application budget on slower developer machines.
	backendLimits.MaxWallTimeMS = 60_000
	r, d := NewRuntimeWithArgs(backendProgram, backendChecker, backendLimits, Sandbox{}, []string{kirPath, outputPath})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("stage24 Kryndel dynamic backend failed: %s", d.Message)
	}
	got, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	want, err := BuildDirectELF(fixtureProgram, fixtureChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	assertNativeArtifact(t, got, "stage24 Int self-hosted output")
	assertNativeArtifact(t, want, "stage24 Int direct ELF oracle")
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("self-hosted ELF execution requires linux-amd64")
	}
	runnable := filepath.Join(dir, "direct-int-stage24-selfhost.run")
	if err := os.WriteFile(runnable, got, 0o700); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(runnable).Output()
	if err != nil {
		t.Fatalf("stage24 self-hosted ELF failed to execute: %v", err)
	}
	wantOutput := "-42\n17\n0\n9223372036854775807\n-9223372036854775808\n255\n1\n0\n"
	if string(output) != wantOutput {
		t.Fatalf("unexpected stage24 self-hosted ELF output %q", output)
	}
}

func TestStage24IntRejectsInvalidInput(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "direct_int_invalid_stage24.kry")
	program, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	checker, d := Check(program, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	data, err := BuildDirectELF(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("direct ELF execution requires linux-amd64")
	}
	dir := t.TempDir()
	runnable := filepath.Join(dir, "direct-int-invalid-stage24")
	if err := os.WriteFile(runnable, data, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command(runnable).Run(); err == nil {
		t.Fatal("invalid decimal input unexpectedly succeeded")
	} else if exitErr, ok := err.(*exec.ExitError); !ok || exitErr.ExitCode() != 1 {
		t.Fatalf("invalid decimal input exited incorrectly: %v", err)
	}
}

func TestStage28DirectU8Array(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "direct_u8_array_roundtrip_stage28.kry")
	program, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	checker, d := Check(program, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	data, err := BuildDirectELF(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("direct ELF execution requires linux-amd64")
	}
	dir := t.TempDir()
	runnable := filepath.Join(dir, "direct-u8-array-stage28")
	if err := os.WriteFile(runnable, data, 0o700); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(runnable).Output()
	if err != nil {
		t.Fatalf("stage28 direct u8_array ELF failed to execute: %v", err)
	}
	if string(output) != "3\n65\n66\n67\n" {
		t.Fatalf("unexpected stage28 direct u8_array output %q", output)
	}
}

func TestStage28DirectFunctionAndArraySlice(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "..", "..", "selfhost", "fixtures", "direct_json_array_stage28.kry")
	program, d := LoadProgram(fixture, DefaultLimits(), "")
	if d != nil {
		t.Fatal(d.Message)
	}
	checker, d := Check(program, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	data, err := BuildDirectELF(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("direct ELF execution requires linux-amd64")
	}
	dir := t.TempDir()
	runnable := filepath.Join(dir, "direct-function-array-slice-stage28")
	if err := os.WriteFile(runnable, data, 0o700); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(runnable).Output()
	if err != nil {
		t.Fatalf("stage28 direct function/array ELF failed to execute: %v", err)
	}
	if string(output) != "expr\n2\n2\n3\n" {
		t.Fatalf("unexpected stage28 function/array output %q", output)
	}
}

func TestSourceCompilerJSONIsRejectedByELFDirect(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("direct ELF capability check requires linux-amd64")
	}
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	compiler := filepath.Join(root, "..", "..", "selfhost", "source_kir_compiler.kry")
	bootstrapLock := loadBootstrapLock(t, filepath.Join(root, "..", "..", "selfhost", "bootstrap.lock.json"))
	compilerLimits := DefaultLimits()
	compilerLimits.MaxArtifactBytes = bootstrapLock.SourceCompilerKIRMaxBytes
	compilerLimits.MaxJSONBytes = bootstrapLock.SourceCompilerKIRMaxBytes
	compilerLimits.MaxArrayElements = bootstrapLock.SourceCompilerKIRMaxArrayElements
	compilerLimits.MaxMemoryBytes = bootstrapLock.BootstrapMemoryBytes
	compilerProgram, d := LoadProgram(compiler, compilerLimits, "")
	if d != nil {
		t.Fatal(d.Message)
	}
	compilerChecker, d := Check(compilerProgram, compilerLimits)
	if d != nil {
		t.Fatal(d.Message)
	}
	_, err = BuildDirectELF(compilerProgram, compilerChecker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err == nil || !strings.Contains(err.Error(), `builtin "json_`) || !strings.Contains(err.Error(), `is not listed as supported by the elf-direct backend`) {
		t.Fatalf("ELF-direct should reject the source compiler with an explicit JSON diagnostic, got %v", err)
	}
}
