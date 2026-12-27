package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"documents-cli/internal/markdown"
)

// searchHit is one output row. Scope "ctx" marks context lines.
type searchHit struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Scope   string `json:"scope"`
	Excerpt string `json:"excerpt"`
}

type searchOptions struct {
	scope         string
	format        string
	paths         []string
	tag           string
	hasTag        bool
	heading       string
	hasHeading    bool
	max           int
	context       int
	caseSensitive bool
	regex         bool
	matcher       *searchMatcher
}

type searchMatcher struct {
	query         string
	caseSensitive bool
	re            *regexp.Regexp
}

func (m *searchMatcher) matchText(s string) bool {
	if m.re != nil {
		return m.re.MatchString(s)
	}
	if m.caseSensitive {
		return strings.Contains(s, m.query)
	}
	return strings.Contains(strings.ToLower(s), strings.ToLower(m.query))
}

// matchTag compares a tag name to the query (leading "#" ignored).
func (m *searchMatcher) matchTag(name, tagQuery string) bool {
	tagQuery = strings.TrimPrefix(tagQuery, "#")
	if m.re != nil {
		return m.re.MatchString(name)
	}
	if m.caseSensitive {
		return name == tagQuery
	}
	return strings.EqualFold(name, tagQuery)
}

// runSearch implements `doc search <query> [...]`.
func runSearch(args []string, preRoot string, hasPre bool, cwd string, stdout, stderr io.Writer) int {
	opts := searchOptions{scope: "all", format: "lines", max: 20}
	afterRoot, hasAfter, rest, ok := parseRootFlags(args)
	if !ok {
		fmt.Fprintln(stderr, "doc search: --root requires a value")
		return exitUsage
	}
	for _, arg := range rest {
		if arg == "-h" || arg == "--help" {
			printSearchUsage(stdout)
			return exitOK
		}
	}
	var remaining []string
	if opts.paths, remaining, ok = parseRepeatedStringFlag(rest, "path"); !ok {
		fmt.Fprintln(stderr, "doc search: --path requires a value")
		return exitUsage
	}
	if opts.tag, opts.hasTag, remaining, ok = extractStringFlag(remaining, "tag"); !ok {
		fmt.Fprintln(stderr, "doc search: --tag requires a non-empty value")
		return exitUsage
	}
	if opts.heading, opts.hasHeading, remaining, ok = extractStringFlag(remaining, "heading"); !ok {
		fmt.Fprintln(stderr, "doc search: --heading requires a non-empty value")
		return exitUsage
	}
	if scope, present, rest, ok2 := extractStringFlag(remaining, "scope"); !ok2 {
		fmt.Fprintln(stderr, "doc search: --scope requires a value")
		return exitUsage
	} else {
		if present {
			opts.scope = scope
		}
		remaining = rest
	}
	if opts.format, remaining, ok = parseFormatFlag(remaining, "lines"); !ok {
		fmt.Fprintln(stderr, "doc search: --format must be lines or json")
		return exitUsage
	}
	if opts.max, _, remaining, ok = parseIntFlag(remaining, "max", 0, 0); !ok {
		fmt.Fprintln(stderr, "doc search: --max must be a non-negative integer")
		return exitUsage
	}
	if opts.context, _, remaining, ok = parseIntFlag(remaining, "context", 0, 0); !ok {
		fmt.Fprintln(stderr, "doc search: --context must be a non-negative integer")
		return exitUsage
	}
	if opts.caseSensitive, remaining, ok = parseBoolFlag(remaining, "case-sensitive"); !ok {
		fmt.Fprintln(stderr, "doc search: --case-sensitive takes true or false")
		return exitUsage
	}
	if opts.regex, remaining, ok = parseBoolFlag(remaining, "regex"); !ok {
		fmt.Fprintln(stderr, "doc search: --regex takes true or false")
		return exitUsage
	}
	if len(remaining) == 0 {
		fmt.Fprintln(stderr, "doc search: a query is required")
		return exitUsage
	}
	for _, arg := range remaining {
		if strings.HasPrefix(arg, "-") {
			fmt.Fprintf(stderr, "doc search: unknown flag %q\n", arg)
			return exitUsage
		}
	}
	opts.scope = normalizeScope(opts.scope)
	if opts.scope == "" {
		fmt.Fprintln(stderr, "doc search: --scope must be headings, body, links, tags, frontmatter or all")
		return exitUsage
	}
	for _, pattern := range opts.paths {
		if !validatePathGlob(pattern) {
			fmt.Fprintf(stderr, "doc search: invalid --path pattern %q\n", pattern)
			return exitUsage
		}
	}
	if opts.hasHeading && !validSelectorShape(opts.heading) {
		fmt.Fprintf(stderr, "doc search: invalid --heading selector %q\n", opts.heading)
		return exitUsage
	}
	query := strings.Join(remaining, " ")
	if query == "" {
		fmt.Fprintln(stderr, "doc search: a query is required")
		return exitUsage
	}
	opts.matcher = &searchMatcher{query: query, caseSensitive: opts.caseSensitive}
	if opts.regex {
		pattern := query
		if !opts.caseSensitive {
			pattern = "(?i)" + pattern
		}
		re, err := regexp.Compile(pattern)
		if err != nil {
			fmt.Fprintf(stderr, "doc search: invalid regex: %v\n", err)
			return exitUsage
		}
		opts.matcher.re = re
	}
	effective, hasEffective := effectiveRoot(preRoot, hasPre, afterRoot, hasAfter)
	rootPath, code := resolveReadRoot(cwd, effective, hasEffective, stderr)
	if code != exitOK {
		return code
	}
	files, err := walkMarkdownFiles(rootPath)
	if err != nil {
		fmt.Fprintf(stderr, "doc search: cannot scan root: %v\n", err)
		return exitUsage
	}
	var hits []searchHit
	for _, display := range files {
		if opts.max > 0 && len(hits) >= opts.max {
			break
		}
		if len(opts.paths) > 0 && !anyGlobMatches(opts.paths, display) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(rootPath, filepath.FromSlash(display)))
		if err != nil {
			fmt.Fprintf(stderr, "doc search: cannot read %s: %v\n", display, err)
			return exitUsage
		}
		doc := markdown.ParseBytes(data)
		if opts.hasTag && !hasTag(doc, opts.tag, opts.matcher) {
			continue
		}
		sectionStart, sectionEnd := -1, len(doc.Lines)
		if opts.hasHeading {
			section, err := doc.FindSection(opts.heading, markdown.SelectorOptions{CaseSensitive: opts.caseSensitive})
			if err != nil {
				continue // files without the heading are skipped
			}
			sectionStart, sectionEnd = section.Start, section.End
		}
		hits = append(hits, searchFile(doc, display, &opts, sectionStart, sectionEnd)...)
		if opts.max > 0 && len(hits) > opts.max {
			hits = hits[:opts.max]
		}
	}
	if opts.format == "json" {
		if hits == nil {
			hits = []searchHit{}
		}
		data, err := json.Marshal(hits)
		if err != nil {
			fmt.Fprintf(stderr, "doc search: cannot encode JSON: %v\n", err)
			return exitWrite
		}
		fmt.Fprintf(stdout, "%s\n", data)
		return exitOK
	}
	for _, hit := range hits {
		fmt.Fprintf(stdout, "%s:%d:%s:%s\n", hit.File, hit.Line, hit.Scope, hit.Excerpt)
	}
	return exitOK
}

func normalizeScope(scope string) string {
	switch scope {
	case "headings", "body", "links", "tags", "frontmatter", "all":
		return scope
	}
	return ""
}

func validSelectorShape(selector string) bool {
	if strings.TrimSpace(selector) == "" {
		return false
	}
	for _, part := range strings.Split(selector, "/") {
		if strings.TrimSpace(part) == "" {
			return false
		}
	}
	return true
}

func anyGlobMatches(patterns []string, p string) bool {
	for _, pattern := range patterns {
		if matchPathGlob(pattern, p) {
			return true
		}
	}
	return false
}

func hasTag(doc *markdown.Document, tag string, m *searchMatcher) bool {
	for _, t := range doc.Tags() {
		if m.matchTag(t.Name, tag) {
			return true
		}
	}
	return false
}

func searchFile(doc *markdown.Document, display string, opts *searchOptions, sectionStart, sectionEnd int) []searchHit {
	fence, comment := markdown.Masks(doc.Lines, doc.BodyStart())
	headingsByLine := make(map[int]markdown.Heading, len(doc.Headings))
	for _, h := range doc.Headings {
		headingsByLine[h.Line] = h
	}
	tagsByLine := make(map[int][]string)
	for _, t := range doc.Tags() {
		tagsByLine[t.Line] = append(tagsByLine[t.Line], t.Name)
	}
	var hits []searchHit
	emitted := make(map[int]bool)
	emitCtx := func(j int) {
		if !emitted[j] {
			emitted[j] = true
			hits = append(hits, searchHit{File: display, Line: j + 1, Scope: "ctx", Excerpt: strings.TrimSpace(doc.Lines[j])})
		}
	}
	for i := 0; i < len(doc.Lines); i++ {
		if i < sectionStart || i >= sectionEnd {
			continue
		}
		line := doc.Lines[i]
		isFrontmatter := doc.Frontmatter != nil && i < doc.Frontmatter.EndLine-1
		heading, isHeading := headingsByLine[i+1]
		hitScope, ok, isBody := searchLine(line, isFrontmatter, heading, isHeading, fence[i], comment[i], tagsByLine[i+1], opts)
		if !ok {
			continue
		}
		excerpt := strings.TrimSpace(line)
		if hitScope == "headings" {
			excerpt = heading.Text
		}
		if opts.context > 0 && isBody {
			for j := max(i-opts.context, sectionStart, 0); j < i; j++ {
				emitCtx(j)
			}
			emitted[i] = true
			hits = append(hits, searchHit{File: display, Line: i + 1, Scope: hitScope, Excerpt: excerpt})
			for j := i + 1; j <= min(i+opts.context, sectionEnd-1, len(doc.Lines)-1); j++ {
				emitCtx(j)
			}
			continue
		}
		emitted[i] = true
		hits = append(hits, searchHit{File: display, Line: i + 1, Scope: hitScope, Excerpt: excerpt})
	}
	return hits
}

// searchLine reports whether a line matches under opts.scope and
// returns the scope to report and whether it is a body hit
// (eligible for --context).
func searchLine(line string, isFrontmatter bool, heading markdown.Heading, isHeading bool, inFence, inComment bool, tags []string, opts *searchOptions) (scope string, ok bool, isBody bool) {
	m := opts.matcher
	matchLine := func() bool { return m.matchText(line) }
	matchHeading := func() bool { return isHeading && m.matchText(heading.Text) }
	matchTags := func() bool {
		for _, name := range tags {
			if m.matchTag(name, m.query) {
				return true
			}
		}
		return false
	}
	containsLink := func() bool { return len(markdown.ParseLinks(line)) > 0 }
	switch opts.scope {
	case "frontmatter":
		if isFrontmatter && matchLine() {
			return "frontmatter", true, false
		}
	case "headings":
		if matchHeading() {
			return "headings", true, false
		}
	case "body":
		if !isFrontmatter && !inComment && matchLine() {
			return "body", true, true
		}
	case "links":
		if !isFrontmatter && !inFence && !inComment && containsLink() && matchLine() {
			return "links", true, false
		}
	case "tags":
		if len(tags) > 0 && matchTags() {
			return "tags", true, false
		}
	case "all":
		if isFrontmatter && matchLine() {
			return "frontmatter", true, false
		}
		if matchHeading() {
			return "headings", true, false
		}
		if len(tags) > 0 && matchTags() {
			return "tags", true, false
		}
		if !isFrontmatter && !inFence && !inComment && containsLink() && matchLine() {
			return "links", true, false
		}
		if !isFrontmatter && !inComment && matchLine() {
			return "body", true, true
		}
	}
	return "", false, false
}

// parseRepeatedStringFlag collects every --name value.
func parseRepeatedStringFlag(args []string, name string) (values []string, rest []string, ok bool) {
	rest = make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--"+name:
			if i+1 >= len(args) {
				return nil, nil, false
			}
			i++
			values = append(values, args[i])
		case strings.HasPrefix(args[i], "--"+name+"="):
			values = append(values, strings.TrimPrefix(args[i], "--"+name+"="))
		default:
			rest = append(rest, args[i])
		}
	}
	return values, rest, true
}

func printSearchUsage(w io.Writer) {
	fmt.Fprintf(w, `Usage: doc search <query> [--scope headings|body|links|tags|frontmatter|all]
                      [--path <glob> ...] [--tag <tag>] [--heading <selector>]
                      [--max N] [--context N] [--case-sensitive] [--regex]
                      [--format lines|json]

Search all .md files under the root. Multiple query words are
joined with a space. Zero hits produce no output, exit 0.
`)
}
