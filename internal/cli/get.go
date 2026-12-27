package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"documents-cli/internal/markdown"
)

// runGet implements `doc get <file> [--heading ...] [--all] ...`.
func runGet(args []string, preRoot string, hasPre bool, cwd string, stdout, stderr io.Writer) int {
	var heading string
	hasHeading := false
	level, occurrence := 0, 0
	caseSensitive, bodyOnly, all := false, false, false
	parse := func(rest []string, _ io.Writer, stderr io.Writer) (string, bool) {
		var remaining []string
		var ok bool
		// Extract --heading first, then typed/bool flags.
		if heading, hasHeading, remaining, ok = extractStringFlag(rest, "heading"); !ok {
			fmt.Fprintln(stderr, "doc get: --heading requires a non-empty value")
			return "", false
		}
		if level, _, remaining, ok = parseIntFlag(remaining, "level", 1, 6); !ok {
			fmt.Fprintln(stderr, "doc get: --level must be an integer 1-6")
			return "", false
		}
		if occurrence, _, remaining, ok = parseIntFlag(remaining, "occurrence", 1, 0); !ok {
			fmt.Fprintln(stderr, "doc get: --occurrence must be a positive integer")
			return "", false
		}
		if caseSensitive, remaining, ok = parseBoolFlag(remaining, "case-sensitive"); !ok {
			fmt.Fprintln(stderr, "doc get: --case-sensitive takes true or false")
			return "", false
		}
		if bodyOnly, remaining, ok = parseBoolFlag(remaining, "body-only"); !ok {
			fmt.Fprintln(stderr, "doc get: --body-only takes true or false")
			return "", false
		}
		if all, remaining, ok = parseBoolFlag(remaining, "all"); !ok {
			fmt.Fprintln(stderr, "doc get: --all takes true or false")
			return "", false
		}
		if len(remaining) != 1 || strings.HasPrefix(remaining[0], "-") {
			fmt.Fprintln(stderr, "doc get: expected exactly one <file> argument")
			return "", false
		}
		if !hasHeading && !all {
			fmt.Fprintln(stderr, "doc get: --heading or --all is required")
			return "", false
		}
		if bodyOnly && !hasHeading {
			fmt.Fprintln(stderr, "doc get: --body-only requires --heading")
			return "", false
		}
		return remaining[0], true
	}
	doc, _, raw, code := loadReadDocument("get", cwd, preRoot, hasPre, args, stdout, stderr, parse)
	if code != exitOK {
		return code
	}
	if hasHeading {
		section, err := doc.FindSection(heading, markdown.SelectorOptions{
			Level:         level,
			Occurrence:    occurrence,
			CaseSensitive: caseSensitive,
		})
		if err != nil {
			if errors.Is(err, markdown.ErrAmbiguous) {
				fmt.Fprintf(stderr, "doc get: %v\n", err)
				return exitAmbiguous
			}
			fmt.Fprintf(stderr, "doc get: %v\n", err)
			return exitUsage
		}
		if bodyOnly {
			body := section.BodyLines(doc)
			if len(body) > 0 {
				fmt.Fprintf(stdout, "%s\n", strings.Join(body, "\n"))
			}
		} else {
			fmt.Fprintf(stdout, "%s\n", section.Text(doc))
		}
		return exitOK
	}
	fmt.Fprint(stdout, raw)
	return exitOK
}

// extractStringFlag removes --name value / --name=value from
// args, reporting whether a non-empty value was present.
func extractStringFlag(args []string, name string) (value string, present bool, rest []string, ok bool) {
	rest = make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--"+name:
			if i+1 >= len(args) || args[i+1] == "" {
				return "", false, nil, false
			}
			i++
			value, present = args[i], true
		case strings.HasPrefix(args[i], "--"+name+"="):
			v := strings.TrimPrefix(args[i], "--"+name+"=")
			if v == "" {
				return "", false, nil, false
			}
			value, present = v, true
		default:
			rest = append(rest, args[i])
		}
	}
	return value, present, rest, true
}
