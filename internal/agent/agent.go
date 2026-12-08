// Package agent routes local questions to notes, demo databases and charts.
package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/DZiniar/console/internal/chart"
	"github.com/DZiniar/console/internal/docs"
)

// EventKind identifies one streamed agent event.
type EventKind string

// Event kinds streamed to the console.
const (
	EventStatus EventKind = "status"
	EventTool   EventKind = "tool"
	EventText   EventKind = "text"
	EventChart  EventKind = "chart"
	EventError  EventKind = "error"
	EventDone   EventKind = "done"
)

// Event is one step in a deterministic agent reply.
type Event struct {
	Kind  EventKind
	Text  string
	Chart *chart.Chart
}

// Agent answers questions over the bundled notes and demo databases.
type Agent struct {
	DemoDir    string
	ContentDir string
	Charts     bool
}

// New returns an agent with charts enabled.
func New(demoDir, contentDir string) *Agent {
	return &Agent{DemoDir: demoDir, ContentDir: contentDir, Charts: true}
}

// Answer classifies a question, runs one tool and returns the event stream.
func (a *Agent) Answer(ctx context.Context, question string) []Event {
	question = strings.TrimSpace(question)
	if question == "" {
		return []Event{errorEvent("Ask a question, or type /help for commands."), doneEvent()}
	}

	route := Classify(question)
	events := []Event{
		statusEvent("Routing question"),
		toolEvent("route · " + string(route)),
	}
	if route == RouteDocuments {
		return append(events, a.Documents(ctx, question)...)
	}
	return append(events, a.executePlan(ctx, planFor(route, question))...)
}

// Documents searches the bundled notes and streams matching excerpts.
func (a *Agent) Documents(_ context.Context, query string) []Event {
	query = strings.TrimSpace(query)
	events := []Event{
		statusEvent("Searching bundled notes"),
		toolEvent("docs · keyword search"),
	}
	if query == "" {
		return append(events, errorEvent("Usage: /docs <query>"), doneEvent())
	}

	hits, err := docs.Search(a.ContentDir, query)
	if err != nil {
		return append(events, errorEvent("Document search failed: "+err.Error()), doneEvent())
	}
	if len(hits) == 0 {
		events = append(events, textEvent(fmt.Sprintf(
			"No bundled note matched %q. Try /docs security, /docs operations or /help.", query,
		)))
		return append(events, doneEvent())
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Found %d note(s) for %q:", len(hits), query)
	for _, hit := range hits {
		fmt.Fprintf(&b, "\n\n%s (%s)\n%s", hit.Document.Title, hit.Document.Name, hit.Excerpt)
	}
	events = append(events, textEvent(b.String()))
	return append(events, doneEvent())
}

func statusEvent(text string) Event { return Event{Kind: EventStatus, Text: text} }
func toolEvent(text string) Event   { return Event{Kind: EventTool, Text: text} }
func textEvent(text string) Event   { return Event{Kind: EventText, Text: text} }
func errorEvent(text string) Event  { return Event{Kind: EventError, Text: text} }
func doneEvent() Event              { return Event{Kind: EventDone} }
