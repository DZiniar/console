package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/DZiniar/console/internal/demo"
	"github.com/DZiniar/console/internal/sqlguard"
)

// IsDatabase reports whether name is a seeded demo database.
func IsDatabase(name string) bool {
	for _, candidate := range demo.Databases {
		if name == candidate {
			return true
		}
	}
	return false
}

// DatabaseForQuery picks a demo database from table names in a query.
func DatabaseForQuery(query string) string {
	lower := strings.ToLower(query)
	switch {
	case strings.Contains(lower, "ticket"), strings.Contains(lower, "support"):
		return demo.Support
	case strings.Contains(lower, "candidate"), strings.Contains(lower, "recruit"):
		return demo.Recruiting
	default:
		return demo.Commerce
	}
}

// RunSQL validates and runs a user-supplied read-only query. When database is
// empty it is inferred from the query text. The table is optional so answers
// can stay compact while explicit /sql output shows rows.
func (a *Agent) RunSQL(ctx context.Context, database, query string, includeTable bool) []Event {
	database = strings.ToLower(strings.TrimSpace(database))
	if database == "" {
		database = DatabaseForQuery(query)
	}
	if !IsDatabase(database) {
		return []Event{
			errorEvent(fmt.Sprintf("Unknown database %q. Use commerce, support or recruiting.", database)),
			doneEvent(),
		}
	}

	events := []Event{
		statusEvent("Checking read-only SQL"),
		toolEvent("guard · " + database),
	}
	engine, err := sqlguard.Open(database, demo.FilePath(a.DemoDir, database))
	if err != nil {
		return append(events, errorEvent(databaseError(database, err)), doneEvent())
	}
	defer engine.Close()

	result, err := engine.Query(ctx, query)
	if err != nil {
		return append(events, errorEvent("SQL rejected: "+err.Error()), doneEvent())
	}
	events = append(events,
		toolEvent(fmt.Sprintf("sql · %s · %d rows · %s", database, len(result.Rows), shortDuration(result.Elapsed))),
	)
	if includeTable {
		events = append(events, textEvent(FormatTable(result, 12)))
	} else {
		events = append(events, textEvent(summarize("SQL result", result, true)))
	}
	if a.Charts {
		if c := chartFromResult("Query chart", result); c != nil {
			events = append(events, Event{Kind: EventChart, Chart: c})
		}
	}
	return append(events, doneEvent())
}

// FormatTable renders a plain text table with numeric columns right-aligned.
func FormatTable(result sqlguard.Result, maxRows int) string {
	if maxRows <= 0 {
		maxRows = 12
	}
	if len(result.Rows) == 0 {
		return "No rows."
	}
	shown := result.Rows
	if len(shown) > maxRows {
		shown = shown[:maxRows]
	}

	widths := make([]int, len(result.Columns))
	for i, column := range result.Columns {
		widths[i] = len([]rune(column))
	}
	cells := make([][]string, len(shown))
	numeric := make([]bool, len(result.Columns))
	for i := range numeric {
		numeric[i] = true
	}
	for r, row := range shown {
		cells[r] = make([]string, len(result.Columns))
		for c := range result.Columns {
			value := formatValue(row[c])
			value = strings.Join(strings.Fields(value), " ")
			cells[r][c] = value
			if _, ok := asFloat(row[c]); !ok {
				numeric[c] = false
			}
			if w := len([]rune(value)); w > widths[c] {
				widths[c] = w
			}
		}
	}
	for c := range widths {
		if widths[c] > 32 {
			widths[c] = 32
		}
	}

	var b strings.Builder
	for c, column := range result.Columns {
		if c > 0 {
			b.WriteString("  ")
		}
		b.WriteString(pad(column, widths[c], false))
	}
	b.WriteByte('\n')
	for c := range result.Columns {
		if c > 0 {
			b.WriteString("  ")
		}
		b.WriteString(strings.Repeat("-", widths[c]))
	}
	b.WriteByte('\n')
	for _, row := range cells {
		for c, cell := range row {
			if c > 0 {
				b.WriteString("  ")
			}
			b.WriteString(pad(truncateCell(cell, widths[c]), widths[c], numeric[c]))
		}
		b.WriteByte('\n')
	}
	if len(shown) < len(result.Rows) {
		fmt.Fprintf(&b, "… %d more rows\n", len(result.Rows)-len(shown))
	}
	return strings.TrimRight(b.String(), "\n")
}

func pad(value string, width int, right bool) string {
	gap := width - len([]rune(value))
	if gap < 0 {
		gap = 0
	}
	if right {
		return strings.Repeat(" ", gap) + value
	}
	return value + strings.Repeat(" ", gap)
}

func truncateCell(value string, width int) string {
	runes := []rune(value)
	if len(runes) <= width {
		return value
	}
	if width <= 1 {
		return string(runes[:width])
	}
	return string(runes[:width-1]) + "…"
}
