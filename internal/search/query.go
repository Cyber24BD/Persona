package search

import (
	"regexp"
	"strings"
	"unicode"
)

var htmlTagRe = regexp.MustCompile(`(?s)<[^>]*>`)

// queryTerms splits a free-text query into safe tokenizer-compatible terms.
// Punctuation and FTS operators are discarded, so arbitrary user input can
// never produce an FTS5 syntax error.
func queryTerms(raw string) []string {
	var terms []string
	var b strings.Builder
	seen := map[string]bool{}
	flush := func() {
		if b.Len() == 0 {
			return
		}
		term := b.String()
		b.Reset()
		key := strings.ToLower(term)
		if seen[key] {
			return
		}
		seen[key] = true
		terms = append(terms, term)
	}
	for _, r := range raw {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || r == '_' {
			b.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return terms
}

// ftsQuery turns safe terms into an FTS5 query where every term is a quoted
// prefix token. Space-separated terms are AND-ed by FTS5 by default.
func ftsQuery(terms []string) string {
	parts := make([]string, 0, len(terms))
	for _, term := range terms {
		term = strings.ReplaceAll(term, `"`, `""`)
		if term == "" {
			continue
		}
		parts = append(parts, `"`+term+`"*`)
	}
	return strings.Join(parts, " ")
}

func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

// cleanSnippet strips HTML tags, Markdown-ish formatting and line breaks and
// collapses whitespace into a plain single-line text excerpt.
func cleanSnippet(s string) string {
	s = htmlTagRe.ReplaceAllString(s, " ")
	s = strings.Map(func(r rune) rune {
		switch r {
		case '\r', '\n', '\t':
			return ' '
		case '#', '*', '`', '_', '~', '>':
			return -1
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

func lowerRunes(s string) []rune {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		out = append(out, unicode.ToLower(r))
	}
	return out
}

func indexRunes(haystack, needle []rune) int {
	if len(needle) == 0 || len(haystack) < len(needle) {
		return -1
	}
	for i := 0; i <= len(haystack)-len(needle); i++ {
		match := true
		for j := range needle {
			if haystack[i+j] != needle[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

func findMatchRuneIndex(text []rune, terms []string) int {
	lower := make([]rune, len(text))
	for i, r := range text {
		lower[i] = unicode.ToLower(r)
	}
	best := -1
	for _, term := range terms {
		needle := lowerRunes(strings.TrimSpace(term))
		if len(needle) == 0 {
			continue
		}
		idx := indexRunes(lower, needle)
		if idx >= 0 && (best < 0 || idx < best) {
			best = idx
		}
	}
	return best
}

const snippetRunes = 150

// makeSnippet builds a plain-text excerpt around the first matching term.
func makeSnippet(title, body string, terms []string) string {
	text := cleanSnippet(body)
	if text == "" {
		text = cleanSnippet(title)
	}
	if text == "" {
		return ""
	}
	runes := []rune(text)
	if len(runes) <= snippetRunes {
		return text
	}
	idx := findMatchRuneIndex(runes, terms)
	start := 0
	if idx >= 0 {
		start = idx - 40
		if start < 0 {
			start = 0
		}
		if start+snippetRunes > len(runes) {
			start = len(runes) - snippetRunes
		}
	}
	end := start + snippetRunes
	excerpt := strings.TrimSpace(string(runes[start:end]))
	if start > 0 {
		excerpt = "…" + excerpt
	}
	if end < len(runes) {
		excerpt += "…"
	}
	return excerpt
}
