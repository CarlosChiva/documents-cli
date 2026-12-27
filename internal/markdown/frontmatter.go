package markdown

import (
	"fmt"
	"strconv"
	"strings"
)

// Values parses the frontmatter block into a map of scalars
// (string, bool, number) and lists of scalars. It reports an
// error on constructs outside that subset (nested mappings,
// flow mappings, unbalanced flow lists, lines without "key:").
func (f *Frontmatter) Values() (map[string]any, error) {
	if f == nil {
		return nil, fmt.Errorf("no frontmatter")
	}
	return ParseFrontmatterValues(f.Lines)
}

// ParseFrontmatterValues parses frontmatter lines (the lines
// between the "---" delimiters) into a map. Duplicate keys keep
// the last value; an empty value with no following block list
// becomes nil (JSON null). An empty input returns an empty,
// non-nil map.
func ParseFrontmatterValues(lines []string) (map[string]any, error) {
	result := make(map[string]any)
	i := 0
	for i < len(lines) {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			i++
			continue
		}
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			return nil, fmt.Errorf("unexpected indented line: %q", line)
		}
		idx := strings.Index(line, ":")
		if idx <= 0 || (idx+1 < len(line) && line[idx+1] != ' ' && line[idx+1] != '\t') {
			return nil, fmt.Errorf("malformed frontmatter line: %q", line)
		}
		key := strings.TrimSpace(line[:idx])
		if key == "" {
			return nil, fmt.Errorf("malformed frontmatter line: %q", line)
		}
		valueStr := strings.TrimSpace(line[idx+1:])
		if valueStr != "" {
			value, err := parseFrontmatterValue(valueStr)
			if err != nil {
				return nil, fmt.Errorf("key %q: %w", key, err)
			}
			result[key] = value
			i++
			continue
		}
		// Empty value: a block list may follow.
		items, next, err := parseBlockList(lines, i+1)
		if err != nil {
			return nil, fmt.Errorf("key %q: %w", key, err)
		}
		if items != nil {
			result[key] = items
			i = next
			continue
		}
		result[key] = nil
		i = next
	}
	return result, nil
}

// parseBlockList collects "- item" lines starting at index from.
// It returns nil items (and from) when no list item follows.
// On success it returns the items and the index of the first
// line after the list.
func parseBlockList(lines []string, from int) ([]any, int, error) {
	var items []any
	j := from
	for j < len(lines) {
		trimmed := strings.TrimSpace(lines[j])
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			j++
			continue
		}
		if trimmed != "-" && !strings.HasPrefix(trimmed, "- ") && !strings.HasPrefix(trimmed, "-\t") {
			break
		}
		itemStr := strings.TrimSpace(strings.TrimPrefix(trimmed, "-"))
		var item any
		if itemStr != "" {
			value, err := parseFrontmatterValue(itemStr)
			if err != nil {
				return nil, from, err
			}
			item = value
		}
		items = append(items, item)
		j++
	}
	if len(items) == 0 {
		return nil, from, nil
	}
	return items, j, nil
}

func parseFrontmatterValue(value string) (any, error) {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "[") {
		if !strings.HasSuffix(value, "]") {
			return nil, fmt.Errorf("unbalanced flow list: %q", value)
		}
		inner := strings.TrimSpace(value[1 : len(value)-1])
		if inner == "" {
			return []any{}, nil
		}
		parts, err := splitFlowList(inner)
		if err != nil {
			return nil, err
		}
		items := make([]any, 0, len(parts))
		for _, part := range parts {
			item, err := parseScalar(part)
			if err != nil {
				return nil, err
			}
			items = append(items, item)
		}
		return items, nil
	}
	if strings.HasPrefix(value, "{") {
		return nil, fmt.Errorf("nested mappings are not supported: %q", value)
	}
	return parseScalar(value)
}

// splitFlowList splits a flow list body on commas outside
// single or double quotes.
func splitFlowList(inner string) ([]string, error) {
	var parts []string
	var current strings.Builder
	var quote byte
	for i := 0; i < len(inner); i++ {
		c := inner[i]
		if quote != 0 {
			current.WriteByte(c)
			if c == quote {
				// '' inside a single-quoted scalar is an escaped
				// quote, not the terminator.
				if quote == '\'' && i+1 < len(inner) && inner[i+1] == '\'' {
					current.WriteByte(inner[i+1])
					i++
					continue
				}
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
			current.WriteByte(c)
		case ',':
			parts = append(parts, current.String())
			current.Reset()
		default:
			current.WriteByte(c)
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("unterminated quote in flow list: %q", inner)
	}
	return append(parts, current.String()), nil
}

// ParseFrontmatterScalar parses one YAML-subset value (scalar or
// flow list) as produced by --set / --frontmatter handling.
func ParseFrontmatterScalar(raw string) (any, error) {
	return parseFrontmatterValue(strings.TrimSpace(raw))
}

// FormatFrontmatterScalar renders a scalar (string, bool, number
// or nil) as YAML. Lists are rendered by callers as block lists.
func FormatFrontmatterScalar(v any) string {
	switch value := v.(type) {
	case nil:
		return "null"
	case bool:
		if value {
			return "true"
		}
		return "false"
	case int:
		return strconv.Itoa(value)
	case int64:
		return strconv.FormatInt(value, 10)
	case float64:
		return strconv.FormatFloat(value, 'g', -1, 64)
	case string:
		if needsYAMLQuoting(value) {
			return strconv.Quote(value)
		}
		return value
	default:
		return fmt.Sprintf("%v", value)
	}
}

func needsYAMLQuoting(s string) bool {
	if s == "" || s != strings.TrimSpace(s) {
		return true
	}
	switch strings.ToLower(s) {
	case "true", "false", "null", "~":
		return true
	}
	if strings.Contains(s, ": ") || strings.HasSuffix(s, ":") || strings.Contains(s, " #") ||
		strings.HasPrefix(s, "#") || strings.HasPrefix(s, "-") || strings.HasPrefix(s, "[") ||
		strings.HasPrefix(s, "{") || strings.ContainsAny(s, "\"'") {
		return true
	}
	if _, err := strconv.ParseInt(s, 10, 64); err == nil {
		return true
	}
	if _, err := strconv.ParseFloat(s, 64); err == nil && strings.ContainsAny(s, "0123456789") {
		return true
	}
	return false
}

// parseScalar converts an unquoted or quoted scalar to a string,
// bool, number or nil.
func parseScalar(raw string) (any, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, nil
	}
	if s[0] == '\'' || s[0] == '"' {
		if len(s) < 2 || s[len(s)-1] != s[0] {
			return nil, fmt.Errorf("unterminated quoted string: %q", s)
		}
	}
	if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' {
		return strings.ReplaceAll(s[1:len(s)-1], "''", "'"), nil
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		unquoted, err := strconv.Unquote(s)
		if err != nil {
			return nil, fmt.Errorf("invalid quoted string: %q", s)
		}
		return unquoted, nil
	}
	// Trailing comment: "value # comment".
	if idx := strings.Index(s, " #"); idx >= 0 {
		s = strings.TrimSpace(s[:idx])
		if s == "" {
			return nil, nil
		}
	}
	switch strings.ToLower(s) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	case "null", "~":
		return nil, nil
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return int(n), nil
	}
	if strings.EqualFold(s, "inf") || strings.EqualFold(s, "+inf") ||
		strings.EqualFold(s, "-inf") || strings.EqualFold(s, "nan") {
		return s, nil
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil && strings.ContainsAny(s, "0123456789") {
		return f, nil
	}
	return s, nil
}
