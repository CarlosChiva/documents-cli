package write

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUnifiedDiff(t *testing.T) {
	oldContent := "one\ntwo\nthree\nfour\nfive\nsix\nseven\n"
	newContent := "one\ntwo\nTHREE\nfour\nfive\nsix\nseven\n"
	diff := UnifiedDiff("note.md", []byte(oldContent), []byte(newContent))
	if !strings.HasPrefix(diff, "--- a/note.md\n+++ b/note.md\n") {
		t.Fatalf("diff header = %q", diff)
	}
	if !strings.Contains(diff, "@@ -1,6 +1,6 @@") || !strings.Contains(diff, "-three\n+THREE\n") {
		t.Fatalf("diff = %q", diff)
	}
	// Far-apart changes split into two hunks.
	oldContent = "l1\nl2\nl3\nl4\nl5\nl6\nl7\nl8\nl9\nl10\nl11\nl12\nl13\n"
	newContent = "CHANGED1\nl2\nl3\nl4\nl5\nl6\nl7\nl8\nl9\nl10\nl11\nl12\nCHANGED13\n"
	diff = UnifiedDiff("n.md", []byte(oldContent), []byte(newContent))
	if strings.Count(diff, "@@ -") != 2 {
		t.Fatalf("diff hunks = %q, want 2", diff)
	}
	if diff := UnifiedDiff("n.md", []byte("same\n"), []byte("same\n")); diff != "" {
		t.Fatalf("identical diff = %q, want empty", diff)
	}
	// Pure insertion into an empty file.
	diff = UnifiedDiff("new.md", nil, []byte("# Title\nbody\n"))
	if !strings.Contains(diff, "+# Title\n+body\n") {
		t.Fatalf("insert diff = %q", diff)
	}
}

func TestWriteVerified(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "note.md")
	if err := WriteVerified(path, []byte("hello\n"), nil, false); err != nil {
		t.Fatalf("WriteVerified new: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o644 {
		t.Fatalf("new file perm = %v, err = %v", info.Mode().Perm(), err)
	}
	// Existing file keeps its permissions.
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteVerified(path, []byte("changed\n"), []byte("hello\n"), true); err != nil {
		t.Fatalf("WriteVerified existing: %v", err)
	}
	info, _ = os.Stat(path)
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("existing perm = %v, want 0600", info.Mode().Perm())
	}
	data, _ := os.ReadFile(path)
	if string(data) != "changed\n" {
		t.Fatalf("content = %q", data)
	}
	// No temp files left behind.
	entries, _ := os.ReadDir(filepath.Dir(path))
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".doc-") {
			t.Fatalf("temp file left behind: %s", e.Name())
		}
	}
}
