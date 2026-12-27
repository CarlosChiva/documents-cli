package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func assetNameFor(version string) string {
	return fmt.Sprintf("doc_%s_%s_%s", version, runtime.GOOS, runtime.GOARCH)
}

func scriptFor(version string) string {
	return "#!/bin/sh\necho doc " + version + "\n"
}

func checksumEntry(content, name string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:]) + "  " + name + "\n"
}

// newReleaseServer serves a latest-release JSON pointing at the
// given asset and checksums.txt (each omittable) and records the
// requested paths.
func newReleaseServer(t *testing.T, tag, assetName, assetBody, checksums string, includeAsset, includeChecksums bool) (*httptest.Server, *[]string) {
	t.Helper()
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.URL.Path)
		switch {
		case r.URL.Path == "/repos/CarlosChiva/documents-cli/releases/latest":
			type assetJSON struct {
				Name string `json:"name"`
				URL  string `json:"browser_download_url"`
			}
			var assets []assetJSON
			if includeAsset {
				assets = append(assets, assetJSON{assetName, "http://" + r.Host + "/assets/" + assetName})
			}
			if includeChecksums {
				assets = append(assets, assetJSON{"checksums.txt", "http://" + r.Host + "/assets/checksums.txt"})
			}
			body, err := json.Marshal(map[string]any{"tag_name": tag, "assets": assets})
			if err != nil {
				t.Errorf("marshal release JSON: %v", err)
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			w.Write(body)
		case r.URL.Path == "/assets/checksums.txt":
			fmt.Fprint(w, checksums)
		case r.URL.Path == "/assets/"+assetName:
			fmt.Fprint(w, assetBody)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	return server, &requests
}

func runUpdateAgainst(t *testing.T, server *httptest.Server, installDir string, args ...string) (int, string, string) {
	t.Helper()
	t.Setenv("DOC_REPO", "CarlosChiva/documents-cli")
	t.Setenv("DOC_INSTALL_DIR", installDir)
	var outBuf, errBuf bytes.Buffer
	code := runUpdateWithBase(args, server.URL, &outBuf, &errBuf)
	return code, outBuf.String(), errBuf.String()
}

func writeInstalled(t *testing.T, installDir, content string) {
	t.Helper()
	if err := os.MkdirAll(installDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(installDir, "doc"), []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
}

func installedVersion(t *testing.T, installDir string) string {
	t.Helper()
	out, err := exec.Command(filepath.Join(installDir, "doc"), "--version").Output()
	if err != nil {
		t.Fatalf("run installed doc --version: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func hasRequest(requests []string, prefix string) bool {
	for _, r := range requests {
		if strings.HasPrefix(r, prefix) {
			return true
		}
	}
	return false
}

func TestUpdateSuccess(t *testing.T) {
	setVersion(t, "0.1.0")
	remote := "0.2.0"
	assetName := assetNameFor(remote)
	asset := scriptFor(remote)
	server, requests := newReleaseServer(t, "v"+remote, assetName, asset, checksumEntry(asset, assetName), true, true)
	installDir := t.TempDir()
	writeInstalled(t, installDir, scriptFor("0.1.0"))

	code, stdout, stderr := runUpdateAgainst(t, server, installDir)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr %q)", code, stderr)
	}
	if !strings.Contains(stdout, "updated doc to "+remote) {
		t.Fatalf("stdout = %q, want updated to %s", stdout, remote)
	}
	if got := installedVersion(t, installDir); got != "doc "+remote {
		t.Fatalf("installed --version = %q, want %q", got, "doc "+remote)
	}
	if _, err := os.Stat(filepath.Join(installDir, "doc.bak")); !os.IsNotExist(err) {
		t.Fatalf("backup left behind after successful update (stat err %v)", err)
	}
	if !hasRequest(*requests, "/assets/") {
		t.Fatalf("requests = %v, want asset downloads", *requests)
	}
}

func TestUpdateCorruptedChecksum(t *testing.T) {
	setVersion(t, "0.1.0")
	remote := "0.2.0"
	assetName := assetNameFor(remote)
	asset := scriptFor(remote)
	// Checksum of different content than the asset served.
	server, _ := newReleaseServer(t, "v"+remote, assetName, asset, checksumEntry("tampered", assetName), true, true)
	installDir := t.TempDir()
	old := scriptFor("0.1.0")
	writeInstalled(t, installDir, old)

	code, _, stderr := runUpdateAgainst(t, server, installDir)
	if code != 4 {
		t.Fatalf("exit = %d, want 4", code)
	}
	if !strings.Contains(stderr, "checksum mismatch") {
		t.Fatalf("stderr = %q, want checksum mismatch", stderr)
	}
	data, err := os.ReadFile(filepath.Join(installDir, "doc"))
	if err != nil || string(data) != old {
		t.Fatalf("installed binary changed: err = %v, content = %q, want %q", err, data, old)
	}
}

func TestUpdateAlreadyUpToDateDownloadsNothing(t *testing.T) {
	setVersion(t, "0.2.0")
	server, requests := newReleaseServer(t, "v0.2.0", assetNameFor("0.2.0"), scriptFor("0.2.0"), "", true, true)
	installDir := t.TempDir()
	writeInstalled(t, installDir, scriptFor("0.2.0"))

	code, stdout, stderr := runUpdateAgainst(t, server, installDir)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr %q)", code, stderr)
	}
	if !strings.Contains(stdout, "up to date") {
		t.Fatalf("stdout = %q, want %q", stdout, "up to date")
	}
	if hasRequest(*requests, "/assets/") {
		t.Fatalf("requests = %v, want no asset downloads", *requests)
	}
}

func TestUpdateLocalNewerDownloadsNothing(t *testing.T) {
	setVersion(t, "0.3.0")
	server, requests := newReleaseServer(t, "v0.2.0", assetNameFor("0.2.0"), scriptFor("0.2.0"), "", true, true)
	installDir := t.TempDir()

	code, stdout, stderr := runUpdateAgainst(t, server, installDir)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr %q)", code, stderr)
	}
	if !strings.Contains(stdout, "local is newer") {
		t.Fatalf("stdout = %q, want %q", stdout, "local is newer")
	}
	if hasRequest(*requests, "/assets/") {
		t.Fatalf("requests = %v, want no asset downloads", *requests)
	}
	if _, err := os.Stat(filepath.Join(installDir, "doc")); !os.IsNotExist(err) {
		t.Fatalf("update installed a binary when local is newer (stat err %v)", err)
	}
}

func TestUpdateMissingAsset(t *testing.T) {
	setVersion(t, "0.1.0")
	remote := "0.2.0"
	assetName := assetNameFor(remote)
	server, _ := newReleaseServer(t, "v"+remote, assetName, scriptFor(remote), checksumEntry(scriptFor(remote), assetName), false, true)
	installDir := t.TempDir()
	old := scriptFor("0.1.0")
	writeInstalled(t, installDir, old)

	code, _, stderr := runUpdateAgainst(t, server, installDir)
	if code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(stderr, assetName) {
		t.Fatalf("stderr = %q, want mention of missing asset %q", stderr, assetName)
	}
	data, err := os.ReadFile(filepath.Join(installDir, "doc"))
	if err != nil || string(data) != old {
		t.Fatalf("installed binary changed: err = %v, content = %q, want %q", err, data, old)
	}
}

func TestUpdateCheckDownloadsNothing(t *testing.T) {
	setVersion(t, "0.1.0")
	server, requests := newReleaseServer(t, "v0.2.0", assetNameFor("0.2.0"), scriptFor("0.2.0"), "", true, true)
	installDir := t.TempDir()

	code, stdout, stderr := runUpdateAgainst(t, server, installDir, "--check")
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr %q)", code, stderr)
	}
	if !strings.Contains(stdout, "update available") {
		t.Fatalf("stdout = %q, want %q", stdout, "update available")
	}
	if hasRequest(*requests, "/assets/") {
		t.Fatalf("requests = %v, want --check to download nothing", *requests)
	}
	if _, err := os.Stat(filepath.Join(installDir, "doc")); !os.IsNotExist(err) {
		t.Fatalf("--check installed a binary (stat err %v)", err)
	}
}

func TestUpdateVerificationFailureRollsBack(t *testing.T) {
	setVersion(t, "0.1.0")
	remote := "0.2.0"
	assetName := assetNameFor(remote)
	// Checksum matches, but the script reports the wrong version.
	asset := scriptFor("0.1.9")
	server, _ := newReleaseServer(t, "v"+remote, assetName, asset, checksumEntry(asset, assetName), true, true)
	installDir := t.TempDir()
	old := scriptFor("0.1.0")
	writeInstalled(t, installDir, old)

	code, _, stderr := runUpdateAgainst(t, server, installDir)
	if code != 4 {
		t.Fatalf("exit = %d, want 4 (stderr %q)", code, stderr)
	}
	data, err := os.ReadFile(filepath.Join(installDir, "doc"))
	if err != nil || string(data) != old {
		t.Fatalf("rollback failed: err = %v, content = %q, want %q", err, data, old)
	}
	if _, err := os.Stat(filepath.Join(installDir, "doc.bak")); !os.IsNotExist(err) {
		t.Fatalf("backup left behind after rollback (stat err %v)", err)
	}
}

func TestUpdateHelpAndBadArgs(t *testing.T) {
	cwd := t.TempDir()
	for _, args := range [][]string{{"help", "update"}, {"update", "-h"}, {"update", "--help"}} {
		code, stdout, _ := run(t, cwd, args...)
		if code != 0 || !strings.Contains(stdout, "Usage: doc update") {
			t.Fatalf("args %v: exit = %d, stdout = %q; want 0 with update usage", args, code, stdout)
		}
	}
	for _, args := range [][]string{{"update", "--bogus"}, {"update", "extra"}, {"update", "--root", cwd}} {
		if code, _, _ := run(t, cwd, args...); code != 2 {
			t.Fatalf("args %v: exit = %d, want 2", args, code)
		}
	}
	if code, stdout, _ := run(t, cwd, "help"); code != 0 || !strings.Contains(stdout, "update") {
		t.Fatalf("help: exit = %d, stdout = %q; want an update line", code, stdout)
	}
}

func TestUpdateRejectsPreSubcommandRoot(t *testing.T) {
	cwd := t.TempDir()
	for _, args := range [][]string{{"--root", cwd, "update"}, {"--root=" + cwd, "update"}} {
		code, _, stderr := run(t, cwd, args...)
		if code != 2 || !strings.Contains(stderr, "--root") {
			t.Fatalf("args %v: exit = %d, stderr = %q; want 2 with a --root error", args, code, stderr)
		}
	}
}
