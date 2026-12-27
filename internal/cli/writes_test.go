package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runStdin(t *testing.T, cwd, stdin string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var outBuf, errBuf bytes.Buffer
	code = RunWithCWD(args, cwd, strings.NewReader(stdin), &outBuf, &errBuf)
	return code, outBuf.String(), errBuf.String()
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%s): %v", path, err)
	}
	return string(data)
}

const writeBase = "# Alpha\nintro\n## Beta\nbeta body\n### Gamma\ngamma body\n## Delta\ndelta body\n"

func setupWrites(t *testing.T) (cwd, docs string) {
	t.Helper()
	docs = filepath.Join(t.TempDir(), "docs")
	writeFile(t, filepath.Join(docs, "note.md"), writeBase)
	return docs, docs
}

func TestNew(t *testing.T) {
	cwd, _ := setupWrites(t)
	code, _, stderr := run(t, cwd, "new", "fresh", "--title", "Fresh Note", "--tags", "one,two", "--body", "Hello body")
	if code != 0 {
		t.Fatalf("new: exit=%d stderr=%q", code, stderr)
	}
	want := "---\ntitle: Fresh Note\ntags:\n  - one\n  - two\n---\n\nHello body\n"
	if got := readFile(t, filepath.Join(cwd, "fresh.md")); got != want {
		t.Fatalf("new file = %q, want %q", got, want)
	}
	// Existing file: exit 4, untouched.
	if code, _, _ := run(t, cwd, "new", "fresh.md", "--body", "other"); code != 4 {
		t.Fatalf("new existing: exit=%d, want 4", code)
	}
	if got := readFile(t, filepath.Join(cwd, "fresh.md")); got != want {
		t.Fatalf("existing file changed: %q", got)
	}
	// --frontmatter comes after title/tags; body from stdin.
	code, _, _ = runStdin(t, cwd, "stdin body\n", "new", "from-stdin", "--title", "T", "--frontmatter", "author: me", "--body-file", "-")
	if code != 0 {
		t.Fatalf("new stdin: exit=%d", code)
	}
	want = "---\ntitle: T\nauthor: me\n---\n\nstdin body\n"
	if got := readFile(t, filepath.Join(cwd, "from-stdin.md")); got != want {
		t.Fatalf("stdin file = %q, want %q", got, want)
	}
	// --body-file.
	bodyFile := filepath.Join(t.TempDir(), "body.txt")
	if err := os.WriteFile(bodyFile, []byte("file body\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, _ = run(t, cwd, "new", "sub/deep", "--body-file", bodyFile)
	if code != 0 {
		t.Fatalf("new body-file: exit=%d", code)
	}
	if got := readFile(t, filepath.Join(cwd, "sub", "deep.md")); got != "file body\n" {
		t.Fatalf("body-file content = %q", got)
	}
}

func TestNewDryRun(t *testing.T) {
	cwd, _ := setupWrites(t)
	code, stdout, _ := run(t, cwd, "new", "ghost", "--body", "hi", "--dry-run")
	if code != 0 || !strings.Contains(stdout, "+++ b/ghost.md") || !strings.Contains(stdout, "+hi\n") {
		t.Fatalf("new dry-run: exit=%d stdout=%q", code, stdout)
	}
	if _, err := os.Stat(filepath.Join(cwd, "ghost.md")); !os.IsNotExist(err) {
		t.Fatalf("dry-run created file, stat err=%v", err)
	}
}

func TestSectionReplaceAppendDelete(t *testing.T) {
	cwd, docs := setupWrites(t)
	path := filepath.Join(docs, "note.md")
	code, _, stderr := run(t, cwd, "section", "note", "--heading", "Alpha/Beta", "--mode", "replace", "--body", "new beta")
	if code != 0 {
		t.Fatalf("replace: exit=%d stderr=%q", code, stderr)
	}
	want := "# Alpha\nintro\n## Beta\nnew beta\n## Delta\ndelta body\n"
	if got := readFile(t, path); got != want {
		t.Fatalf("replace result = %q, want %q", got, want)
	}
	// Append with blank separator; rest preserved.
	code, _, _ = run(t, cwd, "section", "note", "--heading", "Beta", "--mode", "append", "--body", "extra")
	if code != 0 {
		t.Fatalf("append: exit=%d", code)
	}
	want = "# Alpha\nintro\n## Beta\nnew beta\n\nextra\n## Delta\ndelta body\n"
	if got := readFile(t, path); got != want {
		t.Fatalf("append result = %q, want %q", got, want)
	}
	// Delete removes only that section.
	code, _, _ = run(t, cwd, "section", "note", "--heading", "Beta", "--mode", "delete")
	if code != 0 {
		t.Fatalf("delete: exit=%d", code)
	}
	want = "# Alpha\nintro\n## Delta\ndelta body\n"
	if got := readFile(t, path); got != want {
		t.Fatalf("delete result = %q, want %q", got, want)
	}
	// Ambiguous and missing selectors.
	if code, _, _ := run(t, cwd, "section", "note", "--heading", "Beta", "--mode", "delete"); code != 2 {
		t.Fatalf("missing selector: exit=%d, want 2", code)
	}
}

func TestSectionAmbiguous(t *testing.T) {
	cwd, docs := setupWrites(t)
	writeFile(t, filepath.Join(docs, "dup.md"), "# A\n## B\none\n# A\n## B\ntwo\n")
	if code, _, _ := run(t, cwd, "section", "dup", "--heading", "A/B", "--mode", "delete"); code != 3 {
		t.Fatalf("ambiguous section: exit=%d, want 3", code)
	}
}

func TestSectionAdd(t *testing.T) {
	cwd, docs := setupWrites(t)
	path := filepath.Join(docs, "note.md")
	// end under Beta (default level parent+1).
	code, _, stderr := run(t, cwd, "section", "add", "note", "--heading", "New Sub", "--parent", "Alpha/Beta", "--body", "sub body")
	if code != 0 {
		t.Fatalf("add end: exit=%d stderr=%q", code, stderr)
	}
	want := "# Alpha\nintro\n## Beta\nbeta body\n### Gamma\ngamma body\n### New Sub\nsub body\n## Delta\ndelta body\n"
	if got := readFile(t, path); got != want {
		t.Fatalf("add end = %q, want %q", got, want)
	}
	// after: right after the parent heading.
	code, _, _ = run(t, cwd, "section", "add", "note", "--heading", "First", "--parent", "Delta", "--position", "after")
	if code != 0 {
		t.Fatalf("add after: exit=%d", code)
	}
	if got := readFile(t, path); !strings.Contains(got, "## Delta\n### First\ndelta body") {
		t.Fatalf("add after result = %q", got)
	}
	// before: before the parent heading.
	code, _, _ = run(t, cwd, "section", "add", "note", "--heading", "Before Delta", "--parent", "Delta", "--position", "before")
	if code != 0 {
		t.Fatalf("add before: exit=%d", code)
	}
	if got := readFile(t, path); !strings.Contains(got, "### Before Delta\n## Delta\n### First") {
		t.Fatalf("add before result = %q", got)
	}
	// No parent: appended at EOF with default level 2.
	code, _, _ = run(t, cwd, "section", "add", "note", "--heading", "Tail")
	if code != 0 {
		t.Fatalf("add EOF: exit=%d", code)
	}
	if got := readFile(t, path); !strings.HasSuffix(got, "## Tail\n") {
		t.Fatalf("add EOF result = %q", got)
	}
	// Missing parent without --create-parents: exit 2.
	if code, _, _ := run(t, cwd, "section", "add", "note", "--heading", "X", "--parent", "Guide/Setup"); code != 2 {
		t.Fatalf("add missing parent: exit=%d, want 2", code)
	}
	// --create-parents builds the chain at EOF.
	code, _, _ = run(t, cwd, "section", "add", "note", "--heading", "Install", "--parent", "Guide/Setup", "--create-parents")
	if code != 0 {
		t.Fatalf("add create-parents: exit=%d", code)
	}
	got := readFile(t, path)
	if !strings.HasSuffix(got, "# Guide\n## Setup\n### Install\n") {
		t.Fatalf("create-parents result = %q", got)
	}
	// Round-trip through outline/get.
	if code, stdout, _ := run(t, cwd, "outline", "note"); code != 0 || !strings.Contains(stdout, "Guide") {
		t.Fatalf("outline after add: exit=%d stdout=%q", code, stdout)
	}
	if code, stdout, _ := run(t, cwd, "get", "note", "--heading", "Guide/Setup/Install"); code != 0 || stdout != "### Install\n" {
		t.Fatalf("get after add: exit=%d stdout=%q", code, stdout)
	}
}

func TestSectionDryRun(t *testing.T) {
	cwd, docs := setupWrites(t)
	path := filepath.Join(docs, "note.md")
	before := readFile(t, path)
	code, stdout, _ := run(t, cwd, "section", "note", "--heading", "Beta", "--mode", "replace", "--body", "changed", "--dry-run")
	if code != 0 || !strings.Contains(stdout, "--- a/note.md") || !strings.Contains(stdout, "+changed\n") {
		t.Fatalf("section dry-run: exit=%d stdout=%q", code, stdout)
	}
	if readFile(t, path) != before {
		t.Fatal("dry-run modified the file")
	}
	// Dry-run with the same body: no changes.
	code, stdout, _ = run(t, cwd, "section", "note", "--heading", "Gamma", "--mode", "replace", "--body", "gamma body", "--dry-run")
	if code != 0 || stdout != "no changes\n" {
		t.Fatalf("dry-run no changes: exit=%d stdout=%q", code, stdout)
	}
}

func TestMetaWrite(t *testing.T) {
	cwd, docs := setupWrites(t)
	writeFile(t, filepath.Join(docs, "meta.md"), "---\ntitle: Old\ntags:\n  - alpha\ndraft: true\n---\n# Doc\nbody\n")
	path := filepath.Join(docs, "meta.md")
	code, _, stderr := run(t, cwd, "meta", "meta", "--set", "title=New", "--set", "count=42", "--unset", "draft", "--add-tag", "beta")
	if code != 0 {
		t.Fatalf("meta write: exit=%d stderr=%q", code, stderr)
	}
	want := "---\ntitle: New\ntags:\n  - alpha\n  - beta\ncount: 42\n---\n# Doc\nbody\n"
	if got := readFile(t, path); got != want {
		t.Fatalf("meta write = %q, want %q", got, want)
	}
	// remove-tag and duplicate add-tag (idempotent).
	code, _, _ = run(t, cwd, "meta", "meta", "--remove-tag", "alpha", "--add-tag", "beta")
	if code != 0 {
		t.Fatalf("meta remove/add: exit=%d", code)
	}
	want = "---\ntitle: New\ntags:\n  - beta\ncount: 42\n---\n# Doc\nbody\n"
	if got := readFile(t, path); got != want {
		t.Fatalf("meta remove/add = %q, want %q", got, want)
	}
	// Create frontmatter when absent.
	writeFile(t, filepath.Join(docs, "plain.md"), "# Plain\ntext\n")
	code, _, _ = run(t, cwd, "meta", "plain", "--set", "title=Plain Note")
	if code != 0 {
		t.Fatalf("meta create frontmatter: exit=%d", code)
	}
	if got := readFile(t, filepath.Join(docs, "plain.md")); got != "---\ntitle: Plain Note\n---\n\n# Plain\ntext\n" {
		t.Fatalf("created frontmatter = %q", got)
	}
	// Read back via meta --format json.
	code, stdout, _ := run(t, cwd, "meta", "meta", "--format", "json")
	if code != 0 || !strings.Contains(stdout, `"title":"New"`) || !strings.Contains(stdout, `"count":42`) {
		t.Fatalf("meta read-back: exit=%d stdout=%q", code, stdout)
	}
}

func TestLinkAdd(t *testing.T) {
	cwd, docs := setupWrites(t)
	writeFile(t, filepath.Join(docs, "target.md"), "# Target\n")
	path := filepath.Join(docs, "note.md")
	code, _, stderr := run(t, cwd, "link", "add", "note", "--target", "target", "--alias", "Go there", "--heading", "Beta")
	if code != 0 {
		t.Fatalf("link add: exit=%d stderr=%q", code, stderr)
	}
	got := readFile(t, path)
	if !strings.Contains(got, "## Beta\nbeta body\n### Gamma\ngamma body\n[[target|Go there]]\n## Delta") {
		t.Fatalf("link add in section = %q", got)
	}
	// Embed at EOF.
	code, _, _ = run(t, cwd, "link", "add", "note", "--target", "target", "--embed")
	if code != 0 {
		t.Fatalf("link add embed: exit=%d", code)
	}
	if got := readFile(t, path); !strings.HasSuffix(got, "![[target]]\n") {
		t.Fatalf("link add embed result = %q", got)
	}
	// Unresolved target warns on stderr but still inserts.
	code, _, stderr = run(t, cwd, "link", "add", "note", "--target", "Nowhere")
	if code != 0 || !strings.Contains(stderr, "warning") {
		t.Fatalf("link add unresolved: exit=%d stderr=%q", code, stderr)
	}
	if got := readFile(t, path); !strings.HasSuffix(got, "[[Nowhere]]\n") {
		t.Fatalf("unresolved link result = %q", got)
	}
	// --create-target creates the missing note only when unambiguous.
	code, _, _ = run(t, cwd, "link", "add", "note", "--target", "Created Note", "--create-target")
	if code != 0 {
		t.Fatalf("link add create-target: exit=%d", code)
	}
	if got := readFile(t, filepath.Join(docs, "Created Note.md")); got != "# Created Note\n" {
		t.Fatalf("created target = %q", got)
	}
	// Round-trip: links out shows the new links.
	code, stdout, _ := run(t, cwd, "links", "note")
	if code != 0 || !strings.Contains(stdout, "[[target|Go there]]") {
		t.Fatalf("links round-trip: exit=%d stdout=%q", code, stdout)
	}
}

func TestLinkAddHeadingAndAliasTargets(t *testing.T) {
	cwd, docs := setupWrites(t)
	writeFile(t, filepath.Join(docs, "Other.md"), "# Other\n## Section\nbody\n")
	path := filepath.Join(docs, "note.md")
	// A "#heading" suffix resolves against Other.md: no warning.
	code, _, stderr := run(t, cwd, "link", "add", "note", "--target", "Other#Section")
	if code != 0 || strings.Contains(stderr, "warning") {
		t.Fatalf("heading target: exit=%d stderr=%q", code, stderr)
	}
	if got := readFile(t, path); !strings.HasSuffix(got, "[[Other#Section]]\n") {
		t.Fatalf("heading target result = %q", got)
	}
	// A "#^block" suffix likewise.
	code, _, stderr = run(t, cwd, "link", "add", "note", "--target", "Other#^block1")
	if code != 0 || strings.Contains(stderr, "warning") {
		t.Fatalf("block target: exit=%d stderr=%q", code, stderr)
	}
	if got := readFile(t, path); !strings.HasSuffix(got, "[[Other#^block1]]\n") {
		t.Fatalf("block target result = %q", got)
	}
	// An alias carried in the target resolves against Other.md.
	code, _, stderr = run(t, cwd, "link", "add", "note", "--target", "Other|Read me")
	if code != 0 || strings.Contains(stderr, "warning") {
		t.Fatalf("alias target: exit=%d stderr=%q", code, stderr)
	}
	if got := readFile(t, path); !strings.HasSuffix(got, "[[Other|Read me]]\n") {
		t.Fatalf("alias target result = %q", got)
	}
	// --create-target with a "#heading" suffix creates Other2.md,
	// never "Other2#Intro.md".
	code, _, stderr = run(t, cwd, "link", "add", "note", "--target", "Other2#Intro", "--create-target")
	if code != 0 {
		t.Fatalf("create-target heading: exit=%d stderr=%q", code, stderr)
	}
	if got := readFile(t, filepath.Join(docs, "Other2.md")); got != "# Other2\n" {
		t.Fatalf("created heading target = %q", got)
	}
	if _, err := os.Stat(filepath.Join(docs, "Other2#Intro.md")); !os.IsNotExist(err) {
		t.Fatalf("created file with heading suffix, stat err=%v", err)
	}
}

func TestWritesAutoCreateRoot(t *testing.T) {
	base := t.TempDir()
	cwd := filepath.Join(base, "work")
	if err := os.MkdirAll(cwd, 0o755); err != nil {
		t.Fatal(err)
	}
	code, _, stderr := run(t, cwd, "new", "auto", "--body", "hi")
	if code != 0 {
		t.Fatalf("new in bare dir: exit=%d stderr=%q", code, stderr)
	}
	if got := readFile(t, filepath.Join(cwd, "docs", "auto.md")); got != "hi\n" {
		t.Fatalf("auto-created file = %q", got)
	}
}
