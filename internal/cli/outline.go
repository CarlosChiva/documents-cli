package cli

import (
	"encoding/json"
	"fmt"
	"io"
)

// runOutline implements `doc outline <file> [--format lines|json]`.
func runOutline(args []string, preRoot string, hasPre bool, cwd string, stdout, stderr io.Writer) int {
	format := "lines"
	parse := func(rest []string, _ io.Writer, stderr io.Writer) (string, bool) {
		f, remaining, ok := parseFormatFlag(rest, "lines")
		if !ok {
			fmt.Fprintln(stderr, "doc outline: --format must be lines or json")
			return "", false
		}
		format = f
		return singlePositional("outline", remaining, stderr)
	}
	doc, display, _, code := loadReadDocument("outline", cwd, preRoot, hasPre, args, stdout, stderr, parse)
	if code != exitOK {
		return code
	}
	if format == "json" {
		entries := make([]outlineEntry, 0, len(doc.Headings))
		for _, h := range doc.Headings {
			entries = append(entries, outlineEntry{File: display, Line: h.Line, Level: h.Level, Text: h.Text})
		}
		data, err := json.Marshal(entries)
		if err != nil {
			fmt.Fprintf(stderr, "doc outline: cannot encode JSON: %v\n", err)
			return exitWrite
		}
		fmt.Fprintf(stdout, "%s\n", data)
		return exitOK
	}
	for _, h := range doc.Headings {
		fmt.Fprintf(stdout, "%s:%d:%d:%s\n", display, h.Line, h.Level, h.Text)
	}
	return exitOK
}

type outlineEntry struct {
	File  string `json:"file"`
	Line  int    `json:"line"`
	Level int    `json:"level"`
	Text  string `json:"text"`
}
