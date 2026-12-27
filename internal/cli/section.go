package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"documents-cli/internal/markdown"
)

// runSection dispatches `section add` and plain `section`.
func runSection(args []string, preRoot string, hasPre bool, cwd string, stdin io.Reader, stdout, stderr io.Writer) int {
	rest, help, ok := stripRootAndHelp("section", args, stdout)
	if help {
		return exitOK
	}
	if !ok {
		fmt.Fprintln(stderr, "doc section: --root requires a value")
		return exitUsage
	}
	if len(rest) > 0 && rest[0] == "add" {
		return runSectionAdd(rest[1:], args, preRoot, hasPre, cwd, stdin, stdout, stderr)
	}
	return runSectionEdit(rest, args, preRoot, hasPre, cwd, stdin, stdout, stderr)
}

// runSectionEdit implements `section <file> --heading ... --mode ...`.
// args holds the root-stripped arguments for parsing; rootArgs is
// the original argument list (including any after-subcommand
// --root) used only for root resolution.
func runSectionEdit(args []string, rootArgs []string, preRoot string, hasPre bool, cwd string, stdin io.Reader, stdout, stderr io.Writer) int {
	var heading string
	var hasHeading bool
	var mode string
	level, occurrence := 0, 0
	caseSensitive, dryRun := false, false
	body, hasBody, bodyDry, rest, ok := parseBodyFlags(args, stdin, stderr)
	if !ok {
		return exitUsage
	}
	dryRun = bodyDry
	if heading, hasHeading, rest, ok = extractStringFlag(rest, "heading"); !ok {
		fmt.Fprintln(stderr, "doc section: --heading requires a non-empty value")
		return exitUsage
	}
	if mode, _, rest, ok = extractStringFlag(rest, "mode"); !ok {
		fmt.Fprintln(stderr, "doc section: --mode requires a value")
		return exitUsage
	}
	if level, _, rest, ok = parseIntFlag(rest, "level", 1, 6); !ok {
		fmt.Fprintln(stderr, "doc section: --level must be an integer 1-6")
		return exitUsage
	}
	if occurrence, _, rest, ok = parseIntFlag(rest, "occurrence", 1, 0); !ok {
		fmt.Fprintln(stderr, "doc section: --occurrence must be a positive integer")
		return exitUsage
	}
	if caseSensitive, rest, ok = parseBoolFlag(rest, "case-sensitive"); !ok {
		fmt.Fprintln(stderr, "doc section: --case-sensitive takes true or false")
		return exitUsage
	}
	if len(rest) != 1 || strings.HasPrefix(rest[0], "-") {
		fmt.Fprintln(stderr, "doc section: expected exactly one <file> argument")
		return exitUsage
	}
	if !hasHeading {
		fmt.Fprintln(stderr, "doc section: --heading is required")
		return exitUsage
	}
	if mode != "replace" && mode != "append" && mode != "delete" {
		fmt.Fprintln(stderr, "doc section: --mode must be replace, append or delete")
		return exitUsage
	}
	if (mode == "replace" || mode == "append") && !hasBody {
		fmt.Fprintln(stderr, "doc section: --body, --body-file or stdin is required for replace/append")
		return exitUsage
	}
	if mode == "delete" && hasBody {
		fmt.Fprintln(stderr, "doc section: --body is not valid with --mode delete")
		return exitUsage
	}
	display, ok := normalizeDisplayPath(rest[0])
	if !ok {
		fmt.Fprintf(stderr, "doc section: invalid file argument %q\n", rest[0])
		return exitUsage
	}
	rootPath, code := resolveWriteRoot("section", cwd, preRoot, hasPre, rootArgs, dryRun, stderr)
	if code != exitOK {
		return code
	}
	full := writePathInRoot(rootPath, display)
	original, code := loadExistingForWrite("section", rootPath, display, full, stderr)
	if code != exitOK {
		return code
	}
	doc := markdown.ParseBytes(original)
	section, err := doc.FindSection(heading, markdown.SelectorOptions{Level: level, Occurrence: occurrence, CaseSensitive: caseSensitive})
	if err != nil {
		if errors.Is(err, markdown.ErrAmbiguous) {
			fmt.Fprintf(stderr, "doc section: %v\n", err)
			return exitAmbiguous
		}
		fmt.Fprintf(stderr, "doc section: %v\n", err)
		return exitUsage
	}
	lines := append([]string(nil), doc.Lines...)
	var newLines []string
	switch mode {
	case "replace":
		newLines = append(lines[:section.Start+1], splitBodyLines(body)...)
		newLines = append(newLines, lines[section.End:]...)
	case "append":
		newLines = appendSectionBody(lines, section, body)
	case "delete":
		newLines = append(lines[:section.Start], lines[section.End:]...)
	}
	return applyWrite("section", display, full, original, joinLinesPreserving(original, newLines), true, dryRun, stdout, stderr)
}

// appendSectionBody appends body at the end of section, adding
// one blank separator line when the existing body is non-empty.
func appendSectionBody(lines []string, section markdown.Section, body string) []string {
	existing := trimTrailingBlankLines(append([]string(nil), lines[section.Start+1:section.End]...))
	added := trimTrailingBlankLines(splitBodyLines(body))
	var middle []string
	middle = append(middle, existing...)
	if len(existing) > 0 && len(added) > 0 {
		middle = append(middle, "")
	}
	middle = append(middle, added...)
	out := append([]string(nil), lines[:section.Start+1]...)
	out = append(out, middle...)
	out = append(out, lines[section.End:]...)
	return out
}

// runSectionAdd implements `section add <file> --heading <text> ...`.
// As with runSectionEdit, rootArgs is the original argument list
// for root resolution only.
func runSectionAdd(args []string, rootArgs []string, preRoot string, hasPre bool, cwd string, stdin io.Reader, stdout, stderr io.Writer) int {
	var heading string
	var hasHeading bool
	var parent string
	var hasParent bool
	var position string
	level := 0
	createParents, dryRun := false, false
	body, hasBody, bodyDry, rest, ok := parseBodyFlags(args, stdin, stderr)
	if !ok {
		return exitUsage
	}
	dryRun = bodyDry
	if heading, hasHeading, rest, ok = extractStringFlag(rest, "heading"); !ok {
		fmt.Fprintln(stderr, "doc section add: --heading requires a non-empty value")
		return exitUsage
	}
	if parent, hasParent, rest, ok = extractStringFlag(rest, "parent"); !ok {
		fmt.Fprintln(stderr, "doc section add: --parent requires a non-empty value")
		return exitUsage
	}
	if position, _, rest, ok = extractStringFlag(rest, "position"); !ok {
		fmt.Fprintln(stderr, "doc section add: --position requires a value")
		return exitUsage
	}
	if level, _, rest, ok = parseIntFlag(rest, "level", 1, 6); !ok {
		fmt.Fprintln(stderr, "doc section add: --level must be an integer 1-6")
		return exitUsage
	}
	if createParents, rest, ok = parseBoolFlag(rest, "create-parents"); !ok {
		fmt.Fprintln(stderr, "doc section add: --create-parents takes true or false")
		return exitUsage
	}
	if len(rest) != 1 || strings.HasPrefix(rest[0], "-") {
		fmt.Fprintln(stderr, "doc section add: expected exactly one <file> argument")
		return exitUsage
	}
	if !hasHeading {
		fmt.Fprintln(stderr, "doc section add: --heading is required")
		return exitUsage
	}
	if position == "" {
		position = "end"
	}
	if position != "before" && position != "after" && position != "end" {
		fmt.Fprintln(stderr, "doc section add: --position must be before, after or end")
		return exitUsage
	}
	if (position == "before" || position == "after") && !hasParent {
		fmt.Fprintf(stderr, "doc section add: --position %s requires --parent\n", position)
		return exitUsage
	}
	display, ok := normalizeDisplayPath(rest[0])
	if !ok {
		fmt.Fprintf(stderr, "doc section add: invalid file argument %q\n", rest[0])
		return exitUsage
	}
	rootPath, code := resolveWriteRoot("section add", cwd, preRoot, hasPre, rootArgs, dryRun, stderr)
	if code != exitOK {
		return code
	}
	full := writePathInRoot(rootPath, display)
	original, code := loadExistingForWrite("section add", rootPath, display, full, stderr)
	if code != exitOK {
		return code
	}
	doc := markdown.ParseBytes(original)
	lines := append([]string(nil), doc.Lines...)
	if hasParent {
		newLines, writeCode := insertWithParent(lines, parent, heading, level, position, hasBody, body, createParents, stderr)
		if writeCode != exitOK {
			return writeCode
		}
		lines = newLines
	} else {
		if level == 0 {
			level = 2
		}
		insertAt := len(lines)
		lines = insertLinesAt(lines, insertAt, headingLine(level, heading), body, hasBody)
	}
	return applyWrite("section add", display, full, original, joinLinesPreserving(original, lines), true, dryRun, stdout, stderr)
}

func headingLine(level int, text string) []string {
	return []string{strings.Repeat("#", level) + " " + strings.TrimSpace(text)}
}

func insertLinesAt(lines []string, idx int, heading []string, body string, hasBody bool) []string {
	var addition []string
	addition = append(addition, heading...)
	if hasBody {
		addition = append(addition, splitBodyLines(body)...)
	}
	out := append([]string(nil), lines[:idx]...)
	out = append(out, addition...)
	out = append(out, lines[idx:]...)
	return out
}

// insertWithParent inserts the new heading relative to parent.
// It returns the new lines or an exit code to propagate (0 on
// success). Parent creation walks the selector chain, creating
// missing prefixes at the end of the last existing ancestor.
func insertWithParent(lines []string, parent string, heading string, level int, position string, hasBody bool, body string, createParents bool, stderr io.Writer) ([]string, int) {
	segments := splitSelectorSegments(parent)
	if segments == nil {
		fmt.Fprintf(stderr, "doc section add: invalid --parent selector %q\n", parent)
		return nil, exitUsage
	}
	for attempt := 0; attempt < len(segments)+1; attempt++ {
		doc := markdown.ParseBytes(joinLines(lines))
		section, err := doc.FindSection(strings.Join(segments, "/"), markdown.SelectorOptions{})
		if err == nil {
			effectiveLevel := level
			if effectiveLevel == 0 {
				effectiveLevel = section.Heading.Level + 1
				if effectiveLevel > 6 {
					fmt.Fprintln(stderr, "doc section add: parent is at level 6; --level is required")
					return nil, exitUsage
				}
			}
			idx := section.End
			switch position {
			case "before":
				idx = section.Start
			case "after":
				idx = section.Start + 1
			}
			return insertLinesAt(lines, idx, headingLine(effectiveLevel, heading), body, hasBody), 0
		}
		if errors.Is(err, markdown.ErrAmbiguous) {
			fmt.Fprintf(stderr, "doc section add: %v\n", err)
			return nil, exitAmbiguous
		}
		if !createParents {
			fmt.Fprintf(stderr, "doc section add: %v\n", err)
			return nil, exitUsage
		}
		// Create the longest missing prefix: find the deepest
		// existing prefix, create the next segment at its end.
		created := false
		for prefixLen := len(segments) - 1; prefixLen >= 0; prefixLen-- {
			var ancestor *markdown.Section
			if prefixLen > 0 {
				ancestorDoc := markdown.ParseBytes(joinLines(lines))
				if s, aerr := ancestorDoc.FindSection(strings.Join(segments[:prefixLen], "/"), markdown.SelectorOptions{}); aerr == nil {
					ancestor = &s
				} else if errors.Is(aerr, markdown.ErrAmbiguous) {
					fmt.Fprintf(stderr, "doc section add: %v\n", aerr)
					return nil, exitAmbiguous
				} else {
					continue // this prefix is missing; try shorter
				}
			}
			newLevel := 1
			insertAt := len(lines)
			if ancestor != nil {
				newLevel = ancestor.Heading.Level + 1
				insertAt = ancestor.End
			}
			if newLevel > 6 {
				fmt.Fprintln(stderr, "doc section add: parent chain exceeds level 6")
				return nil, exitUsage
			}
			lines = insertLinesAt(lines, insertAt, headingLine(newLevel, segments[prefixLen]), "", false)
			created = true
			break
		}
		if !created {
			fmt.Fprintf(stderr, "doc section add: cannot create parent chain %q\n", parent)
			return nil, exitUsage
		}
		// Loop to retry resolving the full parent.
	}
	fmt.Fprintf(stderr, "doc section add: cannot create parent chain %q\n", parent)
	return nil, exitUsage
}

func splitSelectorSegments(selector string) []string {
	parts := strings.Split(selector, "/")
	for i, part := range parts {
		parts[i] = strings.TrimSpace(part)
		if parts[i] == "" {
			return nil
		}
	}
	return parts
}
