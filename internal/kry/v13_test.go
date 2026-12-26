package kry

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestV13LanguageSurface(t *testing.T) {
	src := &Source{Name: "feature.kry", Text: `
struct Journal { count: Int }
impl Journal { fn read() -> Int { return self.count } }
fn maybe() -> Result[Int, String] { let x: Result[Int, String] = ok(7); return x? }
let values: Array[Int] = [1, 2, 3]
let mut total: Int = 0
for item in values { total = total + item }
let m: Map[String, Int] = {"answer": total}
let s: Set[Int] = |{1, 2, 2}|
let j: Journal = Journal{count: 9}
println(str(m["answer"]))
println(str(set_len(s)))
println(str(j.read()))
unsafe { println("boundary") }
`}
	p, d := Parse(src, DefaultLimits())
	if d != nil {
		t.Fatalf("parse: %s", d.Message)
	}
	if _, d = Check(p, DefaultLimits()); d != nil {
		t.Fatalf("check: %s", d.Message)
	}
}

func TestPackageInstallHTTPAndHash(t *testing.T) {
	root := t.TempDir()
	packageDir := filepath.Join(root, "source")
	if err := os.MkdirAll(packageDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packageDir, "kry.toml"), []byte("[package]\nname = \"util\"\nversion = \"1.0.0\"\nkryndel = \">=1.3.0\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packageDir, "main.kry"), []byte("pub fn answer() -> Int { return 42 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(root, "util.tar.gz")
	if err := PackageArchive(packageDir, archive); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/index/util.json":
			_ = json.NewEncoder(w).Encode(RegistryIndex{Name: "util", Versions: []RegistryVersion{{Version: "1.0.0", URL: serverURLPlaceholder, SHA256: hex.EncodeToString(sum[:])}}})
		case "/packages/util.tar.gz":
			_, _ = w.Write(data)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	indexURL := server.URL + "/packages/util.tar.gz"
	// Replace the placeholder through a second request-independent fixture handler.
	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/index/util.json" {
			_ = json.NewEncoder(w).Encode(RegistryIndex{Name: "util", Versions: []RegistryVersion{{Version: "1.0.0", URL: indexURL, SHA256: hex.EncodeToString(sum[:])}}})
			return
		}
		if r.URL.Path == "/packages/util.tar.gz" {
			_, _ = w.Write(data)
			return
		}
		http.NotFound(w, r)
	})
	project := filepath.Join(root, "project")
	if err := NewProject(project, "consumer"); err != nil {
		t.Fatal(err)
	}
	pm := &PackageManager{Registry: server.URL, Client: server.Client(), CacheDir: filepath.Join(root, "cache")}
	lock, err := pm.Install(project, []string{"util"})
	if err != nil {
		t.Fatal(err)
	}
	if len(lock.Packages) != 1 || lock.Packages[0].SHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("unexpected lock: %#v", lock)
	}
	if _, err := os.Stat(filepath.Join(project, "vendor", "util", "main.kry")); err != nil {
		t.Fatalf("vendor package missing: %v", err)
	}
	if err := os.WriteFile(filepath.Join(project, "main.kry"), []byte("import \"util\"\nlet answer: Int = answer()\nprintln(str(answer))\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	program, diag := LoadProgram(filepath.Join(project, "main.kry"), DefaultLimits(), "")
	if diag != nil {
		t.Fatal(diag)
	}
	if _, diag := Check(program, DefaultLimits()); diag != nil {
		t.Fatal(diag)
	}
}

func TestPackageInstallRejectsMismatchedArchiveBeforeVendoring(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "kry.toml"), []byte("[package]\nname = \"other\"\nversion = \"1.0.0\"\nkryndel = \">=1.3.0\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "main.kry"), []byte("pub fn answer() -> Int { return 42 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(root, "package.tar.gz")
	if err := PackageArchive(source, archivePath); err != nil {
		t.Fatal(err)
	}
	archive, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(archive)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/index/util.json":
			_ = json.NewEncoder(w).Encode(RegistryIndex{Name: "util", Versions: []RegistryVersion{{Version: "1.0.0", URL: "/packages/util-1.0.0.tar.gz", SHA256: hex.EncodeToString(sum[:])}}})
		case "/packages/util-1.0.0.tar.gz":
			_, _ = w.Write(archive)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	project := filepath.Join(root, "project")
	if err := NewProject(project, "consumer"); err != nil {
		t.Fatal(err)
	}
	pm := &PackageManager{Registry: server.URL, Client: server.Client(), CacheDir: filepath.Join(root, "cache")}
	if _, err := pm.Install(project, []string{"util"}); err == nil || !strings.Contains(err.Error(), "manifest coordinates are other@1.0.0, expected util@1.0.0") {
		t.Fatalf("install accepted a hash-valid archive for different coordinates: %v", err)
	}
	if _, err := os.Stat(filepath.Join(project, "vendor", "util")); !os.IsNotExist(err) {
		t.Fatalf("invalid archive was vendored: stat error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "cache", "archives", "util-1.0.0.tar.gz")); !os.IsNotExist(err) {
		t.Fatalf("invalid archive was cached: stat error = %v", err)
	}
}

func TestPackageDownloadRejectsDependencyMetadataMismatch(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "[package]\nname = \"util\"\nversion = \"1.0.0\"\nkryndel = \">=1.3.0\"\n\n[dependencies]\ndep = \"^1.0.0\"\n"
	if err := os.WriteFile(filepath.Join(source, "kry.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "main.kry"), []byte("pub fn answer() -> Int { return 42 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(root, "package.tar.gz")
	if err := PackageArchive(source, archivePath); err != nil {
		t.Fatal(err)
	}
	archive, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(archive)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(archive)
	}))
	defer server.Close()
	cache := filepath.Join(root, "cache")
	pm := &PackageManager{Registry: server.URL, Client: server.Client(), CacheDir: cache}
	version := RegistryVersion{Version: "1.0.0", URL: "/package.tar.gz", SHA256: hex.EncodeToString(sum[:])}
	if _, _, err := pm.download("util", version); err == nil || !strings.Contains(err.Error(), "dependency metadata does not match") {
		t.Fatalf("download accepted dependency metadata missing from the index: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cache, "archives", "util-1.0.0.tar.gz")); !os.IsNotExist(err) {
		t.Fatalf("archive with mismatched dependency metadata was cached: %v", err)
	}
}

func TestPackageDownloadRejectsIncompatibleCompilerRequirement(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "kry.toml"), []byte("[package]\nname = \"future\"\nversion = \"1.0.0\"\nkryndel = \">=999.0.0\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "main.kry"), []byte("pub fn answer() -> Int { return 42 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(root, "package.tar.gz")
	if err := PackageArchive(source, archivePath); err != nil {
		t.Fatal(err)
	}
	archive, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(archive)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(archive)
	}))
	defer server.Close()
	cache := filepath.Join(root, "cache")
	pm := &PackageManager{Registry: server.URL, Client: server.Client(), CacheDir: cache}
	version := RegistryVersion{Version: "1.0.0", URL: "/package.tar.gz", SHA256: hex.EncodeToString(sum[:])}
	if _, _, err := pm.download("future", version); err == nil || !strings.Contains(err.Error(), `package "future" requires Kryndel ">=999.0.0", current compiler is `+CompilerVersion) {
		t.Fatalf("download did not reject the incompatible package requirement: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cache, "archives", "future-1.0.0.tar.gz")); !os.IsNotExist(err) {
		t.Fatalf("incompatible package archive was cached: %v", err)
	}
}

func TestPackageInstallRejectsIncompatibleProjectBeforeEditing(t *testing.T) {
	dir := t.TempDir()
	if err := NewProject(dir, "too-new"); err != nil {
		t.Fatal(err)
	}
	manifest, err := ReadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	manifest.Kryndel = ">=999.0.0"
	if err := WriteManifest(dir, manifest); err != nil {
		t.Fatal(err)
	}
	pm := &PackageManager{CacheDir: filepath.Join(t.TempDir(), "cache")}
	if _, err := pm.Install(dir, []string{"util"}); err == nil || !strings.Contains(err.Error(), "requires Kryndel \">=999.0.0\"") {
		t.Fatalf("install did not reject the incompatible project: %v", err)
	}
	manifest, err = ReadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := manifest.Dependencies["util"]; ok {
		t.Fatal("failed compatibility check changed the project's dependencies")
	}
}

func TestRegistryIndexRejectsInvalidVersionsAndConstraints(t *testing.T) {
	cases := []struct {
		name  string
		index RegistryIndex
	}{{
		name:  "invalid package version",
		index: RegistryIndex{Name: "util", Versions: []RegistryVersion{{Version: "1.2"}}},
	}, {
		name:  "invalid dependency constraint",
		index: RegistryIndex{Name: "util", Versions: []RegistryVersion{{Version: "1.0.0", Dependencies: map[string]string{"dep": ">=garbage"}}}},
	}, {
		name:  "duplicate package version",
		index: RegistryIndex{Name: "util", Versions: []RegistryVersion{{Version: "1.0.0"}, {Version: "1.0.0"}}},
	}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewEncoder(w).Encode(tc.index)
			}))
			defer server.Close()
			pm := &PackageManager{Registry: server.URL, Client: server.Client(), CacheDir: t.TempDir()}
			if _, err := pm.index("util"); err == nil {
				t.Fatal("invalid registry index was accepted")
			}
		})
	}
}

func TestPackageUninstallPrunesDirectAndKeepsTransitive(t *testing.T) {
	dir := t.TempDir()
	if err := NewProject(dir, "uninstall-test"); err != nil {
		t.Fatal(err)
	}
	if err := AddDependency(dir, "foo", "*"); err != nil {
		t.Fatal(err)
	}
	if err := AddDependency(dir, "bar", "*"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"foo", "bar", "shared"} {
		if err := os.MkdirAll(filepath.Join(dir, "vendor", name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "vendor", name, "main.kry"), []byte("pub fn value() -> Int { return 1 }\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	lockData, _ := json.Marshal(LockFile{Version: 1, Packages: []LockedPackage{
		{Name: "foo", Version: "1.0.0", Dependencies: map[string]string{"shared": "*"}},
		{Name: "bar", Version: "1.0.0", Dependencies: map[string]string{"shared": "*"}},
		{Name: "shared", Version: "1.0.0", Dependencies: map[string]string{}},
	}})
	if err := os.WriteFile(filepath.Join(dir, "kry.lock"), append(lockData, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	lock, err := NewPackageManager().Uninstall(dir, []string{"foo"})
	if err != nil {
		t.Fatal(err)
	}
	if len(lock.Packages) != 2 || lock.Packages[0].Name != "bar" || lock.Packages[1].Name != "shared" {
		t.Fatalf("unexpected pruned lock: %#v", lock.Packages)
	}
	if _, err := os.Stat(filepath.Join(dir, "vendor", "foo")); !os.IsNotExist(err) {
		t.Fatalf("direct package still installed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "vendor", "shared", "main.kry")); err != nil {
		t.Fatalf("transitive package was removed: %v", err)
	}
	m, err := ReadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Dependencies["foo"]; ok {
		t.Fatal("uninstalled dependency remains in manifest")
	}
}

const serverURLPlaceholder = "http://invalid.local/packages/util.tar.gz"

func TestNativeBackendHeaders(t *testing.T) {
	p, d := Parse(&Source{Name: "main.kry", Text: "println(\"ok\")\n"}, DefaultLimits())
	if d != nil {
		t.Fatal(d)
	}
	c, d := Check(p, DefaultLimits())
	if d != nil {
		t.Fatal(d)
	}
	compiler := os.Getenv("KRY_CC")
	if compiler == "" {
		compiler = "x86_64-w64-mingw32-gcc"
	}
	if _, err := exec.LookPath(compiler); err != nil {
		t.Logf("skipping Windows PE header assertion: compiler %q is unavailable: %v", compiler, err)
	} else {
		pe, err := BuildNative(p, c, NativeTarget{OS: "windows", Arch: "amd64"}, "exe")
		if err != nil {
			t.Fatal(err)
		}
		if len(pe) < 64 || pe[0] != 'M' || pe[1] != 'Z' {
			t.Fatal("missing MZ signature")
		}
		if _, err := InspectNative(pe); err != nil {
			t.Fatal(err)
		}
	}
	elf, err := BuildNative(p, c, NativeTarget{OS: "linux", Arch: "amd64"}, "elf")
	if err != nil {
		t.Fatal(err)
	}
	if len(elf) < 20 || !bytes.Equal(elf[:4], []byte{0x7f, 'E', 'L', 'F'}) {
		t.Fatal("missing ELF signature")
	}
	if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
		path := filepath.Join(t.TempDir(), "program")
		if err := os.WriteFile(path, elf, 0o755); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(path).Output()
		if err != nil {
			t.Fatalf("AOT executable failed: %v", err)
		}
		if string(out) != "ok\n" {
			t.Fatalf("unexpected AOT output %q", out)
		}
	}
}

// TestNativeBackendFunctions verifies that the C-based AOT backend now compiles
// real functions, recursion, control flow and structs into runnable native code
// (previously such programs were rejected outright).
func TestNativeBackendFunctions(t *testing.T) {
	src := `struct Point { x: Int, y: Int }
fn fib(n: Int) -> Int {
    if n < 2 { return n }
    return fib(n - 1) + fib(n - 2)
}
fn main() -> Nil {
    let p: Point = Point{ x: 3, y: 4 }
    println(str(fib(10)) + ":" + str(p.x + p.y))
    return nil
}
`
	p, d := Parse(&Source{Name: "main.kry", Text: src}, DefaultLimits())
	if d != nil {
		t.Fatal(d)
	}
	c, d := Check(p, DefaultLimits())
	if d != nil {
		t.Fatal(d)
	}
	elf, err := BuildNative(p, c, NativeTarget{OS: "linux", Arch: "amd64"}, "elf")
	if err != nil {
		t.Fatalf("functions must be supported by the native backend: %v", err)
	}
	if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
		path := filepath.Join(t.TempDir(), "program")
		if err := os.WriteFile(path, elf, 0o755); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(path).Output()
		if err != nil {
			t.Fatalf("AOT executable failed: %v", err)
		}
		if string(out) != "55:7\n" {
			t.Fatalf("unexpected AOT output %q", out)
		}
	}
}

// TestNativeBackendBuiltinsParity builds a program that exercises JSON, crypto
// and filesystem builtins natively and checks the output matches the
// interpreter byte-for-byte.
func TestNativeBackendBuiltinsParity(t *testing.T) {
	src := `fn main() -> Nil {
    match json_parse("{\"b\":2,\"a\":[1,2,3]}") {
        ok(doc) => { println(json_stringify(doc)) }
        err(problem) => { println("err") }
    }
    println(hex_encode(crypto_sha256(string_to_bytes("abc"))))
    println(hex_encode(crypto_hmac_sha256(string_to_bytes("key"), string_to_bytes("msg"))))
    println(fs_join_path("/tmp", ["a", "b"]))
    return nil
}
`
	interpreted, diagnostic := runInterpreterCapture(t, src)
	if diagnostic != nil {
		t.Fatalf("interpreter failed: %s", diagnostic.Message)
	}
	native, status, err := buildAndRunNativeAOT(t, src)
	if err != nil {
		t.Fatalf("AOT build failed: %v", err)
	}
	want := "{\"a\":[1,2,3],\"b\":2}\n" +
		"ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad\n" +
		"2d93cbc1be167bcb1637a4a23cbff01a7878f0c50ee833954ea5221bb1b8c628\n" +
		filepath.Clean("/tmp/a/b") + "\n"
	if interpreted != want || status != 0 || native != interpreted {
		t.Fatalf("native builtin output mismatch:\ninterpreter: %q\nAOT (%d): %q\nwant: %q", interpreted, status, native, want)
	}
}

// TestNativeBackendExtendedBuiltins builds a program that exercises the
// extended string, array, collection and math builtins natively and checks the
// output matches the interpreter byte-for-byte.
func TestNativeBackendExtendedBuiltins(t *testing.T) {
	src := `fn main() -> Nil {
    match string_repeat("ab", 3) {
        ok(s) => { println(s) }
        err(e) => { println(e) }
    }
    match string_index_of("hello world", "world") {
        some(i) => { println(i) }
        none => { println(-1) }
    }
    match string_pad_start("7", 3, "0") {
        ok(s) => { println(s) }
        err(e) => { println(e) }
    }
    match string_pad_end("7", 3, ".") {
        ok(s) => { println(s) }
        err(e) => { println(e) }
    }
    println(len(string_lines("a\nb\nc")))
    println(len(string_chars("héllo")))
    println(string_to_upper("abc"))
    println(string_to_lower("ABC"))
    println(array_sort([3, 1, 2]))
    match array_index_of([10, 20, 30], 20) {
        some(i) => { println(i) }
        none => { println(-1) }
    }
    println(array_sum([1, 2, 3, 4]))
    match array_min([5, 2, 9]) {
        some(v) => { println(v) }
        none => { println(0) }
    }
    match array_max([5, 2, 9]) {
        some(v) => { println(v) }
        none => { println(0) }
    }
    println(array_take([1, 2, 3, 4], 2))
    println(array_drop([1, 2, 3, 4], 2))
    let m = {"a": 1, "b": 2}
    println(map_contains_key(m, "a"))
    println(map_values(m))
    println(map_contains_key(map_remove(m, "a"), "a"))
    let s: Set[Int] = |{1, 2, 3}|
    println(set_to_array(set_remove(s, 2)))
    println(tan(0.0))
    println(atan(1.0))
    println(atan2(1.0, 1.0))
    println(exp(0.0))
    println(log10(100.0))
    println(log2(8.0))
    println(trunc(3.9))
    println(sign(-5))
    println(sign(0))
    println(clamp(15, 0, 10))
    println(clamp(-3, 0, 10))
    return nil
}
`
	interpreted, diagnostic := runInterpreterCapture(t, src)
	if diagnostic != nil {
		t.Fatalf("interpreter failed: %s", diagnostic.Message)
	}
	native, status, err := buildAndRunNativeDirect(t, src)
	if err != nil {
		t.Fatalf("extended builtins must be supported by the native backend: %v", err)
	}
	want := "ababab\n6\n007\n7..\n3\n5\nABC\nabc\n[1, 2, 3]\n1\n10\n2\n9\n[1, 2]\n[3, 4]\ntrue\n[1, 2]\nfalse\n[1, 3]\n0\n0.7853981633974483\n0.7853981633974483\n1\n2\n3\n3\n-1\n0\n10\n0\n"
	if interpreted != want || status != 0 || native != interpreted {
		t.Fatalf("native extended builtin output mismatch:\ninterpreter: %q\nAOT (%d): %q\nwant %q", interpreted, status, native, want)
	}
}

// TestNativeBackendConcurrency exercises deterministic native worker handles
// and task groups on the direct machine-code backends.
func TestNativeBackendConcurrency(t *testing.T) {
	src := `fn worker() -> Int {
    return 7
}
fn first() -> Int { return 4 }
fn second() -> Int { return 8 }
fn add_prefix(value: String) -> String { return "prefix:" + value }
fn add_suffix(value: String) -> String { return value + ":suffix" }
fn show(slot: String) -> Nil {
    match poly_dispatch(slot, "value") {
        ok(value) => { println(value) }
        err(message) => { println("error: " + message) }
    }
}
let thread: Thread[Int] = thread_spawn("worker")
let result: Int = await(thread)
println(result)
let group: TaskGroup = task_group()
let a: Thread[Int] = task_spawn(group, "first")
let b: Thread[Int] = task_spawn(group, "second")
match task_group_wait(group) {
    ok(_) => { println("group ok") }
    err(e) => { println(e) }
}
println(await(a) + await(b))
let r1: Result[Nil, String] = poly_register("format", "add_prefix", 10)
let r2: Result[Nil, String] = poly_register("format", "add_suffix", 5)
show("format")
let moved: Result[Nil, String] = poly_reorder("format", "add_suffix", "add_prefix")
show("format")
`
	interpreted, diagnostic := runInterpreterCapture(t, src)
	if diagnostic != nil {
		t.Fatalf("interpreter failed: %s", diagnostic.Message)
	}
	native, status, err := buildAndRunNativeDirect(t, src)
	if err != nil {
		t.Fatalf("concurrency builtins must be supported by the native backend: %v", err)
	}
	want := "7\ngroup ok\n12\nprefix:value\nvalue:suffix\n"
	if interpreted != want || status != 0 || native != interpreted {
		t.Fatalf("native concurrency output mismatch:\ninterpreter: %q\nAOT (%d): %q\nwant %q", interpreted, status, native, want)
	}
}

func buildAndRunNativeDirect(t *testing.T, source string) (string, int, error) {
	return buildAndRunNativeDirectWithLimits(t, source, DefaultLimits())
}

func buildAndRunNativeDirectWithLimits(t *testing.T, source string, limits Limits) (string, int, error) {
	t.Helper()
	program, diagnostic := Parse(&Source{Name: "native-direct.kry", Text: source}, limits)
	if diagnostic != nil {
		return "", 0, diagnostic
	}
	checker, diagnostic := Check(program, limits)
	if diagnostic != nil {
		return "", 0, diagnostic
	}
	var image []byte
	var err error
	name := "native-direct"
	switch {
	case runtime.GOOS == "linux" && runtime.GOARCH == "amd64":
		image, err = BuildDirectELF(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	case runtime.GOOS == "windows" && runtime.GOARCH == "amd64":
		image, err = BuildDirectPE(program, checker, NativeTarget{OS: "windows", Arch: "amd64"})
		name += ".exe"
	default:
		t.Skip("direct native differential requires linux/amd64 or windows/amd64")
		return "", 0, nil
	}
	if err != nil {
		return "", 0, err
	}
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, image, 0o700); err != nil {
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

// TestNativeBackendRejectsUnsupported ensures unsupported builtins fail loudly
// instead of silently degrading to a stub.
func TestNativeBackendRejectsUnsupported(t *testing.T) {
	src := "fn main() -> Nil { websocket_connect(\"ws://x\"); return nil }\n"
	p, d := Parse(&Source{Name: "unsupported.kry", Text: src}, DefaultLimits())
	if d != nil {
		t.Fatal(d)
	}
	c, d := Check(p, DefaultLimits())
	if d != nil {
		t.Fatal(d)
	}
	if _, err := BuildNative(p, c, NativeTarget{OS: "linux", Arch: "amd64"}, "elf"); err == nil {
		t.Fatal("unsupported program was silently emitted as AOT")
	} else if !strings.Contains(err.Error(), "websocket_connect") || !strings.Contains(err.Error(), "interpreter") {
		t.Fatalf("unsupported builtin diagnostic lost its boundary details: %v", err)
	}
}

func TestPackageVersionResolution(t *testing.T) {
	cases := []struct {
		version, constraint string
		want                bool
	}{
		{"1.4.2", "^1.2.0", true}, {"2.0.0", "^1.2.0", false}, {"1.2.9", "~1.2.0", true}, {"1.3.0", "~1.2.0", false}, {"2.0.0", ">=1.5.0", true}, {"1.0.0", "1.0.0", true}, {"1.2.3", "*", true},
		{"0.2.5", "^0.2.3", true}, {"0.3.0", "^0.2.3", false}, {"0.0.4", "^0.0.3", false},
		{"1.0.0", ">=garbage", false}, {"1.0.0", "^1", false}, {"1.0.0", "1.2", false}, {"1.0.0", "1.2.x", false}, {"1.0.0", ">>=1.2.3", false}, {"1.0.0", "1.0.0-beta", false},
	}
	for _, tc := range cases {
		if got := satisfies(tc.version, tc.constraint); got != tc.want {
			t.Errorf("satisfies(%q,%q)=%v, want %v", tc.version, tc.constraint, got, tc.want)
		}
	}
	if !validVersion("1.2.3") || !validVersion("v1.2.3") || validVersion("1.2") || validVersion("1.x.0") || validVersion("01.2.3") {
		t.Fatal("semver validation regression")
	}
	if _, err := parseVersionConstraint(">=garbage"); err == nil {
		t.Fatal("malformed version constraint was accepted")
	}
}

func TestManifestRejectsInvalidPackageVersionsAndRequirements(t *testing.T) {
	base := "[package]\nname = \"demo\"\nversion = \"%s\"\nkryndel = \"%s\"\n"
	for _, tc := range []struct{ version, requirement string }{
		{"1.2", ">=1.0.0"}, {"1.2.x", ">=1.0.0"}, {"1.0.0-beta", ">=1.0.0"},
		{"1.0.0", ">=garbage"}, {"1.0.0", "^1"}, {"1.0.0", "1.2"}, {"1.0.0", "1.2.x"}, {"1.0.0", ">>=1.2.3"}, {"1.0.0", "1.0.0-beta"},
	} {
		if _, err := ParseManifest(fmt.Sprintf(base, tc.version, tc.requirement)); err == nil {
			t.Errorf("accepted version %q and compiler requirement %q", tc.version, tc.requirement)
		}
	}
	if _, err := ParseManifest("[package]\nname = \"demo\"\nversion = \"1.0.0\"\n"); err == nil || !strings.Contains(err.Error(), "Kryndel requirement is required") {
		t.Fatalf("manifest without a compiler requirement: %v", err)
	}
}

func TestEngineRejectsIncompatibleProjectCompilerRequirement(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "kry.toml"), []byte("[package]\nname = \"too-new\"\nversion = \"0.1.0\"\nkryndel = \">=999.0.0\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "main.kry")
	if err := os.WriteFile(path, []byte("fn main() -> Nil { return nil }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, diagnostic := NewEngine().CheckPath(path); diagnostic == nil || !strings.Contains(diagnostic.Message, `package "too-new" requires Kryndel ">=999.0.0", current compiler is `+CompilerVersion) {
		t.Fatalf("incompatible project requirement was not reported clearly: %#v", diagnostic)
	}
}

func TestPackageRejectsTraversal(t *testing.T) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	payload := []byte("bad")
	if err := tw.WriteHeader(&tar.Header{Name: "../escape.kry", Mode: 0o644, Size: int64(len(payload))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(payload); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := extractPackage(buf.Bytes(), t.TempDir()); err == nil {
		t.Fatal("expected traversal rejection")
	}
}

func TestFreshInstallBootstrapAndPublishValidation(t *testing.T) {
	project := filepath.Join(t.TempDir(), "fresh")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	mainPath := filepath.Join(project, "main.kry")
	if err := os.WriteFile(mainPath, []byte("println(\"keep me\")\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := EnsureProject(project, "fresh"); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(mainPath); err != nil || string(got) != "println(\"keep me\")\n" {
		t.Fatalf("EnsureProject overwrote main.kry: %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(project, "kry.toml")); err != nil {
		t.Fatalf("manifest was not bootstrapped: %v", err)
	}

	source := t.TempDir()
	if err := os.WriteFile(filepath.Join(source, "kry.toml"), []byte("[package]\nname = \"discord\"\nversion = \"1.0.0\"\nkryndel = \">=1.3.0\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "main.kry"), []byte("pub fn ok() -> Nil { return nil }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "discord.tar.gz")
	if err := PackageArchive(source, archive); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	if err := validatePublishedArchive(data, "discord", "1.0.0"); err != nil {
		t.Fatalf("valid archive rejected: %v", err)
	}
	if err := validatePublishedArchive(data, "other", "1.0.0"); err == nil {
		t.Fatal("archive with mismatched coordinates was accepted")
	}
	manifest, err := validatePackageArchive(data, "discord", "1.0.0")
	if err != nil || manifest.Kryndel != ">=1.3.0" {
		t.Fatalf("archive validation did not return the checked manifest: %#v, %v", manifest, err)
	}
	missingMain := t.TempDir()
	if err := os.WriteFile(filepath.Join(missingMain, "kry.toml"), []byte("[package]\nname = \"discord\"\nversion = \"1.0.0\"\nkryndel = \">=1.3.0\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	missingMainArchive := filepath.Join(t.TempDir(), "missing-main.tar.gz")
	if err := PackageArchive(missingMain, missingMainArchive); err != nil {
		t.Fatal(err)
	}
	missingMainData, err := os.ReadFile(missingMainArchive)
	if err != nil {
		t.Fatal(err)
	}
	if err := validatePublishedArchive(missingMainData, "discord", "1.0.0"); err == nil || !strings.Contains(err.Error(), "must contain main.kry") {
		t.Fatalf("archive missing its entrypoint was accepted: %v", err)
	}
}

func TestStrictLanguageExtensions(t *testing.T) {
	text := `
const Limit: Int = 2
fn choose(value: Int) -> String { return "int:" + str(value) }
fn choose(value: String) -> String { return "text:" + value }
fn identity[T: Copy](value: T) -> T { return value }
struct Vault { private secret: Int, visible: Int }
fn read() -> Int { let vault: Vault = Vault{secret: Limit, visible: 9}; return vault.secret }
fn worker() -> Int { return 7 }
let actor: Actor[Int] = actor_channel()
actor_send(actor, identity(5))
let received: Int = actor_receive_timeout(actor, 100)
let thread: Thread[Int] = thread_spawn("worker")
let answer: Int = await(thread)
assert_eq(received + answer, 12)
assert_eq(read(), Limit)
println(choose(answer))
actor_close(actor)
`
	p, d := Parse(&Source{Name: "extensions.kry", Text: text}, DefaultLimits())
	if d != nil {
		t.Fatalf("parse: %s", d.Message)
	}
	c, d := Check(p, DefaultLimits())
	if d != nil {
		t.Fatalf("check: %s", d.Message)
	}
	r, d := NewRuntime(p, c, DefaultLimits(), Sandbox{})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("run: %s", d.Message)
	}

	badConst := `const value: Int = int("2")`
	p, d = Parse(&Source{Name: "bad-const.kry", Text: badConst}, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	if _, d = Check(p, DefaultLimits()); d == nil || !strings.Contains(d.Message, "compile-time") {
		t.Fatalf("non-constant initializer accepted: %#v", d)
	}
}

func TestConstantFoldingFastPath(t *testing.T) {
	p, d := Parse(&Source{Name: "fold.kry", Text: "let answer: Int = 2 * (3 + 4)\n"}, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	if _, d = Check(p, DefaultLimits()); d != nil {
		t.Fatal(d.Message)
	}
	if p.Statements[0].Init.ConstValue == nil || p.Statements[0].Init.ConstValue.Kind != VInt || p.Statements[0].Init.ConstValue.I != 14 {
		t.Fatalf("constant expression was not folded: %#v", p.Statements[0].Init.ConstValue)
	}
}

func TestControlledSharedMemoryAndDeepConst(t *testing.T) {
	text := `
let shared: Shared[Int] = shared_new(0)
fn worker() -> Int {
    shared_write(shared, 7)
    return shared_read(shared)
}
let thread: Thread[Int] = thread_spawn("worker")
let result: Int = await(thread)
assert_eq(result, 7)
assert_eq(shared_read(shared), 7)
let old: Int = shared_swap(shared, 9)
assert_eq(old, 7)
assert_eq(shared_read(shared), 9)
`
	p, d := Parse(&Source{Name: "shared.kry", Text: text}, DefaultLimits())
	if d != nil {
		t.Fatalf("parse: %s", d.Message)
	}
	c, d := Check(p, DefaultLimits())
	if d != nil {
		t.Fatalf("check: %s", d.Message)
	}
	r, d := NewRuntime(p, c, DefaultLimits(), Sandbox{})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("run: %s", d.Message)
	}

	if TypeConstSafe(SharedOf(TInt)) {
		t.Fatal("mutable Shared handle accepted as deeply immutable")
	}
}

func TestStructuredTaskGroupAndMultipleDispatch(t *testing.T) {
	text := `
fn first() -> Int { return 4 }
fn second() -> Int { return 8 }
let group: TaskGroup = task_group()
let a: Thread[Int] = task_spawn(group, "first")
let b: Thread[Int] = task_spawn(group, "second")
let joined: Result[Nil,String] = task_group_wait(group)
assert_eq(is_ok(joined), true)
assert_eq(await(a) + await(b), 12)
`
	p, d := Parse(&Source{Name: "tasks.kry", Text: text}, DefaultLimits())
	if d != nil {
		t.Fatalf("parse: %s", d.Message)
	}
	c, d := Check(p, DefaultLimits())
	if d != nil {
		t.Fatalf("check: %s", d.Message)
	}
	r, d := NewRuntime(p, c, DefaultLimits(), Sandbox{})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("run: %s", d.Message)
	}

	ambiguous := `
fn choose(value: Int) -> String { return "int" }
fn choose[T: Copy](value: T) -> String { return "generic" }
let value: String = choose(1)
`
	p, d = Parse(&Source{Name: "ambiguous.kry", Text: ambiguous}, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	if _, d = Check(p, DefaultLimits()); d == nil || !strings.Contains(d.Message, "ambiguous") {
		t.Fatalf("ambiguous overload was accepted: %#v", d)
	}

	cancelText := `
fn slow() -> Int { sleep_ms(500); return 1 }
let cancellable: TaskGroup = task_group()
let pending: Thread[Int] = task_spawn(cancellable, "slow")
task_group_cancel(cancellable)
let cancelled: Result[Nil,String] = task_group_wait(cancellable)
assert_eq(is_ok(cancelled), false)
`
	p, d = Parse(&Source{Name: "cancel.kry", Text: cancelText}, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	c, d = Check(p, DefaultLimits())
	if d != nil {
		t.Fatal(d.Message)
	}
	r, d = NewRuntime(p, c, DefaultLimits(), Sandbox{})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("cancel run: %s", d.Message)
	}
}

func TestTaskSpawnAppliesWorkerSafetyChecks(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "reject global access",
			src: `const secret: Int = 7
fn worker() -> Int { return secret }
let group: TaskGroup = task_group()
let worker_thread: Thread[Int] = task_spawn(group, "worker")
`,
			want: "global binding 'secret' is not available in a worker-safe function",
		},
		{
			name: "reject transitive global access",
			src: `const secret: Int = 7
fn helper() -> Int { return secret }
fn worker() -> Int { return helper() }
let group: TaskGroup = task_group()
let worker_thread: Thread[Int] = task_spawn(group, "worker")
`,
			want: "global binding 'secret' is not available in a worker-safe function",
		},
		{
			name: "allow synchronized shared globals",
			src: `let shared: Shared[Int] = shared_new(0)
fn worker() -> Int { shared_write(shared, 7); return shared_read(shared) }
let group: TaskGroup = task_group()
let worker_thread: Thread[Int] = task_spawn(group, "worker")
`,
		},
		{
			name: "reject nested thread creation",
			src: `fn nested() -> Int { return 1 }
fn worker() -> Int {
    let nested_thread: Thread[Int] = thread_spawn("nested")
    return 0
}
let group: TaskGroup = task_group()
let worker_thread: Thread[Int] = task_spawn(group, "worker")
`,
			want: "builtin 'thread_spawn' is not available in a worker-safe function",
		},
		{
			name: "reject nested worker creation",
			src: `fn nested() -> Int { return 1 }
fn worker() -> Int {
    let group: TaskGroup = task_group()
    let nested_thread: Thread[Int] = task_spawn(group, "nested")
    return 0
}
let group: TaskGroup = task_group()
let worker_thread: Thread[Int] = task_spawn(group, "worker")
`,
			want: "builtin 'task_spawn' is not available in a worker-safe function",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			program, diagnostic := Parse(&Source{Name: "worker.kry", Text: tc.src}, DefaultLimits())
			if diagnostic != nil {
				t.Fatalf("parse: %s", diagnostic.Message)
			}
			_, diagnostic = Check(program, DefaultLimits())
			if tc.want == "" {
				if diagnostic != nil {
					t.Fatalf("check rejected a valid worker: %s", diagnostic.Message)
				}
				return
			}
			if diagnostic == nil || !strings.Contains(diagnostic.Message, tc.want) {
				t.Fatalf("check diagnostic = %v, want substring %q", diagnostic, tc.want)
			}
		})
	}
}

func TestTailCallOptimization(t *testing.T) {
	text := `
fn count(n: Int, acc: Int) -> Int {
    if n == 0 { return acc }
    return count(n - 1, acc + 1)
}
let result: Int = count(10000, 0)
assert_eq(result, 10000)
`
	p, d := Parse(&Source{Name: "tco.kry", Text: text}, DefaultLimits())
	if d != nil {
		t.Fatalf("parse: %s", d.Message)
	}
	c, d := Check(p, DefaultLimits())
	if d != nil {
		t.Fatalf("check: %s", d.Message)
	}
	r, d := NewRuntime(p, c, DefaultLimits(), Sandbox{})
	if d != nil {
		t.Fatal(d.Message)
	}
	if d = r.run(); d != nil {
		t.Fatalf("tco run: %s", d.Message)
	}
}
