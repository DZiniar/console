package main

import (
	"fmt"
	"io"
	"os"
)

const version = "0.1.0"

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "console:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	if len(args) > 0 && (args[0] == "--version" || args[0] == "-version") {
		fmt.Fprintf(stdout, "console %s\n", version)
		return nil
	}
	fmt.Fprintf(stdout, "console %s — local agent console\n", version)
	return nil
}
