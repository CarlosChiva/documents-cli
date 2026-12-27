package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"

	"documents-cli/internal/markdown"
	"documents-cli/internal/write"
)

// runLink dispatches `link add`.
func runLink(args []string, preRoot string, hasPre bool, cwd string, stdin io.Reader, stdout, stderr io.Writer) int {
	rest, help, ok := stripRootAndHelp("link add", args, stdout)
	if help {
		return exitOK
	}
	if !ok {
		fmt.Fprintln(stderr, "doc link: --root requires a value")
		return exitUsage
	}
	if len(rest) == 0 || rest[0] != "add" {
		fmt.Fprintln(stderr, "doc link: expected subcommand `add`")
		printWriteUsage("link add", stderr)
		return exitUsage
	}
	return runLinkAdd(rest[1:], args, preRoot, hasPre, cwd, stdin, stdout, stderr)
}

// runLinkAdd implements `doc link add <file> --target ...`.
// As with the section handlers, rootArgs is the original argument
// list (including any after-subcommand --root) for root
// resolution only; args is root-stripped for parsing.
func runLinkAdd(args []string, rootArgs []string, preRoot string, hasPre bool, cwd string, stdin io.Reader, stdout, stderr io.Writer) int {
	var target, alias, heading, position string
	var hasTarget, hasHeading bool
	embed, createTarget, dryRun := false, false, false
	rest := args
	var ok bool
	if target, hasTarget, rest, ok = extractStringFlag(rest, "target"); !ok {
		fmt.Fprintln(stderr, "doc link add: --target requires a non-empty value")
		return exitUsage
	}
	if !hasTarget {
		fmt.Fprintln(stderr, "doc link add: --target is required")
		return exitUsage
	}
	// Reject targets that escape the root before touching any
	// file: --create-target must never write outside the root,
	// and the source file must stay unmodified.
	if linkTargetEscapesRoot(target) {
		fmt.Fprintf(stderr, "doc link add: target %q escapes the root\n", target)
		return exitUsage
	}
	if alias, _, rest, ok = extractStringFlag(rest, "alias"); !ok {
		fmt.Fprintln(stderr, "doc link add: --alias requires a value")
		return exitUsage
	}
	if heading, hasHeading, rest, ok = extractStringFlag(rest, "heading"); !ok {
		fmt.Fprintln(stderr, "doc link add: --heading requires a non-empty value")
		return exitUsage
	}
	if position, _, rest, ok = extractStringFlag(rest, "position"); !ok {
		fmt.Fprintln(stderr, "doc link add: --position requires a value")
		return exitUsage
	}
	if embed, rest, ok = parseBoolFlag(rest, "embed"); !ok {
		fmt.Fprintln(stderr, "doc link add: --embed takes true or false")
		return exitUsage
	}
	if createTarget, rest, ok = parseBoolFlag(rest, "create-target"); !ok {
		fmt.Fprintln(stderr, "doc link add: --create-target takes true or false")
		return exitUsage
	}
	if dryRun, rest, ok = parseBoolFlag(rest, "dry-run"); !ok {
		fmt.Fprintln(stderr, "doc link add: --dry-run takes true or false")
		return exitUsage
	}
	if position == "" {
		position = "end"
	}
	if position != "start" && position != "end" {
		fmt.Fprintln(stderr, "doc link add: --position must be start or end")
		return exitUsage
	}
	if len(rest) != 1 || strings.HasPrefix(rest[0], "-") {
		fmt.Fprintln(stderr, "doc link add: expected exactly one <file> argument")
		return exitUsage
	}
	display, ok := normalizeDisplayPath(rest[0])
	if !ok {
		fmt.Fprintf(stderr, "doc link add: invalid file argument %q\n", rest[0])
		return exitUsage
	}
	rootPath, code := resolveWriteRoot("link add", cwd, preRoot, hasPre, rootArgs, dryRun, stderr)
	if code != exitOK {
		return code
	}
	full := writePathInRoot(rootPath, display)
	original, code := loadExistingForWrite("link add", rootPath, display, full, stderr)
	if code != exitOK {
		return code
	}
	doc := markdown.ParseBytes(original)
	lines := append([]string(nil), doc.Lines...)
	insertAt := len(lines)
	if hasHeading {
		section, err := doc.FindSection(heading, markdown.SelectorOptions{})
		if err != nil {
			if errors.Is(err, markdown.ErrAmbiguous) {
				fmt.Fprintf(stderr, "doc link add: %v\n", err)
				return exitAmbiguous
			}
			fmt.Fprintf(stderr, "doc link add: %v\n", err)
			return exitUsage
		}
		if position == "start" {
			insertAt = section.Start + 1
		} else {
			insertAt = section.End
		}
	} else if position == "start" {
		insertAt = doc.BodyStart()
	}
	linkText := buildLinkText(target, alias, embed)
	lines = insertLinesAt(lines, insertAt, []string{linkText}, "", false)
	// Resolve against the current tree (before any creation).
	files, _ := walkMarkdownFiles(rootPath)
	_, status := resolveLinkTarget(target, display, files)
	shouldCreate := createTarget && !dryRun && status == "broken"
	if status != "resolved" {
		fmt.Fprintf(stderr, "doc link add: warning: target %q does not resolve (%s)\n", target, status)
	}
	if code := applyWrite("link add", display, full, original, joinLinesPreserving(original, lines), true, dryRun, stdout, stderr); code != exitOK {
		return code
	}
	if shouldCreate {
		return createTargetNote(rootPath, target, files, stderr)
	}
	return exitOK
}

// buildLinkText renders [[target]] / ![[target]] with an alias
// when one is given and the target does not already carry one.
func buildLinkText(target, alias string, embed bool) string {
	text := target
	if alias != "" && !strings.Contains(text, "|") {
		text += "|" + alias
	}
	if embed {
		return "![[" + text + "]]"
	}
	return "[[" + text + "]]"
}

// linkTargetEscapesRoot reports whether the path part of a link
// target (before any #heading or |alias) is absolute or cleans
// to a path starting with "..".
func linkTargetEscapesRoot(target string) bool {
	p := target
	if idx := strings.IndexAny(p, "#|"); idx >= 0 {
		p = p[:idx]
	}
	p = strings.TrimSpace(p)
	if strings.HasPrefix(p, "/") {
		return true
	}
	cleaned := path.Clean(p)
	return cleaned == ".." || strings.HasPrefix(cleaned, "../")
}

// createTargetNote creates the note for a broken, unambiguous
// target at its root-relative location with a single heading.
func createTargetNote(rootPath, target string, files []string, stderr io.Writer) int {
	if linkTargetEscapesRoot(target) {
		fmt.Fprintf(stderr, "doc link add: target %q escapes the root\n", target)
		return exitUsage
	}
	candidate, ok := normalizeLinkPath(target)
	if !ok {
		fmt.Fprintf(stderr, "doc link add: cannot create target %q\n", target)
		return exitWrite
	}
	if candidate == ".." || strings.HasPrefix(candidate, "../") {
		fmt.Fprintf(stderr, "doc link add: target %q escapes the root\n", target)
		return exitUsage
	}
	// Unambiguity is guaranteed by the broken status (no root,
	// relative or basename match), but re-check basename
	// uniqueness defensively.
	var basenameMatches int
	for _, f := range files {
		if strings.EqualFold(path.Base(f), path.Base(candidate)) {
			basenameMatches++
		}
	}
	if basenameMatches > 0 {
		fmt.Fprintf(stderr, "doc link add: target %q is ambiguous; not creating\n", target)
		return exitOK
	}
	full := writePathInRoot(rootPath, candidate)
	if _, err := os.Lstat(full); err == nil {
		return exitOK // appeared meanwhile; do not clobber
	}
	title := strings.TrimSuffix(path.Base(candidate), path.Ext(candidate))
	content := joinLines([]string{"# " + title})
	if err := writeVerifiedCreate(full, content); err != nil {
		fmt.Fprintf(stderr, "doc link add: cannot create target %s: %v\n", candidate, err)
		return exitWrite
	}
	return exitOK
}

func writeVerifiedCreate(full string, content []byte) error {
	return write.WriteVerified(full, content, nil, false)
}
