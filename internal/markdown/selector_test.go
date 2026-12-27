package markdown

import (
	"errors"
	"testing"
)

const selectorDoc = `# Alpha
intro
## Beta
beta body
### Gamma
gamma body
## Beta
second beta
### Gamma
second gamma
# Delta
## Beta
delta beta
`

func TestSelectorChains(t *testing.T) {
	doc := Parse(selectorDoc)
	// Two identical Alpha/Beta/Gamma chains exist; occurrence 1
	// picks the first.
	h, err := doc.FindHeading("Alpha/Beta/Gamma", SelectorOptions{Occurrence: 1})
	if err != nil || h.Line != 5 || h.Level != 3 {
		t.Fatalf("Alpha/Beta/Gamma occurrence 1 = %+v, %v; want line 5 level 3", h, err)
	}
	h, err = doc.FindHeading("Delta/Beta", SelectorOptions{})
	if err != nil || h.Line != 12 {
		t.Fatalf("Delta/Beta = %+v, %v; want line 12", h, err)
	}
	// Single segment matches any heading with that text: Beta is
	// ambiguous (three occurrences).
	if _, err := doc.FindHeading("Beta", SelectorOptions{}); !errors.Is(err, ErrAmbiguous) {
		t.Fatalf("Beta: err = %v, want ErrAmbiguous", err)
	}
	// Chain with a wrong parent is not found.
	if _, err := doc.FindHeading("Delta/Beta/Gamma", SelectorOptions{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Delta/Beta/Gamma: err = %v, want ErrNotFound", err)
	}
	if _, err := doc.FindHeading("Alpha/Gamma", SelectorOptions{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Alpha/Gamma: err = %v, want ErrNotFound (Gamma is under Beta)", err)
	}
}

func TestSelectorCaseSensitivity(t *testing.T) {
	doc := Parse(selectorDoc)
	if _, err := doc.FindHeading("alpha/beta/gamma", SelectorOptions{Occurrence: 1}); err != nil {
		t.Fatalf("case-insensitive chain: %v", err)
	}
	if _, err := doc.FindHeading("alpha/beta/gamma", SelectorOptions{CaseSensitive: true}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("case-sensitive mismatch: err = %v, want ErrNotFound", err)
	}
	if _, err := doc.FindHeading("Alpha/Beta/Gamma", SelectorOptions{CaseSensitive: true, Occurrence: 1}); err != nil {
		t.Fatalf("case-sensitive exact: %v", err)
	}
}

func TestSelectorLevelFilter(t *testing.T) {
	doc := Parse(selectorDoc)
	// Occurrence 1 without level filter is the level-2 Beta.
	h, err := doc.FindHeading("Alpha/Beta", SelectorOptions{Occurrence: 1})
	if err != nil || h.Line != 3 || h.Level != 2 {
		t.Fatalf("Alpha/Beta occurrence 1 = %+v, %v; want line 3", h, err)
	}
	// The Gamma chain at level 3 matches; filtering for level 2
	// finds nothing (level filters only the final heading).
	h, err = doc.FindHeading("Alpha/Beta/Gamma", SelectorOptions{Level: 3, Occurrence: 1})
	if err != nil || h.Line != 5 {
		t.Fatalf("Gamma level 3 occurrence 1 = %+v, %v; want line 5", h, err)
	}
	if _, err := doc.FindHeading("Alpha/Beta/Gamma", SelectorOptions{Level: 2}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Gamma level 2: err = %v, want ErrNotFound", err)
	}
	// "Beta" at level 2 is ambiguous among three; level 3 has none.
	if _, err := doc.FindHeading("Beta", SelectorOptions{Level: 2}); !errors.Is(err, ErrAmbiguous) {
		t.Fatalf("Beta level 2: err = %v, want ErrAmbiguous", err)
	}
	if _, err := doc.FindHeading("Beta", SelectorOptions{Level: 3}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Beta level 3: err = %v, want ErrNotFound", err)
	}
}

func TestSelectorOccurrenceAndAmbiguity(t *testing.T) {
	doc := Parse(selectorDoc)
	// Two identical Alpha/Beta chains.
	var ambErr *AmbiguousError
	if _, err := doc.FindHeading("Alpha/Beta", SelectorOptions{}); !errors.As(err, &ambErr) {
		t.Fatalf("Alpha/Beta: err = %v, want *AmbiguousError", err)
	} else if len(ambErr.Matches) != 2 || ambErr.Matches[0].Line != 3 || ambErr.Matches[1].Line != 7 {
		t.Fatalf("AmbiguousError matches = %+v, want lines 3 and 7", ambErr.Matches)
	}
	h, err := doc.FindHeading("Alpha/Beta", SelectorOptions{Occurrence: 2})
	if err != nil || h.Line != 7 {
		t.Fatalf("Alpha/Beta occurrence 2 = %+v, %v; want line 7", h, err)
	}
	h, err = doc.FindHeading("Alpha/Beta/Gamma", SelectorOptions{Occurrence: 2})
	if err != nil || h.Line != 9 {
		t.Fatalf("Alpha/Beta/Gamma occurrence 2 = %+v, %v; want line 9", h, err)
	}
	if _, err := doc.FindHeading("Alpha/Beta", SelectorOptions{Occurrence: 3}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("occurrence 3 of 2: err = %v, want ErrNotFound", err)
	}
}

func TestSelectorInvalid(t *testing.T) {
	doc := Parse(selectorDoc)
	for _, sel := range []string{"", "  ", "Alpha//Beta", "/Alpha", "Alpha/"} {
		if _, err := doc.FindHeading(sel, SelectorOptions{}); !errors.Is(err, ErrInvalidSelector) {
			t.Fatalf("selector %q: err = %v, want ErrInvalidSelector", sel, err)
		}
	}
	if _, err := doc.FindHeading("Alpha", SelectorOptions{Level: 7}); !errors.Is(err, ErrInvalidSelector) {
		t.Fatalf("level 7: err = %v, want ErrInvalidSelector", err)
	}
	if _, err := doc.FindHeading("Alpha", SelectorOptions{Occurrence: -1}); !errors.Is(err, ErrInvalidSelector) {
		t.Fatalf("occurrence -1: err = %v, want ErrInvalidSelector", err)
	}
	if _, err := doc.FindHeading("Missing", SelectorOptions{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Missing: err = %v, want ErrNotFound", err)
	}
}

func TestFindSection(t *testing.T) {
	doc := Parse(selectorDoc)
	s, err := doc.FindSection("Alpha/Beta/Gamma", SelectorOptions{Occurrence: 1})
	if err != nil {
		t.Fatalf("FindSection: %v", err)
	}
	if s.Heading.Text != "Gamma" || s.Text(doc) != "### Gamma\ngamma body" {
		t.Fatalf("FindSection = %+v text %q", s, s.Text(doc))
	}
	if _, err := doc.FindSection("Nope", SelectorOptions{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("FindSection missing: err = %v, want ErrNotFound", err)
	}
}

func TestResolveAlias(t *testing.T) {
	doc := Parse(selectorDoc)
	h, err := doc.Resolve("Delta", SelectorOptions{})
	if err != nil || h.Line != 11 {
		t.Fatalf("Resolve(Delta) = %+v, %v; want line 11", h, err)
	}
}
