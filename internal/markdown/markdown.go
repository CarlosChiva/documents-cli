// Package markdown parses Obsidian-style Markdown documents:
// frontmatter, ATX headings, sections and heading selectors.
//
// It is intentionally stdlib-only and pure: Parse takes file
// content and returns a Document that later layers (T3-T5) can
// reuse for outline, section extraction and heading-based edits
// without re-implementing fence/comment handling.
package markdown

import (
	"os"
	"strings"
)

// Heading is a single ATX heading.
type Heading struct {
	Line  int    // 1-based line number in the file.
	Level int    // 1-6.
	Text  string // heading text, closing hashes stripped.
	Raw   string // original line, without its line terminator.
}

// Frontmatter is a YAML frontmatter block. It is present only
// when line 1 is "---" and a later line is also "---".
type Frontmatter struct {
	StartLine int      // 1-based, always 1 when present.
	EndLine   int      // 1-based line of the closing "---".
	Lines     []string // lines between the delimiters.
	Content   string   // Lines joined with "\n" (no delimiters).
	Raw       string   // full block including both "---" lines.
}

// Document is a parsed Markdown file.
type Document struct {
	Source string // original content passed to Parse.
	Lines  []string
	// Terminators is parallel to Lines: each entry is "\r\n",
	// "\n", or "" for a final line with no terminator. Write
	// commands use it to preserve line endings byte-for-byte.
	Terminators []string
	Frontmatter *Frontmatter // nil when absent or unclosed.
	Headings    []Heading
}

// BodyStart returns the 0-based index of the first line after
// the frontmatter block, or 0 when there is none.
func (d *Document) BodyStart() int {
	if d.Frontmatter == nil {
		return 0
	}
	// EndLine is 1-based; the next line's 0-based index equals it.
	return d.Frontmatter.EndLine
}

// Parse parses content into a Document. A frontmatter block is
// recognised only when line 1 is "---" and a closing "---" line
// exists; otherwise the whole file is body (headings inside an
// unclosed block are still parsed).
func Parse(content string) *Document {
	lines, terminators := splitLinesAndTerminators(content)
	d := &Document{Source: content, Lines: lines, Terminators: terminators}
	if fm := parseFrontmatter(d.Lines); fm != nil {
		d.Frontmatter = fm
	}
	d.Headings = parseHeadings(d.Lines, d.BodyStart())
	return d
}

// ParseBytes is Parse for byte slices (e.g. os.ReadFile results).
func ParseBytes(content []byte) *Document {
	return Parse(string(content))
}

// ParseFile reads path and parses it.
func ParseFile(path string) (*Document, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseBytes(data), nil
}

func splitLines(content string) []string {
	lines, _ := splitLinesAndTerminators(content)
	return lines
}

// splitLinesAndTerminators splits content on "\n", returning
// line texts without terminators and each line's terminator
// ("\r\n", "\n", or "" for a final unterminated line). A
// trailing newline does not produce a phantom empty line:
// "a\n" is one line, "a\n\n" is two.
func splitLinesAndTerminators(content string) ([]string, []string) {
	if content == "" {
		return nil, nil
	}
	var lines, terminators []string
	start := 0
	for i := 0; i < len(content); i++ {
		if content[i] != '\n' {
			continue
		}
		raw := content[start:i]
		term := "\n"
		if strings.HasSuffix(raw, "\r") {
			raw = strings.TrimSuffix(raw, "\r")
			term = "\r\n"
		}
		lines = append(lines, raw)
		terminators = append(terminators, term)
		start = i + 1
	}
	if start < len(content) {
		lines = append(lines, strings.TrimSuffix(content[start:], "\r"))
		terminators = append(terminators, "")
	}
	return lines, terminators
}

func parseFrontmatter(lines []string) *Frontmatter {
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return nil
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			inner := append([]string(nil), lines[1:i]...)
			return &Frontmatter{
				StartLine: 1,
				EndLine:   i + 1,
				Lines:     inner,
				Content:   strings.Join(inner, "\n"),
				Raw:       strings.Join(lines[:i+1], "\n"),
			}
		}
	}
	return nil // unclosed: not frontmatter
}

// parseHeadings scans lines[start:] for ATX headings, skipping
// fenced code blocks and %%...%% comments.
func parseHeadings(lines []string, start int) []Heading {
	var headings []Heading
	inFence := false
	var fenceChar byte
	fenceLen := 0
	inComment := false

	for i := start; i < len(lines); i++ {
		line := lines[i]

		if inFence {
			if isClosingFence(line, fenceChar, fenceLen) {
				inFence = false
			}
			continue
		}
		if inComment {
			// Comment content: only the closing %% matters; fence
			// markers and headings inside are ignored.
			if strings.Count(line, "%%")%2 == 1 {
				inComment = false
			}
			continue
		}

		if ch, n, ok := fenceMarker(line); ok {
			inFence, fenceChar, fenceLen = true, ch, n
			continue
		}

		// A line starting with %% opens a comment, possibly
		// closing again on the same line.
		if trimmed := strings.TrimLeft(line, " \t"); strings.HasPrefix(trimmed, "%%") {
			if strings.Count(line, "%%")%2 == 1 {
				inComment = true
			}
			continue
		}

		if h, ok := parseATXHeading(line, i+1); ok {
			headings = append(headings, h)
		}
		// A heading (or any other line) may open a comment that
		// spans following lines.
		if strings.Count(line, "%%")%2 == 1 {
			inComment = true
		}
	}
	return headings
}

// fenceMarker reports whether line opens a fence: up to three
// leading spaces, then at least three backticks or tildes. It
// returns the fence character and run length.
func fenceMarker(line string) (byte, int, bool) {
	i := 0
	for i < len(line) && i < 3 && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i >= len(line) || (line[i] != '`' && line[i] != '~') {
		return 0, 0, false
	}
	ch := line[i]
	n := 0
	for i+n < len(line) && line[i+n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0, false
	}
	return ch, n, true
}

// isClosingFence reports whether line closes a fence opened with
// fenceChar repeated fenceLen times: same character, a run at
// least as long, and nothing but whitespace after it.
func isClosingFence(line string, fenceChar byte, fenceLen int) bool {
	i := 0
	for i < len(line) && i < 3 && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	n := 0
	for i+n < len(line) && line[i+n] == fenceChar {
		n++
	}
	if n < fenceLen {
		return false
	}
	return strings.Trim(line[i+n:], " \t") == ""
}

// parseATXHeading parses one line as an ATX heading
// (#{1,6} followed by a space/tab or end of line). The returned
// heading has its closing hash sequence stripped.
func parseATXHeading(line string, lineNo int) (Heading, bool) {
	i := 0
	for i < len(line) && i < 3 && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	start := i
	for i < len(line) && line[i] == '#' {
		i++
	}
	level := i - start
	if level < 1 || level > 6 {
		return Heading{}, false
	}
	if i < len(line) && line[i] != ' ' && line[i] != '\t' {
		return Heading{}, false // "#text" is not a heading
	}
	text := stripClosingHashes(strings.Trim(line[i:], " \t"))
	return Heading{Line: lineNo, Level: level, Text: text, Raw: line}, true
}

// stripClosingHashes removes a trailing run of hashes that is
// preceded by a space/tab (or is the whole text).
func stripClosingHashes(text string) string {
	text = strings.TrimRight(text, " \t")
	n := 0
	for len(text)-1-n >= 0 && text[len(text)-1-n] == '#' {
		n++
	}
	if n == 0 {
		return text
	}
	if len(text)-n == 0 || text[len(text)-n-1] == ' ' || text[len(text)-n-1] == '\t' {
		return strings.TrimRight(text[:len(text)-n], " \t")
	}
	return text
}
