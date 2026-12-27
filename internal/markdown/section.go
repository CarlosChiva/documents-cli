package markdown

import "strings"

// Section is the range of lines belonging to a heading: from the
// heading line up to (but excluding) the next heading of level
// less than or equal to the heading's own, or to EOF.
type Section struct {
	Heading Heading
	Start   int // 0-based index of the heading line.
	End     int // 0-based exclusive end: index of the next
	// heading with level <= Heading.Level, or len(Document.Lines).
}

// StartLine is the 1-based line number of the heading.
func (s Section) StartLine() int { return s.Start + 1 }

// EndLine is the 1-based number of the last line in the section.
// It is s.End because End is a count of lines up to the section's
// last line (End-1 zero-based).
func (s Section) EndLine() int { return s.End }

// Lines returns the section's lines, including the heading line.
// The returned slice aliases the document's lines.
func (s Section) Lines(doc *Document) []string {
	if s.Start < 0 || s.Start >= s.End || s.End > len(doc.Lines) {
		return nil
	}
	return doc.Lines[s.Start:s.End]
}

// Text returns the section's lines joined with "\n", including
// the heading line.
func (s Section) Text(doc *Document) string {
	return strings.Join(s.Lines(doc), "\n")
}

// BodyLines returns the lines after the heading line.
func (s Section) BodyLines(doc *Document) []string {
	lines := s.Lines(doc)
	if len(lines) == 0 {
		return nil
	}
	return lines[1:]
}

// Body returns the body lines joined with "\n" (no heading).
func (s Section) Body(doc *Document) string {
	return strings.Join(s.BodyLines(doc), "\n")
}

// SectionAt returns the section for the heading at index idx in
// d.Headings. The second result is false when idx is out of range.
func (d *Document) SectionAt(idx int) (Section, bool) {
	if idx < 0 || idx >= len(d.Headings) {
		return Section{}, false
	}
	h := d.Headings[idx]
	end := len(d.Lines)
	for _, next := range d.Headings[idx+1:] {
		if next.Level <= h.Level {
			end = next.Line - 1
			break
		}
	}
	return Section{Heading: h, Start: h.Line - 1, End: end}, true
}

// Section returns the section for h, located by its line number.
// It returns the zero Section when no heading on that line exists.
func (d *Document) Section(h Heading) Section {
	for i, candidate := range d.Headings {
		if candidate.Line == h.Line {
			if s, ok := d.SectionAt(i); ok {
				return s
			}
		}
	}
	return Section{}
}
