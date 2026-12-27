package markdown

import (
	"reflect"
	"testing"
)

func TestParseLinks(t *testing.T) {
	links := ParseLinks("See [[Note]] and ![[Image#Section|Alias]] and [[#^block1]] and [[Unclosed")
	want := []Link{
		{Raw: "[[Note]]", Kind: "link", Target: "Note"},
		{Raw: "![[Image#Section|Alias]]", Kind: "embed", Target: "Image", Heading: "Section", Alias: "Alias"},
		{Raw: "[[#^block1]]", Kind: "link", Target: "", Block: "block1"},
	}
	if !reflect.DeepEqual(links, want) {
		t.Fatalf("ParseLinks = %+v, want %+v", links, want)
	}
	links = ParseLinks("[[a/b.md#H D|a]]")
	if len(links) != 1 || links[0].Target != "a/b.md" || links[0].Heading != "H D" || links[0].Alias != "a" {
		t.Fatalf("ParseLinks path = %+v", links)
	}
	if got := ParseLinks("no links here"); len(got) != 0 {
		t.Fatalf("ParseLinks no links = %+v", got)
	}
}

func TestDocumentLinksExcludeHidden(t *testing.T) {
	doc := Parse("# H\n[[Real]]\n```\n[[Fenced]]\n```\n%%\n[[Hidden]]\n%%\n![[Emb]]\n")
	links := doc.Links()
	if len(links) != 2 || links[0].Raw != "[[Real]]" || links[0].Line != 2 || links[1].Kind != "embed" || links[1].Line != 9 {
		t.Fatalf("Links = %+v, want Real at line 2 and embed at line 9", links)
	}
}

func TestDocumentTags(t *testing.T) {
	doc := Parse("---\ntitle: T\ntags:\n  - alpha\n  - a/b\n---\n# Heading\nBody #inline and #a-b_c #nested/deep\n%%\n#hidden\n%%\n")
	want := []Tag{
		{Name: "alpha", Line: 4},
		{Name: "a/b", Line: 5},
		{Name: "inline", Line: 8},
		{Name: "a-b_c", Line: 8},
		{Name: "nested/deep", Line: 8},
	}
	if !reflect.DeepEqual(doc.Tags(), want) {
		t.Fatalf("Tags = %+v, want %+v", doc.Tags(), want)
	}
	// Flow list and scalar tags.
	doc = Parse("---\ntags: [one, two]\n---\n# H\n")
	if got := doc.Tags(); len(got) != 2 || got[0].Name != "one" || got[0].Line != 2 {
		t.Fatalf("flow tags = %+v", got)
	}
	doc = Parse("---\ntags: solo\n---\n# H\n")
	if got := doc.Tags(); len(got) != 1 || got[0].Name != "solo" {
		t.Fatalf("scalar tags = %+v", got)
	}
	// "#Heading" (tag directly after # in text) still counts only
	// when not part of a word; word#tag does not.
	doc = Parse("word#tag\n# Real\n")
	if got := doc.Tags(); len(got) != 0 {
		t.Fatalf("Tags = %+v, want none", got)
	}
	// Tags inside ``` and ~~~ fences are not tags.
	doc = Parse("visible #real\n```\n#in-fence\n```\n~~~\n#in-tilde\n~~~\n%%\n#in-comment\n%%\n")
	want = []Tag{{Name: "real", Line: 1}}
	if got := doc.Tags(); !reflect.DeepEqual(got, want) {
		t.Fatalf("Tags with fences = %+v, want %+v", got, want)
	}
}

func TestMasks(t *testing.T) {
	lines := []string{"# H", "```", "# fenced", "```", "%%", "# hidden", "%%", "visible"}
	fence, comment := Masks(lines, 0)
	wantFence := []bool{false, true, true, true, false, false, false, false}
	wantComment := []bool{false, false, false, false, true, true, true, false}
	if !reflect.DeepEqual(fence, wantFence) || !reflect.DeepEqual(comment, wantComment) {
		t.Fatalf("Masks fence=%v comment=%v, want %v / %v", fence, comment, wantFence, wantComment)
	}
}
