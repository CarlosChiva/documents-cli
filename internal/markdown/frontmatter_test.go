package markdown

import (
	"reflect"
	"testing"
)

func TestFrontmatterValuesScalarsAndLists(t *testing.T) {
	doc := Parse(`---
title: Hello World
draft: true
published: false
count: 42
ratio: 3.14
negative: -5
empty:
nothing: null
tags:
  - alpha
  - beta
  - 7
flow: [one, two, 3]
quoted: "He said \"hi\""
single: 'it''s'
date: 2026-12-27
---
# Head
`)
	values, err := doc.Frontmatter.Values()
	if err != nil {
		t.Fatalf("Values: %v", err)
	}
	want := map[string]any{
		"title":     "Hello World",
		"draft":     true,
		"published": false,
		"count":     42,
		"ratio":     3.14,
		"negative":  -5,
		"empty":     nil,
		"nothing":   nil,
		"tags":      []any{"alpha", "beta", 7},
		"flow":      []any{"one", "two", 3},
		"quoted":    `He said "hi"`,
		"single":    "it's",
		"date":      "2026-12-27",
	}
	if !reflect.DeepEqual(values, want) {
		t.Fatalf("Values = %#v, want %#v", values, want)
	}
}

func TestFrontmatterValuesEmptyAndComments(t *testing.T) {
	doc := Parse("---\n---\n# Head\n")
	values, err := doc.Frontmatter.Values()
	if err != nil || len(values) != 0 || values == nil {
		t.Fatalf("empty frontmatter values = %#v, err = %v; want non-nil empty map", values, err)
	}
	doc = Parse("---\n# a comment\n\ntitle: X # trailing\n---\n# Head\n")
	values, err = doc.Frontmatter.Values()
	if err != nil || values["title"] != "X" || len(values) != 1 {
		t.Fatalf("values = %#v, err = %v; want title only", values, err)
	}
	// Empty flow list and bare "-" list item.
	doc = Parse("---\nflow: []\nitems:\n  -\n  - x\n---\n# H\n")
	values, err = doc.Frontmatter.Values()
	if err != nil {
		t.Fatalf("Values: %v", err)
	}
	if !reflect.DeepEqual(values["flow"], []any{}) {
		t.Fatalf("flow = %#v, want empty []any{}", values["flow"])
	}
	if !reflect.DeepEqual(values["items"], []any{nil, "x"}) {
		t.Fatalf("items = %#v, want [nil x]", values["items"])
	}
}

func TestFrontmatterValuesErrors(t *testing.T) {
	cases := map[string]string{
		"no colon":        "---\njust a line\n---\n# H\n",
		"nested mapping":  "---\nauthor:\n  name: X\n---\n# H\n",
		"flow mapping":    "---\nauthor: {name: X}\n---\n# H\n",
		"unbalanced flow": "---\nflow: [a, b\n---\n# H\n",
		"bad quote":       `---` + "\nq: \"unterminated\n---\n# H\n",
	}
	for name, src := range cases {
		doc := Parse(src)
		if _, err := doc.Frontmatter.Values(); err == nil {
			t.Fatalf("%s: Values() = nil error, want error", name)
		}
	}
}
