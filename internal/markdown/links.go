package markdown

import "strings"

// Link is a parsed [[...]] or ![[...]] reference on one line.
type Link struct {
	Raw     string // exact text, including any leading "!" and the brackets.
	Kind    string // "link" or "embed".
	Target  string // destination, before any "#..." or "|..." suffix.
	Heading string // text after "#" (empty for #^block links).
	Block   string // id after "#^" (empty otherwise).
	Alias   string // text after "|" (empty when absent).
	Line    int    // 1-based line number (set by Document.Links).
}

// ParseLinks parses every [[...]] / ![[...]] reference in line.
// An unclosed "[[" is ignored. Line is left as 0.
func ParseLinks(line string) []Link {
	var links []Link
	for i := 0; i < len(line); {
		if line[i] == '!' && i+2 < len(line) && line[i+1] == '[' && line[i+2] == '[' {
			if link, next, ok := parseLinkAt(line, i, true); ok {
				links = append(links, link)
				i = next
				continue
			}
			i++
			continue
		}
		if line[i] == '[' && i+1 < len(line) && line[i+1] == '[' {
			if link, next, ok := parseLinkAt(line, i, false); ok {
				links = append(links, link)
				i = next
				continue
			}
			i++
			continue
		}
		i++
	}
	return links
}

func parseLinkAt(line string, start int, embed bool) (Link, int, bool) {
	open := start
	if embed {
		open++
	}
	rest := line[open+2:]
	end := strings.Index(rest, "]]")
	if end < 0 {
		return Link{}, 0, false
	}
	inner := rest[:end]
	link := Link{Raw: line[start : open+2+end+2], Kind: "link"}
	if embed {
		link.Kind = "embed"
	}
	// Alias: first "|" separates it from target/heading.
	if idx := strings.Index(inner, "|"); idx >= 0 {
		link.Alias = strings.TrimSpace(inner[idx+1:])
		inner = inner[:idx]
	}
	if idx := strings.Index(inner, "#"); idx >= 0 {
		link.Target = strings.TrimSpace(inner[:idx])
		suffix := strings.TrimSpace(inner[idx+1:])
		if strings.HasPrefix(suffix, "^") {
			link.Block = strings.TrimSpace(suffix[1:])
		} else {
			link.Heading = suffix
		}
	} else {
		link.Target = strings.TrimSpace(inner)
	}
	return link, open + 2 + end + 2, true
}

// Links returns every link in the document in line order,
// excluding lines inside fenced code blocks or %% comments.
func (d *Document) Links() []Link {
	fence, comment := Masks(d.Lines, d.BodyStart())
	var links []Link
	for i := d.BodyStart(); i < len(d.Lines); i++ {
		if fence[i] || comment[i] {
			continue
		}
		for _, link := range ParseLinks(d.Lines[i]) {
			link.Line = i + 1
			links = append(links, link)
		}
	}
	return links
}

// Masks classifies lines[start:] as inside a fenced code block
// (including fence delimiters) or inside a %% comment (including
// lines that open a comment). Lines before start are false.
// A comment-opening line is masked even if the comment closes
// again on the same line.
func Masks(lines []string, start int) (fence, comment []bool) {
	fence = make([]bool, len(lines))
	comment = make([]bool, len(lines))
	inFence := false
	var fenceChar byte
	fenceLen := 0
	inComment := false
	for i := start; i < len(lines); i++ {
		line := lines[i]
		if inFence {
			fence[i] = true
			if isClosingFence(line, fenceChar, fenceLen) {
				inFence = false
			}
			continue
		}
		if inComment {
			comment[i] = true
			if strings.Count(line, "%%")%2 == 1 {
				inComment = false
			}
			continue
		}
		if ch, n, ok := fenceMarker(line); ok {
			fence[i] = true
			inFence, fenceChar, fenceLen = true, ch, n
			continue
		}
		if trimmed := strings.TrimLeft(line, " \t"); strings.HasPrefix(trimmed, "%%") {
			comment[i] = true
			if strings.Count(line, "%%")%2 == 1 {
				inComment = true
			}
			continue
		}
		if strings.Count(line, "%%")%2 == 1 {
			inComment = true
		}
	}
	return fence, comment
}
