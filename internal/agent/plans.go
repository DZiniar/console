package agent

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
	"time"

	"github.com/DZiniar/console/internal/chart"
	"github.com/DZiniar/console/internal/demo"
	"github.com/DZiniar/console/internal/sqlguard"
)

type plan struct {
	db        string
	title     string
	query     string
	aggregate bool
}

func planFor(route Route, question string) plan {
	switch route {
	case RouteCommerce:
		return commercePlan(question)
	case RouteSupport:
		return supportPlan(question)
	case RouteRecruiting:
		return recruitingPlan(question)
	default:
		return commercePlan(question)
	}
}

func commercePlan(question string) plan {
	switch {
	case hasAny(question, "month", "months", "trend", "trends"):
		return plan{
			db: demo.Commerce, title: "Revenue by month", aggregate: true,
			query: `SELECT substr(created_at, 1, 7) AS month,
			               ROUND(SUM(total_cents) / 100.0, 2) AS revenue
			        FROM orders
			        WHERE status = 'paid'
			        GROUP BY month
			        ORDER BY month ASC`,
		}
	case hasAny(question, "product", "products"):
		return plan{
			db: demo.Commerce, title: "Revenue by product", aggregate: true,
			query: `SELECT product, ROUND(SUM(total_cents) / 100.0, 2) AS revenue
			        FROM orders
			        WHERE status = 'paid'
			        GROUP BY product
			        ORDER BY revenue DESC`,
		}
	case hasAny(question, "channel", "channels"):
		return plan{
			db: demo.Commerce, title: "Revenue by channel", aggregate: true,
			query: `SELECT channel, ROUND(SUM(total_cents) / 100.0, 2) AS revenue
			        FROM orders
			        WHERE status = 'paid'
			        GROUP BY channel
			        ORDER BY revenue DESC`,
		}
	case hasAny(question, "status", "statuses"):
		return plan{
			db: demo.Commerce, title: "Orders by status", aggregate: true,
			query: `SELECT status, COUNT(*) AS orders
			        FROM orders
			        GROUP BY status
			        ORDER BY orders DESC`,
		}
	default:
		return plan{
			db: demo.Commerce, title: "Revenue by region", aggregate: true,
			query: `SELECT region, ROUND(SUM(total_cents) / 100.0, 2) AS revenue
			        FROM orders
			        WHERE status = 'paid'
			        GROUP BY region
			        ORDER BY revenue DESC`,
		}
	}
}

func supportPlan(question string) plan {
	switch {
	case hasAny(question, "resolution", "resolved", "resolve", "close", "closing"):
		return plan{
			db: demo.Support, title: "Average resolution time by team",
			query: `SELECT team, ROUND(AVG(resolution_minutes), 1) AS avg_minutes
			        FROM tickets
			        GROUP BY team
			        ORDER BY avg_minutes ASC`,
		}
	case hasAny(question, "priority", "priorities"):
		return plan{
			db: demo.Support, title: "Tickets by priority", aggregate: true,
			query: `SELECT priority, COUNT(*) AS tickets
			        FROM tickets
			        GROUP BY priority
			        ORDER BY tickets DESC`,
		}
	case hasAny(question, "month", "months", "trend", "trends"):
		return plan{
			db: demo.Support, title: "Tickets by month", aggregate: true,
			query: `SELECT substr(created_at, 1, 7) AS month, COUNT(*) AS tickets
			        FROM tickets
			        GROUP BY month
			        ORDER BY month ASC`,
		}
	case hasAny(question, "status", "statuses"):
		return plan{
			db: demo.Support, title: "Tickets by status", aggregate: true,
			query: `SELECT status, COUNT(*) AS tickets
			        FROM tickets
			        GROUP BY status
			        ORDER BY tickets DESC`,
		}
	default:
		return plan{
			db: demo.Support, title: "Average first response by team",
			query: `SELECT team, ROUND(AVG(first_response_minutes), 1) AS avg_minutes
			        FROM tickets
			        GROUP BY team
			        ORDER BY avg_minutes ASC`,
		}
	}
}

func recruitingPlan(question string) plan {
	switch {
	case hasAny(question, "experience", "experienced", "years"):
		return plan{
			db: demo.Recruiting, title: "Average experience by role",
			query: `SELECT role, ROUND(AVG(years_experience), 1) AS avg_years
			        FROM candidates
			        GROUP BY role
			        ORDER BY avg_years DESC`,
		}
	case hasAny(question, "stage", "stages"):
		return plan{
			db: demo.Recruiting, title: "Candidates by stage", aggregate: true,
			query: `SELECT stage, COUNT(*) AS candidates
			        FROM candidates
			        GROUP BY stage
			        ORDER BY candidates DESC`,
		}
	case hasAny(question, "role", "roles"):
		return plan{
			db: demo.Recruiting, title: "Candidates by role", aggregate: true,
			query: `SELECT role, COUNT(*) AS candidates
			        FROM candidates
			        GROUP BY role
			        ORDER BY candidates DESC`,
		}
	default:
		return plan{
			db: demo.Recruiting, title: "Candidates by source", aggregate: true,
			query: `SELECT source, COUNT(*) AS candidates
			        FROM candidates
			        GROUP BY source
			        ORDER BY candidates DESC`,
		}
	}
}

func (a *Agent) executePlan(ctx context.Context, p plan) []Event {
	events := []Event{
		statusEvent("Querying " + p.db),
		toolEvent("sql · " + p.db),
	}
	engine, err := sqlguard.Open(p.db, demo.FilePath(a.DemoDir, p.db))
	if err != nil {
		return append(events, errorEvent(databaseError(p.db, err)), doneEvent())
	}
	defer engine.Close()

	result, err := engine.Query(ctx, p.query)
	if err != nil {
		return append(events, errorEvent("Query failed: "+err.Error()), doneEvent())
	}
	events = append(events,
		toolEvent(fmt.Sprintf("sql · %s · %d rows · %s", p.db, len(result.Rows), shortDuration(result.Elapsed))),
		textEvent(summarize(p.title, result, p.aggregate)),
	)
	if a.Charts {
		if c := chartFromResult(p.title, result); c != nil {
			events = append(events, Event{Kind: EventChart, Chart: c})
		}
	}
	return append(events, doneEvent())
}

func databaseError(name string, err error) string {
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Sprintf("Demo database %q is missing. Run \"console seed\" or /seed first.", name)
	}
	return fmt.Sprintf("Could not open demo database %q: %v", name, err)
}

func shortDuration(d time.Duration) string {
	if d < time.Millisecond {
		return "<1ms"
	}
	return fmt.Sprintf("%.1fms", float64(d.Microseconds())/1000)
}

func summarize(title string, result sqlguard.Result, aggregate bool) string {
	if len(result.Rows) == 0 {
		return title + ": no rows matched."
	}
	column := numericColumn(result)
	if column < 0 {
		return fmt.Sprintf("%s: %d rows.", title, len(result.Rows))
	}

	topLabel := formatValue(result.Rows[0][0])
	topValue, _ := asFloat(result.Rows[0][column])

	var b strings.Builder
	if aggregate {
		total := 0.0
		for _, row := range result.Rows {
			if value, ok := asFloat(row[column]); ok {
				total += value
			}
		}
		fmt.Fprintf(&b, "%s: %d rows, total %s. Top result: %s (%s).",
			title, len(result.Rows), chart.FormatNumber(total), topLabel, chart.FormatNumber(topValue))
	} else {
		fmt.Fprintf(&b, "%s: %d rows. Top result: %s (%s).",
			title, len(result.Rows), topLabel, chart.FormatNumber(topValue))
	}
	if result.Truncated {
		b.WriteString(" Results truncated.")
	}
	return b.String()
}

func chartFromResult(title string, result sqlguard.Result) *chart.Chart {
	column := numericColumn(result)
	if column < 0 || len(result.Rows) == 0 {
		return nil
	}
	c := &chart.Chart{Title: title}
	for _, row := range result.Rows {
		value, ok := asFloat(row[column])
		if !ok {
			continue
		}
		c.Bars = append(c.Bars, chart.Bar{Label: formatValue(row[0]), Value: value})
	}
	if len(c.Bars) == 0 {
		return nil
	}
	return c
}

func numericColumn(result sqlguard.Result) int {
	if len(result.Rows) == 0 {
		return -1
	}
	for column := 1; column < len(result.Columns); column++ {
		allNumeric := true
		for _, row := range result.Rows {
			if _, ok := asFloat(row[column]); !ok {
				allNumeric = false
				break
			}
		}
		if allNumeric {
			return column
		}
	}
	return -1
}

func asFloat(value any) (float64, bool) {
	switch v := value.(type) {
	case int64:
		return float64(v), true
	case int:
		return float64(v), true
	case float64:
		return v, true
	case string:
		n, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return n, err == nil
	case []byte:
		n, err := strconv.ParseFloat(strings.TrimSpace(string(v)), 64)
		return n, err == nil
	default:
		return 0, false
	}
}

func formatValue(value any) string {
	switch v := value.(type) {
	case nil:
		return "NULL"
	case int64:
		return chart.FormatNumber(float64(v))
	case int:
		return chart.FormatNumber(float64(v))
	case float64:
		return chart.FormatNumber(v)
	case string:
		return v
	case []byte:
		return string(v)
	default:
		return fmt.Sprint(v)
	}
}
