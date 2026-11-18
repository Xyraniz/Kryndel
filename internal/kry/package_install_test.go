package kry

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

type installRegistry struct {
	mu       sync.RWMutex
	versions map[string][]RegistryVersion
	archives map[string][]byte
}

func TestPackageUninstallRestoresProjectWhenReplacementFails(t *testing.T) {
	project := t.TempDir()
	packageFile := filepath.Join(project, "vendor", "foo", "main.kry")
	if err := os.MkdirAll(filepath.Dir(packageFile), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		packageFile:                        "old package",
		filepath.Join(project, "kry.toml"): "old manifest",
		filepath.Join(project, "kry.lock"): "old lock",
	}
	for path, contents := range files {
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	stage, err := os.MkdirTemp(project, ".kry-uninstall-test-*")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "manifest"), []byte("new manifest"), 0o600); err != nil {
		t.Fatal(err)
	}
	// The absent staged lock forces failure after the package and manifest moves.
	keep, err := commitPackageChanges(project, stage, nil, []string{"foo"}, true)
	if err == nil || keep {
		t.Fatalf("expected a complete rollback: keep=%t err=%v", keep, err)
	}
	for path, want := range files {
		got, readErr := os.ReadFile(path)
		if readErr != nil || string(got) != want {
			t.Fatalf("%s after rollback = %q, %v; want %q", path, got, readErr, want)
		}
	}
}

type installRoundTripper func(*http.Request) (*http.Response, error)

func (f installRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func newInstallRegistry(t *testing.T) *installRegistry {
	t.Helper()
	r := &installRegistry{versions: map[string][]RegistryVersion{}, archives: map[string][]byte{}}
	return r
}

func (r *installRegistry) roundTrip(request *http.Request) (*http.Response, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	status := http.StatusOK
	var data []byte
	if strings.HasPrefix(request.URL.Path, "/index/") && strings.HasSuffix(request.URL.Path, ".json") {
		name := strings.TrimSuffix(strings.TrimPrefix(request.URL.Path, "/index/"), ".json")
		versions, ok := r.versions[name]
		if !ok {
			status = http.StatusNotFound
		} else {
			data, _ = json.Marshal(RegistryIndex{Name: name, Versions: versions})
		}
	} else if archive, ok := r.archives[request.URL.Path]; ok {
		data = archive
	} else {
		status = http.StatusNotFound
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(bytes.NewReader(data)), Header: make(http.Header), Request: request}, nil
}

func (r *installRegistry) add(t *testing.T, name, version string, dependencies map[string]string) {
	t.Helper()
	manifest := FormatManifest(PackageManifest{Name: name, Version: version, Kryndel: ">=1.3.0", Dependencies: dependencies})
	var buffer bytes.Buffer
	gz := gzip.NewWriter(&buffer)
	tw := tar.NewWriter(gz)
	for filename, content := range map[string]string{"kry.toml": manifest, "main.kry": "pub fn value() -> Int { return 1 }\n"} {
		if err := tw.WriteHeader(&tar.Header{Name: filename, Mode: 0o644, Size: int64(len(content))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	archive := append([]byte(nil), buffer.Bytes()...)
	sum := sha256.Sum256(archive)
	path := fmt.Sprintf("/packages/%s-%s.tar.gz", name, version)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.archives[path] = archive
	r.versions[name] = append(r.versions[name], RegistryVersion{Version: version, URL: path, SHA256: hex.EncodeToString(sum[:]), Dependencies: dependencies})
}

func (r *installRegistry) manager(cache string) *PackageManager {
	return &PackageManager{Registry: "https://registry.test", Client: &http.Client{Transport: installRoundTripper(r.roundTrip)}, CacheDir: cache}
}

func TestConcurrentPackageChangesOnOneProjectAreRejected(t *testing.T) {
	r := newInstallRegistry(t)
	r.add(t, "foo", "1.0.0", nil)
	r.add(t, "bar", "1.0.0", nil)
	root := t.TempDir()
	project := filepath.Join(root, "project")
	if err := NewProject(project, "consumer"); err != nil {
		t.Fatal(err)
	}
	first := r.manager(filepath.Join(root, "cache"))
	second := r.manager(filepath.Join(root, "cache"))
	entered := make(chan struct{})
	release := make(chan struct{})
	first.Client.Transport = installRoundTripper(func(request *http.Request) (*http.Response, error) {
		if request.URL.Path == "/index/foo.json" {
			close(entered)
			<-release
		}
		return r.roundTrip(request)
	})
	result := make(chan error, 1)
	go func() {
		_, err := first.Install(project, []string{"foo"})
		result <- err
	}()
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		close(release)
		t.Fatal("first installation did not reach the registry")
	}
	if _, err := second.Install(project, []string{"bar"}); err == nil || !strings.Contains(err.Error(), "cannot lock project") {
		close(release)
		t.Fatalf("concurrent install was not rejected: %v", err)
	}
	if err := AddDependency(project, "bar", "*"); err == nil || !strings.Contains(err.Error(), "cannot lock project") {
		close(release)
		t.Fatalf("concurrent manifest edit was not rejected: %v", err)
	}
	close(release)
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	if _, err := second.Install(project, []string{"bar"}); err != nil {
		t.Fatal(err)
	}
	manifest, err := ReadManifest(project)
	if err != nil || len(manifest.Dependencies) != 2 || manifest.Dependencies["foo"] != "*" || manifest.Dependencies["bar"] != "*" {
		t.Fatalf("dependencies after retry: %#v, %v", manifest.Dependencies, err)
	}
	archive := filepath.Join(root, "package.tar.gz")
	if err := PackageArchive(project, archive); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	gz, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if header.Name == projectLockName {
			t.Fatal("project lock was included in the package archive")
		}
	}
}

func TestPackageResolutionBacktracksAndRejectsConflicts(t *testing.T) {
	r := newInstallRegistry(t)
	r.add(t, "a", "1.0.0", map[string]string{"shared": "1.0.0"})
	r.add(t, "a", "2.0.0", map[string]string{"shared": "2.0.0"})
	r.add(t, "b", "1.0.0", map[string]string{"shared": "1.0.0"})
	r.add(t, "shared", "1.0.0", nil)
	r.add(t, "shared", "2.0.0", nil)
	root := t.TempDir()
	project := filepath.Join(root, "project")
	if err := NewProject(project, "consumer"); err != nil {
		t.Fatal(err)
	}
	pm := r.manager(filepath.Join(root, "cache"))
	lock, err := pm.Install(project, []string{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	versions := map[string]string{}
	for _, pkg := range lock.Packages {
		versions[pkg.Name] = pkg.Version
	}
	if versions["a"] != "1.0.0" || versions["shared"] != "1.0.0" {
		t.Fatalf("resolver did not backtrack: %#v", versions)
	}

	conflict := filepath.Join(root, "conflict")
	if err := NewProject(conflict, "conflict"); err != nil {
		t.Fatal(err)
	}
	r.add(t, "c", "1.0.0", map[string]string{"shared": "2.0.0"})
	before, err := os.ReadFile(filepath.Join(conflict, "kry.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pm.Install(conflict, []string{"b", "c"}); err == nil {
		t.Fatal("incompatible transitive dependencies were accepted")
	}
	after, err := os.ReadFile(filepath.Join(conflict, "kry.toml"))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("failed resolution changed manifest: %v", err)
	}
	if _, err := os.Stat(filepath.Join(conflict, "vendor")); !os.IsNotExist(err) {
		t.Fatalf("failed resolution created vendor: %v", err)
	}
}

func TestPackageInstallHonorsLockAndExistingPin(t *testing.T) {
	r := newInstallRegistry(t)
	r.add(t, "foo", "1.0.0", nil)
	root := t.TempDir()
	project := filepath.Join(root, "project")
	if err := NewProject(project, "consumer"); err != nil {
		t.Fatal(err)
	}
	pm := r.manager(filepath.Join(root, "cache"))
	if _, err := pm.Install(project, []string{"foo"}); err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	originalHash := r.versions["foo"][0].SHA256
	r.versions["foo"][0].SHA256 = strings.Repeat("0", 64)
	r.mu.Unlock()
	if _, err := pm.Install(project, nil); err == nil {
		t.Fatal("install accepted a changed registry hash for a locked package")
	}
	r.mu.Lock()
	r.versions["foo"][0].SHA256 = originalHash
	r.mu.Unlock()
	r.add(t, "foo", "2.0.0", nil)
	lock, err := pm.Install(project, []string{"foo"})
	if err != nil || len(lock.Packages) != 1 || lock.Packages[0].Version != "1.0.0" {
		t.Fatalf("install changed locked version: %#v, %v", lock, err)
	}
	lock, err = pm.Update(project, nil)
	if err != nil || len(lock.Packages) != 1 || lock.Packages[0].Version != "2.0.0" {
		t.Fatalf("update did not resolve latest version: %#v, %v", lock, err)
	}
	if err := AddDependency(project, "foo", "1.0.0"); err != nil {
		t.Fatal(err)
	}
	lock, err = pm.Update(project, []string{"foo"})
	manifest, manifestErr := ReadManifest(project)
	if err != nil || manifestErr != nil || manifest.Dependencies["foo"] != "1.0.0" || len(lock.Packages) != 1 || lock.Packages[0].Version != "1.0.0" {
		t.Fatalf("requested package changed its pin: lock=%#v manifest=%#v errors=%v, %v", lock, manifest, err, manifestErr)
	}
}

func TestPackageDownloadFailureKeepsExistingProject(t *testing.T) {
	r := newInstallRegistry(t)
	r.add(t, "foo", "1.0.0", nil)
	r.add(t, "bar", "1.0.0", nil)
	root := t.TempDir()
	project := filepath.Join(root, "project")
	if err := NewProject(project, "consumer"); err != nil {
		t.Fatal(err)
	}
	pm := r.manager(filepath.Join(root, "cache"))
	if _, err := pm.Install(project, []string{"foo"}); err != nil {
		t.Fatal(err)
	}
	paths := []string{"kry.toml", "kry.lock", filepath.Join("vendor", "foo", "main.kry")}
	before := make(map[string][]byte, len(paths))
	for _, path := range paths {
		data, err := os.ReadFile(filepath.Join(project, path))
		if err != nil {
			t.Fatal(err)
		}
		before[path] = data
	}
	r.mu.Lock()
	delete(r.archives, "/packages/bar-1.0.0.tar.gz")
	r.mu.Unlock()
	if _, err := pm.Install(project, []string{"bar"}); err == nil {
		t.Fatal("installation succeeded without the requested archive")
	}
	for _, path := range paths {
		data, err := os.ReadFile(filepath.Join(project, path))
		if err != nil || !bytes.Equal(data, before[path]) {
			t.Fatalf("failed install changed %s: %v", path, err)
		}
	}
	if _, err := os.Stat(filepath.Join(project, "vendor", "bar")); !os.IsNotExist(err) {
		t.Fatalf("failed install created bar: %v", err)
	}
}

func TestPackageInstallPreservesManifestPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows permissions are represented by ACLs")
	}
	r := newInstallRegistry(t)
	r.add(t, "foo", "1.0.0", nil)
	root := t.TempDir()
	project := filepath.Join(root, "project")
	if err := NewProject(project, "consumer"); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(project, "kry.toml")
	if err := os.Chmod(manifest, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := r.manager(filepath.Join(root, "cache")).Install(project, []string{"foo"}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(manifest)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("manifest permissions changed: %v, %v", info, err)
	}
}

func TestConcurrentPackageInstallsShareCacheSafely(t *testing.T) {
	r := newInstallRegistry(t)
	r.add(t, "foo", "1.0.0", nil)
	root := t.TempDir()
	pm := r.manager(filepath.Join(root, "cache"))
	projects := make([]string, 6)
	for i := range projects {
		projects[i] = filepath.Join(root, fmt.Sprintf("project-%d", i))
		if err := NewProject(projects[i], fmt.Sprintf("project-%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	errors := make(chan error, len(projects))
	for _, project := range projects {
		go func(project string) {
			_, err := pm.Install(project, []string{"foo"})
			errors <- err
		}(project)
	}
	for range projects {
		if err := <-errors; err != nil {
			t.Errorf("concurrent installation failed: %v", err)
		}
	}
}

func TestPackageInstallRollsBackWhenAReplacementFails(t *testing.T) {
	project := t.TempDir()
	if err := NewProject(project, "consumer"); err != nil {
		t.Fatal(err)
	}
	oldFile := filepath.Join(project, "vendor", "foo", "main.kry")
	if err := os.MkdirAll(filepath.Dir(oldFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(oldFile, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	oldManifest, err := os.ReadFile(filepath.Join(project, "kry.toml"))
	if err != nil {
		t.Fatal(err)
	}
	stage, err := os.MkdirTemp(project, ".kry-install-*")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(stage, "new", "foo"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "new", "foo", "main.kry"), []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	keep, err := commitPackageInstall(project, stage, []string{"foo"}, true)
	if err == nil || keep {
		t.Fatalf("expected rollback after missing staged manifest: keep=%t err=%v", keep, err)
	}
	got, err := os.ReadFile(oldFile)
	if err != nil || string(got) != "old" {
		t.Fatalf("old vendor contents were not restored: %q, %v", got, err)
	}
	manifest, err := os.ReadFile(filepath.Join(project, "kry.toml"))
	if err != nil || !bytes.Equal(manifest, oldManifest) {
		t.Fatalf("old manifest was not restored: %v", err)
	}
}
