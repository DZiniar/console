package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestSeedAskCheck(t *testing.T) {
	root := t.TempDir()
	base := []string{
		"--db", filepath.Join(root, "console.db"),
		"--demo-dir", filepath.Join(root, "demo"),
		"--content", filepath.Join(root, "content"),
	}

	var stdout, stderr bytes.Buffer
	if err := run(append(base, "seed"), &stdout, &stderr); err != nil {
		t.Fatalf("seed: %v\n%s", err, stderr.String())
	}
	if !strings.Contains(stdout.String(), "64 orders") {
		t.Fatalf("seed output:\n%s", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if err := run(append(base, "ask", "Revenue by region"), &stdout, &stderr); err != nil {
		t.Fatalf("ask: %v\n%s", err, stderr.String())
	}
	output := stdout.String()
	if !strings.Contains(output, "Revenue by region") || !strings.Contains(output, "█") {
		t.Fatalf("ask output:\n%s", output)
	}

	stdout.Reset()
	stderr.Reset()
	if err := run(append(base, "--check"), &stdout, &stderr); err != nil {
		t.Fatalf("check: %v\n%s", err, stdout.String())
	}
	if strings.Count(stdout.String(), "ok  ") != 5 {
		t.Fatalf("check output:\n%s", stdout.String())
	}
}

func TestVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if err := run([]string{"--version"}, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), version) {
		t.Fatalf("version output = %q", stdout.String())
	}
}

func TestAskRequiresQuestion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if err := run([]string{"ask"}, &stdout, &stderr); err == nil {
		t.Fatal("expected an error")
	}
}

func TestUnknownCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if err := run([]string{"nonsense"}, &stdout, &stderr); err == nil {
		t.Fatal("expected an error")
	}
}

func TestHelpFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if err := run([]string{"--help"}, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stderr.String(), "Usage:") {
		t.Fatalf("help output:\n%s", stderr.String())
	}
}
