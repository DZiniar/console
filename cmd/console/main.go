package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DZiniar/console/internal/agent"
	"github.com/DZiniar/console/internal/chart"
	"github.com/DZiniar/console/internal/demo"
	"github.com/DZiniar/console/internal/docs"
	"github.com/DZiniar/console/internal/sqlguard"
	"github.com/DZiniar/console/internal/store"
	"github.com/DZiniar/console/internal/tui"
)

const version = "0.1.0"

type config struct {
	DBPath     string
	DemoDir    string
	ContentDir string
}

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "console:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	cfg := config{
		DBPath:     envOr("CONSOLE_DB", "./data/console.db"),
		DemoDir:    envOr("CONSOLE_DEMO_DIR", "./data/demo"),
		ContentDir: envOr("CONSOLE_CONTENT", "./content"),
	}

	fs := flag.NewFlagSet("console", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&cfg.DBPath, "db", cfg.DBPath, "conversation database path (env CONSOLE_DB)")
	fs.StringVar(&cfg.DemoDir, "demo-dir", cfg.DemoDir, "demo database directory (env CONSOLE_DEMO_DIR)")
	fs.StringVar(&cfg.ContentDir, "content", cfg.ContentDir, "Markdown notes directory (env CONSOLE_CONTENT)")
	checkFlag := fs.Bool("check", false, "verify the store, demo databases and notes, then exit")
	versionFlag := fs.Bool("version", false, "print the version and exit")
	fs.Usage = func() { fmt.Fprint(stderr, usageText) }
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *versionFlag {
		fmt.Fprintf(stdout, "console %s\n", version)
		return nil
	}

	command := "tui"
	rest := fs.Args()
	if *checkFlag {
		command = "check"
	}
	if len(rest) > 0 {
		command = rest[0]
	}

	switch command {
	case "tui":
		return runConsole(cfg)
	case "seed", "init":
		return runSeed(cfg, stdout)
	case "ask":
		return runAsk(cfg, rest[1:], stdout)
	case "check":
		return runCheck(cfg, stdout)
	case "threads":
		return runThreads(cfg, stdout)
	case "help":
		fmt.Fprint(stdout, usageText)
		return nil
	default:
		return fmt.Errorf("unknown command %q (try console help)", command)
	}
}

func runConsole(cfg config) error {
	st, err := store.Open(cfg.DBPath)
	if err != nil {
		return fmt.Errorf("open conversation store: %w", err)
	}
	defer st.Close()

	console := tui.New(tui.Config{
		Store:      st,
		Agent:      agent.New(cfg.DemoDir, cfg.ContentDir),
		DemoDir:    cfg.DemoDir,
		ContentDir: cfg.ContentDir,
	})
	program := tea.NewProgram(console, tea.WithAltScreen())
	if _, err := program.Run(); err != nil {
		return fmt.Errorf("run console: %w", err)
	}
	return nil
}

func runSeed(cfg config, stdout io.Writer) error {
	report, err := demo.Seed(cfg.DemoDir, cfg.ContentDir)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Seeded %d notes in %s\n", report.Documents, report.ContentDir)
	fmt.Fprintf(stdout, "  %-32s %d orders\n", demo.FilePath(cfg.DemoDir, demo.Commerce), report.Orders)
	fmt.Fprintf(stdout, "  %-32s %d tickets\n", demo.FilePath(cfg.DemoDir, demo.Support), report.Tickets)
	fmt.Fprintf(stdout, "  %-32s %d candidates\n", demo.FilePath(cfg.DemoDir, demo.Recruiting), report.Candidates)
	fmt.Fprintf(stdout, "Conversation store: %s\n", cfg.DBPath)
	return nil
}

func runAsk(cfg config, words []string, stdout io.Writer) error {
	question := strings.TrimSpace(strings.Join(words, " "))
	if question == "" {
		return errors.New("ask needs a question, for example: console ask \"Revenue by region\"")
	}

	local := agent.New(cfg.DemoDir, cfg.ContentDir)
	var lastError string
	for _, event := range local.Answer(context.Background(), question) {
		switch event.Kind {
		case agent.EventStatus:
			fmt.Fprintf(stdout, "status  %s\n", event.Text)
		case agent.EventTool:
			fmt.Fprintf(stdout, "tool    %s\n", event.Text)
		case agent.EventText:
			fmt.Fprintf(stdout, "\n%s\n", event.Text)
		case agent.EventChart:
			if event.Chart != nil {
				fmt.Fprintf(stdout, "\n%s\n", chart.Render(*event.Chart, 26))
			}
		case agent.EventError:
			lastError = event.Text
			fmt.Fprintf(stdout, "error   %s\n", event.Text)
		}
	}
	if lastError != "" {
		return errors.New(lastError)
	}
	return nil
}

func runCheck(cfg config, stdout io.Writer) error {
	failures := 0
	report := func(ok bool, format string, args ...any) {
		label := "ok  "
		if !ok {
			label = "fail"
			failures++
		}
		fmt.Fprintf(stdout, "%s  %s\n", label, fmt.Sprintf(format, args...))
	}

	st, err := store.Open(cfg.DBPath)
	if err != nil {
		report(false, "store %s: %v", cfg.DBPath, err)
	} else {
		threads, err := st.ListThreads(context.Background(), 1)
		if err != nil {
			report(false, "store %s: %v", cfg.DBPath, err)
		} else {
			report(true, "store %s (%d saved thread(s) shown)", cfg.DBPath, len(threads))
		}
		st.Close()
	}

	tables := map[string]string{
		demo.Commerce:   "orders",
		demo.Support:    "tickets",
		demo.Recruiting: "candidates",
	}
	for _, name := range demo.Databases {
		path := demo.FilePath(cfg.DemoDir, name)
		engine, err := sqlguard.Open(name, path)
		if err != nil {
			report(false, "%s: %v", path, err)
			continue
		}
		result, err := engine.Query(context.Background(), "SELECT COUNT(*) AS rows FROM "+tables[name])
		engine.Close()
		if err != nil {
			report(false, "%s: %v", path, err)
			continue
		}
		rows := "0"
		if len(result.Rows) > 0 {
			rows = fmt.Sprint(result.Rows[0][0])
		}
		report(true, "%s (%s rows)", path, rows)
	}

	documents, err := docs.Load(cfg.ContentDir)
	if err != nil {
		report(false, "notes %s: %v", cfg.ContentDir, err)
	} else {
		report(true, "notes %s (%d documents)", cfg.ContentDir, len(documents))
	}

	if failures > 0 {
		return fmt.Errorf("%d check(s) failed", failures)
	}
	return nil
}

func runThreads(cfg config, stdout io.Writer) error {
	st, err := store.Open(cfg.DBPath)
	if err != nil {
		return fmt.Errorf("open conversation store: %w", err)
	}
	defer st.Close()

	threads, err := st.ListThreads(context.Background(), 20)
	if err != nil {
		return err
	}
	if len(threads) == 0 {
		fmt.Fprintln(stdout, "No saved threads.")
		return nil
	}
	for _, thread := range threads {
		fmt.Fprintf(stdout, "%s  %-22s %s (%d msgs)\n",
			thread.ID, thread.UpdatedAt.Format("2006-01-02 15:04"), thread.Title, thread.MessageCount)
	}
	return nil
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

const usageText = `Console — a local, deterministic agent console.

Usage:
  console [flags]              start the interactive console
  console [flags] seed         write notes and rebuild the demo databases
  console [flags] ask <text>   answer one question and exit
  console [flags] check        verify the store, demo databases and notes
  console [flags] threads      list saved conversations
  console [flags] help         show this help

Flags:
  --db <path>        conversation database (default ./data/console.db)
  --demo-dir <path>  demo databases (default ./data/demo)
  --content <path>   Markdown notes (default ./content)
  --check            same as the check command
  --version          print the version

Environment:
  CONSOLE_DB, CONSOLE_DEMO_DIR, CONSOLE_CONTENT

Examples:
  console seed
  console ask "Revenue by region"
  console --check
  CONSOLE_DB=/tmp/console.db console
`
