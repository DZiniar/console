package agent

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DZiniar/console/internal/demo"
	"github.com/DZiniar/console/internal/sqlguard"
)

func TestClassify(t *testing.T) {
	cases := map[string]Route{
		"Revenue by region":                             RouteCommerce,
		"orders by status":                              RouteCommerce,
		"average first response by team":                RouteSupport,
		"tickets by priority":                           RouteSupport,
		"candidates by source":                          RouteRecruiting,
		"what does the security note say about secrets": RouteDocuments,
		"hello there":                                   RouteDocuments,
	}
	for question, want := range cases {
		if got := Classify(question); got != want {
			t.Errorf("Classify(%q) = %q, want %q", question, got, want)
		}
	}
}

func TestAnswerRoutes(t *testing.T) {
	local := seededAgent(t)
	ctx := context.Background()

	revenue := local.Answer(ctx, "Revenue by region")
	expectText(t, revenue, "Revenue by region")
	expectChart(t, revenue, 4)
	expectTool(t, revenue, "commerce")

	support := local.Answer(ctx, "Average first response by team")
	expectText(t, support, "Average first response by team")
	expectChart(t, support, 4)
	expectTool(t, support, "support")

	recruiting := local.Answer(ctx, "Candidates by source")
	expectText(t, recruiting, "Candidates by source")
	expectChart(t, recruiting, 5)
	expectTool(t, recruiting, "recruiting")

	documents := local.Answer(ctx, "What does the security note say about secrets?")
	expectText(t, documents, "Security and SQL safety")
	if hasKind(documents, EventChart) {
		t.Fatal("document answers should not carry a chart")
	}
}

func TestAnswerWithChartsOff(t *testing.T) {
	local := seededAgent(t)
	local.Charts = false
	events := local.Answer(context.Background(), "Revenue by region")
	if hasKind(events, EventChart) {
		t.Fatal("charts are disabled")
	}
}

func TestAnswerWithoutSeed(t *testing.T) {
	local := New(filepath.Join(t.TempDir(), "missing"), filepath.Join(t.TempDir(), "missing"))
	events := local.Answer(context.Background(), "Revenue by region")
	if !hasKind(events, EventError) {
		t.Fatalf("events = %+v", events)
	}
	expectText(t, events, "console seed")
}

func TestAnswerEmptyQuestion(t *testing.T) {
	events := New("", "").Answer(context.Background(), "   ")
	expectText(t, events, "Ask a question")
}

func TestRunSQL(t *testing.T) {
	local := seededAgent(t)
	events := local.RunSQL(context.Background(), "",
		"SELECT region, ROUND(SUM(total_cents) / 100.0, 2) AS revenue FROM orders WHERE status = 'paid' GROUP BY region ORDER BY revenue DESC", true)
	expectText(t, events, "region")
	expectText(t, events, "APAC")
	expectChart(t, events, 4)
	expectTool(t, events, "commerce")

	events = local.RunSQL(context.Background(), demo.Support, "SELECT COUNT(*) AS tickets FROM tickets", false)
	expectText(t, events, "SQL result")
	if hasKind(events, EventChart) {
		t.Fatal("single-column result should not chart")
	}
}

func TestRunSQLGuard(t *testing.T) {
	local := seededAgent(t)
	events := local.RunSQL(context.Background(), demo.Commerce, "DELETE FROM orders", true)
	expectText(t, events, "SQL rejected")
	if hasKind(events, EventChart) {
		t.Fatal("rejected query should not chart")
	}

	events = local.RunSQL(context.Background(), "payroll", "SELECT 1", true)
	expectText(t, events, "Unknown database")
}

func TestDatabaseForQuery(t *testing.T) {
	cases := map[string]string{
		"SELECT * FROM orders":     demo.Commerce,
		"SELECT * FROM tickets":    demo.Support,
		"select * from candidates": demo.Recruiting,
	}
	for query, want := range cases {
		if got := DatabaseForQuery(query); got != want {
			t.Errorf("DatabaseForQuery(%q) = %q, want %q", query, got, want)
		}
	}
}

func TestFormatTable(t *testing.T) {
	result := sqlResult(
		[]string{"region", "revenue"},
		[][]any{{"APAC", int64(60431)}, {"AMER", int64(56640)}},
	)
	out := FormatTable(result, 10)
	if !strings.Contains(out, "region") || !strings.Contains(out, "APAC") {
		t.Fatalf("table:\n%s", out)
	}
	if !strings.Contains(out, "60,431") {
		t.Fatalf("table should format numbers:\n%s", out)
	}
	if out := FormatTable(result, 1); !strings.Contains(out, "1 more rows") {
		t.Fatalf("expected remainder:\n%s", out)
	}
	if out := FormatTable(sqlResult([]string{"n"}, nil), 5); out != "No rows." {
		t.Fatalf("empty table = %q", out)
	}
}

func sqlResult(columns []string, rows [][]any) sqlguard.Result {
	return sqlguard.Result{Columns: columns, Rows: rows}
}

func seededAgent(t *testing.T) *Agent {
	t.Helper()
	root := t.TempDir()
	demoDir := filepath.Join(root, "demo")
	contentDir := filepath.Join(root, "content")
	if _, err := demo.Seed(demoDir, contentDir); err != nil {
		t.Fatal(err)
	}
	return New(demoDir, contentDir)
}

func expectText(t *testing.T, events []Event, fragment string) {
	t.Helper()
	for _, event := range events {
		if (event.Kind == EventText || event.Kind == EventError) && strings.Contains(event.Text, fragment) {
			return
		}
	}
	t.Fatalf("no text event contained %q: %+v", fragment, events)
}

func expectChart(t *testing.T, events []Event, bars int) {
	t.Helper()
	for _, event := range events {
		if event.Kind == EventChart && event.Chart != nil {
			if len(event.Chart.Bars) != bars {
				t.Fatalf("chart bars = %d, want %d", len(event.Chart.Bars), bars)
			}
			return
		}
	}
	t.Fatalf("no chart event: %+v", events)
}

func expectTool(t *testing.T, events []Event, fragment string) {
	t.Helper()
	for _, event := range events {
		if event.Kind == EventTool && strings.Contains(event.Text, fragment) {
			return
		}
	}
	t.Fatalf("no tool event contained %q: %+v", fragment, events)
}

func hasKind(events []Event, kind EventKind) bool {
	for _, event := range events {
		if event.Kind == kind {
			return true
		}
	}
	return false
}
