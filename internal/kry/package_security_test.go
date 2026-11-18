package kry

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestUninstallRejectsUnsafeLockBeforeRemovingAnything(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "project")
	if err := NewProject(project, "consumer"); err != nil {
		t.Fatal(err)
	}
	if err := AddDependency(project, "foo", "*"); err != nil {
		t.Fatal(err)
	}
	packageDir := filepath.Join(project, "vendor", "foo")
	if err := os.MkdirAll(packageDir, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "outside")
	if err := os.Mkdir(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(outside, "sentinel")
	if err := os.WriteFile(sentinel, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(LockFile{Version: 1, Packages: []LockedPackage{{Name: "foo"}, {Name: "../../outside"}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "kry.lock"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewPackageManager().Uninstall(project, []string{"foo"}); err == nil {
		t.Fatal("uninstall accepted a traversal in the lock")
	}
	for _, path := range []string{sentinel, packageDir} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("uninstall changed %s: %v", path, err)
		}
	}
	manifest, err := ReadManifest(project)
	if err != nil || manifest.Dependencies["foo"] != "*" {
		t.Fatalf("uninstall changed the manifest: %#v, %v", manifest, err)
	}
}

func TestUninstallRejectsSymlinkedVendor(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "project")
	if err := NewProject(project, "consumer"); err != nil {
		t.Fatal(err)
	}
	if err := AddDependency(project, "foo", "*"); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "outside")
	if err := os.MkdirAll(filepath.Join(outside, "foo"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(project, "vendor")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	data, err := json.Marshal(LockFile{Version: 1, Packages: []LockedPackage{{Name: "foo"}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "kry.lock"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewPackageManager().Uninstall(project, []string{"foo"}); err == nil {
		t.Fatal("uninstall accepted a symlinked vendor directory")
	}
	if _, err := os.Stat(filepath.Join(outside, "foo")); err != nil {
		t.Fatalf("uninstall touched the symlink target: %v", err)
	}
}

func TestPackageInstallRejectsSymlinkedVendor(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "project")
	if err := NewProject(project, "consumer"); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "outside")
	if err := os.MkdirAll(filepath.Join(outside, "foo"), 0o755); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(outside, "foo", "sentinel")
	if err := os.WriteFile(sentinel, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(project, "vendor")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	stage, err := os.MkdirTemp(project, ".kry-install-*")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(stage, "new", "foo"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := commitPackageInstall(project, stage, []string{"foo"}, false); err == nil {
		t.Fatal("install accepted a symlinked vendor directory")
	}
	if data, err := os.ReadFile(sentinel); err != nil || string(data) != "keep" {
		t.Fatalf("install touched the symlink target: %q, %v", data, err)
	}
}
