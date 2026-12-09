# Contributing

Console is a small portfolio demo, but it is kept to the same standard as a
real tool: readable Go, deterministic behaviour, tests for the boundaries and
no hidden network calls.

## Set up

You need Go 1.25 or newer. The SQLite driver is pure Go, so `CGO_ENABLED=0`
works too.

```bash
go build ./...
go test ./...
make lint          # go vet + gofmt check

go run ./cmd/console seed
go run ./cmd/console
```

`seed` writes `data/`, which is ignored by git. Do not commit databases,
binaries or anything under `data/`.

## Where things live

| Package | Responsibility |
| --- | --- |
| `internal/store` | Thread and message persistence |
| `internal/sqlguard` | Statement validation and read-only execution |
| `internal/docs` | Loading and ranking Markdown notes |
| `internal/demo` | Deterministic notes and demo databases |
| `internal/chart` | Unicode bars and number formatting |
| `internal/agent` | Routing, plans, events and text tables |
| `internal/tui` | Bubble Tea model, streaming and view |
| `cmd/console` | CLI and process wiring |

## Changing the agent

Add a new route or plan in `internal/agent` when it earns its keep. Keep the
output shaped as events (`status`, `tool`, `text`, `chart`, `error`, `done`) so
the console and `console ask` stay in sync. Every SQL statement must go through
`sqlguard`, and every plan should have a test that checks the answer text and
the chart shape.

If you change a seed in `internal/demo`, expect the agent and README examples
to change. Update them together and keep the reseed test deterministic.

## SQL rules

Queries are one `SELECT` or `WITH` statement, no comments, no stacked
statements and no mutating keywords. Demo handles are opened `mode=ro` with
`query_only`. Do not weaken the guard to make a query convenient; add a
proper plan or a parameter instead. Results are capped at 200 rows.

## TUI rules

The update loop must not block. Long work belongs in a `tea.Cmd`, and streamed
text is revealed with `tea.Tick`. Keep the layout usable at 80 columns, avoid
depending on colour for meaning, and make sure `Esc` and `Ctrl+C` always quit
without leaving the terminal in a broken state.

## Commits

Use Conventional Commits (`feat:`, `fix:`, `docs:`, `test:`, `build:`,
`chore:`). Keep one meaningful unit per commit and make sure the tree builds at
each step. Run the full checks before opening a pull request:

```bash
go build ./...
go vet ./...
go test ./...
gofmt -l $(find . -name '*.go' -not -path './vendor/*')
```

Do not add secrets, tokens, generated databases or a model key. The agent must
stay local and deterministic.
