package agent

import (
	"strings"
	"unicode"
)

// Route is the tool selected for a question.
type Route string

// Routes supported by the local agent.
const (
	RouteCommerce   Route = "commerce"
	RouteSupport    Route = "support"
	RouteRecruiting Route = "recruiting"
	RouteDocuments  Route = "documents"
)

var routeWords = map[Route][]string{
	RouteCommerce: {
		"revenue", "revenues", "sale", "sales", "order", "orders", "customer", "customers",
		"region", "regions", "product", "products", "commerce", "money", "amount", "amounts",
		"pricing", "price", "prices", "units", "channel", "channels", "paid", "pending",
		"refunded", "billing",
	},
	RouteSupport: {
		"ticket", "tickets", "support", "response", "responses", "sla", "team", "teams",
		"priority", "priorities", "resolution", "resolved", "reply", "replies", "helpdesk",
		"subject", "subjects", "triage",
	},
	RouteRecruiting: {
		"candidate", "candidates", "recruiting", "recruitment", "pipeline", "source", "sources",
		"stage", "stages", "hiring", "hire", "hires", "applicant", "applicants", "role", "roles",
		"interview", "interviews", "offer", "offers",
	},
	RouteDocuments: {
		"document", "documents", "doc", "docs", "note", "notes", "guide", "policy", "security",
		"secret", "secrets", "operations", "operation", "runbook", "overview", "readme",
		"markdown", "content", "explain", "summarise", "summarize", "vault",
	},
}

// Classify scores keywords and returns the best route. Unrecognised questions
// fall back to document search.
func Classify(question string) Route {
	tokens := tokenSet(question)
	best := RouteDocuments
	bestScore := 0
	for _, route := range []Route{RouteCommerce, RouteSupport, RouteRecruiting, RouteDocuments} {
		score := 0
		for _, word := range routeWords[route] {
			if tokens[word] {
				score++
			}
		}
		if score > bestScore {
			best, bestScore = route, score
		}
	}
	return best
}

func tokenSet(s string) map[string]bool {
	set := make(map[string]bool)
	var current []rune
	flush := func() {
		if len(current) > 0 {
			set[strings.ToLower(string(current))] = true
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
	return set
}

func hasAny(question string, words ...string) bool {
	tokens := tokenSet(question)
	for _, word := range words {
		if tokens[word] {
			return true
		}
	}
	return false
}
