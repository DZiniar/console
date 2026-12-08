# Console overview

Console is a keyboard-first agent console that runs entirely in the terminal.
It answers questions over four bundled Markdown notes and three small SQLite
databases: commerce, support and recruiting. Nothing leaves the machine and no
model key is required.

The agent is deterministic and local. It classifies each question by keyword,
chooses one tool, runs it, and streams the result back as status, tool, text
and chart events. The same question always returns the same answer because the
databases are generated from fixed seeds.

## Good questions

- Revenue by region
- Orders by status
- Average first response by team
- Tickets by priority
- Candidates by source
- Candidates by stage
- What does the security note say about secrets?
- Summarise the data guide

## Commands

Type `/help` for the command list. `/new` starts a thread, `/threads` lists
saved conversations and `/open <id>` restores one. `/sql` runs a guarded
read-only query, `/docs` searches the notes, `/chart` toggles charts, `/seed`
regenerates the demo data and `/quit` exits.

## What the demo shows

The console keeps the event loop responsive while a reply is revealed one
chunk at a time. SQL is checked before it reaches a read-only SQLite handle,
charts are drawn with Unicode block characters, and every conversation is
stored locally so it survives a restart.
