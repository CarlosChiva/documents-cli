package cli

import (
	"fmt"
	"io"
	"strings"

	"documents-cli/internal/markdown"
)

// metaOp is one ordered frontmatter operation.
type metaOp struct {
	kind  string // set, unset, add-tag, remove-tag
	key   string
	value string // raw value for set; tag for add/remove
}

// runMetaWrite handles `meta <file>` when write flags are present.
func runMetaWrite(args []string, preRoot string, hasPre bool, cwd string, stdin io.Reader, stdout, stderr io.Writer) int {
	rest, help, ok := stripRootAndHelp("meta", args, stdout)
	if help {
		return exitOK
	}
	if !ok {
		fmt.Fprintln(stderr, "doc meta: --root requires a value")
		return exitUsage
	}
	var ops []metaOp
	var dryRun bool
	var positionals []string
	for i := 0; i < len(rest); i++ {
		arg := rest[i]
		switch {
		case arg == "--dry-run":
			dryRun = true
		case strings.HasPrefix(arg, "--dry-run="):
			switch strings.TrimPrefix(arg, "--dry-run=") {
			case "true":
				dryRun = true
			case "false":
			default:
				fmt.Fprintln(stderr, "doc meta: --dry-run takes true or false")
				return exitUsage
			}
		case arg == "--format" || strings.HasPrefix(arg, "--format="):
			fmt.Fprintln(stderr, "doc meta: --format cannot be combined with write flags")
			return exitUsage
		case arg == "--set" || strings.HasPrefix(arg, "--set="):
			v, ok2 := flagValue(rest, &i, "set")
			if !ok2 {
				fmt.Fprintln(stderr, "doc meta: --set requires key=value")
				return exitUsage
			}
			k, val, found := strings.Cut(v, "=")
			if !found || strings.TrimSpace(k) == "" {
				fmt.Fprintln(stderr, "doc meta: --set requires key=value")
				return exitUsage
			}
			ops = append(ops, metaOp{kind: "set", key: strings.TrimSpace(k), value: val})
		case arg == "--unset" || strings.HasPrefix(arg, "--unset="):
			v, ok2 := flagValue(rest, &i, "unset")
			if !ok2 || strings.TrimSpace(v) == "" {
				fmt.Fprintln(stderr, "doc meta: --unset requires a key")
				return exitUsage
			}
			ops = append(ops, metaOp{kind: "unset", key: strings.TrimSpace(v)})
		case arg == "--add-tag" || strings.HasPrefix(arg, "--add-tag="):
			v, ok2 := flagValue(rest, &i, "add-tag")
			if !ok2 || strings.TrimSpace(strings.TrimPrefix(v, "#")) == "" {
				fmt.Fprintln(stderr, "doc meta: --add-tag requires a tag")
				return exitUsage
			}
			ops = append(ops, metaOp{kind: "add-tag", value: strings.TrimPrefix(strings.TrimSpace(v), "#")})
		case arg == "--remove-tag" || strings.HasPrefix(arg, "--remove-tag="):
			v, ok2 := flagValue(rest, &i, "remove-tag")
			if !ok2 || strings.TrimSpace(strings.TrimPrefix(v, "#")) == "" {
				fmt.Fprintln(stderr, "doc meta: --remove-tag requires a tag")
				return exitUsage
			}
			ops = append(ops, metaOp{kind: "remove-tag", value: strings.TrimPrefix(strings.TrimSpace(v), "#")})
		case strings.HasPrefix(arg, "-"):
			fmt.Fprintf(stderr, "doc meta: unknown flag %q\n", arg)
			return exitUsage
		default:
			positionals = append(positionals, arg)
		}
	}
	if len(ops) == 0 {
		// Caller should have routed read-only meta elsewhere;
		// treat as a plain read here for safety.
		return runMetaRead(args, preRoot, hasPre, cwd, stdout, stderr)
	}
	if len(positionals) != 1 {
		fmt.Fprintln(stderr, "doc meta: expected exactly one <file> argument")
		return exitUsage
	}
	display, ok := normalizeDisplayPath(positionals[0])
	if !ok {
		fmt.Fprintf(stderr, "doc meta: invalid file argument %q\n", positionals[0])
		return exitUsage
	}
	rootPath, code := resolveWriteRoot("meta", cwd, preRoot, hasPre, args, dryRun, stderr)
	if code != exitOK {
		return code
	}
	full := writePathInRoot(rootPath, display)
	original, code := loadExistingForWrite("meta", rootPath, display, full, stderr)
	if code != exitOK {
		return code
	}
	doc := markdown.ParseBytes(original)
	newLines, err := applyMetaOps(doc, ops)
	if err != nil {
		fmt.Fprintf(stderr, "doc meta: %v\n", err)
		return exitUsage
	}
	return applyWrite("meta", display, full, original, joinLinesPreserving(original, newLines), true, dryRun, stdout, stderr)
}

// flagValue reads --name value or --name=value, advancing *i
// past the value for the spaced form.
func flagValue(args []string, i *int, name string) (string, bool) {
	if args[*i] == "--"+name {
		if *i+1 >= len(args) {
			return "", false
		}
		*i++
		return args[*i], true
	}
	return strings.TrimPrefix(args[*i], "--"+name+"="), true
}

// applyMetaOps edits the frontmatter lines of doc in place,
// preserving every untouched entry verbatim. It returns the new
// document lines.
func applyMetaOps(doc *markdown.Document, ops []metaOp) ([]string, error) {
	var inner []string
	if doc.Frontmatter != nil {
		inner = append([]string(nil), doc.Frontmatter.Lines...)
	}
	for _, op := range ops {
		switch op.kind {
		case "set":
			parsed, err := markdown.ParseFrontmatterScalar(op.value)
			if err != nil {
				return nil, err
			}
			inner = setFrontmatterKey(inner, op.key, parsed)
		case "unset":
			inner = unsetFrontmatterKey(inner, op.key)
		case "add-tag":
			inner = addFrontmatterTag(inner, op.value)
		case "remove-tag":
			inner = removeFrontmatterTag(inner, op.value)
		}
	}
	if doc.Frontmatter != nil {
		out := append([]string(nil), doc.Lines[:1]...)
		out = append(out, inner...)
		out = append(out, doc.Lines[doc.Frontmatter.EndLine-1:]...)
		return out, nil
	}
	// Create frontmatter at the top of the file.
	out := []string{"---"}
	out = append(out, inner...)
	out = append(out, "---")
	if len(doc.Lines) > 0 {
		out = append(out, "")
		out = append(out, doc.Lines...)
	}
	return out, nil
}

// frontmatterEntryRange returns the [start, end) range of the
// entry for key (top-level line plus its indented lines), or
// ok=false when the key is absent.
func frontmatterEntryRange(lines []string, key string) (int, int, bool) {
	for i, line := range lines {
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue
		}
		colon := strings.Index(line, ":")
		if colon <= 0 || strings.TrimSpace(line[:colon]) != key {
			continue
		}
		end := i + 1
		for end < len(lines) && (strings.HasPrefix(lines[end], " ") || strings.HasPrefix(lines[end], "\t")) {
			end++
		}
		return i, end, true
	}
	return 0, 0, false
}

func setFrontmatterKey(lines []string, key string, parsed any) []string {
	entry := frontmatterEntryLines(key, parsed)
	if start, end, ok := frontmatterEntryRange(lines, key); ok {
		out := append([]string(nil), lines[:start]...)
		out = append(out, entry...)
		out = append(out, lines[end:]...)
		return out
	}
	return append(append([]string(nil), lines...), entry...)
}

func frontmatterEntryLines(key string, parsed any) []string {
	if items, ok := parsed.([]any); ok {
		out := []string{key + ":"}
		for _, item := range items {
			out = append(out, "  - "+markdown.FormatFrontmatterScalar(item))
		}
		return out
	}
	return []string{key + ": " + markdown.FormatFrontmatterScalar(parsed)}
}

func unsetFrontmatterKey(lines []string, key string) []string {
	if start, end, ok := frontmatterEntryRange(lines, key); ok {
		return append(append([]string(nil), lines[:start]...), lines[end:]...)
	}
	return lines
}

// tagsKey finds the tags/tag entry (case-insensitive).
func tagsKey(lines []string) (string, int, int, bool) {
	for _, key := range []string{"tags", "tag"} {
		if start, end, ok := frontmatterEntryRange(lines, key); ok {
			return key, start, end, true
		}
	}
	return "", 0, 0, false
}

func existingTagNames(lines []string, start, end int) []string {
	colon := strings.Index(lines[start], ":")
	value := strings.TrimSpace(lines[start][colon+1:])
	if value != "" {
		parsed, err := markdown.ParseFrontmatterScalar(value)
		if err != nil {
			return nil
		}
		var names []string
		switch v := parsed.(type) {
		case string:
			if v != "" {
				names = append(names, v)
			}
		case []any:
			for _, item := range v {
				if s, ok := item.(string); ok && s != "" {
					names = append(names, s)
				}
			}
		}
		return names
	}
	var names []string
	for _, line := range lines[start+1 : end] {
		item := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "-"))
		if item != "" {
			if parsed, err := markdown.ParseFrontmatterScalar(item); err == nil {
				if s, ok := parsed.(string); ok && s != "" {
					names = append(names, s)
				}
			}
		}
	}
	return names
}

func tagsEntryLines(key string, names []string) []string {
	out := []string{key + ":"}
	for _, name := range names {
		out = append(out, "  - "+markdown.FormatFrontmatterScalar(name))
	}
	return out
}

func addFrontmatterTag(lines []string, tag string) []string {
	if key, start, end, ok := tagsKey(lines); ok {
		names := existingTagNames(lines, start, end)
		for _, name := range names {
			if strings.EqualFold(name, tag) {
				return lines // already present
			}
		}
		names = append(names, tag)
		out := append([]string(nil), lines[:start]...)
		out = append(out, tagsEntryLines(key, names)...)
		out = append(out, lines[end:]...)
		return out
	}
	return append(append([]string(nil), lines...), tagsEntryLines("tags", []string{tag})...)
}

func removeFrontmatterTag(lines []string, tag string) []string {
	key, start, end, ok := tagsKey(lines)
	if !ok {
		return lines
	}
	var kept []string
	for _, name := range existingTagNames(lines, start, end) {
		if !strings.EqualFold(name, tag) {
			kept = append(kept, name)
		}
	}
	out := append([]string(nil), lines[:start]...)
	if len(kept) > 0 {
		out = append(out, tagsEntryLines(key, kept)...)
	}
	out = append(out, lines[end:]...)
	return out
}
