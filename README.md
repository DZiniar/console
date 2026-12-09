# Console

A keyboard-first agent console that runs in your terminal. Ask a question about
revenue, support tickets, the hiring pipeline or the bundled notes; a local,
deterministic agent picks a tool, runs it, and streams the answer back with a
Unicode bar chart when the result has categories and numbers.

Console is a demo, not a hosted AI product. There is no network call, no model
key and no language model. Routing is keyword-based, SQL comes from a small set
of fixed query plans, and the demo data is generated from fixed seeds, so the
same question always produces the same answer.

```
┌──────────────────────────────┐
│ Bubble Tea event loop        │  transcript · input · status bar
└──────────────┬───────────────┘
               │ status → tool → text → chart → done
┌──────────────▼───────────────┐
│ deterministic local agent    │  notes · SQL · charts
└──────────────┬───────────────┘
               │ read-only, query_only
┌──────────────▼───────────────┐
│ SQLite                       │  console.db + commerce/support/recruiting
└──────────────────────────────┘
```

## Example session

```text
$ console seed
Seeded 4 notes in ./content
  data/demo/commerce.db            64 orders
  data/demo/support.db             48 tickets
  data/demo/recruiting.db          40 candidates
Conversation store: ./data/console.db

$ console
CONSOLE  local agent console                       t_4f2a91c7d0ab · charts on
────────────────────────────────────────────────────────────────────────────────
you › Revenue by region

· route · commerce
· sql · commerce · 4 rows · <1ms
console › Revenue by region: 4 rows, total 207,787. Top result: APAC (60,431).

          Revenue by region
          APAC  ██████████████████████████ 60,431
          AMER  ████████████████████████▍ 56,640
          EMEA  █████████████████████ 48,856
          LATAM ██████████████████ 41,860

› ▌
ready · t_4f2a91c7d0ab                              enter send · /help · esc quit
```

Other questions worth trying:

- `Orders by status`
- `Average first response by team`
- `Tickets by priority`
- `Candidates by source`
- `Candidates by stage`
- `What does the security note say about secrets?`

## Install and run

Console needs Go 1.25 or newer and does not require cgo. It uses the pure-Go
`modernc.org/sqlite` driver.

```bash
git clone https://github.com/DZiniar/console.git
cd console
go build -o bin/console ./cmd/console

./bin/console seed     # notes + three demo databases
./bin/console          # interactive console
```

Or use the Makefile:

```bash
make build
make seed
make run
```

From a checkout you can also install the binary with
`go install ./cmd/console`; the repository is private, so a plain
`go install ...@latest` needs access to it.

## CLI

```bash
console [flags]              start the interactive console
console [flags] seed         write notes and rebuild the demo databases
console [flags] ask "..."    answer one question and exit
console [flags] check        verify the store, databases and notes
console [flags] threads      list saved conversations
console [flags] help         show usage
```

Flags go before the command:

| Flag | Environment | Default | Purpose |
| --- | --- | --- | --- |
| `--db` | `CONSOLE_DB` | `./data/console.db` | Conversation store |
| `--demo-dir` | `CONSOLE_DEMO_DIR` | `./data/demo` | Demo databases |
| `--content` | `CONSOLE_CONTENT` | `./content` | Markdown notes |
| `--check` | | | Run diagnostics and exit |
| `--version` | | | Print the version |

See `.env.example` for reference values. Console reads environment variables;
it does not load the file automatically.

`console ask` prints the same event stream the console renders and exits
non-zero if the agent reports an error. `console check` exits non-zero when a
database, the store or the notes are missing, which makes it a usable smoke
test or container check.

## Console commands

| Command | Action |
| --- | --- |
| `/help` | Show commands and keyboard shortcuts |
| `/new` | Start a new thread; old threads stay saved |
| `/threads` | List recent saved threads |
| `/open <id>` | Open a thread by full id or unique prefix |
| `/sql [db] <query>` | Run one guarded read-only query |
| `/docs <query>` | Search the bundled Markdown notes |
| `/chart` | Toggle charts in agent replies |
| `/seed` | Regenerate notes and demo databases |
| `/quit` | Exit; `Esc` and `Ctrl+C` also quit cleanly |

`/sql` accepts an optional database prefix (`commerce`, `support`,
`recruiting`). Without one, table names in the query select the database, and
the default is commerce. For example:

```text
/sql support SELECT team, ROUND(AVG(first_response_minutes), 1) AS avg_minutes
              FROM tickets GROUP BY team ORDER BY avg_minutes ASC
```

Keyboard: `Enter` sends, `Up`/`Down` recall history, `PgUp`/`PgDn` scroll the
transcript, `Ctrl+U` clears the input and `Ctrl+W` deletes a word.

## Agent routing

| Route | Trigger examples | Tool |
| --- | --- | --- |
| Commerce | revenue, orders, products, regions, channels | `commerce.db` |
| Support | tickets, response time, priority, resolution | `support.db` |
| Recruiting | candidates, pipeline, source, stage, role | `recruiting.db` |
| Documents | security, notes, operations, guide, fallback | `content/*.md` |

The agent emits `status`, `tool`, `text`, `chart` and `done` events. The TUI
queues those events and reveals text a few runes at a time with `tea.Tick`, so
the update loop never blocks on rendering or a database query. Replies and
tool traces are appended to the transcript; the final assistant message and the
chart text are saved to SQLite.

## Data model

One local SQLite file stores the single-user conversation history:

```sql
threads(id TEXT PRIMARY KEY, title TEXT, created_at TEXT, updated_at TEXT)
messages(id INTEGER PRIMARY KEY, thread_id TEXT REFERENCES threads(id),
         role TEXT, content TEXT, created_at TEXT)
```

The first question creates a thread and uses the question as its title. Every
user and assistant message is appended, and the most recently updated thread is
restored on startup. `/threads` and `/open` read the same store.

The three demo databases are regenerated by `console seed`:

| Database | Table | Rows | Columns |
| --- | --- | --- | --- |
| `commerce.db` | `orders` | 64 | region, product, channel, units, total_cents, status, customer, created_at |
| `support.db` | `tickets` | 48 | team, priority, first_response_minutes, resolution_minutes, status, subject, created_at |
| `recruiting.db` | `candidates` | 40 | name, role, source, stage, applied_at, years_experience |

All values are produced from fixed seeds (`math/rand` with hard-coded sources),
so reseeding gives identical rows. The notes in `content/*.md` are embedded in
the binary and copied out by `seed`, so a fresh clone always has searchable
documents.

## SQL safety

The guard runs before every query:

- exactly one statement, with at most one trailing semicolon;
- must start with `SELECT` or `WITH`;
- comments (`--` and `/* ... */`), stacked statements and unterminated quotes
  are rejected;
- mutating and administrative keywords such as `INSERT`, `UPDATE`, `DELETE`,
  `CREATE`, `DROP`, `ALTER`, `PRAGMA`, `ATTACH`, `VACUUM` and `BEGIN` are
  rejected, even inside a `WITH` clause;
- queries are capped at 4096 characters and results at 200 rows.

The guard is defence in depth, not the only defence. Demo databases are opened
through SQLite's read-only URI (`mode=ro`) and every connection sets
`PRAGMA query_only = ON`, so a write is refused by SQLite even if it reaches
the driver. See `content/security.md` for the full note.

## Project layout

```text
cmd/console/       CLI entry point, seed/ask/check commands
internal/agent/    routing, query plans, event stream, tables
internal/chart/    Unicode bar renderer and number formatting
internal/demo/     deterministic seeding of notes and databases
internal/docs/     Markdown loading and keyword search
internal/sqlguard/ SQL guard and read-only query engine
internal/store/    SQLite thread and message persistence
internal/tui/      Bubble Tea model, streaming and view
content/           four bundled notes (also embedded)
```

## Tests

```bash
go build ./...
go vet ./...
go test ./...
```

The tests cover thread persistence and reopening, the SQL guard and a real
read-only database handle, deterministic seeding, document ranking, number
formatting and chart rendering, agent routing and SQL diagnostics, and the TUI
input/streaming/persistence path. A CLI test runs `seed`, `ask` and `check`
against a temporary directory.

GitHub Actions runs `go build ./...`, `go vet ./...` and `go test ./...` on
every push and pull request.

## Limitations

This is an honest local demo. The agent does not understand free-form language
beyond keyword routing, and it chooses from a fixed set of queries rather than
writing SQL itself. The data is synthetic and small. The store is single-user
with no authentication. It is not a sandbox for arbitrary untrusted SQL or a
template for a multi-tenant service.

Charts show the first numeric column after the label column. A query with no
numeric result still returns a text table through `/sql`, just without a chart.

## License

MIT. Copyright (c) 2025 D. Ziniar.
