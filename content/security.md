# Security and SQL safety

Console treats the demo databases as untrusted input even though they are
local files. Every SQL statement passes a guard before execution.

## What the guard allows

- Exactly one statement.
- A statement that starts with `SELECT` or `WITH`.
- Quoted strings and quoted identifiers, including escaped quotes.
- A single trailing semicolon.

## What the guard rejects

- Comments, both `--` and `/* ... */`.
- Stacked statements such as `SELECT 1; DROP TABLE orders`.
- Mutating or administrative keywords, including `INSERT`, `UPDATE`,
  `DELETE`, `CREATE`, `DROP`, `ALTER`, `PRAGMA`, `ATTACH`, `VACUUM` and
  `BEGIN`.
- Empty queries and queries longer than the configured limit.

## Defence in depth

The guard is only the first layer. Demo databases are opened through a
read-only SQLite URI (`mode=ro`) and every connection also sets
`PRAGMA query_only = ON`. Even a guard bypass would be refused by SQLite.
Results are capped at 200 rows so a broad query cannot flood the terminal.

## Secrets

The repository contains no credentials, tokens or model keys. The agent never
makes a network call. Local conversation history lives in `data/console.db`;
the demo databases live in `data/demo/`. Both are ignored by git.

Do not put personal data in the demo databases or in saved threads if you plan
to share your working directory.
