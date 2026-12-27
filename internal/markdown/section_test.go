package markdown

import "testing"

const nestedDoc = `# A
a body
## B
b body
### C
c body
## D
d body
# E
e body
`

func TestSectionsNested(t *testing.T) {
	doc := Parse(nestedDoc)
	// Heading order: A(1), B(3), C(5), D(7), E(9).
	cases := []struct {
		idx      int
		startEnd [2]int
		text     string
	}{
		{0, [2]int{0, 8}, "# A\na body\n## B\nb body\n### C\nc body\n## D\nd body"},
		{1, [2]int{2, 6}, "## B\nb body\n### C\nc body"},
		{2, [2]int{4, 6}, "### C\nc body"},
		{3, [2]int{6, 8}, "## D\nd body"},
		{4, [2]int{8, 10}, "# E\ne body"},
	}
	for _, c := range cases {
		s, ok := doc.SectionAt(c.idx)
		if !ok {
			t.Fatalf("SectionAt(%d): not ok", c.idx)
		}
		if s.Start != c.startEnd[0] || s.End != c.startEnd[1] {
			t.Fatalf("SectionAt(%d) range = %d:%d, want %v", c.idx, s.Start, s.End, c.startEnd)
		}
		if s.Text(doc) != c.text {
			t.Fatalf("SectionAt(%d) text = %q, want %q", c.idx, s.Text(doc), c.text)
		}
	}
}

func TestSectionByHeadingAndBounds(t *testing.T) {
	doc := Parse(nestedDoc)
	s := doc.Section(doc.Headings[2]) // C
	if s.Heading.Text != "C" || s.StartLine() != 5 || s.EndLine() != 6 {
		t.Fatalf("Section(C) = %+v, want lines 5-6", s)
	}
	if s.Body(doc) != "c body" {
		t.Fatalf("Section(C).Body = %q, want %q", s.Body(doc), "c body")
	}
	if _, ok := doc.SectionAt(len(doc.Headings)); ok {
		t.Fatal("SectionAt out of range: want not ok")
	}
	if _, ok := doc.SectionAt(-1); ok {
		t.Fatal("SectionAt(-1): want not ok")
	}
	if got := doc.Section(Heading{Line: 999}); got != (Section{}) {
		t.Fatalf("Section(unknown) = %+v, want zero", got)
	}
	// A heading with no body.
	doc = Parse("# Only\n")
	s, _ = doc.SectionAt(0)
	if s.Text(doc) != "# Only" || s.Body(doc) != "" {
		t.Fatalf("single heading section = %q / %q", s.Text(doc), s.Body(doc))
	}
}
