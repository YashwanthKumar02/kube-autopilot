package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const maxRunbookChars = 4000

// searchRunbooks scores each markdown file by how often the query's words (3+ letters)
// occur in it and returns the best two.
// shortcut: keyword counting, no stemming or embeddings; fine for a handful of runbooks,
// switch to embedding search when there are hundreds.
func searchRunbooks(dir, query string) (string, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.md"))
	if err != nil || len(files) == 0 {
		return "", fmt.Errorf("no runbooks found in %s", dir)
	}
	var terms []string
	for _, w := range strings.Fields(strings.ToLower(query)) {
		if w = strings.Trim(w, `.,:;!?"'()`); len(w) >= 3 {
			terms = append(terms, w)
		}
	}

	type hit struct {
		name  string
		score int
		body  string
	}
	var hits []hit
	var names []string
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return "", err
		}
		name, body := filepath.Base(f), string(b)
		names = append(names, name)
		lower, score := strings.ToLower(body), 0
		for _, t := range terms {
			score += strings.Count(lower, t)
		}
		if score > 0 {
			hits = append(hits, hit{name, score, body})
		}
	}
	if len(hits) == 0 {
		return "No runbook matched. Available: " + strings.Join(names, ", "), nil
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })

	var out strings.Builder
	for _, h := range hits[:min(2, len(hits))] {
		body := h.body
		if len(body) > maxRunbookChars {
			body = body[:maxRunbookChars] + "\n[truncated]"
		}
		fmt.Fprintf(&out, "=== %s (score %d) ===\n%s\n", h.name, h.score, body)
	}
	return out.String(), nil
}
