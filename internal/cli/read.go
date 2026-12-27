package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"documents-cli/internal/markdown"
)

// effectiveRoot picks the --root after the subcommand when
// present, else the one before it.
func effectiveRoot(preRoot string, hasPre bool, afterRoot string, hasAfter bool) (string, bool) {
	if hasAfter {
		return afterRoot, true
	}
	return preRoot, hasPre
}

// singlePositional reports whether rest is exactly one
// non-flag argument, returning it.
func singlePositional(cmd string, rest []string, stderr io.Writer) (string, bool) {
	if len(rest) != 1 || strings.HasPrefix(rest[0], "-") {
		fmt.Fprintf(stderr, "doc %s: expected exactly one <file> argument\n", cmd)
		return "", false
	}
	return rest[0], true
}

// loadReadDocument is the shared first step for read commands:
// strip --root, handle -h/--help, parse the command's flags via
// parse (which returns the single file argument or reports an
// error), resolve the root (--root after the subcommand wins),
// resolve the file inside the root and parse it.
func loadReadDocument(cmd, cwd, preRoot string, hasPre bool, args []string, stdout, stderr io.Writer, parse func([]string, io.Writer, io.Writer) (string, bool)) (*markdown.Document, string, string, int) {
	afterRoot, hasAfter, rest, ok := parseRootFlags(args)
	if !ok {
		fmt.Fprintf(stderr, "doc %s: --root requires a value\n", cmd)
		return nil, "", "", exitUsage
	}
	for _, arg := range rest {
		if arg == "-h" || arg == "--help" {
			printReadUsage(cmd, stdout)
			return nil, "", "", exitOK
		}
	}
	fileArg, ok := parse(rest, stdout, stderr)
	if !ok {
		return nil, "", "", exitUsage
	}
	effective, hasEffective := effectiveRoot(preRoot, hasPre, afterRoot, hasAfter)
	rootPath, code := resolveReadRoot(cwd, effective, hasEffective, stderr)
	if code != exitOK {
		return nil, "", "", code
	}
	display, full, code := resolveFileInRoot(cmd, rootPath, fileArg, stderr)
	if code != exitOK {
		return nil, "", "", code
	}
	data, err := os.ReadFile(full)
	if err != nil {
		fmt.Fprintf(stderr, "doc %s: cannot read %s: %v\n", cmd, display, err)
		return nil, "", "", exitUsage
	}
	return markdown.ParseBytes(data), display, string(data), exitOK
}

// resolveFileInRoot validates fileArg as a root-relative path
// (optional ".md", case-insensitive) and returns its slash
// display form and full path. Missing files and directories are
// exit-2 errors.
func resolveFileInRoot(cmd, rootPath, fileArg string, stderr io.Writer) (display, full string, code int) {
	if fileArg == "" || filepath.IsAbs(fileArg) {
		fmt.Fprintf(stderr, "doc %s: file argument must be a non-empty path relative to the root\n", cmd)
		return "", "", exitUsage
	}
	cleaned := filepath.Clean(filepath.FromSlash(fileArg))
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		fmt.Fprintf(stderr, "doc %s: file argument %q escapes the root\n", cmd, fileArg)
		return "", "", exitUsage
	}
	ext := filepath.Ext(cleaned)
	if ext == "" {
		cleaned += ".md"
	} else if !strings.EqualFold(ext, ".md") {
		fmt.Fprintf(stderr, "doc %s: file argument %q must end in .md\n", cmd, fileArg)
		return "", "", exitUsage
	}
	display = filepath.ToSlash(cleaned)
	full = filepath.Join(rootPath, filepath.FromSlash(display))
	info, err := os.Stat(full)
	if err != nil {
		fmt.Fprintf(stderr, "doc %s: file not found: %s\n", cmd, display)
		return "", "", exitUsage
	}
	if info.IsDir() {
		fmt.Fprintf(stderr, "doc %s: %s is a directory\n", cmd, display)
		return "", "", exitUsage
	}
	return display, full, exitOK
}

// parseFormatFlag parses --format lines|json (default def).
func parseFormatFlag(args []string, def string) (format string, rest []string, ok bool) {
	format = def
	rest = make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--format":
			if i+1 >= len(args) {
				return "", nil, false
			}
			i++
			format = args[i]
		case strings.HasPrefix(args[i], "--format="):
			format = strings.TrimPrefix(args[i], "--format=")
		default:
			rest = append(rest, args[i])
		}
	}
	if format != "lines" && format != "json" {
		return "", nil, false
	}
	return format, rest, true
}

// parseIntFlag parses --name value or --name=value, validating
// min <= value <= max when max > 0.
func parseIntFlag(args []string, name string, min, max int) (value int, present bool, rest []string, ok bool) {
	rest = make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--"+name:
			if i+1 >= len(args) {
				return 0, false, nil, false
			}
			i++
			v, err := strconv.Atoi(args[i])
			if err != nil || v < min || (max > 0 && v > max) {
				return 0, false, nil, false
			}
			value, present = v, true
		case strings.HasPrefix(args[i], "--"+name+"="):
			v, err := strconv.Atoi(strings.TrimPrefix(args[i], "--"+name+"="))
			if err != nil || v < min || (max > 0 && v > max) {
				return 0, false, nil, false
			}
			value, present = v, true
		default:
			rest = append(rest, args[i])
		}
	}
	return value, present, rest, true
}

// parseBoolFlag parses --name, --name=true and --name=false.
func parseBoolFlag(args []string, name string) (value bool, rest []string, ok bool) {
	rest = make([]string, 0, len(args))
	for _, arg := range args {
		switch {
		case arg == "--"+name:
			value = true
		case strings.HasPrefix(arg, "--"+name+"="):
			switch strings.TrimPrefix(arg, "--"+name+"=") {
			case "true":
				value = true
			case "false":
				value = false
			default:
				return false, nil, false
			}
		default:
			rest = append(rest, arg)
		}
	}
	return value, rest, true
}

func printReadUsage(cmd string, w io.Writer) {
	switch cmd {
	case "outline":
		fmt.Fprintf(w, `Usage: doc outline <file> [--format lines|json]

List the headings of <file> (relative to the root, .md optional).
Lines format: path:line:level:text. JSON is an array of
{"file","line","level","text"} objects.
`)
	case "get":
		fmt.Fprintf(w, `Usage: doc get <file> [--heading <selector>] [--level N] [--occurrence N]
                     [--case-sensitive] [--body-only] [--all]

Print the section for --heading (heading line plus body, or body
only with --body-only), or the whole file with --all. Without
--heading and without --all this is a usage error.
`)
	case "meta":
		printWriteUsage("meta", w)
	case "search":
		printSearchUsage(w)
	case "links":
		printLinksUsage(w)
	}
}
