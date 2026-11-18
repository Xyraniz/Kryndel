package kry

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

func (pm *PackageManager) packageURL(raw string) string {
	if parsed, err := url.Parse(raw); err == nil && !parsed.IsAbs() {
		return pm.Registry + "/" + strings.TrimLeft(raw, "/")
	}
	return raw
}

func (pm *PackageManager) resolveGraph(direct map[string]string, target string, locked map[string]LockedPackage) (map[string]RegistryVersion, error) {
	constraints := make(map[string][]string, len(direct))
	for name, requirement := range direct {
		constraints[name] = []string{requirement}
	}
	indexes := map[string]RegistryIndex{}
	attempts := 0
	resolutionLimit := errors.New("dependency resolution limit exceeded")
	var search func(map[string][]string, map[string]RegistryVersion) (map[string]RegistryVersion, error)
	search = func(required map[string][]string, selected map[string]RegistryVersion) (map[string]RegistryVersion, error) {
		if len(required) > 1024 {
			return nil, resolutionLimit
		}
		for name, version := range selected {
			for _, requirement := range required[name] {
				if !satisfies(version.Version, requirement) {
					return nil, fmt.Errorf("%s@%s does not satisfy %q", name, version.Version, requirement)
				}
			}
		}
		name := ""
		for _, candidate := range sortedKeys(required) {
			if _, exists := selected[candidate]; !exists {
				name = candidate
				break
			}
		}
		if name == "" {
			return selected, nil
		}
		index, exists := indexes[name]
		if !exists {
			var err error
			index, err = pm.index(name)
			if err != nil {
				return nil, err
			}
			indexes[name] = index
		}
		var lastErr error
		for _, version := range index.Versions {
			if pin, exists := locked[name]; exists && (version.Version != pin.Version || !strings.EqualFold(version.SHA256, pin.SHA256) || pm.packageURL(version.URL) != pin.URL) {
				continue
			}
			matches := true
			for _, requirement := range required[name] {
				if !satisfies(version.Version, requirement) {
					matches = false
					break
				}
			}
			if !matches {
				continue
			}
			attempts++
			if attempts > 100000 {
				return nil, resolutionLimit
			}
			nextRequired := make(map[string][]string, len(required))
			for dependency, requirements := range required {
				nextRequired[dependency] = append([]string(nil), requirements...)
			}
			for dependency, requirement := range resolvedDependencies(version.Dependencies, version.TargetDependencies, target) {
				nextRequired[dependency] = append(nextRequired[dependency], requirement)
			}
			nextSelected := make(map[string]RegistryVersion, len(selected)+1)
			for dependency, chosen := range selected {
				nextSelected[dependency] = chosen
			}
			nextSelected[name] = version
			result, err := search(nextRequired, nextSelected)
			if err == nil {
				return result, nil
			}
			if errors.Is(err, resolutionLimit) {
				return nil, err
			}
			lastErr = err
		}
		if lastErr != nil {
			return nil, fmt.Errorf("cannot resolve %s: %w", name, lastErr)
		}
		if _, exists := locked[name]; exists {
			return nil, fmt.Errorf("locked package %s does not satisfy its requirements or is unavailable; run kry update", name)
		}
		return nil, fmt.Errorf("no version of %s satisfies %q", name, required[name])
	}
	return search(constraints, map[string]RegistryVersion{})
}

type packageInstallSwap struct {
	target, source, backup string
	hadOld, installed      bool
}

func commitPackageInstall(dir, stage string, names []string, manifestChanged bool) (bool, error) {
	return commitPackageChanges(dir, stage, names, nil, manifestChanged)
}

func commitPackageChanges(dir, stage string, installs, removals []string, manifestChanged bool) (bool, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return false, err
	}
	defer root.Close()
	stageName := filepath.Base(stage)
	if err := root.Mkdir(filepath.Join(stageName, "backup"), 0o700); err != nil {
		return false, err
	}
	swaps := make([]packageInstallSwap, 0, len(installs)+len(removals)+2)
	for _, name := range installs {
		target := filepath.Join("vendor", name)
		if !safeComponents(dir, filepath.Join(dir, target)) {
			return false, fmt.Errorf("package path for %q traverses a symlink", name)
		}
		swaps = append(swaps, packageInstallSwap{target: target, source: filepath.Join(stageName, "new", name)})
	}
	for _, name := range removals {
		target := filepath.Join("vendor", name)
		if !safeComponents(dir, filepath.Join(dir, target)) {
			return false, fmt.Errorf("package path for %q traverses a symlink", name)
		}
		swaps = append(swaps, packageInstallSwap{target: target})
	}
	if manifestChanged {
		swaps = append(swaps, packageInstallSwap{target: "kry.toml", source: filepath.Join(stageName, "manifest")})
	}
	swaps = append(swaps, packageInstallSwap{target: "kry.lock", source: filepath.Join(stageName, "lock")})
	for _, swap := range swaps {
		if info, err := root.Lstat(swap.target); err == nil && info.Mode()&os.ModeSymlink != 0 {
			return false, fmt.Errorf("installation target %q is a symlink", swap.target)
		} else if err != nil && !os.IsNotExist(err) {
			return false, err
		}
	}
	vendorCreated := false
	if len(installs) > 0 {
		if _, err := root.Lstat("vendor"); os.IsNotExist(err) {
			if err := root.Mkdir("vendor", 0o755); err != nil {
				return false, err
			}
			vendorCreated = true
		} else if err != nil {
			return false, err
		}
	}
	for index := range swaps {
		swap := &swaps[index]
		swap.backup = filepath.Join(stageName, "backup", fmt.Sprint(index))
		if _, err := root.Lstat(swap.target); err == nil {
			if err = root.Rename(swap.target, swap.backup); err != nil {
				return rollbackPackageInstall(root, swaps[:index], vendorCreated, stage, err)
			}
			swap.hadOld = true
		} else if !os.IsNotExist(err) {
			return rollbackPackageInstall(root, swaps[:index], vendorCreated, stage, err)
		}
		if swap.source != "" {
			if err := root.Rename(swap.source, swap.target); err != nil {
				return rollbackPackageInstall(root, swaps[:index+1], vendorCreated, stage, err)
			}
			swap.installed = true
		}
	}
	return false, nil
}

func rollbackPackageInstall(root *os.Root, swaps []packageInstallSwap, vendorCreated bool, stage string, cause error) (bool, error) {
	var rollbackErr error
	for index := len(swaps) - 1; index >= 0; index-- {
		swap := swaps[index]
		if swap.installed {
			rollbackErr = errors.Join(rollbackErr, root.RemoveAll(swap.target))
		}
		if swap.hadOld {
			rollbackErr = errors.Join(rollbackErr, root.Rename(swap.backup, swap.target))
		}
	}
	if vendorCreated {
		rollbackErr = errors.Join(rollbackErr, root.Remove("vendor"))
	}
	if rollbackErr != nil {
		return true, fmt.Errorf("installation failed: %v; rollback incomplete, backups retained at %s: %w", cause, stage, rollbackErr)
	}
	return false, cause
}
