package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func run(t *testing.T, cwd string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var outBuf, errBuf bytes.Buffer
	code = RunWithCWD(args, cwd, strings.NewReader(""), &outBuf, &errBuf)
	return code, outBuf.String(), errBuf.String()
}

func mkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatalf("MkdirAll(%s): %v", path, err)
	}
}

func TestHelpAndVersion(t *testing.T) {
	cwd := t.TempDir()
	for _, args := range [][]string{{"help"}, {"-h"}, {"--help"}, {"help", "init"}} {
		code, stdout, _ := run(t, cwd, args...)
		if code != 0 {
			t.Fatalf("args %v: exit = %d, want 0", args, code)
		}
		if !strings.Contains(stdout, "Usage:") {
			t.Fatalf("args %v: stdout = %q, want Usage", args, stdout)
		}
	}
	code, stdout, _ := run(t, cwd, "--version")
	if code != 0 || stdout != "doc 0.1.0\n" {
		t.Fatalf("--version: exit = %d, stdout = %q; want 0, %q", code, stdout, "doc 0.1.0\n")
	}
}

func TestNoArgsAndUnknown(t *testing.T) {
	cwd := t.TempDir()
	if code, _, _ := run(t, cwd); code != 2 {
		t.Fatalf("no args: exit = %d, want 2", code)
	}
	if code, _, _ := run(t, cwd, "bogus"); code != 2 {
		t.Fatalf("unknown command: exit = %d, want 2", code)
	}
	if code, _, _ := run(t, cwd, "--bogus"); code != 2 {
		t.Fatalf("unknown flag: exit = %d, want 2", code)
	}
}

func TestInitCreatesDocsIdempotently(t *testing.T) {
	cwd := t.TempDir()
	for i := 0; i < 2; i++ {
		code, _, stderr := run(t, cwd, "init")
		if code != 0 {
			t.Fatalf("init run %d: exit = %d, stderr = %q", i, code, stderr)
		}
	}
	docs := filepath.Join(cwd, "docs")
	info, err := os.Stat(docs)
	if err != nil || !info.IsDir() {
		t.Fatalf("docs dir: stat err = %v", err)
	}
	entries, err := os.ReadDir(docs)
	if err != nil || len(entries) != 0 {
		t.Fatalf("docs should be empty (no extra files): entries = %v, err = %v", entries, err)
	}
}

func TestInitFallbackGit(t *testing.T) {
	repo := t.TempDir()
	mkdir(t, filepath.Join(repo, ".git"))
	cwd := filepath.Join(repo, "sub")
	mkdir(t, cwd)

	code, _, stderr := run(t, cwd, "init")
	if code != 0 {
		t.Fatalf("init: exit = %d, stderr = %q", code, stderr)
	}
	if info, err := os.Stat(filepath.Join(repo, "docs")); err != nil || !info.IsDir() {
		t.Fatalf("repo/docs not created: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cwd, "docs")); !os.IsNotExist(err) {
		t.Fatalf("init created cwd/docs instead of repo/docs, stat err = %v", err)
	}
}

func TestInitReusesExistingAncestorDocs(t *testing.T) {
	repo := t.TempDir()
	mkdir(t, filepath.Join(repo, "docs"))
	cwd := filepath.Join(repo, "sub")
	mkdir(t, cwd)

	code, _, stderr := run(t, cwd, "init")
	if code != 0 {
		t.Fatalf("init: exit = %d, stderr = %q", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(cwd, "docs")); !os.IsNotExist(err) {
		t.Fatalf("init created nested docs/, stat err = %v", err)
	}
}

func TestInitInsideDocsDoesNotNest(t *testing.T) {
	repo := t.TempDir()
	docs := filepath.Join(repo, "docs")
	mkdir(t, docs)
	if code, _, stderr := run(t, docs, "init"); code != 0 {
		t.Fatalf("init inside docs: exit = %d, stderr = %q", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(docs, "docs")); !os.IsNotExist(err) {
		t.Fatalf("init created docs/docs, stat err = %v", err)
	}
}

func TestInitRootBeforeAndAfter(t *testing.T) {
	t.Run("before", func(t *testing.T) {
		cwd := t.TempDir()
		explicit := filepath.Join(cwd, "explicit")
		if code, _, stderr := run(t, cwd, "--root", explicit, "init"); code != 0 {
			t.Fatalf("init --root before: exit = %d, stderr = %q", code, stderr)
		}
		if _, err := os.Stat(explicit); err != nil {
			t.Fatalf("explicit root not created: %v", err)
		}
		if _, err := os.Stat(filepath.Join(cwd, "docs")); !os.IsNotExist(err) {
			t.Fatalf("init also created cwd/docs, stat err = %v", err)
		}
	})
	t.Run("after", func(t *testing.T) {
		cwd := t.TempDir()
		explicit := filepath.Join(cwd, "explicit")
		if code, _, stderr := run(t, cwd, "init", "--root", explicit); code != 0 {
			t.Fatalf("init --root after: exit = %d, stderr = %q", code, stderr)
		}
		if _, err := os.Stat(explicit); err != nil {
			t.Fatalf("explicit root not created: %v", err)
		}
	})
	t.Run("after wins", func(t *testing.T) {
		cwd := t.TempDir()
		first := filepath.Join(cwd, "first")
		second := filepath.Join(cwd, "second")
		if code, _, stderr := run(t, cwd, "--root", first, "init", "--root", second); code != 0 {
			t.Fatalf("init both --root: exit = %d, stderr = %q", code, stderr)
		}
		if _, err := os.Stat(second); err != nil {
			t.Fatalf("after --root not created: %v", err)
		}
		if _, err := os.Stat(first); !os.IsNotExist(err) {
			t.Fatalf("before --root should lose, stat err = %v", err)
		}
	})
	t.Run("equals form", func(t *testing.T) {
		cwd := t.TempDir()
		explicit := filepath.Join(cwd, "explicit")
		if code, _, stderr := run(t, cwd, "init", "--root="+explicit); code != 0 {
			t.Fatalf("init --root=: exit = %d, stderr = %q", code, stderr)
		}
		if _, err := os.Stat(explicit); err != nil {
			t.Fatalf("explicit root not created: %v", err)
		}
	})
}

func TestInitBadArgs(t *testing.T) {
	cwd := t.TempDir()
	for _, args := range [][]string{
		{"init", "--root"},
		{"--root"},
		{"init", "--bogus"},
		{"init", "extra"},
		{"init", "--root="},
	} {
		if code, _, _ := run(t, cwd, args...); code != 2 {
			t.Fatalf("args %v: exit = %d, want 2", args, code)
		}
	}
}

func TestInitRootIsFile(t *testing.T) {
	cwd := t.TempDir()
	file := filepath.Join(cwd, "a-file")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := run(t, cwd, "init", "--root", file); code != 4 {
		t.Fatalf("init --root <file>: exit = %d, want 4", code)
	}
}

func TestReadWithoutDocsExit2NoCreate(t *testing.T) {
	base := t.TempDir()
	mkdir(t, filepath.Join(base, ".git"))
	cwd := filepath.Join(base, "sub")
	mkdir(t, cwd)

	var errBuf bytes.Buffer
	_, code := resolveReadRoot(cwd, "", false, &errBuf)
	if code != 2 {
		t.Fatalf("read without docs: exit = %d, want 2", code)
	}
	if !strings.Contains(errBuf.String(), "doc init") {
		t.Fatalf("read without docs: stderr = %q, want suggestion to run doc init", errBuf.String())
	}
	if _, err := os.Stat(filepath.Join(base, "docs")); !os.IsNotExist(err) {
		t.Fatalf("read resolution created docs/, stat err = %v", err)
	}

	// Explicit --root that does not exist is also exit 2, no creation.
	var errBuf2 bytes.Buffer
	if _, code := resolveReadRoot(cwd, filepath.Join(base, "missing"), true, &errBuf2); code != 2 {
		t.Fatalf("read with missing --root: exit = %d, want 2", code)
	}
	if _, err := os.Stat(filepath.Join(base, "missing")); !os.IsNotExist(err) {
		t.Fatalf("read resolution created --root, stat err = %v", err)
	}
}

func TestReadResolutionReusesDocs(t *testing.T) {
	repo := t.TempDir()
	docs := filepath.Join(repo, "docs")
	mkdir(t, docs)
	cwd := filepath.Join(repo, "sub")
	mkdir(t, cwd)
	var errBuf bytes.Buffer
	got, code := resolveReadRoot(cwd, "", false, &errBuf)
	if code != 0 || got != docs {
		t.Fatalf("read resolution = %q, %d; want %q, 0 (stderr %q)", got, code, docs, errBuf.String())
	}
}
