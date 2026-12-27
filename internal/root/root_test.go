package root

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func mkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatalf("MkdirAll(%s): %v", path, err)
	}
}

func writeFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll(%s): %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile(%s): %v", path, err)
	}
}

func TestExplicitRootReadAndCreate(t *testing.T) {
	base := t.TempDir()
	explicit := filepath.Join(base, "custom-docs")

	// Read: explicit root that does not exist -> error.
	if _, err := ResolveRead(base, explicit); !errors.Is(err, ErrRootNotExist) {
		t.Fatalf("ResolveRead missing explicit: err = %v, want ErrRootNotExist", err)
	}

	// Create: explicit root is returned as-is without creation.
	got, err := ResolveCreate(base, explicit)
	if err != nil {
		t.Fatalf("ResolveCreate explicit: %v", err)
	}
	if got != explicit {
		t.Fatalf("ResolveCreate explicit = %q, want %q", got, explicit)
	}
	if _, err := os.Stat(explicit); !os.IsNotExist(err) {
		t.Fatalf("ResolveCreate created explicit root, stat err = %v", err)
	}

	// Read: existing explicit root succeeds.
	mkdir(t, explicit)
	got, err = ResolveRead(base, explicit)
	if err != nil {
		t.Fatalf("ResolveRead existing explicit: %v", err)
	}
	if got != explicit {
		t.Fatalf("ResolveRead explicit = %q, want %q", got, explicit)
	}

	// Relative explicit root resolves against cwd.
	rel, err := ResolveRead(base, "custom-docs")
	if err != nil {
		t.Fatalf("ResolveRead relative explicit: %v", err)
	}
	if rel != explicit {
		t.Fatalf("ResolveRead relative explicit = %q, want %q", rel, explicit)
	}

	// Explicit root that is a file -> ErrRootNotDir.
	file := filepath.Join(base, "a-file")
	writeFile(t, file)
	if _, err := ResolveRead(base, file); !errors.Is(err, ErrRootNotDir) {
		t.Fatalf("ResolveRead file explicit: err = %v, want ErrRootNotDir", err)
	}
}

func TestDocsInAncestor(t *testing.T) {
	repo := t.TempDir()
	docs := filepath.Join(repo, "docs")
	mkdir(t, docs)
	cwd := filepath.Join(repo, "a", "b")
	mkdir(t, cwd)

	got, err := ResolveRead(cwd, "")
	if err != nil {
		t.Fatalf("ResolveRead ancestor docs: %v", err)
	}
	if got != docs {
		t.Fatalf("ResolveRead = %q, want %q", got, docs)
	}

	// Nearest docs/ wins over a farther one.
	near := filepath.Join(repo, "a", "docs")
	mkdir(t, near)
	got, err = ResolveRead(cwd, "")
	if err != nil {
		t.Fatalf("ResolveRead nearest docs: %v", err)
	}
	if got != near {
		t.Fatalf("ResolveRead nearest = %q, want %q", got, near)
	}
}

func TestCWDInsideDocs(t *testing.T) {
	repo := t.TempDir()
	docs := filepath.Join(repo, "docs")
	sub := filepath.Join(docs, "sub")
	mkdir(t, sub)

	for _, cwd := range []string{docs, sub} {
		got, err := ResolveRead(cwd, "")
		if err != nil {
			t.Fatalf("ResolveRead(%s): %v", cwd, err)
		}
		if got != docs {
			t.Fatalf("ResolveRead(%s) = %q, want %q", cwd, got, docs)
		}
		// Create resolution also reuses the existing docs/.
		got, err = ResolveCreate(cwd, "")
		if err != nil {
			t.Fatalf("ResolveCreate(%s): %v", cwd, err)
		}
		if got != docs {
			t.Fatalf("ResolveCreate(%s) = %q, want %q", cwd, got, docs)
		}
	}

	// CWD itself is docs/ even when a nested docs/ also exists.
	mkdir(t, filepath.Join(docs, "docs"))
	got, err := ResolveRead(docs, "")
	if err != nil {
		t.Fatalf("ResolveRead(docs with nested docs): %v", err)
	}
	if got != docs {
		t.Fatalf("ResolveRead(docs with nested docs) = %q, want %q", got, docs)
	}
}

func TestFallbackGit(t *testing.T) {
	repo := t.TempDir()
	mkdir(t, filepath.Join(repo, ".git"))
	cwd := filepath.Join(repo, "sub", "deep")
	mkdir(t, cwd)

	got, err := ResolveCreate(cwd, "")
	if err != nil {
		t.Fatalf("ResolveCreate git fallback: %v", err)
	}
	if want := filepath.Join(repo, "docs"); got != want {
		t.Fatalf("ResolveCreate git fallback = %q, want %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(repo, "docs")); !os.IsNotExist(err) {
		t.Fatalf("ResolveCreate created fallback docs, stat err = %v", err)
	}

	// Read must fail and create nothing.
	if _, err := ResolveRead(cwd, ""); !errors.Is(err, ErrNoDocs) {
		t.Fatalf("ResolveRead git fallback: err = %v, want ErrNoDocs", err)
	}
	if _, err := os.Stat(filepath.Join(repo, "docs")); !os.IsNotExist(err) {
		t.Fatalf("ResolveRead created docs/, stat err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(cwd, "docs")); !os.IsNotExist(err) {
		t.Fatalf("ResolveRead created cwd/docs/, stat err = %v", err)
	}
}

func TestFallbackGitFile(t *testing.T) {
	// .git as a file (worktree) also counts.
	repo := t.TempDir()
	writeFile(t, filepath.Join(repo, ".git"))
	cwd := filepath.Join(repo, "sub")
	mkdir(t, cwd)
	got, err := ResolveCreate(cwd, "")
	if err != nil {
		t.Fatalf("ResolveCreate .git file fallback: %v", err)
	}
	if want := filepath.Join(repo, "docs"); got != want {
		t.Fatalf("ResolveCreate .git file fallback = %q, want %q", got, want)
	}
}

func TestFallbackCWD(t *testing.T) {
	base := t.TempDir()
	cwd := filepath.Join(base, "work")
	mkdir(t, cwd)

	got, err := ResolveCreate(cwd, "")
	if err != nil {
		t.Fatalf("ResolveCreate CWD fallback: %v", err)
	}
	if want := filepath.Join(cwd, "docs"); got != want {
		t.Fatalf("ResolveCreate CWD fallback = %q, want %q", got, want)
	}

	if _, err := ResolveRead(cwd, ""); !errors.Is(err, ErrNoDocs) {
		t.Fatalf("ResolveRead CWD fallback: err = %v, want ErrNoDocs", err)
	}
	if _, err := os.Stat(filepath.Join(cwd, "docs")); !os.IsNotExist(err) {
		t.Fatalf("ResolveRead created docs/, stat err = %v", err)
	}
}

func TestDocsAsFileIsNotDocs(t *testing.T) {
	base := t.TempDir()
	writeFile(t, filepath.Join(base, "docs")) // a file, not a directory
	cwd := filepath.Join(base, "sub")
	mkdir(t, cwd)
	if _, err := ResolveRead(cwd, ""); !errors.Is(err, ErrNoDocs) {
		t.Fatalf("ResolveRead docs-as-file: err = %v, want ErrNoDocs", err)
	}
}

func TestResolveDispatch(t *testing.T) {
	base := t.TempDir()
	docs := filepath.Join(base, "docs")
	mkdir(t, docs)
	if got, err := Resolve(base, "", false); err != nil || got != docs {
		t.Fatalf("Resolve read = %q, %v; want %q", got, err, docs)
	}
	if got, err := Resolve(base, "", true); err != nil || got != docs {
		t.Fatalf("Resolve create = %q, %v; want %q", got, err, docs)
	}
}
