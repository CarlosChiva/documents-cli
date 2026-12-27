// Package root resolves the docs/ root directory.
//
// Precedence: explicit --root, then the nearest docs/ directory at or
// above the current working directory, then (for creation only) a
// fallback base: the nearest ancestor containing .git, else the CWD
// itself. Read resolution never creates anything.
package root

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ErrNoDocs is returned by read resolution when no docs/ directory
// exists at or above the CWD and no explicit root was given.
var ErrNoDocs = errors.New("no docs/ directory found")

// ErrRootNotExist is returned by read resolution when an explicit
// --root does not exist.
var ErrRootNotExist = errors.New("root does not exist")

// ErrRootNotDir is returned when an explicit --root exists but is
// not a directory.
var ErrRootNotDir = errors.New("root is not a directory")

// Resolve resolves the root for the given mode. forCreation selects
// the fallback behaviour: reads fail with ErrNoDocs when no docs/
// exists, while creation resolves to <fallback base>/docs/ even if
// it does not exist yet. An explicit root is used as-is (resolved
// against cwd when relative); reads require it to exist and be a
// directory, creation does not.
func Resolve(cwd, explicit string, forCreation bool) (string, error) {
	if forCreation {
		return ResolveCreate(cwd, explicit)
	}
	return ResolveRead(cwd, explicit)
}

// ResolveRead resolves the root for a read operation. It never
// creates anything.
func ResolveRead(cwd, explicit string) (string, error) {
	if explicit != "" {
		abs := Absolute(cwd, explicit)
		info, err := os.Stat(abs)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return "", fmt.Errorf("%w: %s", ErrRootNotExist, abs)
			}
			return "", err
		}
		if !info.IsDir() {
			return "", fmt.Errorf("%w: %s", ErrRootNotDir, abs)
		}
		return abs, nil
	}
	if found, ok := FindDocs(cwd); ok {
		return found, nil
	}
	return "", ErrNoDocs
}

// ResolveCreate resolves the root for a creation operation (init and
// writes). It returns the root path without creating anything; the
// caller creates it. An already-existing docs/ above the CWD wins
// over the fallback base.
func ResolveCreate(cwd, explicit string) (string, error) {
	if explicit != "" {
		return Absolute(cwd, explicit), nil
	}
	if found, ok := FindDocs(cwd); ok {
		return found, nil
	}
	return filepath.Join(FindGitBase(cwd), "docs"), nil
}

// Absolute resolves explicit against cwd when relative and cleans
// the result. An empty explicit returns the cleaned cwd.
func Absolute(cwd, explicit string) string {
	if explicit == "" {
		if abs, err := filepath.Abs(cwd); err == nil {
			return abs
		}
		return filepath.Clean(cwd)
	}
	if filepath.IsAbs(explicit) {
		return filepath.Clean(explicit)
	}
	base := cwd
	if abs, err := filepath.Abs(cwd); err == nil {
		base = abs
	}
	return filepath.Clean(filepath.Join(base, explicit))
}

// FindDocs returns the nearest docs/ directory at or above cwd,
// including cwd itself when it is named docs. It checks whether a
// directory is itself named docs before checking for a docs/
// subdirectory, so the nearest docs/ wins. The second return value
// is false when no docs/ directory exists at or above cwd.
func FindDocs(cwd string) (string, bool) {
	dir, err := filepath.Abs(cwd)
	if err != nil {
		dir = filepath.Clean(cwd)
	}
	for {
		if filepath.Base(dir) == "docs" && isDir(dir) {
			return dir, true
		}
		if candidate := filepath.Join(dir, "docs"); isDir(candidate) {
			return candidate, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

// FindGitBase returns the nearest ancestor of cwd (including cwd
// itself) containing a .git entry (directory or file), or cwd when
// there is none.
func FindGitBase(cwd string) string {
	dir, err := filepath.Abs(cwd)
	if err != nil {
		dir = filepath.Clean(cwd)
	}
	start := dir
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return start
		}
		dir = parent
	}
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
