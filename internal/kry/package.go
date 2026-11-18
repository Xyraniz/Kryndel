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
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	maxPackageArchiveBytes         int64 = 64 << 20
	maxPackageArchiveExpandedBytes int64 = 512 << 20
	maxPackageArchiveEntries             = 10_000
	maxPackageEntryBytes           int64 = 64 << 20
)

type PackageManifest struct {
	Name, Version, Kryndel, LanguageVersion string
	Dependencies                            map[string]string
	TargetDependencies                      map[string]map[string]string
}

type LockedPackage struct {
	Name, Version, URL, SHA256 string
	Dependencies               map[string]string
}

type LockFile struct {
	Version  int             `json:"version"`
	Packages []LockedPackage `json:"packages"`
}

type RegistryVersion struct {
	Version            string                       `json:"version"`
	URL                string                       `json:"url"`
	SHA256             string                       `json:"sha256"`
	Dependencies       map[string]string            `json:"dependencies,omitempty"`
	TargetDependencies map[string]map[string]string `json:"target_dependencies,omitempty"`
}

type RegistryIndex struct {
	Name     string            `json:"name"`
	Versions []RegistryVersion `json:"versions"`
}

type PackageManager struct {
	Registry string
	Client   *http.Client
	CacheDir string
	Offline  bool
}

func NewPackageManager() *PackageManager {
	reg := os.Getenv("KRY_REGISTRY")
	if reg == "" {
		reg = "https://raw.githubusercontent.com/Xyraniz/Kryndel/main/registry"
	}
	cache := os.Getenv("KRY_CACHE")
	if cache == "" {
		if h, err := os.UserHomeDir(); err == nil {
			cache = filepath.Join(h, ".cache", "kryndel")
		} else {
			cache = filepath.Join(os.TempDir(), "kryndel-cache")
		}
	}
	return &PackageManager{Registry: strings.TrimRight(reg, "/"), Client: &http.Client{Timeout: 20 * time.Second}, CacheDir: cache, Offline: os.Getenv("KRY_OFFLINE") == "1"}
}

func (pm *PackageManager) httpClient() *http.Client {
	client := pm.Client
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	clientCopy := *client
	checkRedirect := client.CheckRedirect
	clientCopy.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) > 0 && !sameHTTPOrigin(via[len(via)-1].URL, req.URL) {
			return fmt.Errorf("cross-origin redirect blocked")
		}
		if checkRedirect != nil {
			return checkRedirect(req, via)
		}
		if len(via) >= 10 {
			return fmt.Errorf("stopped after 10 redirects")
		}
		return nil
	}
	return &clientCopy
}

func sameHTTPOrigin(a, b *url.URL) bool {
	return a != nil && b != nil && strings.EqualFold(a.Scheme, b.Scheme) && strings.EqualFold(a.Host, b.Host)
}

func ParseManifest(data string) (PackageManifest, error) {
	m := PackageManifest{LanguageVersion: LanguageVersion, Dependencies: map[string]string{}, TargetDependencies: map[string]map[string]string{}}
	section := ""
	for _, raw := range strings.Split(strings.ReplaceAll(data, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(strings.SplitN(raw, "#", 2)[0])
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.Trim(line, "[]")
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			return m, fmt.Errorf("invalid manifest line %q", raw)
		}
		key := strings.TrimSpace(parts[0])
		value := strings.Trim(strings.TrimSpace(parts[1]), "\"")
		switch section {
		case "package":
			switch key {
			case "name":
				m.Name = value
			case "version":
				m.Version = value
			case "kryndel":
				m.Kryndel = value
			case "language_version":
				m.LanguageVersion = value
			default:
				return m, fmt.Errorf("unknown package key %q", key)
			}
		case "dependencies":
			m.Dependencies[key] = value
		default:
			if strings.HasPrefix(section, "target.") && strings.HasSuffix(section, ".dependencies") {
				target := strings.TrimSuffix(strings.TrimPrefix(section, "target."), ".dependencies")
				if m.TargetDependencies[target] == nil {
					m.TargetDependencies[target] = map[string]string{}
				}
				m.TargetDependencies[target][key] = value
			} else {
				return m, fmt.Errorf("unknown manifest section [%s]", section)
			}
		}
	}
	if !validPackageName(m.Name) {
		return m, fmt.Errorf("package name must contain only letters, digits, '-' or '_' and be non-empty")
	}
	if !validVersion(m.Version) {
		return m, fmt.Errorf("package version %q is invalid; expected MAJOR.MINOR.PATCH", m.Version)
	}
	if m.Kryndel == "" {
		return m, fmt.Errorf("package Kryndel requirement is required")
	}
	if _, err := parseVersionConstraint(m.Kryndel); err != nil {
		return m, fmt.Errorf("invalid Kryndel requirement: %w", err)
	}
	if err := validateDependencyConstraints(m.Dependencies); err != nil {
		return m, err
	}
	for target, dependencies := range m.TargetDependencies {
		if err := validateDependencyConstraints(dependencies); err != nil {
			return m, fmt.Errorf("target %q: %w", target, err)
		}
	}
	if err := checkLanguageVersion(m.LanguageVersion); err != nil {
		return m, err
	}
	return m, nil
}

func FormatManifest(m PackageManifest) string {
	var b strings.Builder
	b.WriteString("[package]\nname = \"")
	b.WriteString(m.Name)
	b.WriteString("\"\nversion = \"")
	b.WriteString(m.Version)
	b.WriteString("\"\nkryndel = \"")
	b.WriteString(m.Kryndel)
	b.WriteString("\"\nlanguage_version = \"")
	languageVersion := m.LanguageVersion
	if languageVersion == "" {
		languageVersion = LanguageVersion
	}
	b.WriteString(languageVersion)
	b.WriteString("\"\n\n[dependencies]\n")
	keys := sortedKeys(m.Dependencies)
	for _, k := range keys {
		b.WriteString(k + " = \"" + m.Dependencies[k] + "\"\n")
	}
	targets := sortedKeys(m.TargetDependencies)
	for _, target := range targets {
		b.WriteString("\n[target." + target + ".dependencies]\n")
		for _, k := range sortedKeys(m.TargetDependencies[target]) {
			b.WriteString(k + " = \"" + m.TargetDependencies[target][k] + "\"\n")
		}
	}
	return b.String()
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func validateDependencyConstraints(dependencies map[string]string) error {
	for name, constraint := range dependencies {
		if !validPackageName(name) {
			return fmt.Errorf("invalid dependency name %q", name)
		}
		if _, err := parseVersionConstraint(constraint); err != nil {
			return fmt.Errorf("dependency %q: %w", name, err)
		}
	}
	return nil
}

func validPackageName(s string) bool {
	if s == "" || len(s) > 128 {
		return false
	}
	for _, r := range s {
		if !(r == '-' || r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

func ReadManifest(dir string) (PackageManifest, error) {
	data, err := os.ReadFile(filepath.Join(dir, "kry.toml"))
	if err != nil {
		return PackageManifest{}, err
	}
	return ParseManifest(string(data))
}

func ValidateProjectForPath(path string) error {
	return validateProjectForPath(path, "")
}

func validateProjectForPath(path, restrictedRoot string) error {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	dir := filepath.Dir(absPath)
	if info, statErr := os.Stat(absPath); statErr == nil && info.IsDir() {
		dir = absPath
	}
	if restrictedRoot != "" {
		root, err := filepath.Abs(restrictedRoot)
		if err != nil || !within(root, dir) {
			return fmt.Errorf("project path is outside restricted root")
		}
		sandbox := Sandbox{Root: root, Restricted: true}
		for {
			manifestPath := filepath.Join(dir, "kry.toml")
			relative, err := filepath.Rel(root, manifestPath)
			if err != nil {
				return err
			}
			data, err := sandbox.ReadLimited(relative, 16<<20)
			if err == nil {
				manifest, err := ParseManifest(string(data))
				if err != nil {
					return fmt.Errorf("invalid project manifest %s: %w", manifestPath, err)
				}
				return ValidateCompilerRequirement(manifest.Name, manifest.Kryndel)
			}
			if !os.IsNotExist(err) {
				return fmt.Errorf("cannot inspect project manifest %s: %w", manifestPath, err)
			}
			if dir == root {
				return nil
			}
			dir = filepath.Dir(dir)
		}
	}
	for {
		manifestPath := filepath.Join(dir, "kry.toml")
		if _, statErr := os.Stat(manifestPath); statErr == nil {
			manifest, readErr := ReadManifest(dir)
			if readErr != nil {
				return fmt.Errorf("invalid project manifest %s: %w", manifestPath, readErr)
			}
			return ValidateCompilerRequirement(manifest.Name, manifest.Kryndel)
		} else if !os.IsNotExist(statErr) {
			return fmt.Errorf("cannot inspect project manifest %s: %w", manifestPath, statErr)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil
		}
		dir = parent
	}
}

func WriteManifest(dir string, m PackageManifest) error {
	return os.WriteFile(filepath.Join(dir, "kry.toml"), []byte(FormatManifest(m)), 0o644)
}

func AddDependency(dir, name, version string) error {
	if !validPackageName(name) {
		return fmt.Errorf("invalid package name %q", name)
	}
	unlock, err := lockPackageProject(dir)
	if err != nil {
		return err
	}
	defer unlock()
	m, err := ReadManifest(dir)
	if err != nil {
		return err
	}
	if version == "" {
		version = "*"
	}
	m.Dependencies[name] = version
	return WriteManifest(dir, m)
}

func RemoveDependency(dir, name string) error {
	unlock, err := lockPackageProject(dir)
	if err != nil {
		return err
	}
	defer unlock()
	m, err := ReadManifest(dir)
	if err != nil {
		return err
	}
	delete(m.Dependencies, name)
	return WriteManifest(dir, m)
}

func (pm *PackageManager) index(name string) (RegistryIndex, error) {
	if !validPackageName(name) {
		return RegistryIndex{}, fmt.Errorf("invalid package name %q", name)
	}
	cachePath := filepath.Join(pm.CacheDir, "index", name+".json")
	var data []byte
	if pm.Offline {
		file, err := os.Open(cachePath)
		if err != nil {
			return RegistryIndex{}, fmt.Errorf("offline mode: registry index for %s is not cached", name)
		}
		data, err = ReadAllLimit(file, 4<<20)
		_ = file.Close()
		if err != nil {
			return RegistryIndex{}, err
		}
	} else {
		resp, err := pm.httpClient().Get(pm.Registry + "/index/" + url.PathEscape(name) + ".json")
		if err != nil {
			return RegistryIndex{}, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return RegistryIndex{}, fmt.Errorf("registry returned HTTP %d", resp.StatusCode)
		}
		data, err = io.ReadAll(io.LimitReader(resp.Body, (4<<20)+1))
		if err != nil {
			return RegistryIndex{}, err
		}
	}
	if len(data) > 4<<20 {
		return RegistryIndex{}, fmt.Errorf("registry index is too large")
	}
	var idx RegistryIndex
	if err := json.Unmarshal(data, &idx); err != nil {
		return idx, fmt.Errorf("invalid registry index: %w", err)
	}
	if idx.Name != name {
		return idx, fmt.Errorf("registry index name mismatch")
	}
	seenVersions := make(map[string]bool, len(idx.Versions))
	for _, version := range idx.Versions {
		if !validVersion(version.Version) {
			return RegistryIndex{}, fmt.Errorf("registry index for %s contains invalid version %q", name, version.Version)
		}
		if seenVersions[version.Version] {
			return RegistryIndex{}, fmt.Errorf("registry index for %s contains duplicate version %q", name, version.Version)
		}
		seenVersions[version.Version] = true
		if err := validateDependencyConstraints(version.Dependencies); err != nil {
			return RegistryIndex{}, fmt.Errorf("registry index for %s@%s: %w", name, version.Version, err)
		}
		for target, dependencies := range version.TargetDependencies {
			if err := validateDependencyConstraints(dependencies); err != nil {
				return RegistryIndex{}, fmt.Errorf("registry index for %s@%s target %q: %w", name, version.Version, target, err)
			}
		}
	}
	sort.Slice(idx.Versions, func(i, j int) bool { return compareVersion(idx.Versions[i].Version, idx.Versions[j].Version) > 0 })
	if !pm.Offline {
		if err := os.MkdirAll(filepath.Dir(cachePath), 0o755); err == nil {
			_ = atomicWrite(cachePath, data)
		}
	}
	return idx, nil
}

func (pm *PackageManager) download(name string, v RegistryVersion) (LockedPackage, []byte, error) {
	if v.URL == "" || v.SHA256 == "" {
		return LockedPackage{}, nil, fmt.Errorf("registry entry for %s@%s lacks URL or SHA-256", name, v.Version)
	}
	downloadURL := pm.packageURL(v.URL)
	archivePath := filepath.Join(pm.CacheDir, "archives", name+"-"+v.Version+".tar.gz")
	var data []byte
	var err error
	if pm.Offline {
		data, err = readPackageArchive(archivePath)
		if err != nil {
			return LockedPackage{}, nil, fmt.Errorf("offline mode: package %s@%s is not cached", name, v.Version)
		}
	} else {
		resp, getErr := pm.httpClient().Get(downloadURL)
		if getErr != nil {
			return LockedPackage{}, nil, getErr
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return LockedPackage{}, nil, fmt.Errorf("package download returned HTTP %d", resp.StatusCode)
		}
		data, err = io.ReadAll(io.LimitReader(resp.Body, maxPackageArchiveBytes+1))
		if err != nil {
			return LockedPackage{}, nil, err
		}
	}
	if int64(len(data)) > maxPackageArchiveBytes {
		return LockedPackage{}, nil, fmt.Errorf("package is too large")
	}
	sum := sha256.Sum256(data)
	got := hex.EncodeToString(sum[:])
	if !strings.EqualFold(got, v.SHA256) {
		if pm.Offline {
			_ = os.Remove(archivePath)
		}
		return LockedPackage{}, nil, fmt.Errorf("hash mismatch for %s@%s", name, v.Version)
	}
	manifest, err := validatePackageArchive(data, name, v.Version)
	if err != nil {
		if pm.Offline {
			_ = os.Remove(archivePath)
		}
		return LockedPackage{}, nil, fmt.Errorf("invalid package %s@%s: %w", name, v.Version, err)
	}
	if !sameStringMap(manifest.Dependencies, v.Dependencies) || !sameTargetDependencyMap(manifest.TargetDependencies, v.TargetDependencies) {
		if pm.Offline {
			_ = os.Remove(archivePath)
		}
		return LockedPackage{}, nil, fmt.Errorf("package %s@%s dependency metadata does not match the registry index", name, v.Version)
	}
	if err := ValidateCompilerRequirement(manifest.Name, manifest.Kryndel); err != nil {
		return LockedPackage{}, nil, err
	}
	if !pm.Offline {
		if err := os.MkdirAll(filepath.Dir(archivePath), 0o755); err != nil {
			return LockedPackage{}, nil, err
		}
		if err := atomicWrite(archivePath, data); err != nil {
			matching := false
			for attempt := 0; attempt < 20; attempt++ {
				cached, readErr := readPackageArchive(archivePath)
				if readErr == nil && bytes.Equal(cached, data) {
					matching = true
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			if !matching {
				return LockedPackage{}, nil, err
			}
		}
	}
	return LockedPackage{Name: name, Version: v.Version, URL: downloadURL, SHA256: got, Dependencies: v.Dependencies}, data, nil
}

func readPackageArchive(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, maxPackageArchiveBytes+1))
}

func sameStringMap(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for key, value := range a {
		if b[key] != value {
			return false
		}
	}
	return true
}

func sameTargetDependencyMap(a, b map[string]map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for target, dependencies := range a {
		if !sameStringMap(dependencies, b[target]) {
			return false
		}
	}
	return true
}

func resolvedDependencies(base map[string]string, targeted map[string]map[string]string, target string) map[string]string {
	dependencies := make(map[string]string, len(base)+len(targeted[target]))
	for name, constraint := range base {
		dependencies[name] = constraint
	}
	for name, constraint := range targeted[target] {
		dependencies[name] = constraint
	}
	return dependencies
}

func extractPackage(data []byte, dest string) error {
	if int64(len(data)) > maxPackageArchiveBytes {
		return fmt.Errorf("package archive is too large")
	}
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("invalid package archive: %w", err)
	}
	defer gz.Close()
	archive := &io.LimitedReader{R: gz, N: maxPackageArchiveExpandedBytes + 1}
	tr := tar.NewReader(archive)
	seen := map[string]bool{}
	entries := 0
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		entries++
		if entries > maxPackageArchiveEntries {
			return fmt.Errorf("package archive contains too many entries")
		}
		if h.Typeflag != tar.TypeReg {
			return fmt.Errorf("package contains unsupported entry %q", h.Name)
		}
		name, err := safeArchivePath(h.Name)
		if err != nil {
			return err
		}
		if seen[name] {
			return fmt.Errorf("package contains duplicate entry %q", name)
		}
		seen[name] = true
		if h.Size < 0 || h.Size > maxPackageEntryBytes {
			return fmt.Errorf("package entry %q is too large", name)
		}
		target := filepath.Join(dest, name)
		if !within(dest, target) {
			return fmt.Errorf("package path escapes destination")
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		f, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		_, copyErr := io.CopyN(f, tr, h.Size)
		closeErr := f.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	if _, err := io.Copy(io.Discard, archive); err != nil {
		return err
	}
	if archive.N == 0 {
		return fmt.Errorf("package archive expands beyond the configured limit")
	}
	return nil
}

func safeArchivePath(name string) (string, error) {
	name = strings.ReplaceAll(name, "\\", "/")
	if name == "" || strings.HasPrefix(name, "/") || strings.ContainsRune(name, 0) {
		return "", fmt.Errorf("unsafe package path %q", name)
	}
	clean := filepath.Clean(filepath.FromSlash(name))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path traversal in package entry %q", name)
	}
	return clean, nil
}

func (pm *PackageManager) Install(dir string, requested []string) (LockFile, error) {
	return pm.installWithProjectLock(dir, requested, false, false)
}

func (pm *PackageManager) Update(dir string, requested []string) (LockFile, error) {
	return pm.installWithProjectLock(dir, requested, true, false)
}

// InstallOrInit also creates a manifest and entrypoint for a new CLI project.
func (pm *PackageManager) InstallOrInit(dir string, requested []string, update bool) (LockFile, error) {
	return pm.installWithProjectLock(dir, requested, update, true)
}

func (pm *PackageManager) installWithProjectLock(dir string, requested []string, update, initialize bool) (LockFile, error) {
	unlock, err := lockPackageProject(dir)
	if err != nil {
		return LockFile{}, err
	}
	defer unlock()
	if initialize {
		if _, err := os.Stat(filepath.Join(dir, "kry.toml")); os.IsNotExist(err) {
			if err := EnsureProject(dir, filepath.Base(dir)); err != nil {
				return LockFile{}, err
			}
		} else if err != nil {
			return LockFile{}, err
		}
	}
	return pm.install(dir, requested, update)
}

func (pm *PackageManager) install(dir string, requested []string, update bool) (LockFile, error) {
	m, err := ReadManifest(dir)
	if err != nil {
		return LockFile{}, err
	}
	if err := ValidateCompilerRequirement(m.Name, m.Kryndel); err != nil {
		return LockFile{}, err
	}
	manifestChanged := false
	for _, name := range requested {
		if !validPackageName(name) {
			return LockFile{}, fmt.Errorf("invalid package name %q", name)
		}
		if _, exists := m.Dependencies[name]; !exists {
			m.Dependencies[name] = "*"
			manifestChanged = true
		}
	}
	target := runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" && runtime.GOARCH == "amd64" {
		target = "windows-x64"
	}
	if runtime.GOOS == "windows" && runtime.GOARCH == "arm64" {
		target = "windows-arm64"
	}
	locked := map[string]LockedPackage{}
	if !update {
		data, readErr := os.ReadFile(filepath.Join(dir, "kry.lock"))
		if readErr == nil {
			var previous LockFile
			if err := json.Unmarshal(data, &previous); err != nil || previous.Version != 1 {
				return LockFile{}, fmt.Errorf("invalid kry.lock")
			}
			for _, pkg := range previous.Packages {
				if !validPackageName(pkg.Name) || !validVersion(pkg.Version) || len(pkg.SHA256) != 64 || pkg.URL == "" {
					return LockFile{}, fmt.Errorf("invalid package %q in kry.lock", pkg.Name)
				}
				if _, err := hex.DecodeString(pkg.SHA256); err != nil {
					return LockFile{}, fmt.Errorf("invalid hash for %q in kry.lock", pkg.Name)
				}
				if _, exists := locked[pkg.Name]; exists {
					return LockFile{}, fmt.Errorf("duplicate package %q in kry.lock", pkg.Name)
				}
				locked[pkg.Name] = pkg
			}
		} else if !os.IsNotExist(readErr) {
			return LockFile{}, fmt.Errorf("cannot read kry.lock: %w", readErr)
		}
	}
	selected, err := pm.resolveGraph(resolvedDependencies(m.Dependencies, m.TargetDependencies, target), target, locked)
	if err != nil {
		return LockFile{}, err
	}
	stage, err := os.MkdirTemp(dir, ".kry-install-*")
	if err != nil {
		return LockFile{}, err
	}
	keepStage := false
	defer func() {
		if !keepStage {
			_ = os.RemoveAll(stage)
		}
	}()
	if err := os.MkdirAll(filepath.Join(stage, "new"), 0o755); err != nil {
		return LockFile{}, err
	}
	lock := LockFile{Version: 1}
	for _, name := range sortedKeys(selected) {
		version := selected[name]
		pkg, archive, err := pm.download(name, version)
		if err != nil {
			return LockFile{}, err
		}
		if err := extractPackage(archive, filepath.Join(stage, "new", name)); err != nil {
			return LockFile{}, err
		}
		pkg.Dependencies = resolvedDependencies(version.Dependencies, version.TargetDependencies, target)
		lock.Packages = append(lock.Packages, pkg)
	}
	data, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		return LockFile{}, err
	}
	lockMode := os.FileMode(0o644)
	if info, err := os.Stat(filepath.Join(dir, "kry.lock")); err == nil {
		lockMode = info.Mode().Perm()
	}
	if err := os.WriteFile(filepath.Join(stage, "lock"), append(data, '\n'), lockMode); err != nil {
		return LockFile{}, err
	}
	if manifestChanged {
		manifestMode := os.FileMode(0o644)
		if info, err := os.Stat(filepath.Join(dir, "kry.toml")); err == nil {
			manifestMode = info.Mode().Perm()
		}
		if err := os.WriteFile(filepath.Join(stage, "manifest"), []byte(FormatManifest(m)), manifestMode); err != nil {
			return LockFile{}, err
		}
	}
	keepStage, err = commitPackageInstall(dir, stage, sortedKeys(selected), manifestChanged)
	if err != nil {
		return LockFile{}, err
	}
	return lock, nil
}

// Uninstall removes direct dependencies and prunes only packages recorded in
// kry.lock that are no longer reachable from the remaining manifest roots.
// It never touches the global cache, so a later install can reuse downloads.
func (pm *PackageManager) Uninstall(dir string, requested []string) (LockFile, error) {
	unlock, err := lockPackageProject(dir)
	if err != nil {
		return LockFile{}, err
	}
	defer unlock()
	return pm.uninstall(dir, requested)
}

func (pm *PackageManager) uninstall(dir string, requested []string) (LockFile, error) {
	m, err := ReadManifest(dir)
	if err != nil {
		return LockFile{}, err
	}
	if len(requested) == 0 {
		return LockFile{}, fmt.Errorf("uninstall expects at least one package")
	}
	for _, name := range requested {
		if !validPackageName(name) {
			return LockFile{}, fmt.Errorf("invalid package name %q", name)
		}
		if _, ok := m.Dependencies[name]; !ok {
			return LockFile{}, fmt.Errorf("package %q is not a direct dependency", name)
		}
		delete(m.Dependencies, name)
	}
	lock := LockFile{Version: 1}
	if data, readErr := os.ReadFile(filepath.Join(dir, "kry.lock")); readErr == nil {
		if err := json.Unmarshal(data, &lock); err != nil {
			return LockFile{}, fmt.Errorf("invalid kry.lock: %w", err)
		}
	} else if !os.IsNotExist(readErr) {
		return LockFile{}, fmt.Errorf("cannot read kry.lock: %w", readErr)
	}
	byName := make(map[string]LockedPackage, len(lock.Packages))
	for _, pkg := range lock.Packages {
		if !validPackageName(pkg.Name) {
			return LockFile{}, fmt.Errorf("invalid package name %q in kry.lock", pkg.Name)
		}
		if _, exists := byName[pkg.Name]; exists {
			return LockFile{}, fmt.Errorf("duplicate package %q in kry.lock", pkg.Name)
		}
		byName[pkg.Name] = pkg
	}
	oldPackages := append([]LockedPackage(nil), lock.Packages...)
	lock.Packages = nil
	reachable := map[string]bool{}
	queue := sortedKeys(m.Dependencies)
	target := runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" && runtime.GOARCH == "amd64" {
		target = "windows-x64"
	} else if runtime.GOOS == "windows" && runtime.GOARCH == "arm64" {
		target = "windows-arm64"
	}
	for targetPackage := range m.TargetDependencies[target] {
		queue = append(queue, targetPackage)
	}
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		if reachable[name] {
			continue
		}
		reachable[name] = true
		if pkg, ok := byName[name]; ok {
			for dep := range pkg.Dependencies {
				queue = append(queue, dep)
			}
			sort.Strings(queue)
		}
	}
	var removals []string
	for _, pkg := range oldPackages {
		if !reachable[pkg.Name] {
			removals = append(removals, pkg.Name)
			continue
		}
		lock.Packages = append(lock.Packages, pkg)
	}
	sort.Strings(removals)
	sort.Slice(lock.Packages, func(i, j int) bool { return lock.Packages[i].Name < lock.Packages[j].Name })
	data, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		return LockFile{}, err
	}
	stage, err := os.MkdirTemp(dir, ".kry-uninstall-*")
	if err != nil {
		return LockFile{}, err
	}
	keepStage := false
	defer func() {
		if !keepStage {
			_ = os.RemoveAll(stage)
		}
	}()
	for _, file := range []struct {
		name, target string
		data         []byte
	}{
		{"manifest", "kry.toml", []byte(FormatManifest(m))},
		{"lock", "kry.lock", append(data, '\n')},
	} {
		mode := os.FileMode(0o644)
		if info, err := os.Stat(filepath.Join(dir, file.target)); err == nil {
			mode = info.Mode().Perm()
		}
		if err := os.WriteFile(filepath.Join(stage, file.name), file.data, mode); err != nil {
			return LockFile{}, err
		}
	}
	keepStage, err = commitPackageChanges(dir, stage, nil, removals, true)
	if err != nil {
		return LockFile{}, err
	}
	return lock, nil
}

func copyPackageTree(src, dest string) error {
	if err := os.RemoveAll(dest); err != nil {
		return err
	}
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		out := filepath.Join(dest, rel)
		if d.IsDir() {
			return os.MkdirAll(out, 0o755)
		}
		if !within(src, path) || !within(dest, out) {
			return fmt.Errorf("package copy escaped destination")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		return os.WriteFile(out, data, 0o644)
	})
}

func (pm *PackageManager) CleanCache() error { return os.RemoveAll(pm.CacheDir) }

func (pm *PackageManager) Search(term string) ([]string, error) {
	if pm.Offline {
		return nil, fmt.Errorf("offline mode: registry search is unavailable")
	}
	resp, err := pm.httpClient().Get(pm.Registry + "/search?q=" + url.QueryEscape(term))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("registry returned HTTP %d", resp.StatusCode)
	}
	var names []string
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&names); err != nil {
		return nil, err
	}
	return names, nil
}

func (pm *PackageManager) Publish(dir string) error {
	m, err := ReadManifest(dir)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp("", m.Name+"-"+m.Version+"-*.tar.gz")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if err := tmp.Close(); err != nil {
		return err
	}
	defer os.Remove(tmpPath)
	if err := PackageArchive(dir, tmpPath); err != nil {
		return err
	}
	data, err := os.ReadFile(tmpPath)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPut, pm.Registry+"/publish/"+url.PathEscape(m.Name)+"/"+url.PathEscape(m.Version), bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/gzip")
	resp, err := pm.httpClient().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return fmt.Errorf("registry publish failed: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

func NewProject(dir, name string) error {
	if name == "" {
		name = filepath.Base(dir)
	}
	if !validPackageName(name) {
		return fmt.Errorf("invalid project name")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return ensureProjectFiles(dir, name, true)
}

// EnsureProject makes `kry install package` useful in a freshly created
// directory without overwriting an existing entrypoint.
func EnsureProject(dir, name string) error {
	if name == "" {
		name = filepath.Base(dir)
	}
	if !validPackageName(name) {
		name = "kryndel-app"
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return ensureProjectFiles(dir, name, false)
}

func ensureProjectFiles(dir, name string, replaceMain bool) error {
	m := PackageManifest{Name: name, Version: "0.1.0", Kryndel: ">=" + CompilerVersion, LanguageVersion: LanguageVersion, Dependencies: map[string]string{}, TargetDependencies: map[string]map[string]string{}}
	if _, err := os.Stat(filepath.Join(dir, "kry.toml")); os.IsNotExist(err) {
		if err := WriteManifest(dir, m); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	mainPath := filepath.Join(dir, "main.kry")
	if replaceMain {
		return os.WriteFile(mainPath, []byte("fn main() -> Nil {\n    println(\"Hello from Kryndel\")\n}\n"), 0o644)
	}
	if _, err := os.Stat(mainPath); os.IsNotExist(err) {
		return os.WriteFile(mainPath, []byte("fn main() -> Nil {\n    println(\"Hello from Kryndel\")\n}\n"), 0o644)
	} else if err != nil {
		return err
	}
	return nil
}

func PackageArchive(dir, out string) error {
	unlock, err := lockPackageProject(dir)
	if err != nil {
		return err
	}
	defer unlock()
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	defer f.Close()
	gz := gzip.NewWriter(f)
	defer gz.Close()
	tw := tar.NewWriter(gz)
	defer tw.Close()
	var files []string
	err = filepath.WalkDir(dir, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("package contains non-regular file %q", path)
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		if rel == "kry.lock" || rel == projectLockName || filepath.Base(path) == ".DS_Store" {
			return nil
		}
		if len(files) == maxPackageArchiveEntries {
			return fmt.Errorf("package archive contains too many entries")
		}
		files = append(files, rel)
		return nil
	})
	if err != nil {
		return err
	}
	sort.Strings(files)
	for _, rel := range files {
		name, err := safeArchivePath(rel)
		if err != nil {
			return err
		}
		file, err := root.Open(rel)
		if err != nil {
			return err
		}
		info, err := file.Stat()
		if err != nil {
			_ = file.Close()
			return err
		}
		if !info.Mode().IsRegular() {
			_ = file.Close()
			return fmt.Errorf("package contains non-regular file %q", rel)
		}
		if info.Size() < 0 || info.Size() > maxPackageEntryBytes {
			_ = file.Close()
			return fmt.Errorf("package entry %q is too large", rel)
		}
		h := &tar.Header{Name: name, Mode: 0o644, Size: info.Size(), ModTime: time.Unix(0, 0), Typeflag: tar.TypeReg}
		if err := tw.WriteHeader(h); err != nil {
			_ = file.Close()
			return err
		}
		if _, copyErr := io.CopyN(tw, file, info.Size()); copyErr != nil {
			_ = file.Close()
			return copyErr
		}
		if err := file.Close(); err != nil {
			return err
		}
	}
	return nil
}

func ServeRegistry(root, addr string) error {
	var publishMu sync.Mutex
	mux := http.NewServeMux()
	mux.HandleFunc("/search", func(w http.ResponseWriter, r *http.Request) {
		term := strings.ToLower(r.URL.Query().Get("q"))
		entries, _ := os.ReadDir(filepath.Join(root, "index"))
		var names []string
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
				continue
			}
			name := strings.TrimSuffix(entry.Name(), ".json")
			if term == "" || strings.Contains(strings.ToLower(name), term) {
				names = append(names, name)
			}
		}
		sort.Strings(names)
		w.Header().Set("Cache-Control", "public, max-age=300")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(names)
	})
	mux.HandleFunc("/publish/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut && r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/publish/"), "/")
		if len(parts) != 2 || !validPackageName(parts[0]) || !validVersion(parts[1]) {
			http.Error(w, "invalid package coordinates", http.StatusBadRequest)
			return
		}
		data, err := io.ReadAll(io.LimitReader(r.Body, maxPackageArchiveBytes+1))
		if err != nil || int64(len(data)) > maxPackageArchiveBytes {
			http.Error(w, "invalid package body", http.StatusBadRequest)
			return
		}
		publishMu.Lock()
		defer publishMu.Unlock()
		manifest, err := validatePackageArchive(data, parts[0], parts[1])
		if err != nil {
			http.Error(w, "invalid package archive: "+err.Error(), http.StatusBadRequest)
			return
		}
		if err := os.MkdirAll(filepath.Join(root, "packages"), 0o755); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		fileName := parts[0] + "-" + parts[1] + ".tar.gz"
		if err := atomicWrite(filepath.Join(root, "packages", fileName), data); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		sum := sha256.Sum256(data)
		indexPath := filepath.Join(root, "index", parts[0]+".json")
		_ = os.MkdirAll(filepath.Dir(indexPath), 0o755)
		idx := RegistryIndex{Name: parts[0]}
		if old, err := os.ReadFile(indexPath); err == nil {
			_ = json.Unmarshal(old, &idx)
		}
		found := false
		for i := range idx.Versions {
			if idx.Versions[i].Version == parts[1] {
				idx.Versions[i] = RegistryVersion{Version: parts[1], URL: "/packages/" + fileName, SHA256: hex.EncodeToString(sum[:]), Dependencies: manifest.Dependencies, TargetDependencies: manifest.TargetDependencies}
				found = true
			}
		}
		if !found {
			idx.Versions = append(idx.Versions, RegistryVersion{Version: parts[1], URL: "/packages/" + fileName, SHA256: hex.EncodeToString(sum[:]), Dependencies: manifest.Dependencies, TargetDependencies: manifest.TargetDependencies})
		}
		encoded, _ := json.MarshalIndent(idx, "", "  ")
		if err := atomicWrite(indexPath, append(encoded, '\n')); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.WriteHeader(http.StatusCreated)
	})
	mux.HandleFunc("/index/", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/index/"), ".json")
		if !validPackageName(name) {
			http.Error(w, "invalid name", http.StatusBadRequest)
			return
		}
		data, err := os.ReadFile(filepath.Join(root, "index", name+".json"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=300")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(data)
	})
	mux.Handle("/packages/", http.StripPrefix("/packages/", http.FileServer(http.Dir(filepath.Join(root, "packages")))))
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	localAddr, ok := listener.Addr().(*net.TCPAddr)
	if !ok || !localAddr.IP.IsLoopback() {
		_ = listener.Close()
		return fmt.Errorf("registry refuses non-loopback address %q because publishing has no authentication", addr)
	}
	return http.Serve(listener, mux)
}

func atomicWrite(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".kry-registry-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}

func validatePublishedArchive(data []byte, expectedName, expectedVersion string) error {
	_, err := validatePackageArchive(data, expectedName, expectedVersion)
	return err
}

func validatePackageArchive(data []byte, expectedName, expectedVersion string) (PackageManifest, error) {
	if int64(len(data)) > maxPackageArchiveBytes {
		return PackageManifest{}, fmt.Errorf("package archive is too large")
	}
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return PackageManifest{}, fmt.Errorf("gzip: %w", err)
	}
	defer gz.Close()
	archive := &io.LimitedReader{R: gz, N: maxPackageArchiveExpandedBytes + 1}
	tr := tar.NewReader(archive)
	seen := map[string]bool{}
	entries := 0
	var manifest []byte
	mainFound := false
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return PackageManifest{}, err
		}
		entries++
		if entries > maxPackageArchiveEntries {
			return PackageManifest{}, fmt.Errorf("archive contains too many entries")
		}
		if h.Typeflag != tar.TypeReg {
			return PackageManifest{}, fmt.Errorf("entry %q is not a regular file", h.Name)
		}
		name, err := safeArchivePath(h.Name)
		if err != nil {
			return PackageManifest{}, err
		}
		if seen[name] {
			return PackageManifest{}, fmt.Errorf("duplicate entry %q", name)
		}
		seen[name] = true
		if h.Size < 0 || h.Size > maxPackageEntryBytes {
			return PackageManifest{}, fmt.Errorf("entry %q is too large", name)
		}
		content, err := io.ReadAll(io.LimitReader(tr, h.Size+1))
		if err != nil || int64(len(content)) != h.Size {
			return PackageManifest{}, fmt.Errorf("truncated entry %q", name)
		}
		if name == "kry.toml" {
			manifest = content
		}
		if name == "main.kry" {
			mainFound = true
		}
	}
	if _, err := io.Copy(io.Discard, archive); err != nil {
		return PackageManifest{}, err
	}
	if archive.N == 0 {
		return PackageManifest{}, fmt.Errorf("package archive expands beyond the configured limit")
	}
	if len(manifest) == 0 {
		return PackageManifest{}, fmt.Errorf("archive must contain kry.toml")
	}
	if !mainFound {
		return PackageManifest{}, fmt.Errorf("archive must contain main.kry")
	}
	m, err := ParseManifest(string(manifest))
	if err != nil {
		return PackageManifest{}, err
	}
	if m.Name != expectedName || m.Version != expectedVersion {
		return PackageManifest{}, fmt.Errorf("manifest coordinates are %s@%s, expected %s@%s", m.Name, m.Version, expectedName, expectedVersion)
	}
	return m, nil
}
