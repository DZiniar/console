// Package sqlguard validates and runs read-only SQL against the demo databases.
package sqlguard

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Guard validates a single read-only SQL statement.
type Guard struct {
	MaxLength int
}

// DefaultMaxLength bounds the size of an accepted query.
const DefaultMaxLength = 4096

var mutatingKeywords = regexp.MustCompile(`(?i)\b(abort|alter|analyze|attach|begin|commit|create|delete|detach|drop|end|insert|load_extension|pragma|reindex|release|replace|rollback|savepoint|trigger|update|vacuum)\b`)

// Check rejects comments, stacked statements, mutating keywords and anything
// that is not a single SELECT or WITH statement.
func (g Guard) Check(query string) error {
	limit := g.MaxLength
	if limit <= 0 {
		limit = DefaultMaxLength
	}
	if strings.TrimSpace(query) == "" {
		return errors.New("query is empty")
	}
	if len([]rune(query)) > limit {
		return fmt.Errorf("query is longer than %d characters", limit)
	}
	if strings.ContainsRune(query, '\x00') {
		return errors.New("query contains a NUL byte")
	}

	clean, err := stripLiterals(query)
	if err != nil {
		return err
	}
	clean = strings.TrimSpace(clean)
	if clean == "" {
		return errors.New("query is empty")
	}
	first := strings.ToLower(strings.TrimLeft(strings.Fields(clean)[0], "("))
	if first != "select" && first != "with" {
		return errors.New("only SELECT or WITH statements are allowed")
	}
	if match := mutatingKeywords.FindString(clean); match != "" {
		return fmt.Errorf("keyword %q is not allowed", strings.ToUpper(match))
	}
	return nil
}

// stripLiterals replaces quoted strings and identifiers with spaces, rejects
// comments and rejects anything after a trailing semicolon.
func stripLiterals(query string) (string, error) {
	var b strings.Builder
	b.Grow(len(query))
	runes := []rune(query)
	var quote rune

	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if quote != 0 {
			if r == quote {
				if i+1 < len(runes) && runes[i+1] == quote {
					b.WriteString("  ")
					i++
					continue
				}
				quote = 0
			}
			b.WriteRune(' ')
			continue
		}

		switch r {
		case '\'', '"', '`':
			quote = r
			b.WriteRune(' ')
		case '-':
			if i+1 < len(runes) && runes[i+1] == '-' {
				return "", errors.New("comments are not allowed")
			}
			b.WriteRune(r)
		case '/':
			if i+1 < len(runes) && runes[i+1] == '*' {
				return "", errors.New("comments are not allowed")
			}
			b.WriteRune(r)
		case ';':
			if strings.TrimSpace(string(runes[i+1:])) != "" {
				return "", errors.New("only one statement is allowed")
			}
			b.WriteRune(' ')
			i = len(runes)
		default:
			b.WriteRune(r)
		}
	}
	if quote != 0 {
		return "", errors.New("unterminated quoted string")
	}
	return b.String(), nil
}
