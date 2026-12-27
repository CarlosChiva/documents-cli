package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Layout:
//
//	docs/a.md      frontmatter tags, headings, body, fenced + hidden text
//	docs/b.md      links to a, root, relative, broken, ambiguous
//	docs/sub/a.md  duplicate basename a
//	docs/sub/c.md  link to ../a, embed
//	docs/.hidden/x.md, docs/notes.txt (must be skipped)
func setupSearchLinks(t *testing.T) (cwd, docs string) {
	t.Helper()
	docs = filepath.Join(t.TempDir(), "docs")
	writeFile(t, filepath.Join(docs, "a.md"), `---
title: Alpha Note
tags:
  - alpha
  - shared
---
# Alpha
alpha body needle here
## Beta
beta body
#gamma tagline
%% hidden needle %%
`)
	writeFile(t, filepath.Join(docs, "b.md"), `# B
links to [[a]] and [[sub/c#Section|See C]] and [[Missing]] and [[a]] again
![[a#Beta]]
relative [[sub/c]]
`)
	writeFile(t, filepath.Join(docs, "sub", "a.md"), `# Sub A
sub alpha needle
`)
	writeFile(t, filepath.Join(docs, "sub", "c.md"), `# Section
see [[../a]] and ![[../a]]
needle in c
`)
	writeFile(t, filepath.Join(docs, "p", "dup.md"), "# Dup P\n")
	writeFile(t, filepath.Join(docs, "q", "dup.md"), "# Dup Q\n")
	writeFile(t, filepath.Join(docs, "d.md"), `# D
see [[dup]] here
`)
	writeFile(t, filepath.Join(docs, ".hidden", "x.md"), `# Hidden
needle hidden
`)
	writeFile(t, filepath.Join(docs, "notes.txt"), "needle in txt\n")
	return docs, docs
}

func TestSearchScopes(t *testing.T) {
	cwd, _ := setupSearchLinks(t)
	// headings: "Beta" only as heading text.
	code, stdout, stderr := run(t, cwd, "search", "Beta", "--scope", "headings")
	if code != 0 || stdout != "a.md:9:headings:Beta\n" {
		t.Fatalf("headings search: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	// body: needle in a.md line 6 and sub/a.md line 2 and sub/c.md line 3;
	// hidden-comment and hidden-dir and .txt excluded.
	code, stdout, _ = run(t, cwd, "search", "needle", "--scope", "body")
	want := "a.md:8:body:alpha body needle here\nsub/a.md:2:body:sub alpha needle\nsub/c.md:3:body:needle in c\n"
	if code != 0 || stdout != want {
		t.Fatalf("body search: exit=%d stdout=%q want %q", code, stdout, want)
	}
	// frontmatter: title line.
	code, stdout, _ = run(t, cwd, "search", "Alpha Note", "--scope", "frontmatter")
	if code != 0 || stdout != "a.md:2:frontmatter:title: Alpha Note\n" {
		t.Fatalf("frontmatter search: exit=%d stdout=%q", code, stdout)
	}
	// links: lines containing [[...]] (b.md line 2 and 3, sub/c.md line 2).
	code, stdout, _ = run(t, cwd, "search", "[[a]]", "--scope", "links")
	if code != 0 || stdout != "b.md:2:links:links to [[a]] and [[sub/c#Section|See C]] and [[Missing]] and [[a]] again\n" {
		t.Fatalf("links search: exit=%d stdout=%q", code, stdout)
	}
	// tags: query matches tag names, frontmatter + inline.
	code, stdout, _ = run(t, cwd, "search", "alpha", "--scope", "tags")
	if code != 0 || stdout != "a.md:4:tags:- alpha\n" {
		t.Fatalf("tags search alpha: exit=%d stdout=%q", code, stdout)
	}
	code, stdout, _ = run(t, cwd, "search", "gamma", "--scope", "tags")
	if code != 0 || stdout != "a.md:11:tags:#gamma tagline\n" {
		t.Fatalf("tags search gamma: exit=%d stdout=%q", code, stdout)
	}
	// Zero hits: empty output, exit 0.
	code, stdout, _ = run(t, cwd, "search", "no-such-word", "--scope", "body")
	if code != 0 || stdout != "" {
		t.Fatalf("zero hits: exit=%d stdout=%q", code, stdout)
	}
	// Multi-word query joined with a space.
	code, stdout, _ = run(t, cwd, "search", "alpha", "body", "--scope", "body")
	if code != 0 || stdout != "a.md:8:body:alpha body needle here\n" {
		t.Fatalf("joined query: exit=%d stdout=%q", code, stdout)
	}
}

func TestSearchFilters(t *testing.T) {
	cwd, _ := setupSearchLinks(t)
	// --path glob: only sub/**.
	code, stdout, _ := run(t, cwd, "search", "needle", "--scope", "body", "--path", "sub/**")
	if code != 0 || stdout != "sub/a.md:2:body:sub alpha needle\nsub/c.md:3:body:needle in c\n" {
		t.Fatalf("--path sub/**: exit=%d stdout=%q", code, stdout)
	}
	// --path single-segment *.md matches only top level.
	_, stdout, _ = run(t, cwd, "search", "needle", "--scope", "body", "--path", "*.md")
	if stdout != "a.md:8:body:alpha body needle here\n" {
		t.Fatalf("--path *.md: stdout=%q", stdout)
	}
	// Repeatable --path, OR semantics.
	_, stdout, _ = run(t, cwd, "search", "needle", "--scope", "body", "--path", "sub/a.md", "--path", "sub/c.md")
	if stdout != "sub/a.md:2:body:sub alpha needle\nsub/c.md:3:body:needle in c\n" {
		t.Fatalf("repeatable --path: stdout=%q", stdout)
	}
	// --tag restricts to files carrying the tag.
	_, stdout, _ = run(t, cwd, "search", "needle", "--scope", "body", "--tag", "alpha")
	if stdout != "a.md:8:body:alpha body needle here\n" {
		t.Fatalf("--tag alpha: stdout=%q", stdout)
	}
	// --heading restricts to the section; sub/a.md has no Alpha
	// heading and is skipped, not an error.
	_, stdout, _ = run(t, cwd, "search", "needle", "--scope", "body", "--heading", "Alpha")
	if stdout != "a.md:8:body:alpha body needle here\n" {
		t.Fatalf("--heading Alpha: stdout=%q", stdout)
	}
	_, stdout, _ = run(t, cwd, "search", "needle", "--scope", "body", "--heading", "Beta")
	if stdout != "" {
		t.Fatalf("--heading Beta: stdout=%q, want empty", stdout)
	}
	// --max and unlimited.
	_, stdout, _ = run(t, cwd, "search", "needle", "--scope", "body", "--max", "1")
	if stdout != "a.md:8:body:alpha body needle here\n" {
		t.Fatalf("--max 1: stdout=%q", stdout)
	}
	_, stdout, _ = run(t, cwd, "search", "needle", "--scope", "body", "--max", "0")
	if !strings.Contains(stdout, "sub/c.md:3") {
		t.Fatalf("--max 0: stdout=%q", stdout)
	}
	// Default is case-insensitive; --case-sensitive is not.
	_, stdout, _ = run(t, cwd, "search", "NEEDLE", "--scope", "body")
	if !strings.Contains(stdout, "a.md:8:body") {
		t.Fatalf("case-insensitive default: stdout=%q", stdout)
	}
	_, stdout, _ = run(t, cwd, "search", "NEEDLE", "--scope", "body", "--case-sensitive")
	if stdout != "" {
		t.Fatalf("case-sensitive: stdout=%q, want empty", stdout)
	}
	// --regex.
	_, stdout, _ = run(t, cwd, "search", "^sub.*needle", "--scope", "body", "--regex")
	if stdout != "sub/a.md:2:body:sub alpha needle\n" {
		t.Fatalf("--regex: stdout=%q", stdout)
	}
	if code, _, _ := run(t, cwd, "search", "[", "--regex"); code != 2 {
		t.Fatalf("bad regex: exit=%d, want 2", code)
	}
}

func TestSearchHeadingCaseSensitive(t *testing.T) {
	cwd, _ := setupSearchLinks(t)
	// Default: heading matching is case-insensitive.
	_, stdout, _ := run(t, cwd, "search", "needle", "--scope", "body", "--heading", "alpha")
	if stdout != "a.md:8:body:alpha body needle here\n" {
		t.Fatalf("--heading alpha (default): stdout=%q", stdout)
	}
	// --case-sensitive: the lowercase selector matches nothing.
	_, stdout, _ = run(t, cwd, "search", "needle", "--scope", "body", "--heading", "alpha", "--case-sensitive")
	if stdout != "" {
		t.Fatalf("--heading alpha --case-sensitive: stdout=%q, want empty", stdout)
	}
	// The exact-case selector still matches.
	_, stdout, _ = run(t, cwd, "search", "needle", "--scope", "body", "--heading", "Alpha", "--case-sensitive")
	if stdout != "a.md:8:body:alpha body needle here\n" {
		t.Fatalf("--heading Alpha --case-sensitive: stdout=%q", stdout)
	}
}

func TestSearchTagsExcludeFences(t *testing.T) {
	docs := filepath.Join(t.TempDir(), "docs")
	writeFile(t, filepath.Join(docs, "f.md"), "# F\nvisible #real\n```\n#hidden-fence\n```\n")
	if code, stdout, _ := run(t, docs, "search", "hidden-fence", "--scope", "tags"); code != 0 || stdout != "" {
		t.Fatalf("tags in fence: exit=%d stdout=%q, want empty", code, stdout)
	}
	if _, stdout, _ := run(t, docs, "search", "needle", "--scope", "body", "--tag", "hidden-fence"); stdout != "" {
		t.Fatalf("--tag hidden-fence: stdout=%q, want empty", stdout)
	}
	if _, stdout, _ := run(t, docs, "search", "real", "--scope", "tags"); stdout != "f.md:2:tags:visible #real\n" {
		t.Fatalf("visible tag: stdout=%q", stdout)
	}
}

func TestSearchContextAndJSON(t *testing.T) {
	cwd, _ := setupSearchLinks(t)
	code, stdout, _ := run(t, cwd, "search", "needle", "--scope", "body", "--path", "sub/c.md", "--context", "1")
	want := "sub/c.md:2:ctx:see [[../a]] and ![[../a]]\nsub/c.md:3:body:needle in c\n"
	if code != 0 || stdout != want {
		t.Fatalf("context: exit=%d stdout=%q want %q", code, stdout, want)
	}
	code, stdout, _ = run(t, cwd, "search", "needle", "--scope", "body", "--path", "sub/c.md", "--format", "json")
	var hits []struct {
		File    string `json:"file"`
		Line    int    `json:"line"`
		Scope   string `json:"scope"`
		Excerpt string `json:"excerpt"`
	}
	if code != 0 || json.Unmarshal([]byte(stdout), &hits) != nil || len(hits) != 1 || hits[0].File != "sub/c.md" || hits[0].Scope != "body" {
		t.Fatalf("search json: exit=%d stdout=%q hits=%+v", code, stdout, hits)
	}
	_, stdout, _ = run(t, cwd, "search", "zzz", "--format", "json")
	if strings.TrimSpace(stdout) != "[]" {
		t.Fatalf("search zero json = %q, want []", stdout)
	}
}

func TestSearchErrors(t *testing.T) {
	cwd, _ := setupSearchLinks(t)
	for _, args := range [][]string{
		{"search"},
		{"search", "x", "--scope", "bogus"},
		{"search", "x", "--max", "-1"},
		{"search", "x", "--context", "-1"},
		{"search", "x", "--path", "["},
		{"search", "x", "--heading", "A//B"},
		{"search", "x", "--format", "yaml"},
	} {
		if code, _, _ := run(t, cwd, args...); code != 2 {
			t.Fatalf("args %v: exit=%d, want 2", args, code)
		}
	}
	bare := t.TempDir()
	if code, _, _ := run(t, bare, "search", "x"); code != 2 {
		t.Fatalf("search without docs: exit=%d, want 2", code)
	}
}

func TestLinksOut(t *testing.T) {
	cwd, _ := setupSearchLinks(t)
	code, stdout, stderr := run(t, cwd, "links", "b")
	if code != 0 {
		t.Fatalf("links b: exit=%d stderr=%q", code, stderr)
	}
	// b.md: [[a]] resolves via the root candidate (a.md),
	// [[sub/c#Section]] resolved, [[Missing]] broken,
	// ![[a#Beta]] embed resolved, [[sub/c]] resolved.
	want := "b.md:2:resolved:link:[[a]]\n" +
		"b.md:2:resolved:link:[[sub/c#Section|See C]]\n" +
		"b.md:2:broken:link:[[Missing]]\n" +
		"b.md:2:resolved:link:[[a]]\n" +
		"b.md:3:resolved:embed:![[a#Beta]]\n" +
		"b.md:4:resolved:link:[[sub/c]]\n"
	if stdout != want {
		t.Fatalf("links out stdout = %q, want %q", stdout, want)
	}
	// [[dup]] has no root or relative candidate, but two
	// basename candidates (p/dup.md and q/dup.md): ambiguous.
	_, stdout, _ = run(t, cwd, "links", "d")
	if stdout != "d.md:2:ambiguous:link:[[dup]]\n" {
		t.Fatalf("links ambiguous: stdout=%q", stdout)
	}
	// --type embed only.
	_, stdout, _ = run(t, cwd, "links", "b", "--type", "embed")
	if stdout != "b.md:3:resolved:embed:![[a#Beta]]\n" {
		t.Fatalf("--type embed: stdout=%q", stdout)
	}
	// Unique relative resolution: sub/c links to ../a.
	_, stdout, _ = run(t, cwd, "links", "sub/c")
	if stdout != "sub/c.md:2:resolved:link:[[../a]]\nsub/c.md:2:resolved:embed:![[../a]]\n" {
		t.Fatalf("links sub/c: stdout=%q", stdout)
	}
}

func TestLinksJSON(t *testing.T) {
	cwd, _ := setupSearchLinks(t)
	code, stdout, _ := run(t, cwd, "links", "b", "--format", "json")
	var entries []struct {
		File     string `json:"file"`
		Line     int    `json:"line"`
		Raw      string `json:"raw"`
		Target   string `json:"target"`
		Resolved string `json:"resolved"`
		Status   string `json:"status"`
		Kind     string `json:"kind"`
		Heading  string `json:"heading"`
		Block    string `json:"block"`
		Alias    string `json:"alias"`
	}
	if code != 0 || json.Unmarshal([]byte(stdout), &entries) != nil || len(entries) != 6 {
		t.Fatalf("links json: exit=%d stdout=%q entries=%+v", code, stdout, entries)
	}
	if entries[1].Resolved != "sub/c.md" || entries[1].Heading != "Section" || entries[1].Alias != "See C" {
		t.Fatalf("entry 1 = %+v", entries[1])
	}
	if entries[0].Resolved != "a.md" || entries[0].Status != "resolved" {
		t.Fatalf("entry 0 = %+v", entries[0])
	}
	if entries[4].Kind != "embed" || entries[4].Heading != "Beta" {
		t.Fatalf("entry 4 = %+v", entries[4])
	}
}

func TestLinksInAndBoth(t *testing.T) {
	cwd, _ := setupSearchLinks(t)
	// Inbound to sub/c: b.md lines 2 and 4 (both resolve).
	code, stdout, _ := run(t, cwd, "links", "sub/c", "--direction", "in")
	if code != 0 || stdout != "b.md:2:resolved:link:[[sub/c#Section|See C]]\nb.md:4:resolved:link:[[sub/c]]\n" {
		t.Fatalf("links in sub/c: exit=%d stdout=%q", code, stdout)
	}
	// Inbound to a.md: b.md's [[a]] links (root candidate) and
	// sub/c's [[../a]] links all resolve to a.md.
	_, stdout, _ = run(t, cwd, "links", "a", "--direction", "in")
	if stdout != "b.md:2:resolved:link:[[a]]\nb.md:2:resolved:link:[[a]]\nb.md:3:resolved:embed:![[a#Beta]]\nsub/c.md:2:resolved:link:[[../a]]\nsub/c.md:2:resolved:embed:![[../a]]\n" {
		t.Fatalf("links in a: stdout=%q", stdout)
	}
	// Both for sub/c: out links then in links.
	_, stdout, _ = run(t, cwd, "links", "sub/c", "--direction", "both")
	want := "sub/c.md:2:resolved:link:[[../a]]\nsub/c.md:2:resolved:embed:![[../a]]\nb.md:2:resolved:link:[[sub/c#Section|See C]]\nb.md:4:resolved:link:[[sub/c]]\n"
	if stdout != want {
		t.Fatalf("links both sub/c: stdout=%q want %q", stdout, want)
	}
}

func TestLinksErrors(t *testing.T) {
	cwd, _ := setupSearchLinks(t)
	for _, args := range [][]string{
		{"links", "missing"},
		{"links", "b", "--direction", "sideways"},
		{"links", "b", "--type", "weird"},
		{"links", "b", "--heading", "Missing"},
	} {
		if code, _, _ := run(t, cwd, args...); code != 2 {
			t.Fatalf("args %v: exit=%d, want 2", args, code)
		}
	}
}
