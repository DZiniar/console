// Package content bundles the Markdown notes shipped with Console.
package content

import "embed"

// FS contains the four canonical note files.
//
//go:embed *.md
var FS embed.FS

// Names lists the bundled notes in a stable order.
var Names = []string{
	"overview.md",
	"data-guide.md",
	"security.md",
	"operations.md",
}
