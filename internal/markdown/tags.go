package markdown

import (
	"regexp"
	"strings"
)

// Tag is one tag occurrence: a name without the leading "#"
// and the 1-based line it occurs on.
type Tag struct {
	Name string
	Line int
}

var inlineTagRe = regexp.MustCompile(`#([A-Za-z0-9_-]+(?:/[A-Za-z0-9_-]+)*)`)

// Tags returns every tag occurrence in document order: frontmatter
// tags (the "tags"/"tag" key, as a scalar, flow list or block
// list) and inline #tags in body lines. Heading lines contribute
// only tags inside their text, since "# Heading" has no tag char
// directly after "#". Comment and fenced lines are excluded.
func (d *Document) Tags() []Tag {
	var tags []Tag
	if d.Frontmatter != nil {
		tags = append(tags, frontmatterTags(d.Frontmatter)...)
	}
	fence, comment := Masks(d.Lines, d.BodyStart())
	for i := d.BodyStart(); i < len(d.Lines); i++ {
		if fence[i] || comment[i] {
			continue
		}
		for _, loc := range inlineTagRe.FindAllStringSubmatchIndex(d.Lines[i], -1) {
			// A "#" preceded by a word character or another
			// "#" is part of a word or a heading, not a tag.
			if loc[0] > 0 {
				prev := d.Lines[i][loc[0]-1]
				if prev == '#' || isTagWordChar(prev) {
					continue
				}
			}
			tags = append(tags, Tag{Name: d.Lines[i][loc[2]:loc[3]], Line: i + 1})
		}
	}
	return tags
}

func isTagWordChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' ||
		c >= '0' && c <= '9' || c == '_' || c == '-'
}

// frontmatterTags extracts tags from the "tags" (or "tag") key.
// Line numbers are absolute (1-based in the file).
func frontmatterTags(fm *Frontmatter) []Tag {
	var tags []Tag
	for idx, line := range fm.Lines {
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue
		}
		colon := strings.Index(line, ":")
		if colon <= 0 {
			continue
		}
		if key := strings.TrimSpace(line[:colon]); !strings.EqualFold(key, "tags") && !strings.EqualFold(key, "tag") {
			continue
		}
		lineNo := idx + 2 // fm line 0 is file line 1's content
		value := strings.TrimSpace(line[colon+1:])
		if value != "" {
			if parsed, err := parseFrontmatterValue(value); err == nil {
				for _, name := range scalarStrings(parsed) {
					tags = append(tags, Tag{Name: name, Line: lineNo})
				}
			}
			return tags
		}
		// Block list: following "- item" lines.
		for j := idx + 1; j < len(fm.Lines); j++ {
			trimmed := strings.TrimSpace(fm.Lines[j])
			if trimmed != "-" && !strings.HasPrefix(trimmed, "- ") && !strings.HasPrefix(trimmed, "-\t") {
				break
			}
			if item := strings.TrimSpace(strings.TrimPrefix(trimmed, "-")); item != "" {
				if parsed, err := parseScalar(item); err == nil {
					for _, name := range scalarStrings(parsed) {
						tags = append(tags, Tag{Name: name, Line: j + 2})
					}
				}
			} else {
				tags = append(tags, Tag{Name: "", Line: j + 2})
			}
		}
		return tags
	}
	return nil
}

func scalarStrings(v any) []string {
	switch value := v.(type) {
	case string:
		if value == "" {
			return nil
		}
		return []string{value}
	case []any:
		var names []string
		for _, item := range value {
			names = append(names, scalarStrings(item)...)
		}
		return names
	default:
		return nil
	}
}
