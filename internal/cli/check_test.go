package cli

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func setVersion(t *testing.T, v string) {
	t.Helper()
	old := Version
	Version = v
	t.Cleanup(func() { Version = old })
}

func runCheckWithServer(t *testing.T, server *httptest.Server, args ...string) (int, string, string) {
	t.Helper()
	t.Setenv("DOC_REPO", "CarlosChiva/documents-cli")
	var outBuf, errBuf bytes.Buffer
	code := runCheckWithBase(args, server.URL, &outBuf, &errBuf)
	return code, outBuf.String(), errBuf.String()
}

func releaseServer(t *testing.T, status int, body string) (*httptest.Server, *string) {
	t.Helper()
	var path string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}))
	t.Cleanup(server.Close)
	return server, &path
}

func TestCheckNewerRemote(t *testing.T) {
	setVersion(t, "0.1.0")
	server, path := releaseServer(t, http.StatusOK, `{"tag_name":"v0.2.0"}`)
	code, stdout, stderr := runCheckWithServer(t, server)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr %q)", code, stderr)
	}
	if *path != "/repos/CarlosChiva/documents-cli/releases/latest" {
		t.Fatalf("path = %q, want /repos/CarlosChiva/documents-cli/releases/latest", *path)
	}
	if !strings.Contains(stdout, "local: 0.1.0") || !strings.Contains(stdout, "remote: 0.2.0") {
		t.Fatalf("stdout = %q, want local and remote versions", stdout)
	}
	if !strings.Contains(stdout, "update available") {
		t.Fatalf("stdout = %q, want %q", stdout, "update available")
	}
}

func TestCheckEqualRemote(t *testing.T) {
	setVersion(t, "0.1.0")
	server, _ := releaseServer(t, http.StatusOK, `{"tag_name":"v0.1.0"}`)
	code, stdout, stderr := runCheckWithServer(t, server)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr %q)", code, stderr)
	}
	if !strings.Contains(stdout, "local: 0.1.0") || !strings.Contains(stdout, "remote: 0.1.0") {
		t.Fatalf("stdout = %q, want local and remote versions", stdout)
	}
	if !strings.Contains(stdout, "up to date") {
		t.Fatalf("stdout = %q, want %q", stdout, "up to date")
	}
}

func TestCheckOlderRemote(t *testing.T) {
	setVersion(t, "0.2.0")
	server, _ := releaseServer(t, http.StatusOK, `{"tag_name":"v0.1.0"}`)
	code, stdout, stderr := runCheckWithServer(t, server)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr %q)", code, stderr)
	}
	if !strings.Contains(stdout, "local: 0.2.0") || !strings.Contains(stdout, "remote: 0.1.0") {
		t.Fatalf("stdout = %q, want local and remote versions", stdout)
	}
	if !strings.Contains(stdout, "local is newer") {
		t.Fatalf("stdout = %q, want %q", stdout, "local is newer")
	}
}

func TestCheckNotFound(t *testing.T) {
	setVersion(t, "0.1.0")
	server, _ := releaseServer(t, http.StatusNotFound, `{"message":"Not Found"}`)
	code, _, stderr := runCheckWithServer(t, server)
	if code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(stderr, "doc check:") || !strings.Contains(stderr, "404") {
		t.Fatalf("stderr = %q, want a clear doc check message mentioning 404", stderr)
	}
}

func TestCheckInvalidJSON(t *testing.T) {
	setVersion(t, "0.1.0")
	server, _ := releaseServer(t, http.StatusOK, `not json{{`)
	code, _, stderr := runCheckWithServer(t, server)
	if code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(stderr, "doc check:") {
		t.Fatalf("stderr = %q, want a doc check error", stderr)
	}
}

func TestCheckHelpAndBadArgs(t *testing.T) {
	cwd := t.TempDir()
	for _, args := range [][]string{{"help", "check"}, {"check", "-h"}, {"check", "--help"}} {
		code, stdout, _ := run(t, cwd, args...)
		if code != 0 || !strings.Contains(stdout, "Usage: doc check") {
			t.Fatalf("args %v: exit = %d, stdout = %q; want 0 with check usage", args, code, stdout)
		}
	}
	for _, args := range [][]string{{"check", "--bogus"}, {"check", "extra"}, {"check", "--root", cwd}} {
		if code, _, _ := run(t, cwd, args...); code != 2 {
			t.Fatalf("args %v: exit = %d, want 2", args, code)
		}
	}
	if code, stdout, _ := run(t, cwd, "help"); code != 0 || !strings.Contains(stdout, "check") {
		t.Fatalf("help: exit = %d, stdout = %q; want a check line", code, stdout)
	}
}

func TestCheckRejectsPreSubcommandRoot(t *testing.T) {
	cwd := t.TempDir()
	for _, args := range [][]string{{"--root", cwd, "check"}, {"--root=" + cwd, "check"}} {
		code, _, stderr := run(t, cwd, args...)
		if code != 2 || !strings.Contains(stderr, "--root") {
			t.Fatalf("args %v: exit = %d, stderr = %q; want 2 with a --root error", args, code, stderr)
		}
	}
}

func TestParseAndCompareSemver(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want int
	}{
		{"0.1.0", "0.1.0", 0},
		{"0.1.0", "0.2.0", -1},
		{"0.2.0", "0.1.0", 1},
		{"1.0.0", "0.9.9", 1},
		{"0.1.1", "0.1.0", 1},
		{"v1.2.3", "1.2.3", 0},
	} {
		a, err := parseSemver(tc.a)
		if err != nil {
			t.Fatalf("parseSemver(%q): %v", tc.a, err)
		}
		b, err := parseSemver(tc.b)
		if err != nil {
			t.Fatalf("parseSemver(%q): %v", tc.b, err)
		}
		if got := compareSemver(a, b); got != tc.want {
			t.Fatalf("compareSemver(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
	for _, invalid := range []string{"", "1.2", "1.2.3.4", "1.2.x", "1..3", "-1.2.3", "1.2.3-alpha", "v"} {
		if _, err := parseSemver(invalid); err == nil {
			t.Fatalf("parseSemver(%q): want error, got nil", invalid)
		}
	}
}
