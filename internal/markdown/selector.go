package markdown

import (
	"errors"
	"fmt"
	"strings"
)

// Errors for heading selector resolution. Callers map them to
// exit codes: ErrNotFound / ErrInvalidSelector -> 2,
// ErrAmbiguous -> 3.
var (
	ErrNotFound        = errors.New("heading not found")
	ErrAmbiguous       = errors.New("heading selector is ambiguous")
	ErrInvalidSelector = errors.New("invalid heading selector")
)

// AmbiguousError carries every heading matching a selector when
// no --occurrence disambiguates them, so callers can list the
// occurrences.
type AmbiguousError struct {
	Selector string
	Matches  []Heading
}

func (e *AmbiguousError) Error() string {
	parts := make([]string, len(e.Matches))
	for i, h := range e.Matches {
		parts[i] = fmt.Sprintf("line %d: %s", h.Line, h.Text)
	}
	return fmt.Sprintf("%s: %q has %d matches: %s",
		ErrAmbiguous, e.Selector, len(e.Matches), strings.Join(parts, "; "))
}

// Is reports whether target is the ErrAmbiguous sentinel.
func (e *AmbiguousError) Is(target error) bool { return target == ErrAmbiguous }

// SelectorOptions controls heading selector resolution.
type SelectorOptions struct {
	// Level filters the final heading only; 0 means any level.
	Level int
	// Occurrence is 1-based; 0 means unspecified (ambiguous
	// when there is more than one match).
	Occurrence    int
	CaseSensitive bool
}

// FindHeading resolves a selector path such as "A/B/C" against
// the document's headings. Each segment matches the heading text
// of a heading in the ancestor chain (nearest previous heading
// with a lower level), so a single segment matches any heading
// with that text and a chain matches a heading nested under the
// preceding segments. Matching is case-insensitive unless
// CaseSensitive is set. Level filters only the final heading.
//
// Multiple matches without Occurrence return an *AmbiguousError
// (errors.Is ErrAmbiguous); no match, an out-of-range occurrence
// or a malformed selector returns ErrNotFound or
// ErrInvalidSelector.
func (d *Document) FindHeading(selector string, opts SelectorOptions) (Heading, error) {
	segments, err := parseSelector(selector, opts)
	if err != nil {
		return Heading{}, err
	}
	var matches []Heading
	for i, h := range d.Headings {
		if opts.Level != 0 && h.Level != opts.Level {
			continue
		}
		if matchChain(d.headingChain(i), segments, opts.CaseSensitive) {
			matches = append(matches, h)
		}
	}
	if len(matches) == 0 {
		return Heading{}, fmt.Errorf("%w: %q", ErrNotFound, selector)
	}
	if opts.Occurrence != 0 {
		if opts.Occurrence > len(matches) {
			return Heading{}, fmt.Errorf("%w: %q occurrence %d (only %d match(es))",
				ErrNotFound, selector, opts.Occurrence, len(matches))
		}
		return matches[opts.Occurrence-1], nil
	}
	if len(matches) > 1 {
		return Heading{}, &AmbiguousError{Selector: selector, Matches: matches}
	}
	return matches[0], nil
}

// Resolve is an alias for FindHeading.
func (d *Document) Resolve(selector string, opts SelectorOptions) (Heading, error) {
	return d.FindHeading(selector, opts)
}

// FindSection resolves selector like FindHeading and returns the
// matching heading's section.
func (d *Document) FindSection(selector string, opts SelectorOptions) (Section, error) {
	h, err := d.FindHeading(selector, opts)
	if err != nil {
		return Section{}, err
	}
	return d.Section(h), nil
}

func parseSelector(selector string, opts SelectorOptions) ([]string, error) {
	if opts.Level < 0 || opts.Level > 6 {
		return nil, fmt.Errorf("%w: --level %d out of range 1-6", ErrInvalidSelector, opts.Level)
	}
	if opts.Occurrence < 0 {
		return nil, fmt.Errorf("%w: --occurrence %d is negative", ErrInvalidSelector, opts.Occurrence)
	}
	if strings.TrimSpace(selector) == "" {
		return nil, fmt.Errorf("%w: empty selector", ErrInvalidSelector)
	}
	raw := strings.Split(selector, "/")
	segments := make([]string, len(raw))
	for i, part := range raw {
		segments[i] = strings.TrimSpace(part)
		if segments[i] == "" {
			return nil, fmt.Errorf("%w: %q has an empty segment", ErrInvalidSelector, selector)
		}
	}
	return segments, nil
}

// headingChain returns the ancestor chain for the heading at
// index idx, from the topmost ancestor down to (and including)
// the heading itself. A heading's parent is the nearest previous
// heading with a strictly lower level.
func (d *Document) headingChain(idx int) []Heading {
	var chain []Heading
	for i := idx; i >= 0; {
		chain = append([]Heading{d.Headings[i]}, chain...)
		parent := -1
		for j := i - 1; j >= 0; j-- {
			if d.Headings[j].Level < d.Headings[i].Level {
				parent = j
				break
			}
		}
		if parent < 0 {
			break
		}
		i = parent
	}
	return chain
}

// matchChain reports whether the last len(segments) headings of
// chain match segments in order.
func matchChain(chain []Heading, segments []string, caseSensitive bool) bool {
	if len(chain) < len(segments) {
		return false
	}
	tail := chain[len(chain)-len(segments):]
	for i, segment := range segments {
		if caseSensitive {
			if tail[i].Text != segment {
				return false
			}
		} else if !strings.EqualFold(tail[i].Text, segment) {
			return false
		}
	}
	return true
}
