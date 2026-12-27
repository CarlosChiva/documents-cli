package markdown

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestFrontmatterPresent(t *testing.T) {
	doc := Parse("---\ntitle: Hello\ntags:\n  - a\n  - b\n---\n# Head\nbody\n")
	if doc.Frontmatter == nil {
		t.Fatal("Frontmatter nil, want present")
	}
	fm := doc.Frontmatter
	if fm.StartLine != 1 || fm.EndLine != 6 {
		t.Fatalf("frontmatter lines = %d-%d, want 1-6", fm.StartLine, fm.EndLine)
	}
	if want := []string{"title: Hello", "tags:", "  - a", "  - b"}; !reflect.DeepEqual(fm.Lines, want) {
		t.Fatalf("frontmatter Lines = %q, want %q", fm.Lines, want)
	}
	if fm.Content != "title: Hello\ntags:\n  - a\n  - b" {
		t.Fatalf("frontmatter Content = %q", fm.Content)
	}
	if fm.Raw != "---\ntitle: Hello\ntags:\n  - a\n  - b\n---" {
		t.Fatalf("frontmatter Raw = %q", fm.Raw)
	}
	if doc.BodyStart() != 6 {
		t.Fatalf("BodyStart = %d, want 6", doc.BodyStart())
	}
	if len(doc.Headings) != 1 || doc.Headings[0].Text != "Head" || doc.Headings[0].Line != 7 {
		t.Fatalf("Headings = %+v, want one Head at line 7", doc.Headings)
	}
}

func TestFrontmatterAbsent(t *testing.T) {
	doc := Parse("# Head\nbody\n")
	if doc.Frontmatter != nil {
		t.Fatalf("Frontmatter = %+v, want nil", doc.Frontmatter)
	}
	if doc.BodyStart() != 0 {
		t.Fatalf("BodyStart = %d, want 0", doc.BodyStart())
	}
	if len(doc.Headings) != 1 || doc.Headings[0].Line != 1 {
		t.Fatalf("Headings = %+v, want one at line 1", doc.Headings)
	}
	// Empty frontmatter block is still frontmatter.
	doc = Parse("---\n---\n# Head\n")
	if doc.Frontmatter == nil || doc.Frontmatter.EndLine != 2 || len(doc.Frontmatter.Lines) != 0 {
		t.Fatalf("empty frontmatter = %+v, want present 1-2 with no lines", doc.Frontmatter)
	}
}

func TestFrontmatterUnclosed(t *testing.T) {
	doc := Parse("---\ntitle: x\n# Heading\nbody\n")
	if doc.Frontmatter != nil {
		t.Fatalf("unclosed frontmatter = %+v, want nil", doc.Frontmatter)
	}
	// The whole file is body: the heading inside is parsed.
	if len(doc.Headings) != 1 || doc.Headings[0].Text != "Heading" || doc.Headings[0].Line != 3 {
		t.Fatalf("Headings = %+v, want Heading at line 3", doc.Headings)
	}
}

func TestFrontmatterNotOnFirstLine(t *testing.T) {
	doc := Parse("\n---\n# Head\n---\n")
	if doc.Frontmatter != nil {
		t.Fatalf("Frontmatter = %+v, want nil when --- is not on line 1", doc.Frontmatter)
	}
	if len(doc.Headings) != 1 || doc.Headings[0].Line != 3 {
		t.Fatalf("Headings = %+v, want Head at line 3", doc.Headings)
	}
}

func TestATXHeadings(t *testing.T) {
	doc := Parse("# One\n## Two ##\n### Three ###   \n#### Four#\n#NoSpace\n####### Seven\n##\n  ## Indented\n    ## Code\n")
	want := []Heading{
		{Line: 1, Level: 1, Text: "One"},
		{Line: 2, Level: 2, Text: "Two"},
		{Line: 3, Level: 3, Text: "Three"},
		{Line: 4, Level: 4, Text: "Four#"},
		{Line: 7, Level: 2, Text: ""},
		{Line: 8, Level: 2, Text: "Indented"},
	}
	if len(doc.Headings) != len(want) {
		t.Fatalf("Headings = %+v, want %d headings", doc.Headings, len(want))
	}
	for i, w := range want {
		got := doc.Headings[i]
		if got.Line != w.Line || got.Level != w.Level || got.Text != w.Text {
			t.Fatalf("heading %d = %+v, want %+v", i, got, w)
		}
	}
}

func TestHeadingsInsideFencesIgnored(t *testing.T) {
	doc := Parse("# Real\n```go\n# Fake\n## Also fake\n```\n## After\n~~~\n# Tilde fake\n~~~\n# Real2\n```\n# Unclosed fake\n")
	want := []struct {
		line, level int
		text        string
	}{
		{1, 1, "Real"}, {6, 2, "After"}, {10, 1, "Real2"},
	}
	if len(doc.Headings) != len(want) {
		t.Fatalf("Headings = %+v, want %d", doc.Headings, len(want))
	}
	for i, w := range want {
		got := doc.Headings[i]
		if got.Line != w.line || got.Level != w.level || got.Text != w.text {
			t.Fatalf("heading %d = %+v, want line %d level %d %q", i, got, w.line, w.level, w.text)
		}
	}
	// A ``` fence does not close a ~~~ fence, and a closing run
	// shorter than the opening one does not close.
	doc = Parse("~~~\n# fake\n```\n# still fake\n~~~~\n# Real\n````\n# fake2\n```\n# still fake2\n````\n# Real2\n")
	if len(doc.Headings) != 2 || doc.Headings[0].Text != "Real" || doc.Headings[1].Text != "Real2" {
		t.Fatalf("Headings = %+v, want Real and Real2 only", doc.Headings)
	}
}

func TestHeadingsInsideCommentsIgnored(t *testing.T) {
	doc := Parse("# Real\n%%\n# Hidden\n## Hidden2\n%%\n## Visible\n%% # Inline hidden %%\n# Visible2\n%% unclosed\n# Hidden3\n")
	want := []string{"Real", "Visible", "Visible2"}
	if len(doc.Headings) != len(want) {
		t.Fatalf("Headings = %+v, want %v", doc.Headings, want)
	}
	for i, text := range want {
		if doc.Headings[i].Text != text {
			t.Fatalf("heading %d = %q, want %q", i, doc.Headings[i].Text, text)
		}
	}
	// A fence marker inside a comment does not open a fence.
	doc = Parse("%%\n```\n%%\n# Real\n")
	if len(doc.Headings) != 1 || doc.Headings[0].Text != "Real" {
		t.Fatalf("Headings = %+v, want Real only", doc.Headings)
	}
}

func TestParseFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "note.md")
	if err := os.WriteFile(path, []byte("---\ntitle: T\n---\n# Head\ntext\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := ParseFile(path)
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	if doc.Frontmatter == nil || len(doc.Headings) != 1 || doc.Headings[0].Text != "Head" {
		t.Fatalf("ParseFile doc = %+v, want frontmatter and Head", doc)
	}
	if _, err := ParseFile(filepath.Join(dir, "missing.md")); err == nil {
		t.Fatal("ParseFile missing: want error")
	}
}
