package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultAPIBase = "https://api.github.com"
	defaultRepo    = "CarlosChiva/documents-cli"
)

// semver is a major.minor.patch version.
type semver struct {
	major, minor, patch int
}

// parseSemver parses a major.minor.patch version, allowing a
// leading "v" (as in GitHub release tags).
func parseSemver(s string) (semver, error) {
	original := s
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return semver{}, fmt.Errorf("invalid version %q: want major.minor.patch", original)
	}
	var v semver
	for i, part := range parts {
		if part == "" {
			return semver{}, fmt.Errorf("invalid version %q: want major.minor.patch", original)
		}
		for _, r := range part {
			if r < '0' || r > '9' {
				return semver{}, fmt.Errorf("invalid version %q: want major.minor.patch", original)
			}
		}
		n, err := strconv.Atoi(part)
		if err != nil {
			return semver{}, fmt.Errorf("invalid version %q: want major.minor.patch", original)
		}
		switch i {
		case 0:
			v.major = n
		case 1:
			v.minor = n
		case 2:
			v.patch = n
		}
	}
	return v, nil
}

// compareSemver returns -1, 0 or 1 as a is less than, equal to or
// greater than b.
func compareSemver(a, b semver) int {
	switch {
	case a.major != b.major:
		if a.major < b.major {
			return -1
		}
		return 1
	case a.minor != b.minor:
		if a.minor < b.minor {
			return -1
		}
		return 1
	case a.patch != b.patch:
		if a.patch < b.patch {
			return -1
		}
		return 1
	default:
		return 0
	}
}

// releaseAsset is one asset of a GitHub release.
type releaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

// githubRelease is the subset of a GitHub release JSON that
// check/update need. TagName is normalized with any leading "v"
// stripped.
type githubRelease struct {
	TagName string         `json:"tag_name"`
	Assets  []releaseAsset `json:"assets"`
}

// fetchRelease fetches GET {apiBase}/repos/{owner}/{repo}/releases/latest
// and parses the release JSON. It returns an error on network
// failures, non-200 responses (including 404 when there is no
// release yet), and invalid JSON.
func fetchRelease(apiBase, repo string) (githubRelease, error) {
	if strings.TrimSpace(apiBase) == "" {
		return githubRelease{}, fmt.Errorf("empty API base URL")
	}
	parts := strings.Split(repo, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return githubRelease{}, fmt.Errorf("invalid repository %q: want owner/name", repo)
	}
	url := strings.TrimRight(apiBase, "/") + "/repos/" + repo + "/releases/latest"
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return githubRelease{}, fmt.Errorf("cannot fetch latest release from %s: %w", url, err)
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return githubRelease{}, fmt.Errorf("cannot fetch latest release from %s: %w", url, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return githubRelease{}, fmt.Errorf("cannot read latest release response: %w", err)
	}
	if resp.StatusCode == http.StatusNotFound {
		return githubRelease{}, fmt.Errorf("no release yet for %s (HTTP 404)", repo)
	}
	if resp.StatusCode != http.StatusOK {
		return githubRelease{}, fmt.Errorf("latest release request failed: HTTP %s", resp.Status)
	}
	var release githubRelease
	if err := json.Unmarshal(body, &release); err != nil {
		return githubRelease{}, fmt.Errorf("invalid release JSON: %w", err)
	}
	release.TagName = strings.TrimPrefix(release.TagName, "v")
	if release.TagName == "" {
		return githubRelease{}, fmt.Errorf("release JSON has no tag_name")
	}
	return release, nil
}

// fetchLatestRelease fetches the latest release and returns its
// tag with a leading "v" stripped.
func fetchLatestRelease(apiBase, repo string) (string, error) {
	release, err := fetchRelease(apiBase, repo)
	if err != nil {
		return "", err
	}
	return release.TagName, nil
}

// resolveRepo returns the repository to query, from DOC_REPO
// (owner/name) or the default repository.
func resolveRepo() (string, error) {
	repo := os.Getenv("DOC_REPO")
	if repo == "" {
		repo = defaultRepo
	}
	if parts := strings.Split(repo, "/"); len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", fmt.Errorf("invalid DOC_REPO %q: want owner/name", repo)
	}
	return repo, nil
}

// runCheck implements `doc check` against the default GitHub API
// base, with the repository taken from DOC_REPO (owner/name) or
// the default repository.
func runCheck(args []string, stdout, stderr io.Writer) int {
	return runCheckWithBase(args, defaultAPIBase, stdout, stderr)
}

// runCheckWithBase implements `doc check` against an explicit API
// base URL so tests can inject an httptest server. The repository
// is taken from DOC_REPO (owner/name) or the default repository.
func runCheckWithBase(args []string, apiBase string, stdout, stderr io.Writer) int {
	for _, arg := range args {
		switch {
		case arg == "-h" || arg == "--help":
			printCheckUsage(stdout)
			return exitOK
		case strings.HasPrefix(arg, "-"):
			fmt.Fprintf(stderr, "doc check: unknown flag %q\n", arg)
			return exitUsage
		default:
			fmt.Fprintf(stderr, "doc check: unexpected argument %q\n", arg)
			return exitUsage
		}
	}

	repo, err := resolveRepo()
	if err != nil {
		fmt.Fprintf(stderr, "doc check: %v\n", err)
		return exitUsage
	}

	remote, err := fetchLatestRelease(apiBase, repo)
	if err != nil {
		fmt.Fprintf(stderr, "doc check: %v\n", err)
		return exitUsage
	}
	local, err := parseSemver(Version)
	if err != nil {
		fmt.Fprintf(stderr, "doc check: invalid local version %q: %v\n", Version, err)
		return exitUsage
	}
	remoteVersion, err := parseSemver(remote)
	if err != nil {
		fmt.Fprintf(stderr, "doc check: invalid remote version %q: %v\n", remote, err)
		return exitUsage
	}

	fmt.Fprintf(stdout, "local: %s\nremote: %s\n", Version, remote)
	switch {
	case compareSemver(local, remoteVersion) < 0:
		fmt.Fprintln(stdout, "update available")
	case compareSemver(local, remoteVersion) > 0:
		fmt.Fprintln(stdout, "local is newer")
	default:
		fmt.Fprintln(stdout, "up to date")
	}
	return exitOK
}

func printCheckUsage(w io.Writer) {
	fmt.Fprintf(w, `Usage: doc check

Check whether a newer release is available on GitHub by
comparing the compiled version against the latest release.
Prints the local and remote versions and whether an update is
available, the versions are equal, or the local version is
newer. Exit 0 in all three cases; exit 2 on network errors,
invalid responses, or when no release exists yet.

The repository defaults to %s; override it with
DOC_REPO=owner/name.
`, defaultRepo)
}
