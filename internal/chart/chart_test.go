package chart

import (
	"strings"
	"testing"
)

func TestFormatNumber(t *testing.T) {
	cases := map[float64]string{
		0:        "0",
		999:      "999",
		1000:     "1,000",
		1234567:  "1,234,567",
		12450.5:  "12,450.50",
		-3200:    "-3,200",
		0.256:    "0.26",
		10000000: "10,000,000",
	}
	for value, want := range cases {
		if got := FormatNumber(value); got != want {
			t.Errorf("FormatNumber(%v) = %q, want %q", value, got, want)
		}
	}
}

func TestRender(t *testing.T) {
	c := Chart{Title: "Revenue by region", Bars: []Bar{
		{Label: "APAC", Value: 60431},
		{Label: "AMER", Value: 56640},
		{Label: "EMEA", Value: 48856},
	}}
	out := Render(c, 24)
	if !strings.Contains(out, "Revenue by region") {
		t.Fatalf("missing title:\n%s", out)
	}
	if !strings.Contains(out, "████") {
		t.Fatalf("missing bars:\n%s", out)
	}
	if !strings.Contains(out, "60,431") || !strings.Contains(out, "APAC") {
		t.Fatalf("missing values:\n%s", out)
	}
	if !strings.Contains(out, "█") {
		t.Fatal("expected block characters")
	}
}

func TestRenderCapsBars(t *testing.T) {
	var c Chart
	for i := 0; i < 14; i++ {
		c.Bars = append(c.Bars, Bar{Label: "row", Value: float64(i + 1)})
	}
	out := Render(c, 10)
	if !strings.Contains(out, "4 more") {
		t.Fatalf("expected remainder note:\n%s", out)
	}
}

func TestRenderEmptyAndZero(t *testing.T) {
	if out := Render(Chart{}, 20); out != "(no data)" {
		t.Fatalf("empty = %q", out)
	}
	out := Render(Chart{Title: "Zero", Bars: []Bar{{Label: "a", Value: 0}}}, 20)
	if !strings.Contains(out, "a") || !strings.Contains(out, "0") {
		t.Fatalf("zero chart:\n%s", out)
	}
	if strings.Contains(out, "█") {
		t.Fatalf("zero chart should have no bars:\n%s", out)
	}
}
