// Package docs loads the bundled Markdown notes and searches them by keyword.
package docs

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

// Document is one Markdown note.
type Document struct {
	Name  string
	Title string
	Body  string
}

// Hit is a scored search result with a short excerpt.
type Hit struct {
	Document Document
	Score    int
	Excerpt  string
}

// Load reads every regular .md file in dir, sorted by name.
func Load(dir string) ([]Document, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read content directory: %w", err)
	}
	var documents []Document
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".md") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		body, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", entry.Name(), err)
		}
		documents = append(documents, Document{
			Name:  entry.Name(),
			Title: titleOf(string(body), entry.Name()),
			Body:  string(body),
		})
	}
	sort.Slice(documents, func(i, j int) bool { return documents[i].Name < documents[j].Name })
	if len(documents) == 0 {
		return nil, fmt.Errorf("no Markdown notes in %s", dir)
	}
	return documents, nil
}

// Search loads dir and returns at most three matching notes, best first.
func Search(dir, query string) ([]Hit, error) {
	documents, err := Load(dir)
	if err != nil {
		return nil, err
	}
	return SearchDocuments(documents, query), nil
}

// SearchDocuments scores documents against a natural-language query.
func SearchDocuments(documents []Document, query string) []Hit {
	terms := uniqueTokens(query)
	if len(terms) == 0 {
		return nil
	}

	hits := make([]Hit, 0, len(documents))
	for _, doc := range documents {
		titleTokens := tokenSet(doc.Title)
		bodyCounts := tokenCounts(doc.Body)
		score := 0
		for _, term := range terms {
			if titleTokens[term] {
				score += 8
			}
			score += bodyCounts[term]
		}
		if score == 0 {
			continue
		}
		hits = append(hits, Hit{
			Document: doc,
			Score:    score,
			Excerpt:  bestExcerpt(doc.Body, terms),
		})
	}

	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].Score == hits[j].Score {
			return hits[i].Document.Name < hits[j].Document.Name
		}
		return hits[i].Score > hits[j].Score
	})
	if len(hits) > 3 {
		hits = hits[:3]
	}
	return hits
}

// TitleOf returns the first level-one heading, or a filename fallback.
func TitleOf(body, name string) string { return titleOf(body, name) }

func titleOf(body, name string) string {
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "# ") {
			if title := strings.TrimSpace(strings.TrimPrefix(line, "# ")); title != "" {
				return title
			}
		}
	}
	base := strings.TrimSuffix(name, filepath.Ext(name))
	base = strings.ReplaceAll(base, "-", " ")
	if base == "" {
		return "Untitled note"
	}
	return strings.ToUpper(base[:1]) + base[1:]
}

func bestExcerpt(body string, terms []string) string {
	paragraphs := strings.Split(body, "\n\n")
	best, bestScore := "", -1
	for _, paragraph := range paragraphs {
		text := collapse(paragraph)
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		score := 0
		counts := tokenCounts(text)
		for _, term := range terms {
			score += counts[term]
		}
		if score > bestScore {
			best, bestScore = text, score
		}
	}
	if best == "" {
		best = collapse(body)
	}
	return truncate(best, 260)
}

func collapse(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	return strings.Join(strings.Fields(s), " ")
}

func truncate(s string, limit int) string {
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	cut := string(runes[:limit])
	if i := strings.LastIndexByte(cut, ' '); i > limit/2 {
		cut = cut[:i]
	}
	return strings.TrimSpace(cut) + "…"
}

func uniqueTokens(s string) []string {
	seen := make(map[string]bool)
	var terms []string
	for _, token := range tokenize(s) {
		if stopwords[token] || seen[token] || len([]rune(token)) < 2 {
			continue
		}
		seen[token] = true
		terms = append(terms, token)
	}
	return terms
}

func tokenSet(s string) map[string]bool {
	set := make(map[string]bool)
	for _, token := range tokenize(s) {
		set[token] = true
	}
	return set
}

func tokenCounts(s string) map[string]int {
	counts := make(map[string]int)
	for _, token := range tokenize(s) {
		counts[token]++
	}
	return counts
}

func tokenize(s string) []string {
	var tokens []string
	var current []rune
	flush := func() {
		if len(current) > 0 {
			tokens = append(tokens, strings.ToLower(string(current)))
			current = current[:0]
		}
	}
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			current = append(current, r)
		} else {
			flush()
		}
	}
	flush()
	return tokens
}

var stopwords = map[string]bool{
	"a": true, "about": true, "all": true, "an": true, "and": true, "any": true,
	"are": true, "as": true, "at": true, "be": true, "been": true, "but": true,
	"by": true, "can": true, "could": true, "did": true, "do": true, "doc": true,
	"docs": true, "document": true, "documents": true, "does": true, "for": true,
	"from": true, "give": true, "had": true, "has": true, "have": true, "how": true,
	"i": true, "in": true, "into": true, "is": true, "it": true, "its": true,
	"list": true, "me": true, "more": true, "most": true, "note": true,
	"notes": true, "of": true, "on": true, "or": true, "over": true, "please": true,
	"say": true, "says": true, "show": true, "should": true, "summarise": true,
	"summarize": true, "tell": true, "that": true, "the": true, "these": true,
	"this": true, "those": true, "to": true, "under": true, "was": true,
	"we": true, "were": true, "what": true, "when": true, "where": true,
	"which": true, "who": true, "why": true, "will": true, "with": true,
	"would": true, "you": true,
}
