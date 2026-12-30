---
type: note
created: 2026-09-22
lang: en
---

yomihon opens a Markdown folder as a local reading library. Each note has its sections in the sidebar, and its end lists the notes that link to it and what is wrong with it. A course puts units in order; search opens notes at the matching text.

[[The rules file]] is optional. It declares note types, the fields a note may write, and which types are courses and indexes.

## What it does not do

It does not organise or repair files. [[Diagnostics are reports]] describes how it presents problems. It never edits a note: a note's frontmatter, its `draft` flag included, changes only in the author's editor. The only thing it writes into the vault is the reader's own highlights, thoughts and questions, one file for each computer under `reader-notes/.yomihon/marks/`.

The server listens only on `127.0.0.1`. See [[Privacy and egress]] for network and command-line privacy boundaries.
