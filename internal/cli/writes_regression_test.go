package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAfterRootSectionAndSectionAdd(t *testing.T) {
	base := t.TempDir()
	primary := filepath.Join(base, "docs")
	other := filepath.Join(base, "other")
	writeFile(t, filepath.Join(primary, "note.md"), "# Alpha\nprimary\n")
	writeFile(t, filepath.Join(other, "note.md"), "# Alpha\nother\n")
	cwd := filepath.Join(primary, "sub")
	if err := os.MkdirAll(cwd, 0o755); err != nil {
		t.Fatal(err)
	}

	// section with --root after the subcommand.
	if code, _, stderr := run(t, cwd, "section", "note", "--heading", "Alpha", "--mode", "append", "--body", "appended", "--root", other); code != 0 {
		t.Fatalf("section after --root: exit=%d stderr=%q", code, stderr)
	}
	if got := readFile(t, filepath.Join(other, "note.md")); got != "# Alpha\nother\n\nappended\n" {
		t.Fatalf("other root after section = %q", got)
	}
	if got := readFile(t, filepath.Join(primary, "note.md")); got != "# Alpha\nprimary\n" {
		t.Fatalf("primary root was modified: %q", got)
	}

	// section add with --root after the sub-subcommand.
	if code, _, stderr := run(t, cwd, "section", "add", "note", "--heading", "Added", "--root", other); code != 0 {
		t.Fatalf("section add after --root: exit=%d stderr=%q", code, stderr)
	}
	if got := readFile(t, filepath.Join(other, "note.md")); !containsLine(got, "## Added") {
		t.Fatalf("other root after section add = %q", got)
	}
	if got := readFile(t, filepath.Join(primary, "note.md")); got != "# Alpha\nprimary\n" {
		t.Fatalf("primary root modified by section add: %q", got)
	}
}

func TestAfterRootLinkAdd(t *testing.T) {
	base := t.TempDir()
	primary := filepath.Join(base, "docs")
	other := filepath.Join(base, "other")
	writeFile(t, filepath.Join(primary, "note.md"), "# Alpha\nprimary\n")
	writeFile(t, filepath.Join(other, "note.md"), "# Alpha\nother\n")
	writeFile(t, filepath.Join(other, "target.md"), "# Target\n")
	cwd := filepath.Join(primary, "sub")
	if err := os.MkdirAll(cwd, 0o755); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := run(t, cwd, "link", "add", "note", "--target", "target", "--root", other); code != 0 {
		t.Fatalf("link add after --root: exit=%d stderr=%q", code, stderr)
	}
	if got := readFile(t, filepath.Join(other, "note.md")); got != "# Alpha\nother\n[[target]]\n" {
		t.Fatalf("other root after link add = %q", got)
	}
	if got := readFile(t, filepath.Join(primary, "note.md")); got != "# Alpha\nprimary\n" {
		t.Fatalf("primary root modified by link add: %q", got)
	}
}

func containsLine(content, line string) bool {
	for _, l := range splitBodyLines(content) {
		if l == line {
			return true
		}
	}
	return false
}

func TestLinkAddEscapingTarget(t *testing.T) {
	for _, target := range []string{"../outside", "sub/../../outside", "/absolute"} {
		t.Run(target, func(t *testing.T) {
			base := t.TempDir()
			docs := filepath.Join(base, "docs")
			writeFile(t, filepath.Join(docs, "note.md"), "# Note\nbody\n")
			before := readFile(t, filepath.Join(docs, "note.md"))
			code, _, _ := run(t, docs, "link", "add", "note", "--target", target, "--create-target")
			if code != 2 {
				t.Fatalf("link add %q: exit=%d, want 2", target, code)
			}
			if got := readFile(t, filepath.Join(docs, "note.md")); got != before {
				t.Fatalf("source modified for escaping target: %q", got)
			}
			if _, err := os.Stat(filepath.Join(base, "outside.md")); !os.IsNotExist(err) {
				t.Fatalf("escaping target created %s, stat err=%v", filepath.Join(base, "outside.md"), err)
			}
			if _, err := os.Stat(filepath.Join(base, "absolute.md")); !os.IsNotExist(err) {
				t.Fatalf("absolute target created file, stat err=%v", err)
			}
		})
	}
}

func TestSectionEditPreservesCRLF(t *testing.T) {
	base := t.TempDir()
	docs := filepath.Join(base, "docs")
	writeFile(t, filepath.Join(docs, "crlf.md"), "# Alpha\r\nintro\r\n## Beta\r\nbeta body\r\n## Delta\r\ndelta body\r\n")
	if code, _, stderr := run(t, docs, "section", "crlf", "--heading", "Beta", "--mode", "replace", "--body", "new beta"); code != 0 {
		t.Fatalf("CRLF section replace: exit=%d stderr=%q", code, stderr)
	}
	want := "# Alpha\r\nintro\r\n## Beta\r\nnew beta\r\n## Delta\r\ndelta body\r\n"
	if got := readFile(t, filepath.Join(docs, "crlf.md")); got != want {
		t.Fatalf("CRLF result = %q, want %q", got, want)
	}
}

func TestSectionEditPreservesNoTrailingNewline(t *testing.T) {
	base := t.TempDir()
	docs := filepath.Join(base, "docs")
	writeFile(t, filepath.Join(docs, "notrail.md"), "# Alpha\nintro\n## Beta\nbeta body")
	if code, _, stderr := run(t, docs, "section", "notrail", "--heading", "Beta", "--mode", "replace", "--body", "replaced"); code != 0 {
		t.Fatalf("no-trailing-newline section replace: exit=%d stderr=%q", code, stderr)
	}
	want := "# Alpha\nintro\n## Beta\nreplaced"
	if got := readFile(t, filepath.Join(docs, "notrail.md")); got != want {
		t.Fatalf("no-trailing-newline result = %q, want %q", got, want)
	}
	// Append at EOF in a file without trailing newline also
	// stays without one.
	writeFile(t, filepath.Join(docs, "notrail2.md"), "# Alpha\nintro")
	if code, _, _ := run(t, docs, "section", "add", "notrail2", "--heading", "Tail"); code != 0 {
		t.Fatalf("section add on no-trailing file: exit=%d", code)
	}
	if got := readFile(t, filepath.Join(docs, "notrail2.md")); got != "# Alpha\nintro\n## Tail" {
		t.Fatalf("section add no-trailing result = %q", got)
	}
}
