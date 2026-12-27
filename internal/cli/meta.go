package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// runMeta dispatches to the read-only form when no write flags
// are present, and to the write form otherwise.
func runMeta(args []string, preRoot string, hasPre bool, cwd string, stdout, stderr io.Writer) int {
	_, _, rest, ok := parseRootFlags(args)
	if ok {
		for _, arg := range rest {
			if arg == "--set" || arg == "--unset" || arg == "--add-tag" || arg == "--remove-tag" ||
				strings.HasPrefix(arg, "--set=") || strings.HasPrefix(arg, "--unset=") ||
				strings.HasPrefix(arg, "--add-tag=") || strings.HasPrefix(arg, "--remove-tag=") {
				return runMetaWrite(args, preRoot, hasPre, cwd, nil, stdout, stderr)
			}
		}
	}
	return runMetaRead(args, preRoot, hasPre, cwd, stdout, stderr)
}

func runMetaRead(args []string, preRoot string, hasPre bool, cwd string, stdout, stderr io.Writer) int {
	format := "lines"
	parse := func(rest []string, _ io.Writer, stderr io.Writer) (string, bool) {
		f, remaining, ok := parseFormatFlag(rest, "lines")
		if !ok {
			fmt.Fprintln(stderr, "doc meta: --format must be lines or json")
			return "", false
		}
		format = f
		return singlePositional("meta", remaining, stderr)
	}
	doc, _, _, code := loadReadDocument("meta", cwd, preRoot, hasPre, args, stdout, stderr, parse)
	if code != exitOK {
		return code
	}
	if doc.Frontmatter == nil {
		fmt.Fprintln(stderr, "doc meta: file has no frontmatter")
		return exitUsage
	}
	if format == "json" {
		values, err := doc.Frontmatter.Values()
		if err != nil {
			fmt.Fprintf(stderr, "doc meta: %v\n", err)
			return exitUsage
		}
		data, err := json.Marshal(values)
		if err != nil {
			fmt.Fprintf(stderr, "doc meta: cannot encode JSON: %v\n", err)
			return exitWrite
		}
		fmt.Fprintf(stdout, "%s\n", data)
		return exitOK
	}
	fmt.Fprintf(stdout, "%s\n", doc.Frontmatter.Raw)
	return exitOK
}
