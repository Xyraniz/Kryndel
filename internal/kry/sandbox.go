package kry

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
)

type Sandbox struct {
	Root       string
	Restricted bool
}

func (s Sandbox) allowsBuiltin(b Builtin) bool {
	if !s.Restricted {
		return true
	}
	switch b.Effects {
	case "pure", "diagnostic", "io", "collections", "json", "crypto", "random", "thread", "concurrency", "actor", "shared", "async", "dispatch":
		return true
	case "filesystem", "fs":
		return isSandboxAwareFilesystemBuiltin(b.Name)
	case "time":
		return b.Name == "datetime_format" || b.Name == "datetime_parse"
	default:
		// New effect categories remain denied until explicitly reviewed.
		return false
	}
}

func isSandboxAwareFilesystemBuiltin(name string) bool {
	switch name {
	case "fs_read_text", "fs_write_text", "fs_read_bytes", "fs_write_bytes", "fs_exists",
		"fs_read_dir", "fs_create_dir", "fs_create_dir_all", "fs_remove_file", "fs_remove_dir_all",
		"fs_copy_file", "fs_move_file", "fs_is_file", "fs_is_dir", "fs_file_size", "fs_file_modified_time",
		"fs_join_path", "fs_absolute_path", "fs_temp_dir", "fs_temp_file", "dotenv_load":
		return true
	default:
		return false
	}
}

func (s Sandbox) Resolve(name string, write bool) (string, error) {
	if strings.IndexByte(name, 0) >= 0 {
		return "", errors.New("path contains NUL")
	}
	if s.Restricted {
		if filepath.IsAbs(name) || hasParent(name) {
			return "", errors.New("path denied by sandbox")
		}
		p := filepath.Join(s.Root, name)
		if !within(s.Root, p) || !safeComponents(s.Root, p) {
			return "", errors.New("path denied by sandbox")
		}
		if write {
			parent := filepath.Dir(p)
			if !safeComponents(s.Root, parent) {
				return "", errors.New("path denied by sandbox")
			}
			if fi, e := os.Lstat(p); e == nil && fi.Mode()&os.ModeSymlink != 0 {
				return "", errors.New("path denied by sandbox")
			}
		}
		return p, nil
	}
	if filepath.IsAbs(name) {
		return filepath.Clean(name), nil
	}
	p, _ := filepath.Abs(name)
	return filepath.Clean(p), nil
}

// restrictedPath keeps the final filesystem operation anchored to an open
// root, even if a checked path component is replaced concurrently.
func (s Sandbox) restrictedPath(name string, write bool) (*os.Root, string, error) {
	path, err := s.Resolve(name, write)
	if err != nil {
		return nil, "", err
	}
	relative, err := filepath.Rel(s.Root, path)
	if err != nil {
		return nil, "", err
	}
	root, err := os.OpenRoot(s.Root)
	if err != nil {
		return nil, "", err
	}
	return root, relative, nil
}

func (s Sandbox) openRead(name string) (*os.File, error) {
	if s.Restricted {
		root, relative, err := s.restrictedPath(name, false)
		if err != nil {
			return nil, err
		}
		defer root.Close()
		return root.Open(relative)
	}
	path, err := s.Resolve(name, false)
	if err != nil {
		return nil, err
	}
	return os.Open(path)
}

func (s Sandbox) Read(name string) ([]byte, error) {
	f, err := s.openRead(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

func (s Sandbox) ReadFile(name string) ([]byte, error) { return s.Read(name) }

func (s Sandbox) ReadPrefix(name string, max int) ([]byte, error) {
	if max < 0 {
		return nil, errors.New("input limit cannot be negative")
	}
	f, err := s.openRead(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, int64(max)))
}

func (s Sandbox) ReadLimited(name string, max int) ([]byte, error) {
	f, err := s.openRead(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := ReadAllLimit(f, max)
	if err != nil {
		return nil, err
	}
	if len(data) > max {
		return nil, errors.New("file exceeds configured input limit")
	}
	return data, nil
}

func (s Sandbox) ReadDir(name string) ([]os.DirEntry, error) {
	if s.Restricted {
		root, relative, err := s.restrictedPath(name, false)
		if err != nil {
			return nil, err
		}
		defer root.Close()
		return fs.ReadDir(root.FS(), filepath.ToSlash(relative))
	}
	p, err := s.Resolve(name, false)
	if err != nil {
		return nil, err
	}
	return os.ReadDir(p)
}

func (s Sandbox) Stat(name string) (os.FileInfo, error) {
	if s.Restricted {
		root, relative, err := s.restrictedPath(name, false)
		if err != nil {
			return nil, err
		}
		defer root.Close()
		return root.Stat(relative)
	}
	p, err := s.Resolve(name, false)
	if err != nil {
		return nil, err
	}
	return os.Stat(p)
}

func (s Sandbox) Mkdir(name string, perm os.FileMode) error {
	if s.Restricted {
		root, relative, err := s.restrictedPath(name, true)
		if err != nil {
			return err
		}
		defer root.Close()
		return root.Mkdir(relative, perm)
	}
	p, err := s.Resolve(name, true)
	if err != nil {
		return err
	}
	return os.Mkdir(p, perm)
}

func (s Sandbox) MkdirAll(name string, perm os.FileMode) error {
	if s.Restricted {
		root, relative, err := s.restrictedPath(name, true)
		if err != nil {
			return err
		}
		defer root.Close()
		return root.MkdirAll(relative, perm)
	}
	p, err := s.Resolve(name, true)
	if err != nil {
		return err
	}
	return os.MkdirAll(p, perm)
}

func (s Sandbox) Remove(name string) error {
	if s.Restricted {
		root, relative, err := s.restrictedPath(name, true)
		if err != nil {
			return err
		}
		defer root.Close()
		return root.Remove(relative)
	}
	p, err := s.Resolve(name, true)
	if err != nil {
		return err
	}
	return os.Remove(p)
}

func (s Sandbox) RemoveAll(name string) error {
	if s.Restricted {
		root, relative, err := s.restrictedPath(name, true)
		if err != nil {
			return err
		}
		defer root.Close()
		if relative == "." {
			return errors.New("cannot remove sandbox root")
		}
		return root.RemoveAll(relative)
	}
	p, err := s.Resolve(name, true)
	if err != nil {
		return err
	}
	return os.RemoveAll(p)
}

func (s Sandbox) WriteFile(name string, data []byte, _ os.FileMode) error {
	return s.Write(name, data)
}

func (s Sandbox) Rename(oldName, newName string) error {
	if s.Restricted {
		root, oldRelative, err := s.restrictedPath(oldName, true)
		if err != nil {
			return err
		}
		defer root.Close()
		newPath, err := s.Resolve(newName, true)
		if err != nil {
			return err
		}
		newRelative, err := filepath.Rel(s.Root, newPath)
		if err != nil {
			return err
		}
		return root.Rename(oldRelative, newRelative)
	}
	oldPath, err := s.Resolve(oldName, true)
	if err != nil {
		return err
	}
	newPath, err := s.Resolve(newName, true)
	if err != nil {
		return err
	}
	return os.Rename(oldPath, newPath)
}

func (s Sandbox) Exists(name string) (bool, error) {
	if s.Restricted {
		root, relative, err := s.restrictedPath(name, false)
		if err != nil {
			return false, err
		}
		defer root.Close()
		_, err = root.Lstat(relative)
		if err == nil {
			return true, nil
		}
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	p, e := s.Resolve(name, false)
	if e != nil {
		return false, e
	}
	_, e = os.Lstat(p)
	if e == nil {
		return true, nil
	}
	if os.IsNotExist(e) {
		return false, nil
	}
	return false, e
}
func (s Sandbox) Write(name string, data []byte) error {
	return s.writeFrom(name, bytes.NewReader(data))
}

func (s Sandbox) CopyFile(src, dst string) error {
	f, err := s.openRead(src)
	if err != nil {
		return err
	}
	defer f.Close()
	return s.writeFrom(dst, f)
}

func (s Sandbox) writeFrom(name string, source io.Reader) error {
	if s.Restricted {
		return s.writeRestricted(name, source)
	}
	p, e := s.Resolve(name, true)
	if e != nil {
		return e
	}
	parent := filepath.Dir(p)
	if s.Restricted && !safeComponents(s.Root, parent) {
		return errors.New("path denied by sandbox")
	}
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	if s.Restricted && !safeComponents(s.Root, parent) {
		return errors.New("path denied by sandbox")
	}
	tmp, err := os.CreateTemp(parent, ".kryndel-write-")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		tmp.Close()
		if !ok {
			os.Remove(tmpName)
		}
	}()
	if _, err = io.Copy(tmp, source); err != nil {
		return err
	}
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	if s.Restricted && !safeComponents(s.Root, parent) {
		return errors.New("path denied by sandbox")
	}
	if fi, err := os.Lstat(p); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		return errors.New("path denied by sandbox")
	}
	if err = os.Rename(tmpName, p); err != nil {
		return err
	}
	ok = true
	return nil
}

func (s Sandbox) writeRestricted(name string, source io.Reader) error {
	root, relative, err := s.restrictedPath(name, true)
	if err != nil {
		return err
	}
	defer root.Close()
	parent := filepath.Dir(relative)
	if err := root.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	tmp, tmpName, err := createRootTemp(root, parent, ".kryndel-write-")
	if err != nil {
		return err
	}
	defer root.Remove(tmpName)
	if _, err := io.Copy(tmp, source); err != nil {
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
	if info, err := root.Lstat(relative); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return errors.New("path denied by sandbox")
	} else if err != nil && !os.IsNotExist(err) {
		return err
	}
	return root.Rename(tmpName, relative)
}

func createRootTemp(root *os.Root, directory, prefix string) (*os.File, string, error) {
	if strings.ContainsAny(prefix, `/\`) || strings.ContainsRune(prefix, 0) {
		return nil, "", errors.New("temporary file prefix contains a path separator or NUL")
	}
	for attempt := 0; attempt < 10; attempt++ {
		var random [16]byte
		if _, err := rand.Read(random[:]); err != nil {
			return nil, "", err
		}
		name := filepath.Join(directory, prefix+hex.EncodeToString(random[:]))
		file, err := root.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			return file, name, nil
		}
		if !os.IsExist(err) {
			return nil, "", err
		}
	}
	return nil, "", errors.New("cannot create a unique temporary file")
}

func (s Sandbox) restrictedTempFile(prefix string) (string, error) {
	root, directory, err := s.restrictedPath("tmp", true)
	if err != nil {
		return "", err
	}
	defer root.Close()
	if err := root.MkdirAll(directory, 0o700); err != nil {
		return "", err
	}
	file, name, err := createRootTemp(root, directory, prefix+"-")
	if err != nil {
		return "", err
	}
	if err := file.Close(); err != nil {
		_ = root.Remove(name)
		return "", err
	}
	return filepath.ToSlash(name), nil
}

func ReadAllLimit(r io.Reader, max int) ([]byte, error) {
	if max < 0 {
		return nil, errors.New("input limit cannot be negative")
	}
	if int64(max) == math.MaxInt64 {
		return io.ReadAll(r)
	}
	return io.ReadAll(io.LimitReader(r, int64(max)+1))
}
