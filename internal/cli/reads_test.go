package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const noteContent = `---
title: Sample Note
tags:
  - alpha
  - beta
draft: false
count: 3
---
# Alpha
intro
## Beta
beta body
### Gamma
gamma body
## Beta
second beta
# Delta
delta body
`

func setupReads(t *testing.T) (cwd, docs string) {
	t.Helper()
	docs = filepath.Join(t.TempDir(), "docs")
	if err := os.MkdirAll(filepath.Join(docs, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docs, "note.md"), []byte(noteContent), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docs, "sub", "deep.md"), []byte("# Deep\ndeep body\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docs, "nofm.md"), []byte("# Plain\ntext\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docs, "empty.md"), []byte("just text, no headings\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(docs, "sub"), docs
}

func TestOutlineLines(t *testing.T) {
	cwd, _ := setupReads(t)
	code, stdout, stderr := run(t, cwd, "outline", "note")
	if code != 0 {
		t.Fatalf("outline: exit = %d, stderr = %q", code, stderr)
	}
	want := "note.md:9:1:Alpha\nnote.md:11:2:Beta\nnote.md:13:3:Gamma\nnote.md:15:2:Beta\nnote.md:17:1:Delta\n"
	if stdout != want {
		t.Fatalf("outline stdout = %q, want %q", stdout, want)
	}
	// With .md and from a subdirectory, path stays root-relative.
	code, stdout, _ = run(t, cwd, "outline", "sub/deep.md")
	if code != 0 || stdout != "sub/deep.md:1:1:Deep\n" {
		t.Fatalf("outline sub/deep: exit = %d, stdout = %q", code, stdout)
	}
	// No headings: empty output, exit 0.
	code, stdout, _ = run(t, cwd, "outline", "empty")
	if code != 0 || stdout != "" {
		t.Fatalf("outline empty: exit = %d, stdout = %q", code, stdout)
	}
}

func TestOutlineJSON(t *testing.T) {
	cwd, _ := setupReads(t)
	code, stdout, stderr := run(t, cwd, "outline", "--format", "json", "note.md")
	if code != 0 {
		t.Fatalf("outline json: exit = %d, stderr = %q", code, stderr)
	}
	var entries []struct {
		File  string `json:"file"`
		Line  int    `json:"line"`
		Level int    `json:"level"`
		Text  string `json:"text"`
	}
	if err := json.Unmarshal([]byte(stdout), &entries); err != nil {
		t.Fatalf("outline json unmarshal: %v (stdout %q)", err, stdout)
	}
	if len(entries) != 5 || entries[0] != (struct {
		File  string `json:"file"`
		Line  int    `json:"line"`
		Level int    `json:"level"`
		Text  string `json:"text"`
	}{File: "note.md", Line: 9, Level: 1, Text: "Alpha"}) {
		t.Fatalf("outline json entries = %+v", entries)
	}
	// Empty outline is [], not null.
	_, stdout, _ = run(t, cwd, "outline", "empty", "--format=json")
	if strings.TrimSpace(stdout) != "[]" {
		t.Fatalf("outline empty json = %q, want []", stdout)
	}
}

func TestOutlineErrors(t *testing.T) {
	cwd, docs := setupReads(t)
	for _, args := range [][]string{
		{"outline", "missing"},
		{"outline"},
		{"outline", "note", "extra"},
		{"outline", "note", "--format", "yaml"},
		{"outline", "../note"},
		{"outline", "note.txt"},
		{"outline", "/abs/path"},
	} {
		if code, _, _ := run(t, cwd, args...); code != 2 {
			t.Fatalf("args %v: exit = %d, want 2", args, code)
		}
	}
	// --root after the subcommand wins over before.
	code, stdout, _ := run(t, t.TempDir(), "--root", docs, "outline", "note", "--root", docs)
	if code != 0 || !strings.HasPrefix(stdout, "note.md:") {
		t.Fatalf("outline with --root: exit = %d, stdout = %q", code, stdout)
	}
	// No docs/ anywhere above: exit 2 and nothing is created.
	bare := t.TempDir()
	if code, _, _ := run(t, bare, "outline", "note"); code != 2 {
		t.Fatalf("outline without docs: exit = %d, want 2", code)
	}
	if _, err := os.Stat(filepath.Join(bare, "docs")); !os.IsNotExist(err) {
		t.Fatalf("outline created docs/, stat err = %v", err)
	}
}

func TestGetSection(t *testing.T) {
	cwd, _ := setupReads(t)
	// Alpha/Beta is ambiguous (two Betas under Alpha).
	if code, _, _ := run(t, cwd, "get", "note", "--heading", "Alpha/Beta"); code != 3 {
		t.Fatalf("get Alpha/Beta: exit = %d, want 3 (ambiguous)", code)
	}
	code, stdout, _ := run(t, cwd, "get", "note", "--heading", "Alpha/Beta", "--occurrence", "2")
	if code != 0 || stdout != "## Beta\nsecond beta\n" {
		t.Fatalf("get occurrence 2: exit = %d, stdout = %q", code, stdout)
	}
	code, stdout, _ = run(t, cwd, "get", "note", "--heading", "Alpha/Beta/Gamma", "--body-only")
	if code != 0 || stdout != "gamma body\n" {
		t.Fatalf("get --body-only: exit = %d, stdout = %q", code, stdout)
	}
	code, stdout, _ = run(t, cwd, "get", "note", "--heading", "delta")
	if code != 0 || stdout != "# Delta\ndelta body\n" {
		t.Fatalf("get case-insensitive: exit = %d, stdout = %q", code, stdout)
	}
	if code, _, _ := run(t, cwd, "get", "note", "--heading", "delta", "--case-sensitive"); code != 2 {
		t.Fatalf("get case-sensitive miss: exit = %d, want 2", code)
	}
	// Level filters the final heading: first level-2 Beta's
	// section includes its Gamma subsection.
	code, stdout, _ = run(t, cwd, "get", "note", "--heading", "Beta", "--level", "2", "--occurrence", "1")
	if code != 0 || stdout != "## Beta\nbeta body\n### Gamma\ngamma body\n" {
		t.Fatalf("get Beta level 2 occ 1: exit = %d, stdout = %q", code, stdout)
	}
	// No level-3 heading is named Beta.
	if code, _, _ := run(t, cwd, "get", "note", "--heading", "Beta", "--level", "3"); code != 2 {
		t.Fatalf("get Beta level 3: exit = %d, want 2", code)
	}
}

func TestGetAllAndErrors(t *testing.T) {
	cwd, _ := setupReads(t)
	code, stdout, _ := run(t, cwd, "get", "note", "--all")
	if code != 0 || stdout != noteContent {
		t.Fatalf("get --all: exit = %d, stdout = %q", code, stdout)
	}
	for _, args := range [][]string{
		{"get", "note"},
		{"get", "note", "--heading", "Missing"},
		{"get", "missing", "--all"},
		{"get", "note", "--heading", "Alpha", "--level", "9"},
		{"get", "note", "--heading", "Alpha", "--occurrence", "0"},
		{"get", "note", "--heading", "Alpha", "--occurrence", "99"},
		{"get", "note", "--all", "--body-only"},
		{"get", "note", "--heading"},
	} {
		if code, _, _ := run(t, cwd, args...); code != 2 {
			t.Fatalf("args %v: exit = %d, want 2", args, code)
		}
	}
}

func TestMeta(t *testing.T) {
	cwd, _ := setupReads(t)
	code, stdout, stderr := run(t, cwd, "meta", "note")
	if code != 0 {
		t.Fatalf("meta: exit = %d, stderr = %q", code, stderr)
	}
	want := "---\ntitle: Sample Note\ntags:\n  - alpha\n  - beta\ndraft: false\ncount: 3\n---\n"
	if stdout != want {
		t.Fatalf("meta stdout = %q, want %q", stdout, want)
	}
	code, stdout, _ = run(t, cwd, "meta", "note", "--format", "json")
	if code != 0 {
		t.Fatalf("meta json: exit = %d", code)
	}
	var values map[string]any
	if err := json.Unmarshal([]byte(stdout), &values); err != nil {
		t.Fatalf("meta json unmarshal: %v", err)
	}
	if values["title"] != "Sample Note" || values["draft"] != false || values["count"] != float64(3) {
		t.Fatalf("meta json values = %#v", values)
	}
	if tags, ok := values["tags"].([]any); !ok || len(tags) != 2 || tags[0] != "alpha" || tags[1] != "beta" {
		t.Fatalf("meta json tags = %#v", values["tags"])
	}
	for _, args := range [][]string{
		{"meta", "nofm"},
		{"meta", "missing"},
		{"meta", "note", "--format", "yaml"},
		{"meta"},
	} {
		if code, _, _ := run(t, cwd, args...); code != 2 {
			t.Fatalf("args %v: exit = %d, want 2", args, code)
		}
	}
}
