// Package chart renders compact Unicode bar charts for the terminal.
package chart

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Bar is one labelled value.
type Bar struct {
	Label string
	Value float64
}

// Chart is a titled collection of bars.
type Chart struct {
	Title string
	Bars  []Bar
}

const maxBars = 10

var partialBlocks = []rune{'▏', '▎', '▍', '▌', '▋', '▊', '▉'}

// Render draws a chart using full and partial block characters. Width is the
// bar area in characters; values above the cap are listed as a remainder.
func Render(c Chart, width int) string {
	if width <= 0 {
		width = 24
	}
	if width < 8 {
		width = 8
	}
	if width > 40 {
		width = 40
	}

	var b strings.Builder
	if c.Title != "" {
		b.WriteString(c.Title)
		b.WriteByte('\n')
	}
	if len(c.Bars) == 0 {
		b.WriteString("(no data)")
		return b.String()
	}

	shown := c.Bars
	if len(shown) > maxBars {
		shown = shown[:maxBars]
	}
	labelWidth := 0
	maxValue := 0.0
	valueWidth := 1
	for _, bar := range shown {
		if w := len([]rune(bar.Label)); w > labelWidth {
			labelWidth = w
		}
		if bar.Value > maxValue {
			maxValue = bar.Value
		}
		if w := len(FormatNumber(bar.Value)); w > valueWidth {
			valueWidth = w
		}
	}
	if labelWidth > 16 {
		labelWidth = 16
	}

	for _, bar := range shown {
		label := truncate(bar.Label, labelWidth)
		value := bar.Value
		if value < 0 {
			value = 0
		}
		filled := 0.0
		if maxValue > 0 {
			filled = value / maxValue * float64(width*8)
		}
		units := int(math.Round(filled))
		if units == 0 && bar.Value > 0 {
			units = 1
		}
		if units > width*8 {
			units = width * 8
		}
		full := units / 8
		part := units % 8

		fmt.Fprintf(&b, "%-*s %s", labelWidth, label, strings.Repeat("█", full))
		if part > 0 {
			b.WriteRune(partialBlocks[part-1])
		}
		fmt.Fprintf(&b, " %*s\n", valueWidth, FormatNumber(bar.Value))
	}
	if len(c.Bars) > len(shown) {
		fmt.Fprintf(&b, "  … %d more\n", len(c.Bars)-len(shown))
	}
	return strings.TrimRight(b.String(), "\n")
}

// FormatNumber renders whole numbers with thousands separators and other
// numbers with two decimals.
func FormatNumber(value float64) string {
	negative := value < 0
	if negative {
		value = -value
	}
	var raw string
	if math.Abs(value-math.Round(value)) < 0.005 {
		raw = strconv.FormatInt(int64(math.Round(value)), 10)
	} else {
		raw = strconv.FormatFloat(value, 'f', 2, 64)
	}

	parts := strings.SplitN(raw, ".", 2)
	whole := parts[0]
	var grouped strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			grouped.WriteByte(',')
		}
		grouped.WriteRune(r)
	}
	out := grouped.String()
	if len(parts) == 2 {
		out += "." + parts[1]
	}
	if negative {
		out = "-" + out
	}
	return out
}

func truncate(s string, limit int) string {
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	if limit <= 1 {
		return string(runes[:limit])
	}
	return string(runes[:limit-1]) + "…"
}
