# Running and operating Console

## First run

Generate the notes and demo databases, then start the console:

```bash
console seed
console
```

`console seed` is idempotent. It rewrites the four Markdown notes from the
embedded copies and recreates the three demo databases from fixed seeds.
Running it again produces the same data and does not touch saved threads.

## Files and locations

| Path | Purpose |
| --- | --- |
| `data/console.db` | Saved threads and messages |
| `data/demo/commerce.db` | Orders and revenue |
| `data/demo/support.db` | Support tickets |
| `data/demo/recruiting.db` | Candidate pipeline |
| `content/*.md` | Searchable notes |

Use `--db` or `CONSOLE_DB` to move the conversation store. The demo directory
and content directory can be changed with `--demo-dir` and `--content`.

## Conversation lifecycle

The first question creates a thread and names it after the question. Every
user and assistant message is appended to SQLite, and the most recent thread is
restored on startup. `/threads` lists saved ids, `/open` accepts a full id or an
unambiguous prefix, and `/new` starts a fresh thread without deleting anything.

## Diagnostics

`console --check` opens the store, counts each demo table and verifies the
notes. It exits non-zero when something is missing, which makes it useful in a
container health check. `console ask "Revenue by region"` runs one question
non-interactively and prints the same event stream the console displays.

## Reset

Delete `data/` and run `console seed` again. This removes saved conversations
as well as demo data. To keep conversations, delete only `data/demo/`.
