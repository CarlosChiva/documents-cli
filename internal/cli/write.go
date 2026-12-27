package cli

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"documents-cli/internal/markdown"
	"documents-cli/internal/root"
	"documents-cli/internal/write"
)

// resolveWriteRoot resolves the root for a write: like a read
// when dryRun (nothing is created), otherwise via the creation
// fallback and creating the root tree.
func resolveWriteRoot(cmd, cwd, preRoot string, hasPre bool, args []string, dryRun bool, stderr io.Writer) (string, int) {
	afterRoot, hasAfter, _, ok := parseRootFlags(args)
	if !ok {
		fmt.Fprintf(stderr, "doc %s: --root requires a value\n", cmd)
		return "", exitUsage
	}
	effective, hasEffective := effectiveRoot(preRoot, hasPre, afterRoot, hasAfter)
	if dryRun {
		return resolveReadRoot(cwd, effective, hasEffective, stderr)
	}
	resolved, err := root.ResolveCreate(cwd, effective)
	if err != nil {
		fmt.Fprintf(stderr, "doc %s: cannot resolve root: %v\n", cmd, err)
		return "", exitUsage
	}
	if err := os.MkdirAll(resolved, 0o755); err != nil {
		fmt.Fprintf(stderr, "doc %s: cannot create root %s: %v\n", cmd, resolved, err)
		return "", exitWrite
	}
	return resolved, exitOK
}

// normalizeDisplayPath validates a root-relative file argument
// (optional ".md") and returns its slash display form.
func normalizeDisplayPath(fileArg string) (string, bool) {
	if fileArg == "" || filepath.IsAbs(fileArg) {
		return "", false
	}
	cleaned := filepath.Clean(filepath.FromSlash(fileArg))
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", false
	}
	switch ext := filepath.Ext(cleaned); {
	case ext == "":
		cleaned += ".md"
	case !strings.EqualFold(ext, ".md"):
		return "", false
	}
	return filepath.ToSlash(cleaned), true
}

// writePathInRoot resolves a display path inside root.
func writePathInRoot(rootPath, display string) string {
	return filepath.Join(rootPath, filepath.FromSlash(display))
}

// applyWrite writes newContent to full, or prints a unified diff
// when dryRun. Identical content prints "no changes" and writes
// nothing. original/existed describe the pre-existing file.
func applyWrite(cmd, display, full string, original, newContent []byte, existed bool, dryRun bool, stdout, stderr io.Writer) int {
	if existed && bytes.Equal(original, newContent) {
		fmt.Fprintln(stdout, "no changes")
		return exitOK
	}
	if dryRun {
		diff := write.UnifiedDiff(display, original, newContent)
		if diff == "" {
			fmt.Fprintln(stdout, "no changes")
		} else {
			fmt.Fprint(stdout, diff)
		}
		return exitOK
	}
	if err := write.WriteVerified(full, newContent, original, existed); err != nil {
		fmt.Fprintf(stderr, "doc %s: %v\n", cmd, err)
		return exitWrite
	}
	return exitOK
}

// loadExistingForWrite reads an existing file for an in-place
// write. A missing file is exit 2.
func loadExistingForWrite(cmd, rootPath, display, full string, stderr io.Writer) ([]byte, int) {
	data, err := os.ReadFile(full)
	if err != nil {
		if os.IsNotExist(err) {
			fmt.Fprintf(stderr, "doc %s: file not found: %s\n", cmd, display)
		} else {
			fmt.Fprintf(stderr, "doc %s: cannot read %s: %v\n", cmd, display, err)
		}
		return nil, exitUsage
	}
	if info, err := os.Stat(full); err == nil && info.IsDir() {
		fmt.Fprintf(stderr, "doc %s: %s is a directory\n", cmd, display)
		return nil, exitUsage
	}
	return data, exitOK
}

// splitBodyLines splits a body into lines, dropping the trailing
// newline sentinel and CR characters.
func splitBodyLines(body string) []string {
	if body == "" {
		return nil
	}
	lines := strings.Split(body, "\n")
	if n := len(lines); n > 0 && lines[n-1] == "" {
		lines = lines[:n-1]
	}
	for i := range lines {
		lines[i] = strings.TrimSuffix(lines[i], "\r")
	}
	return lines
}

// trimTrailingBlankLines removes trailing empty lines in place.
func trimTrailingBlankLines(lines []string) []string {
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// joinLines renders lines as file content: each line terminated
// by "\n"; an empty slice renders as an empty file. Use for new
// files only; existing files go through joinLinesPreserving.
func joinLines(lines []string) []byte {
	if len(lines) == 0 {
		return []byte{}
	}
	return []byte(strings.Join(lines, "\n") + "\n")
}

// joinLinesPreserving renders edited lines using the original
// file's line endings: line i keeps the original terminator at
// the same index when available (inserted lines use the file's
// dominant ending), and the output ends with a terminator only
// when the original file did.
func joinLinesPreserving(original []byte, lines []string) []byte {
	if len(lines) == 0 {
		return []byte{}
	}
	orig := markdown.ParseBytes(original)
	dominant := "\n"
	for _, term := range orig.Terminators {
		if term != "" {
			dominant = term
			break
		}
	}
	hasTrailing := len(orig.Terminators) > 0 && orig.Terminators[len(orig.Terminators)-1] != ""
	var b strings.Builder
	for i, line := range lines {
		b.WriteString(line)
		if i == len(lines)-1 {
			if hasTrailing {
				b.WriteString(dominant)
			}
			continue
		}
		if i < len(orig.Terminators) && orig.Terminators[i] != "" {
			b.WriteString(orig.Terminators[i])
		} else {
			b.WriteString(dominant)
		}
	}
	return []byte(b.String())
}

// parseBodyFlags extracts --body/--body-file/--dry-run from args
// and reads the body (file path, or "-" for stdin). It returns
// the body (possibly empty when neither flag was given), whether
// a body source was given, and the remaining arguments.
func parseBodyFlags(args []string, stdin io.Reader, stderr io.Writer) (body string, hasBody bool, dryRun bool, rest []string, ok bool) {
	rest = make([]string, 0, len(args))
	var bodyValue, bodyFile string
	var hasBodyValue, hasBodyFile bool
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--body":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "doc: --body requires a value")
				return "", false, false, nil, false
			}
			i++
			bodyValue, hasBodyValue = args[i], true
		case strings.HasPrefix(args[i], "--body="):
			bodyValue, hasBodyValue = strings.TrimPrefix(args[i], "--body="), true
		case args[i] == "--body-file":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "doc: --body-file requires a value")
				return "", false, false, nil, false
			}
			i++
			bodyFile, hasBodyFile = args[i], true
		case strings.HasPrefix(args[i], "--body-file="):
			bodyFile, hasBodyFile = strings.TrimPrefix(args[i], "--body-file="), true
		case args[i] == "--dry-run":
			dryRun = true
		case strings.HasPrefix(args[i], "--dry-run="):
			switch strings.TrimPrefix(args[i], "--dry-run=") {
			case "true":
				dryRun = true
			case "false":
			default:
				fmt.Fprintln(stderr, "doc: --dry-run takes true or false")
				return "", false, false, nil, false
			}
		default:
			rest = append(rest, args[i])
		}
	}
	if hasBodyValue && hasBodyFile {
		fmt.Fprintln(stderr, "doc: --body and --body-file are mutually exclusive")
		return "", false, false, nil, false
	}
	switch {
	case hasBodyValue:
		return bodyValue, true, dryRun, rest, true
	case hasBodyFile:
		if bodyFile == "-" {
			data, err := io.ReadAll(stdin)
			if err != nil {
				fmt.Fprintf(stderr, "doc: cannot read body from stdin: %v\n", err)
				return "", false, false, nil, false
			}
			return string(data), true, dryRun, rest, true
		}
		data, err := os.ReadFile(bodyFile)
		if err != nil {
			fmt.Fprintf(stderr, "doc: cannot read --body-file %s: %v\n", bodyFile, err)
			return "", false, false, nil, false
		}
		return string(data), true, dryRun, rest, true
	default:
		return "", false, dryRun, rest, true
	}
}

// stripRootAndHelp removes --root from args and, when -h/--help
// appears, prints usage and returns help=true. On a --root parse
// failure it returns ok=false.
func stripRootAndHelp(cmd string, args []string, stdout io.Writer) (rest []string, help, ok bool) {
	_, _, rest, ok = parseRootFlags(args)
	if !ok {
		return nil, false, false
	}
	for _, arg := range rest {
		if arg == "-h" || arg == "--help" {
			printWriteUsage(cmd, stdout)
			return nil, true, true
		}
	}
	return rest, false, true
}

func printWriteUsage(cmd string, w io.Writer) {
	switch cmd {
	case "new":
		fmt.Fprintf(w, `Usage: doc new <file> [--title <text>] [--tags <tag> ...] [--frontmatter <yaml>]
                       [--body <text>] [--body-file <path>|-] [--dry-run]

Create a new note (exit 4 if it exists). Frontmatter, when
generated, lists title, then tags, then --frontmatter content.
`)
	case "section":
		fmt.Fprintf(w, `Usage: doc section <file> --heading <selector> --mode replace|append|delete
                       [--level N] [--occurrence N] [--case-sensitive]
                       [--body <text>] [--body-file <path>|-] [--dry-run]
       doc section add <file> --heading <text> [--level N] [--parent <selector>]
                       [--position before|after|end] [--create-parents]
                       [--body <text>] [--body-file <path>|-] [--dry-run]

Edit or add a heading section. replace keeps the heading line;
append adds body at the section end.
`)
	case "link add":
		fmt.Fprintf(w, `Usage: doc link add <file> --target <target> [--alias <text>] [--embed]
                       [--heading <selector>] [--position start|end]
                       [--create-target] [--dry-run]

Insert a [[target]] link (or ![[target]] with --embed) in a
section or at the end of the file.
`)
	case "meta":
		fmt.Fprintf(w, `Usage: doc meta <file> [--set key=value ...] [--unset key ...]
                       [--add-tag <tag> ...] [--remove-tag <tag> ...] [--dry-run]
       doc meta <file> [--format lines|json]

Write flags edit the frontmatter in place, creating it when
absent. Without write flags, meta prints the frontmatter.
`)
	}
}
