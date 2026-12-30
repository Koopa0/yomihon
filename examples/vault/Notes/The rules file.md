---
aliases: [contract, The vault contract, vault-schema, An older approach]
type: note
created: 2026-09-22
lang: en
---

A Markdown folder is readable without a rules file: yomihon uses its own types and fields. A rules file declares the folders it checks, the note types and the role each plays in courses and maps, the fields a note may write, the values some of them may take, and command-line privacy boundaries.

These declarations belong in `System/schemas/vault-schema.toml`. Use this vault's file as a starting point. ^single-source

It replaced an older approach that inferred types from folders. That note was deleted rather than kept beside this one, and its name is among this note's `aliases`, so a link written to it still arrives here.

## The shape of it

This excerpt declares where the notes are, two types and the fields a note may write:

```toml
[folders]
checked = ["Concepts", "Lessons", "Notes"]
domain_from = ["Concepts", "Lessons"]

[enums]
domain = ["yomihon", "japanese", "go"]

[fields]
common = ["type", "aliases", "lang", "created"]
required = ["type"]

[types.note]

[types.lesson]
role = "lesson"
fields = ["slug", "level"]
```

The field list is closed: a note writes the fields yomihon defines that the rules file gives it, and Obsidian's own `tags`, `aliases` and `cssclasses`. `title` and `domain` are not written at all — see [[Frontmatter]]. A note still being written says so with `draft: true` — see [[Drafts]]. The excerpt is not a complete file.

## When it cannot be read

A rules file that is unreadable or invalid produces a page notice and turns off courses and maps. Reading, folder navigation and search remain available. The `check`, `coverage`, `exists` and `marks` commands refuse to run until the file can be used and declares `[privacy]`; in a folder with no rules file they answer.
