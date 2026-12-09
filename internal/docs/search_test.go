package docs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadAndSearch(t *testing.T) {
	dir := t.TempDir()
	writeDoc(t, dir, "security.md", "# Security notes\n\nRotate secrets and keep tokens out of git.\n")
	writeDoc(t, dir, "data.md", "# Data guide\n\nThe orders table stores revenue in cents.\n")
	writeDoc(t, dir, "ops.md", "# Operations\n\nRun the seed command before starting.\n")

	documents, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(documents) != 3 {
		t.Fatalf("documents = %d, want 3", len(documents))
	}
	if documents[0].Title != "Data guide" {
		t.Fatalf("first title = %q", documents[0].Title)
	}

	hits, err := Search(dir, "security secrets tokens")
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) == 0 || hits[0].Document.Name != "security.md" {
		t.Fatalf("hits = %+v", hits)
	}
	if !strings.Contains(strings.ToLower(hits[0].Excerpt), "secrets") {
		t.Fatalf("excerpt = %q", hits[0].Excerpt)
	}
	if strings.HasPrefix(hits[0].Excerpt, "#") {
		t.Fatalf("excerpt should not be a heading: %q", hits[0].Excerpt)
	}

	hits, err = Search(dir, "orders revenue")
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) == 0 || hits[0].Document.Name != "data.md" {
		t.Fatalf("hits = %+v", hits)
	}

	hits, err = Search(dir, "what is the of")
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 0 {
		t.Fatalf("stopword query returned %+v", hits)
	}
}

func TestSearchResultsAreCapped(t *testing.T) {
	var documents []Document
	for i := 0; i < 6; i++ {
		documents = append(documents, Document{
			Name:  "doc" + string(rune('a'+i)) + ".md",
			Title: "Revenue",
			Body:  "Revenue and orders",
		})
	}
	hits := SearchDocuments(documents, "revenue")
	if len(hits) != 3 {
		t.Fatalf("hits = %d, want 3", len(hits))
	}
}

func TestLoadEmptyDirectory(t *testing.T) {
	if _, err := Load(t.TempDir()); err == nil {
		t.Fatal("expected empty directory to fail")
	}
}

func writeDoc(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
