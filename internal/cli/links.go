package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"documents-cli/internal/markdown"
)

// linkEntry is one output row for `links`.
type linkEntry struct {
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

type linksOptions struct {
	direction  string
	typ        string
	heading    string
	hasHeading bool
	format     string
}

// runLinks implements `doc links <file> [...]`.
func runLinks(args []string, preRoot string, hasPre bool, cwd string, stdout, stderr io.Writer) int {
	opts := linksOptions{direction: "out", typ: "all", format: "lines"}
	parse := func(rest []string, _ io.Writer, stderr io.Writer) (string, bool) {
		var remaining []string
		var ok bool
		if opts.heading, opts.hasHeading, remaining, ok = extractStringFlag(rest, "heading"); !ok {
			fmt.Fprintln(stderr, "doc links: --heading requires a non-empty value")
			return "", false
		}
		if dir, present, rest, ok2 := extractStringFlag(remaining, "direction"); !ok2 {
			fmt.Fprintln(stderr, "doc links: --direction requires a value")
			return "", false
		} else {
			if present {
				opts.direction = dir
			}
			remaining = rest
		}
		if typ, present, rest, ok2 := extractStringFlag(remaining, "type"); !ok2 {
			fmt.Fprintln(stderr, "doc links: --type requires a value")
			return "", false
		} else {
			if present {
				opts.typ = typ
			}
			remaining = rest
		}
		if opts.format, remaining, ok = parseFormatFlag(remaining, "lines"); !ok {
			fmt.Fprintln(stderr, "doc links: --format must be lines or json")
			return "", false
		}
		if opts.direction != "out" && opts.direction != "in" && opts.direction != "both" {
			fmt.Fprintln(stderr, "doc links: --direction must be out, in or both")
			return "", false
		}
		if opts.typ != "link" && opts.typ != "embed" && opts.typ != "all" {
			fmt.Fprintln(stderr, "doc links: --type must be link, embed or all")
			return "", false
		}
		return singlePositional("links", remaining, stderr)
	}
	doc, display, _, code := loadReadDocument("links", cwd, preRoot, hasPre, args, stdout, stderr, parse)
	if code != exitOK {
		return code
	}
	// loadReadDocument returns no root path; re-resolve it the
	// same way (it is a pure read, nothing is created).
	afterRoot, hasAfter, _, _ := parseRootFlags(args)
	effective, hasEffective := effectiveRoot(preRoot, hasPre, afterRoot, hasAfter)
	rootPath, rootCode := resolveReadRoot(cwd, effective, hasEffective, stderr)
	if rootCode != exitOK {
		return rootCode
	}
	files, err := walkMarkdownFiles(rootPath)
	if err != nil {
		fmt.Fprintf(stderr, "doc links: cannot scan root: %v\n", err)
		return exitUsage
	}
	if opts.hasHeading && opts.direction != "in" {
		// --heading restricts out links only; validate it here
		// so a bad selector is an error, not silent emptiness.
		if _, err := doc.FindSection(opts.heading, markdown.SelectorOptions{}); err != nil {
			if errors.Is(err, markdown.ErrAmbiguous) {
				fmt.Fprintf(stderr, "doc links: %v\n", err)
				return exitAmbiguous
			}
			fmt.Fprintf(stderr, "doc links: %v\n", err)
			return exitUsage
		}
	}
	var entries []linkEntry
	if opts.direction == "out" || opts.direction == "both" {
		entries = append(entries, outLinks(doc, display, files, &opts)...)
	}
	if opts.direction == "in" || opts.direction == "both" {
		in := inLinks(rootPath, files, display, &opts)
		if opts.direction == "both" {
			// Union: drop in entries already reported as out.
			seen := make(map[string]bool)
			for _, e := range entries {
				seen[fmt.Sprintf("%s\x00%d\x00%s", e.File, e.Line, e.Raw)] = true
			}
			for _, e := range in {
				if !seen[fmt.Sprintf("%s\x00%d\x00%s", e.File, e.Line, e.Raw)] {
					entries = append(entries, e)
				}
			}
		} else {
			entries = in
		}
	}
	if entries == nil {
		entries = []linkEntry{}
	}
	if opts.format == "json" {
		data, err := json.Marshal(entries)
		if err != nil {
			fmt.Fprintf(stderr, "doc links: cannot encode JSON: %v\n", err)
			return exitWrite
		}
		fmt.Fprintf(stdout, "%s\n", data)
		return exitOK
	}
	for _, e := range entries {
		fmt.Fprintf(stdout, "%s:%d:%s:%s:%s\n", e.File, e.Line, e.Status, e.Kind, e.Raw)
	}
	return exitOK
}

func outLinks(doc *markdown.Document, display string, files []string, opts *linksOptions) []linkEntry {
	var section *markdown.Section
	if opts.hasHeading {
		s, err := doc.FindSection(opts.heading, markdown.SelectorOptions{})
		if err != nil {
			return nil // already validated by runLinks
		}
		section = &s
	}
	var entries []linkEntry
	for _, link := range doc.Links() {
		if opts.typ != "all" && link.Kind != opts.typ {
			continue
		}
		if section != nil && (link.Line-1 < section.Start || link.Line-1 >= section.End) {
			continue
		}
		resolved, status := resolveLinkTarget(link.Target, display, files)
		entries = append(entries, linkEntry{
			File: display, Line: link.Line, Raw: link.Raw, Target: link.Target,
			Resolved: resolved, Status: status, Kind: link.Kind,
			Heading: link.Heading, Block: link.Block, Alias: link.Alias,
		})
	}
	return entries
}

func inLinks(rootPath string, files []string, wanted string, opts *linksOptions) []linkEntry {
	var entries []linkEntry
	for _, display := range files {
		if display == wanted {
			// Self-links still count as inbound; do not skip.
		}
		data, err := os.ReadFile(filepath.Join(rootPath, filepath.FromSlash(display)))
		if err != nil {
			continue
		}
		doc := markdown.ParseBytes(data)
		for _, link := range doc.Links() {
			if opts.typ != "all" && link.Kind != opts.typ {
				continue
			}
			resolved, status := resolveLinkTarget(link.Target, display, files)
			if status == "resolved" && resolved == wanted {
				entries = append(entries, linkEntry{
					File: display, Line: link.Line, Raw: link.Raw, Target: link.Target,
					Resolved: resolved, Status: status, Kind: link.Kind,
					Heading: link.Heading, Block: link.Block, Alias: link.Alias,
				})
			}
		}
	}
	return entries
}

// resolveLinkTarget resolves target for a link in sourceDisplay.
// Order: root-relative, relative to the source directory, then
// unique basename. It returns ("", "broken") or ("", "ambiguous")
// when resolution is not unique.
func resolveLinkTarget(target, sourceDisplay string, files []string) (resolved, status string) {
	target = strings.TrimSpace(target)
	if target == "" {
		return sourceDisplay, "resolved"
	}
	candidate, ok := normalizeLinkPath(target)
	if !ok {
		return "", "broken"
	}
	exists := make(map[string]bool, len(files))
	for _, f := range files {
		exists[f] = true
	}
	if exists[candidate] {
		return candidate, "resolved"
	}
	dir := path.Dir(sourceDisplay)
	if dir != "." {
		if rel := path.Join(dir, candidate); !strings.HasPrefix(rel, "../") && rel != ".." && exists[rel] {
			return rel, "resolved"
		}
	}
	var matches []string
	base := path.Base(candidate)
	for _, f := range files {
		if strings.EqualFold(path.Base(f), base) {
			matches = append(matches, f)
		}
	}
	switch len(matches) {
	case 1:
		return matches[0], "resolved"
	case 0:
		return "", "broken"
	default:
		return "", "ambiguous"
	}
}

// linkPathPart returns the path part of a link target: the
// text before any "#heading"/"#^block" or "|alias" suffix.
func linkPathPart(target string) string {
	if idx := strings.IndexAny(target, "#|"); idx >= 0 {
		return target[:idx]
	}
	return target
}

// normalizeLinkPath strips any "#heading"/"#^block" or "|alias"
// suffix (so resolution and creation never treat them as part
// of the file name), strips a leading "/", cleans the path and
// appends ".md" when there is no extension. It reports false
// for empty paths and non-.md extensions. ".." segments are
// kept: they only become meaningful (or invalid) when resolved
// relative to the source directory.
func normalizeLinkPath(target string) (string, bool) {
	p := path.Clean(strings.TrimPrefix(linkPathPart(target), "/"))
	if p == "." {
		return "", false
	}
	switch ext := path.Ext(p); {
	case ext == "":
		p += ".md"
	case !strings.EqualFold(ext, ".md"):
		return "", false
	}
	return p, true
}

func printLinksUsage(w io.Writer) {
	fmt.Fprintf(w, `Usage: doc links <file> [--direction out|in|both] [--type link|embed|all]
                       [--heading <selector>] [--format lines|json]

List links out of, or in to, <file>. Lines format:
source:line:status:kind:raw. JSON objects carry file, line, raw,
target, resolved, status, kind, heading, block and alias.
`)
}
