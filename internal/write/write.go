// Package write implements safe file replacement for the doc
// write commands: temp file in the same directory + rename,
// permissions (0644 for new files, preserved for existing),
// and re-read verification with restoration on failure.
package write

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
)

// WriteVerified atomically replaces path with content and then
// re-reads the file to verify the bytes. On verification failure
// it restores the original bytes (or removes the file when it
// did not exist before) and returns an error. existed reports
// whether path already existed, and original holds its bytes.
func WriteVerified(path string, content, original []byte, existed bool) error {
	var perm os.FileMode = 0o644
	if existed {
		if info, err := os.Stat(path); err == nil {
			perm = info.Mode().Perm()
		}
	}
	if err := atomicWrite(path, content, perm); err != nil {
		return err
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, content) {
		if !existed {
			_ = os.Remove(path)
		} else {
			_ = atomicWrite(path, original, perm)
		}
		if err != nil {
			return fmt.Errorf("verification failed for %s: %w", path, err)
		}
		return fmt.Errorf("verification failed for %s: bytes differ after writing", path)
	}
	return nil
}

func atomicWrite(path string, content []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".doc-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op after a successful rename
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(content); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
