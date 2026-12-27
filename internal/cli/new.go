package cli

import (
	"fmt"
	"io"
	"os"
	"strings"

	"documents-cli/internal/markdown"
)

// runNew implements `doc new <file> [--title] [--tags] [--frontmatter]
// [--body] [--body-file] [--dry-run]`.
func runNew(args []string, preRoot string, hasPre bool, cwd string, stdin io.Reader, stdout, stderr io.Writer) int {
	rest, help, ok := stripRootAndHelp("new", args, stdout)
	if help {
		return exitOK
	}
	if !ok {
		fmt.Fprintln(stderr, "doc new: --root requires a value")
		return exitUsage
	}
	var title string
	var hasTitle bool
	var tags []string
	var frontmatter string
	var hasFrontmatter bool
	body, hasBody, dryRun, remaining, ok := parseBodyFlags(rest, stdin, stderr)
	if !ok {
		return exitUsage
	}
	// Parse the remaining flags sequentially.
	for i := 0; i < len(remaining); i++ {
		switch {
		case remaining[i] == "--title":
			if i+1 >= len(remaining) {
				fmt.Fprintln(stderr, "doc new: --title requires a value")
				return exitUsage
			}
			i++
			title, hasTitle = remaining[i], true
		case strings.HasPrefix(remaining[i], "--title="):
			title, hasTitle = strings.TrimPrefix(remaining[i], "--title="), true
		case remaining[i] == "--tags":
			if i+1 >= len(remaining) {
				fmt.Fprintln(stderr, "doc new: --tags requires a value")
				return exitUsage
			}
			i++
			tags = append(tags, splitTagList(remaining[i])...)
		case strings.HasPrefix(remaining[i], "--tags="):
			tags = append(tags, splitTagList(strings.TrimPrefix(remaining[i], "--tags="))...)
		case remaining[i] == "--frontmatter":
			if i+1 >= len(remaining) {
				fmt.Fprintln(stderr, "doc new: --frontmatter requires a value")
				return exitUsage
			}
			i++
			frontmatter, hasFrontmatter = remaining[i], true
		case strings.HasPrefix(remaining[i], "--frontmatter="):
			frontmatter, hasFrontmatter = strings.TrimPrefix(remaining[i], "--frontmatter="), true
		default:
			if strings.HasPrefix(remaining[i], "-") {
				fmt.Fprintf(stderr, "doc new: unknown flag %q\n", remaining[i])
				return exitUsage
			}
		}
	}
	// Positional extraction: scan rest, skipping every flag and
	// its value.
	positionals := scanNewPositionals(rest)
	if len(positionals) != 1 {
		fmt.Fprintln(stderr, "doc new: expected exactly one <file> argument")
		return exitUsage
	}
	_ = hasBody
	display, ok := normalizeDisplayPath(positionals[0])
	if !ok {
		fmt.Fprintf(stderr, "doc new: invalid file argument %q\n", positionals[0])
		return exitUsage
	}
	// Root resolution creates the tree for real writes only.
	// The root path is re-resolved from args (pre/after --root).
	rootPath, code := resolveWriteRoot("new", cwd, preRoot, hasPre, args, dryRun, stderr)
	if code != exitOK {
		return code
	}
	full := writePathInRoot(rootPath, display)
	if _, err := os.Lstat(full); err == nil {
		fmt.Fprintf(stderr, "doc new: file already exists: %s\n", display)
		return exitWrite
	} else if err != nil && !os.IsNotExist(err) {
		fmt.Fprintf(stderr, "doc new: cannot stat %s: %v\n", display, err)
		return exitWrite
	}
	content := buildNewContent(title, hasTitle, tags, frontmatter, hasFrontmatter, body)
	return applyWrite("new", display, full, nil, content, false, dryRun, stdout, stderr)
}

// splitTagList splits a comma-separated --tags value, trimming
// whitespace and leading "#" characters.
func splitTagList(value string) []string {
	var out []string
	for _, part := range strings.Split(value, ",") {
		part = strings.Trim(strings.TrimSpace(part), "#")
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func buildNewContent(title string, hasTitle bool, tags []string, frontmatter string, hasFrontmatter bool, body string) []byte {
	var lines []string
	if hasTitle || len(tags) > 0 || hasFrontmatter {
		lines = append(lines, "---")
		if hasTitle {
			lines = append(lines, "title: "+markdown.FormatFrontmatterScalar(title))
		}
		if len(tags) > 0 {
			lines = append(lines, "tags:")
			for _, tag := range tags {
				lines = append(lines, "  - "+markdown.FormatFrontmatterScalar(tag))
			}
		}
		if hasFrontmatter {
			lines = append(lines, trimFrontmatterInput(frontmatter)...)
		}
		lines = append(lines, "---")
	}
	bodyLines := trimTrailingBlankLines(splitBodyLines(body))
	if len(bodyLines) > 0 {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, bodyLines...)
	}
	return joinLines(lines)
}

// trimFrontmatterInput strips optional --- delimiters and
// trailing blank lines from --frontmatter input.
func trimFrontmatterInput(input string) []string {
	lines := splitBodyLines(input)
	lines = trimTrailingBlankLines(lines)
	if len(lines) > 0 && strings.TrimSpace(lines[0]) == "---" {
		lines = lines[1:]
	}
	if len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "---" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func scanNewPositionals(args []string) []string {
	var positionals []string
	skipNext := false
	for _, arg := range args {
		if skipNext {
			skipNext = false
			continue
		}
		switch {
		case arg == "--root" || arg == "--title" || arg == "--tags" || arg == "--frontmatter" || arg == "--body" || arg == "--body-file":
			skipNext = true
		case strings.HasPrefix(arg, "-"):
		default:
			positionals = append(positionals, arg)
		}
	}
	return positionals
}
