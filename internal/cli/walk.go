package cli

import (
	"io/fs"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// walkMarkdownFiles returns the root-relative (slash) paths of
// every *.md file under root (extension case-insensitive) in
// deterministic lexicographic order. Hidden directories are
// skipped and symlinks are never followed or listed.
func walkMarkdownFiles(root string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if !strings.EqualFold(filepath.Ext(d.Name()), ".md") {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

// matchPathGlob reports whether slash path matches pattern,
// where * matches within a single segment and ** matches any
// number of segments (including zero).
func matchPathGlob(pattern, p string) bool {
	return matchSegments(strings.Split(pattern, "/"), strings.Split(p, "/"))
}

func matchSegments(pat, segs []string) bool {
	if len(pat) == 0 {
		return len(segs) == 0
	}
	if pat[0] == "**" {
		for skip := 0; skip <= len(segs); skip++ {
			if matchSegments(pat[1:], segs[skip:]) {
				return true
			}
		}
		return false
	}
	if len(segs) == 0 {
		return false
	}
	matched, err := path.Match(pat[0], segs[0])
	if err != nil || !matched {
		return false
	}
	return matchSegments(pat[1:], segs[1:])
}

// validatePathGlob reports whether pattern is a usable glob.
func validatePathGlob(pattern string) bool {
	for _, seg := range strings.Split(pattern, "/") {
		if seg == "**" {
			continue
		}
		if _, err := path.Match(seg, ""); err != nil {
			return false
		}
	}
	return true
}
