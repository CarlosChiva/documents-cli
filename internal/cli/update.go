package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// runUpdate implements `doc update` against the default GitHub
// API base.
func runUpdate(args []string, stdout, stderr io.Writer) int {
	return runUpdateWithBase(args, defaultAPIBase, stdout, stderr)
}

// runUpdateWithBase implements `doc update` against an explicit
// API base URL so tests can inject an httptest server. The
// repository is taken from DOC_REPO (owner/name) or the default
// repository.
func runUpdateWithBase(args []string, apiBase string, stdout, stderr io.Writer) int {
	checkOnly := false
	for _, arg := range args {
		switch {
		case arg == "-h" || arg == "--help":
			printUpdateUsage(stdout)
			return exitOK
		case arg == "--check":
			checkOnly = true
		case strings.HasPrefix(arg, "-"):
			fmt.Fprintf(stderr, "doc update: unknown flag %q\n", arg)
			return exitUsage
		default:
			fmt.Fprintf(stderr, "doc update: unexpected argument %q\n", arg)
			return exitUsage
		}
	}
	if checkOnly {
		return runCheckWithBase(nil, apiBase, stdout, stderr)
	}

	repo, err := resolveRepo()
	if err != nil {
		fmt.Fprintf(stderr, "doc update: %v\n", err)
		return exitUsage
	}
	release, err := fetchRelease(apiBase, repo)
	if err != nil {
		fmt.Fprintf(stderr, "doc update: %v\n", err)
		return exitUsage
	}
	remote := release.TagName
	local, err := parseSemver(Version)
	if err != nil {
		fmt.Fprintf(stderr, "doc update: invalid local version %q: %v\n", Version, err)
		return exitUsage
	}
	remoteVersion, err := parseSemver(remote)
	if err != nil {
		fmt.Fprintf(stderr, "doc update: invalid remote version %q: %v\n", remote, err)
		return exitUsage
	}

	fmt.Fprintf(stdout, "local: %s\nremote: %s\n", Version, remote)
	switch cmp := compareSemver(local, remoteVersion); {
	case cmp == 0:
		fmt.Fprintln(stdout, "up to date")
		return exitOK
	case cmp > 0:
		fmt.Fprintln(stdout, "local is newer")
		return exitOK
	}
	fmt.Fprintln(stdout, "update available")

	assetName := fmt.Sprintf("doc_%s_%s_%s", remote, runtime.GOOS, runtime.GOARCH)
	asset, ok := findReleaseAsset(release, assetName)
	if !ok || asset.BrowserDownloadURL == "" {
		fmt.Fprintf(stderr, "doc update: asset %q not found in latest release\n", assetName)
		return exitUsage
	}
	checksumsAsset, ok := findReleaseAsset(release, "checksums.txt")
	if !ok || checksumsAsset.BrowserDownloadURL == "" {
		fmt.Fprintln(stderr, "doc update: checksums.txt not found in latest release")
		return exitUsage
	}
	checksums, err := downloadURL(checksumsAsset.BrowserDownloadURL)
	if err != nil {
		fmt.Fprintf(stderr, "doc update: %v\n", err)
		return exitWrite
	}
	expected, err := checksumFor(checksums, assetName)
	if err != nil {
		fmt.Fprintf(stderr, "doc update: %v\n", err)
		return exitWrite
	}
	data, err := downloadURL(asset.BrowserDownloadURL)
	if err != nil {
		fmt.Fprintf(stderr, "doc update: %v\n", err)
		return exitWrite
	}
	sum := sha256.Sum256(data)
	if actual := hex.EncodeToString(sum[:]); !strings.EqualFold(actual, expected) {
		fmt.Fprintf(stderr, "doc update: checksum mismatch for %s: expected %s, got %s\n", assetName, expected, actual)
		return exitWrite
	}

	installDir, err := resolveInstallDir()
	if err != nil {
		fmt.Fprintf(stderr, "doc update: %v\n", err)
		return exitWrite
	}
	if err := installBinary(installDir, data, remote); err != nil {
		fmt.Fprintf(stderr, "doc update: %v\n", err)
		return exitWrite
	}
	fmt.Fprintf(stdout, "updated doc to %s\n", remote)
	return exitOK
}

func findReleaseAsset(release githubRelease, name string) (releaseAsset, bool) {
	for _, asset := range release.Assets {
		if asset.Name == name {
			return asset, true
		}
	}
	return releaseAsset{}, false
}

// downloadURL fetches url and returns its body.
func downloadURL(url string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("cannot download %s: %w", url, err)
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cannot download %s: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s failed: HTTP %s", url, resp.Status)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("cannot read download %s: %w", url, err)
	}
	return body, nil
}

// checksumFor returns the SHA-256 listed for filename in
// checksums.txt content, in `<sha256>  <filename>` format.
func checksumFor(checksums []byte, filename string) (string, error) {
	for _, line := range strings.Split(string(checksums), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[1] == filename {
			return fields[0], nil
		}
	}
	return "", fmt.Errorf("no checksum entry for %q in checksums.txt", filename)
}

// resolveInstallDir returns DOC_INSTALL_DIR, or
// $HOME/.local/bin derived from os.UserHomeDir().
func resolveInstallDir() (string, error) {
	if dir := os.Getenv("DOC_INSTALL_DIR"); dir != "" {
		return dir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("cannot determine install directory: %w", err)
	}
	return filepath.Join(home, ".local", "bin"), nil
}

// installBinary backs up any existing binary in installDir, writes
// data to a temp file in the same directory, chmods it +x and
// renames it over <installDir>/doc, then verifies the installed
// binary reports remote. On any failure after the rename it
// restores the backup (or removes the new binary when there was
// none) and returns an error.
func installBinary(installDir string, data []byte, remote string) error {
	if err := os.MkdirAll(installDir, 0o755); err != nil {
		return fmt.Errorf("cannot create install directory %s: %w", installDir, err)
	}
	target := filepath.Join(installDir, "doc")
	backupPath := target + ".bak"
	hadBackup := false
	if _, err := os.Stat(target); err == nil {
		if err := copyFile(target, backupPath, 0o755); err != nil {
			return fmt.Errorf("cannot back up current binary: %w", err)
		}
		hadBackup = true
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("cannot inspect current binary: %w", err)
	}

	tmp, err := os.CreateTemp(installDir, ".doc-*")
	if err != nil {
		os.Remove(backupPath)
		return fmt.Errorf("cannot create temporary binary: %w", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		os.Remove(backupPath)
		return fmt.Errorf("cannot write temporary binary: %w", err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		os.Remove(backupPath)
		return fmt.Errorf("cannot write temporary binary: %w", err)
	}
	if err := os.Chmod(tmpName, 0o755); err != nil {
		os.Remove(tmpName)
		os.Remove(backupPath)
		return fmt.Errorf("cannot make temporary binary executable: %w", err)
	}
	if err := os.Rename(tmpName, target); err != nil {
		os.Remove(tmpName)
		restoreBackup(target, backupPath, hadBackup)
		return fmt.Errorf("cannot install new binary: %w", err)
	}
	if err := verifyInstalledBinary(target, remote); err != nil {
		restoreBackup(target, backupPath, hadBackup)
		return fmt.Errorf("installed binary verification failed: %w; restored previous version", err)
	}
	if hadBackup {
		os.Remove(backupPath)
	}
	return nil
}

func copyFile(src, dst string, perm os.FileMode) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, perm)
}

// restoreBackup replaces target with the backup at backupPath, or
// removes target when there was no previous binary.
func restoreBackup(target, backupPath string, hadBackup bool) {
	if !hadBackup {
		os.Remove(target)
		return
	}
	// Renaming the backup over the target restores the previous
	// binary atomically.
	if err := os.Rename(backupPath, target); err != nil {
		// Fall back to copying the backup contents.
		if copyErr := copyFile(backupPath, target, 0o755); copyErr == nil {
			os.Remove(backupPath)
		}
	}
}

// verifyInstalledBinary runs the installed binary with --version
// and checks its output is `doc <remote>`.
func verifyInstalledBinary(target, remote string) error {
	out, err := exec.Command(target, "--version").Output()
	if err != nil {
		return fmt.Errorf("cannot run installed binary: %w", err)
	}
	if got := strings.TrimSpace(string(out)); got != "doc "+remote {
		return fmt.Errorf("installed binary reports %q, want %q", got, "doc "+remote)
	}
	return nil
}

func printUpdateUsage(w io.Writer) {
	fmt.Fprintf(w, `Usage: doc update [--check]

Download the latest release from GitHub, verify its SHA-256
against checksums.txt, and install it as doc in
${DOC_INSTALL_DIR:-$HOME/.local/bin}. If the compiled version
is already the latest or newer, prints the status and exits 0
without downloading.

--check only reports whether an update is available, like
doc check, and downloads nothing. Exit 0 on success or when
already up to date; exit 2 on usage, network or parse errors
fetching the latest release, or when the asset or
checksums.txt is missing; exit 4 on download, checksum,
installation or verification failures.

The repository defaults to %s; override it with
DOC_REPO=owner/name.
`, defaultRepo)
}
