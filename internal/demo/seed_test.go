package demo

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/DZiniar/console/content"
	"github.com/DZiniar/console/internal/sqlguard"
)

func TestSeedCreatesDeterministicData(t *testing.T) {
	root := t.TempDir()
	demoDir := filepath.Join(root, "demo")
	contentDir := filepath.Join(root, "content")

	report, err := Seed(demoDir, contentDir)
	if err != nil {
		t.Fatal(err)
	}
	if report.Documents != 4 || report.Orders != 64 || report.Tickets != 48 || report.Candidates != 40 {
		t.Fatalf("unexpected report: %+v", report)
	}
	for _, name := range content.Names {
		body, err := os.ReadFile(filepath.Join(contentDir, name))
		if err != nil {
			t.Fatal(err)
		}
		embedded, err := content.FS.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if string(body) != string(embedded) {
			t.Fatalf("%s does not match the embedded copy", name)
		}
	}

	first := map[string]string{
		Commerce:   dumpTable(t, FilePath(demoDir, Commerce), "orders"),
		Support:    dumpTable(t, FilePath(demoDir, Support), "tickets"),
		Recruiting: dumpTable(t, FilePath(demoDir, Recruiting), "candidates"),
	}

	secondReport, err := Seed(demoDir, contentDir)
	if err != nil {
		t.Fatal(err)
	}
	if secondReport != report {
		t.Fatalf("second report = %+v, want %+v", secondReport, report)
	}
	for name, want := range first {
		if got := dumpTable(t, FilePath(demoDir, name), tableFor(name)); got != want {
			t.Fatalf("%s changed after reseeding", name)
		}
	}
}

func TestSeedCountsMatchQueries(t *testing.T) {
	root := t.TempDir()
	demoDir := filepath.Join(root, "demo")
	if _, err := Seed(demoDir, filepath.Join(root, "content")); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name  string
		table string
		query string
	}{
		{Commerce, "orders", "SELECT COUNT(*) AS n FROM orders WHERE status = 'paid'"},
		{Support, "tickets", "SELECT COUNT(*) AS n FROM tickets WHERE first_response_minutes > 0"},
		{Recruiting, "candidates", "SELECT COUNT(*) AS n FROM candidates WHERE years_experience > 0"},
	}
	for _, tc := range cases {
		engine, err := sqlguard.Open(tc.name, FilePath(demoDir, tc.name))
		if err != nil {
			t.Fatal(err)
		}
		result, err := engine.Query(context.Background(), tc.query)
		engine.Close()
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Rows) != 1 {
			t.Fatalf("%s: rows = %d", tc.name, len(result.Rows))
		}
		if fmt.Sprint(result.Rows[0][0]) == "0" {
			t.Fatalf("%s: unexpected zero count", tc.name)
		}
	}
}

func dumpTable(t *testing.T, path, table string) string {
	t.Helper()
	engine, err := sqlguard.Open("dump", path)
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	result, err := engine.Query(context.Background(), "SELECT * FROM "+table+" ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprint(result.Rows)
}

func tableFor(database string) string {
	switch database {
	case Commerce:
		return "orders"
	case Support:
		return "tickets"
	default:
		return "candidates"
	}
}
