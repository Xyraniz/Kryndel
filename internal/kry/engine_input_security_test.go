package kry

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEngineRejectsRestrictedArtifactOutsideRoot(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "sandbox")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(parent, "main.kry")
	artifact := filepath.Join(parent, "main.kexe")
	if err := os.WriteFile(source, []byte("println(42)\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	engine := NewEngine()
	if diagnostic := engine.BuildPath(source, artifact); diagnostic != nil {
		t.Fatal(diagnostic.Message)
	}
	engine.RestrictedRoot = root
	for _, path := range []string{source, artifact} {
		if _, _, diagnostic := engine.CheckPath(path); diagnostic == nil || diagnostic.Category != CatIO {
			t.Fatalf("restricted input %s was not rejected: %#v", path, diagnostic)
		}
	}
}

func TestEngineBoundsArtifactRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "oversized.kexe")
	if err := os.WriteFile(path, make([]byte, 4097), 0o600); err != nil {
		t.Fatal(err)
	}
	engine := NewEngine()
	engine.Limits.MaxArtifactBytes = 4096
	if _, _, diagnostic := engine.CheckPath(path); diagnostic == nil || diagnostic.Category != CatResource {
		t.Fatalf("oversized artifact was not rejected by its input limit: %#v", diagnostic)
	}
}

func TestRestrictedProjectValidationStopsAtRoot(t *testing.T) {
	parent := t.TempDir()
	if err := NewProject(parent, "parent"); err != nil {
		t.Fatal(err)
	}
	manifest, err := ReadManifest(parent)
	if err != nil {
		t.Fatal(err)
	}
	manifest.Kryndel = ">=999.0.0"
	if err := WriteManifest(parent, manifest); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(parent, "restricted")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "main.kry")
	if err := os.WriteFile(path, []byte("println(42)\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ValidateProjectForPath(path); err == nil {
		t.Fatal("unrestricted validation did not see the incompatible parent manifest")
	}
	engine := NewEngine()
	engine.RestrictedRoot = root
	if _, _, diagnostic := engine.CheckPath(path); diagnostic != nil {
		t.Fatalf("restricted validation inspected a manifest above its root: %s", diagnostic.Message)
	}
}

func TestRuntimeBoundsFilesystemReads(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "large.txt"), []byte(strings.Repeat("x", 4096)), 0o600); err != nil {
		t.Fatal(err)
	}
	source := `println(is_err(fs_read_text("large.txt")))
println(is_err(fs_read_bytes("large.txt")))
println(is_err(dotenv_load("large.txt")))
println(is_err(fs_copy_file("large.txt", "copy.txt")))
`
	sourcePath := filepath.Join(root, "main.kry")
	if err := os.WriteFile(sourcePath, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name      string
		maxSource int
		maxMemory int64
	}{{"source", 1024, 1 << 20}, {"memory", 8192, 1024}} {
		t.Run(test.name, func(t *testing.T) {
			engine := NewEngine()
			engine.RestrictedRoot = root
			engine.Limits.MaxSourceBytes = test.maxSource
			engine.Limits.MaxMemoryBytes = test.maxMemory
			output, diagnostic := captureEngineRun(t, func() *Diagnostic {
				_, diagnostic := engine.RunPath(sourcePath)
				return diagnostic
			})
			if diagnostic != nil || output != "true\ntrue\ntrue\nfalse\n" {
				t.Fatalf("limited reads = %q, diagnostic %#v", output, diagnostic)
			}
			if info, err := os.Stat(filepath.Join(root, "copy.txt")); err != nil || info.Size() != 4096 {
				t.Fatalf("streamed copy was not completed: %v, %v", info, err)
			}
		})
	}
}

func TestWorkersShareExecutionBudgets(t *testing.T) {
	cases := []struct {
		name, source, message string
		instructions          uint64
		memory                int64
	}{
		{
			name: "instructions",
			source: `fn job() -> Int { let mut i: Int = 0 while i < 100 { i = i + 1 } return i }
let a: Thread[Int] = thread_spawn("job")
let b: Thread[Int] = thread_spawn("job")
println(await(a) + await(b))
`,
			message: "instruction limit exceeded", instructions: 1000, memory: 1 << 20,
		},
		{
			name: "memory",
			source: `fn job() -> Int { let values: Array[Int] = [0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19] return len(values) }
let a: Thread[Int] = thread_spawn("job")
let b: Thread[Int] = thread_spawn("job")
println(await(a) + await(b))
`,
			message: "memory budget exceeded", instructions: 100000, memory: 1024,
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "main.kry")
			if err := os.WriteFile(path, []byte(test.source), 0o600); err != nil {
				t.Fatal(err)
			}
			engine := NewEngine()
			engine.Limits.MaxInstructions = test.instructions
			engine.Limits.MaxMemoryBytes = test.memory
			_, diagnostic := engine.RunPath(path)
			if diagnostic == nil || diagnostic.Category != CatResource || !strings.Contains(diagnostic.Message, test.message) {
				t.Fatalf("shared %s budget was not enforced: %#v", test.name, diagnostic)
			}
		})
	}
}
