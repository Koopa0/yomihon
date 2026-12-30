---
name: yomihon
description: >-
   How to write Markdown that yomihon reads as a course, a map and a searchable
   note: frontmatter, filenames, the course marker, the dialect.
when_to_use: >-
   Before writing or revising a note for a yomihon-read vault, and when a note
   reads fine in Obsidian but is missing from a course, a count, prev/next, a
   map or search, or when a link you know is broken is not being reported.
metadata:
   version: "2.0.0"
   author: Koopa
---

# Authoring for yomihon

yomihon reads a folder of Markdown and projects it: a reading page, a graph, a
search index, a map, a course with counts and prev/next. Prose alone gets the
reading page, and gets it well — no marker is needed to be read, linked,
searched or rendered.

**Everything beyond that is declared, never inferred.** yomihon reads no
structure, and no claim about a note's quality or whether it is finished, out of
heading wording, list punctuation, or indentation. When it cannot determine a
projection it keeps the prose, stops, and reports. It never guesses and never
flattens, and it never edits a note of yours: a note changes only where you
edit it. The one thing it writes in your vault is the reader's own marks (a
highlight, a thought, a question), one file for each
computer under `reader-notes/.yomihon/marks/`; those are the reader's words, not
notes, and the scan never lists them. Where a reader keeps a reading place goes
in a file of yomihon's own outside the vault. No command reads the bookmark; one
command, `marks`, reads the marked locations, and only to list them. Do not run
`git stash`, `git clean` or `git reset --hard` over `reader-notes/` without
committing it first: they remove marks, and the marks are the reader's words.

Everything below assumes a `yomihon` on your `PATH`. `yomihon --version` says
which one it is; this page's probe is how you find out what it can see.
`yomihon serve` runs until you stop it, so the recipes that use it are two
things to do, not one line to paste.

The rules file (`<vault>/System/schemas/vault-schema.toml`) owns the folders it
checks, the note types and the role each plays in courses and maps, which of
yomihon's fields a note may write and the values some may take, and the privacy
boundary. Every vault's is different; `examples/vault` in this repository ships
a small working one. The code owns the dialect, the course grammar, link
resolution and search. Where this page and `yomihon check` disagree, `check` is
right.

This file is the entry point: it names every decision a note has to make and
sends you to the file that owns the whole of each subject. Beside it,
`references/` holds one file per subject, and each is the authority for what it
covers. This page names things in a sentence each; when a rule needs more than
a sentence it links rather than explaining it a second way, because a second
explanation is what drifts.

## What carrying this skill changes

Four habits, and they are the whole of it:

1. **You settle the filename before the title,** because the filename is what a
   `[[link]]` resolves against and the title is not.
2. **You open the vault's rules file before choosing frontmatter,** because
   which of yomihon's fields a note may write, and which values some may take,
   is declared per vault.
3. **You declare structure rather than implying it** — a course is a list with
   a role written on each branch, not an arrangement a reader can see.
4. **You run `yomihon check` before you call a note done,** because the ways
   this goes wrong are mostly silent: the page still reads, and the count is
   quietly different from what you meant.

## Checking your work

```bash
yomihon check --root <vault> --format json [--all] [--deny <severity|rule-id>]... [--baseline <file>] [path...]
```

Every finding carries a `rule_id`. Fix by rule id, re-run, repeat until your
file is quiet.

Exit codes: `0` nothing named by `--deny` was found · `1` a `--deny` gate hit ·
`2` the command could not run. Findings alone never fail it, so a green exit
without `--deny` is not evidence of a clean vault. A severity passed to
`--deny` is a threshold, not a match: `--deny warn` fails on warnings and
errors both.

To gate on course structure, use `--deny warn --all` on the path you touched.
`--all` restores the link and course findings that touch nothing inside
`[folders] checked`, which the default report drops. What it cannot do is
make the frontmatter rules judge a note filed outside that layer — those never
ran, and no flag starts them; `references/diagnostics.md` owns the difference.

That gate is not a completeness claim, and this page makes none. It misses at
least three things by design: anything your vault has declared owed rather
than missing, which sits at `info`; a side branch declared with headings
rather than nested rows, which `references/courses.md` shows passing in
silence; and a lesson you never listed, which `course.disk_unlisted` almost never
catches. The severity model is in `references/diagnostics.md`.

A folder with **no rules file** is read, not refused, unless a rules file lies above it or inside it: a command started inside a vault's folder, or above one, is refused, because the rules that govern it are not the ones it would read. Run it from the vault's own folder or pass that folder as `--root`. Nothing is withheld,
because nothing declared anything to withhold, and the report says so first:
`No rules file in this folder: nothing is withheld. The checks that need note
types did not run.` The frontmatter rules are those checks, so a quiet report
over such a folder says of frontmatter only that every note's could be read: a
block that is not valid YAML, or never closes, is still reported as
`schema.frontmatter`. The course and index rules do
run, by the built-in type names `course` and `study-path`, `index`, `moc` and
`map`, and `unit` and `lesson`. The `json` format carries no such line, since a
program reads each of its lines as a finding.

When the command cannot run at all it exits 2 with **empty stdout** and the
reason on stderr. On a vault that otherwise looks healthy the cause is almost
always a rules file yomihon could not use. One carrying no `[privacy]` section is
the most common, and the refusal says so and names the table to add. Any other
refused rules file, such as one written for another rules file format, reads
the same whatever is wrong with it, because a rules file it could not load has
granted nothing. `check` will not say what:
naming the reason would quote the rules file back out under the very policy that
is missing. Read it where reading is the point:

```bash
yomihon serve --root <vault>       # then open the address it prints
```

The server states the cause on the page and logs it at startup. Two of the
lines it logs there are worth knowing anyway, because a course or a map that
projects nothing shows up in them as a number, and in `check` not at all:

```
level=INFO msg="yomihon serving" addr=127.0.0.1:9610 vault=…
level=INFO msg="vault snapshot built" files=53 ... paths=4 maps=3 ...
```

Every rule, flag and refusal of `check`, `coverage` and `exists` is in
`references/diagnostics.md`.

### Prove your instrument

A binary too old for a rule reports nothing rather than failing, so a quiet
report is not evidence until you have watched this binary report *something*.
Prove it against a tree built to fail, never against the vault you are judging:
zero course findings on a healthy vault is exactly what a blind binary prints
on any vault.

The probe below writes its own vault — rules file and all — so nothing it says
depends on your rules file's spellings, checked folders or privacy policy, and a
wrong answer is about the binary rather than about your notes. It reads the
**exit code and the stderr line**, never stdout, because every refusal prints
nothing at all on stdout and a check that reads stdout scores a refusal as a
clean pass. Naming a rule id rather than a severity is what turns an old
binary's silence into an answer: one that has never heard of
`course.role_missing` refuses the flag outright instead of running quietly, so
the case this section exists to catch arrives as a message rather than as a
clean report:

```bash
probe=$(mktemp -d)
mkdir -p "$probe/System/schemas"
cat > "$probe/System/schemas/vault-schema.toml" <<'TOML'
[types.probe]
role = "course"
[privacy]
never_egress_dirs = []
TOML
cat > "$probe/Probe.md" <<'MD'
---
type: probe
---

## Undeclared

- [[Anything]]
MD
yomihon check --root "$probe" --all --deny course.role_missing >/dev/null 2>"$probe/err"
verdict=$?
reason=$(cat "$probe/err" 2>/dev/null)
rm -rf "$probe"
case "$verdict" in
  1) echo "proven: this binary reports course.role_missing" ;;
  0) echo "blind: it knows the rule and did not report it where one is guaranteed" ;;
  127) echo "no binary: there is no yomihon on your PATH" ;;
  *) case "$reason" in
       *"unknown --deny"*) echo "too old: this binary has never heard of course.role_missing" ;;
       *) echo "refused: $reason" ;;
     esac ;;
esac
```

Five answers, five different facts, and none of them reads as success by
accident:

| Verdict | What it tells you |
|---|---|
| **proven** | exit 1: the gate fired, so this binary sees the course rules |
| **blind** | exit 0: it accepted `course.role_missing` as a real rule id and then reported none where one is guaranteed. Trust none of its quiet course reports |
| **too old** | exit 2, `unknown --deny` on stderr: it has never heard of this rule, which is the plainest answer the probe can give you |
| **no binary** | exit 127 |
| **refused** | exit 2 with any other message: it could not read the probe vault and has said nothing about its rules. A binary built before this rules file format lands here too, because it cannot use that rules file. The message is printed for you |

Keeping stderr is what separates the last three, and it is the difference
between telling a reader their binary is out of date and sending them to debug
a rules file. Do not run this under `set -e`: *proven* is the verdict that exits
non-zero, so `set -e` would abort on success and leave the good news silent.

**Watch it fail before you trust it.** Two mutations do that without touching
anything else:

- change `--deny course.role_missing` to `--deny collision.alias`, a real rule id
  that nothing in a one-note tree can produce — *blind*;
- delete the `- [[Anything]]` row, leaving a heading with nothing under it. A
  branch that lists no lesson is structural rather than unclassified, so no
  finding is due — *blind*.

A third shows why `--all` is in the command, and carries a side effect worth
naming. Add a `[folders]` table with `checked = ["Elsewhere"]` and drop
`--all`: the finding is discarded for touching nothing inside the knowledge
layer, and the verdict is *blind*; put `--all` back and it is *proven* again.
That rules file also earns a `schema.unmatched_knowledge_dir`, because the probe
tree has no `Elsewhere` — which is exactly why this gate names a rule id rather
than `--deny warn`. A severity threshold would have turned that injected error
into a false *proven*.

## What the reader marked

```bash
yomihon marks --root <vault> --format json
```

One JSON object per line, newest first: each question the reader has marked and
not resolved (`"kind":"location"`) and each note of the type that holds the
rules file's `thought` role that declares `draft: true` (`"kind":"thought"`). A location
carries `path`, `anchor`, `anchor_text`, `title`, `wikilink` and `create_time`;
a thought carries `path`, `title`, `wikilink` and `create_date`. A field with no
value is left out, except a lost location's `anchor`. A `title` is the note's
first `#` heading, else its frontmatter's `title`, and is left out when it wrote
neither; the file name never stands in. A thought's `create_date` is the day its own `created` field declares, and
that day is what orders thoughts among the marks: a thought that declares none
is listed after every dated item. `wikilink` is written with its brackets, the
form a `based_on` takes, and is left out wherever it could point somewhere
else — a heading another heading of the note shares, or a path a link cannot
spell back. A location whose note or heading is gone is still listed, with
`lost` saying `note` or `location` and `anchor` present but empty: an anchor
is made from a heading's words, and with the heading gone nothing is left to
check them against. A mark in a folder the rules file keeps out of the scan
(`[folders] ignored`) is not listed. No note body is in the output beyond the
words of a heading or drill card and the title; read the note through its
path when you need it.

Use it to pick up where the reader stopped understanding, not to decide for
them: a marked location is a question the reader has not asked yet, and
whether a thought is finished is theirs to say, by taking `draft: true` out of
it. The command changes nothing unless it is given `--adopt`, which brings
across the marks, the bookmark and the finished notes this computer kept for a
folder that has moved, and is the reader's to use. An empty list is not a finding either way: reading that left no mark is
complete reading, and a mark is a lead to investigate, not a verdict on the
lesson it sits in (`references/writing-for-the-reader.md`).

The list never prints what the reader wrote. When the reader asks you to work from
their own words, ask for those:

```bash
yomihon marks --root <vault> --export
```

It prints every highlight, thought and question as Markdown: the passage, the note
and section it is from, and the words beside it, under the same privacy
declaration. A mark whose own words are listed only after `deleted.` was deleted, and
one of the files still holds other words of it.

Exit codes: `0` with the list, an empty one included · `2` the command could
not run. stdout is the list alone. When no location is listed, stderr says
only whether a marks file was found for the folder; it does not say why a file
that was found lists nothing. It refuses rather than hand over a partial list:
an unreadable marks file, a note or a folder outside withheld ground that could
not be read, or no configuration directory to find the marks in. A note there
whose frontmatter could not be read, or one larger than 1 MiB, may be a thought
still open, so the list is given without it and one line on stderr names it.
It refuses when a rules file exists and declares no `[privacy]`, and when one of
its `[folders] templates` cannot be used, since a template would then be listed as
a thought; a folder with no rules file at
all is listed in full, and says so first outside the `json` format. With a rules
file that declares `[privacy]`, nothing under a directory that
declaration withholds is listed, counted or hinted at, including a thought
whose title or `based_on` points there and a location whose heading or note
title does. A title or heading points there when it links there in any link
syntax — a wikilink, an inline or reference link, an HTML `href` — or spells a
withheld directory as a name followed by a slash, read past case, fullwidth
forms, HTML character references, percent-escapes (repeated ones included),
characters that draw nothing, and combining marks. A letter of another script
that only looks like a Latin one, such as Cyrillic `Р`, is not recognised.
Plain words that merely share a withheld note's file name are the author's own
and are listed as written.

## Frontmatter: a closed list, and the rules file chooses from it

yomihon defines the fields a note may carry, and the list is closed. A key
outside it is `schema.unknown_key`, an error, even when nothing would have read
it; there is no key that is safe because it looks ordinary and none to invent.
The fields:

| Field | What it is |
|---|---|
| `type` | which of the rules file's note types this is. Always allowed |
| `aliases` | further names a `[[link]]` resolves against. Always allowed |
| `draft` | `true` says the note is still being written. Always allowed; see below |
| `based_on` | the note or notes this one is written from, each quoted: `["[[Note]]"]`. `provenance.unresolved` reports one that reaches nothing |
| `lang` | the language of the note's own text, as a BCP 47 tag such as `zh-Hant` or `ja`; `schema.language` reports a malformed one |
| `created` | the day the note was made, `2026-11-12`. It dates a report and orders the thoughts `marks` lists |
| `slug` | a lesson's stable key. The type that holds the `lesson` role must write it |
| `level` | how much the lesson assumes. When `[enums] level` lists values, it is one of them |
| `prerequisites` | the notes to read first, quoted as in `based_on`. The note's end lists them as links |
| `verified_on`, `verified_with` | the day you checked the note, shown at its end, and what you checked it with, which no page shows yet |

`type`, `draft`, `aliases` and Obsidian's own `tags` and `cssclasses` need no
listing. Every other field a note writes has to be listed by the rules file
first: `[fields] common` for any note, a type's own `fields` for that type
alone. A rules file whose field lists name anything that is neither in the table
nor one of Obsidian's, `title` and `domain` included, is refused whole.

Open the vault's rules file before choosing a key, and expect three things from a
rules file you have not seen, because each makes a legal-looking note wrong:

- a field can be legal on one type and unknown on another, and `created` and
  `lang` count only when `[fields] common` lists them;
- a note whose `type` the rules file does not declare has its type-only fields
  left unjudged and reported once as `schema.type_dependent`;
- a note outside the folders the rules file calls checked is read and linked and
  searched, but is not judged, so silence over it is not a verdict.

A note writes no title and no domain. Its title is its first `#` heading,
else a `title` its frontmatter writes all the same, else its file name. Its domain is the folder it sits in below a
root `[folders] domain_from` names, and a note directly under a root has none,
with nothing reported about it. Writing `title` or `domain` is
`schema.unknown_key`.

A finished note writes no `draft` at all; `draft: false` says the same. Taking
`draft: true` out of a note, or putting it back, is done in your editor:
nothing else records how far along a note is, and no command or button does it
for you. A `draft` written as anything but `true` or `false` is `schema.draft`.
When one note replaces another, the old one is deleted and its name goes into
the new one's `aliases`; `references/writing-for-the-reader.md` has the rule
and when it does not apply.

`references/frontmatter.md` is every table of the rules file, what each one does
to a note you are writing, and what happens when one is missing.

## Names are keys; titles are not

| | |
|---|---|
| Exact lookup | four forms of the note's location — filename stem, filename, vault-relative path stem, that path — plus any `aliases` |
| Slash target with no exact claimant | complete path suffix at a `/` boundary, such as `[[Atlas/README]]` for `Notes/Projects/Atlas/README.md`; one candidate links, several stay ambiguous |
| Never resolves against | a note's title: its first `#` heading, else its frontmatter's `title`. A link written against a title finds nothing; `check` names it `link.title_not_alias` and tells you which note you meant |
| Two files, one name | every `[[link]]` to it is ambiguous and yomihon refuses to guess: nothing links, a span lists the candidates. Original key collisions produce `collision.name`, but only for a name some `[[link]]` or `![[embed]]` is written against (files that share a name and are linked by path or not at all draw nothing); suffix lookup adds no collision keys. Two notes declaring one alias is `collision.alias` |
| Normalisation | trimmed, NFC, compared without regard to case, so `[[L01]]` and `[[l01]]` are one key and two files differing only in case collide. A note ends in `.md` or `.markdown`, in any case, and both drop from the name: `Plan.md` and `Plan.markdown` collide too |

Give a note a name unique in the vault; add an alias when a second spelling
should work, or when the note an old name belonged to has been deleted and this
one took its place; use a distinguishing parent-folder suffix or the full vault-relative
path when a generic name is unavoidable. Existing keys and aliases win before
suffix lookup. Fragments, embeds, and how to mark a link as owed rather than
broken are in `references/names-and-links.md`.

## What the renderer treats specially

CommonMark and GFM render — tables, task lists, strikethrough, bare-URL
autolinks — plus footnotes. A bare URL links only at the start of a line, after
an ASCII space or one of `* _ ~ (`, or right after another inline element;
after `：`, `，`, `（`, `「`, CJK text, a tab or a no-break space it stays plain
text and `check` says nothing, so write `<https://…>` there (the positions are
tabulated in `references/names-and-links.md`). A page that pulls a second body
into itself with an embed prefixes that body's footnote ids (`fn:1` in the
host, `y1-fn:1` in the embedded one), so two notes' footnotes on one page never
collide. Beyond that:

| Written | Renders as | Miss behaviour |
|---|---|---|
| `[[Note]]` | a link | unresolved → marked in place, `link.broken`; ambiguous → a span listing the candidates |
| `[[Note\|alias]]` | a link labelled `alias` | split order is `\|` first, then `#`, then `^` |
| `[[Note#Heading]]` | a link into that section | the address is kept, the note still links, `link.section_missing` |
| `[[Note#^id]]` | a link to that block | the fragment is **withdrawn**, the link leads to the whole note, `link.block_missing` |
| `![[Note]]` | the note's body, inline | one level deep only: an embed inside an embed is not expanded |
| `![[Note#Heading]]` | an excerpt | nothing is shown; the block names the address that failed and links the note |
| `> [!warning] Title` | a callout | a type outside the list below → a neutral note-style callout with its authored title, or its type name when untitled. The note page names it under the page's own diagnostics; `check` has no rule for it |
| `> [!tip]-` / `> [!tip]+` | a native `<details>`, closed / open | — |
| `text. ^my-id` | a block address a link can reach | works on a heading, an ordinary paragraph, a callout's body line and an unknown callout's opening line; refused on a recognised callout's opening line and on a table row; the caret stays in the rendered id; the id after the caret uses `[A-Za-z0-9-]`, as in Obsidian; anything else stays text, and a link to it reports `link.block_missing` |
| `==text==` | a highlight | exactly two `=` on each side. A single `=` is literal; surplus `=` also stay literal, outside the mark on the left and inside it on the right, so `===x===` gives `=<mark>x=</mark>` |
| `%%hidden%%` | nothing | unclosed runs to the end of the body, with a diagnostic naming the body line it opened on |
| `<!-- a remark -->` | hidden, like `%%…%%` | both spellings hide a remark from the reading page, search text and link extraction. Delimiters shown inside code remain literal. A `read-aloud` marker keeps its handling in the row below |
| ` ```mermaid ` | a diagram | case-insensitive, and the whole info string must be that word; the source is carried twice so it still reads without JavaScript |
| ` ```go ` | highlighted code | an unrecognised language falls back to plain text **silently, with no diagnostic** |
| TeX math (`$…$`, `$$…$$`) | not rendered as math | read as ordinary Markdown, so backslash escapes apply. Use a fenced code block to preserve TeX source |
| `<ruby>漢<rt>かん</rt></ruby>` | ruby text | bare `ruby`, `rt`, `rp`, `br`, `kbd`, `sub`, `sup`, `mark` and `u` are the allowlist; only the first three accept `lang=`. The last five need their closer in the same paragraph, cell, heading or HTML block, so an unclosed or self-closing one stays visible as text. Any tag or attribute named neither here nor in the next row is escaped and stays visible |
| `<details><summary>Raw log</summary>` … `</details>` | a passage that folds | bare `details` and `summary`, or `details open` to start open. The tags stand at the start of a line, a blank line parts them from the Markdown they fold, and the closer stands in the same list item, quote or callout as the opener; a tag with no partner stays visible as text |
| `![[name.html]]` | a **figure**: the file in a frame of its own | see "Figures" below; a figure whose markup reaches outside it is not shown, and a stand-in names why. `![alt](name.html)` stays an ordinary link |
| `![alt](pic.png)` | an image | a remote destination becomes an explicit link, never a request; a destination that is neither local nor http shows the alt text alone |
| `## 標題` | a heading with an anchor | letters and digits, with the marks written on them, survive; other characters collapse to `-`, and a repeated slug bumps `-2`, `-3` until it is free |
| `<!-- read-aloud: zh-Hant -->` | a speech control on the next paragraph | accepts any well-formed BCP 47 tag, such as `ja`, `zh-Hant`, `en` or `fr`, and gives the paragraph its canonical language. Write `zh-Hant` for Traditional Chinese passages; `zh` alone selects Simplified-script voices through likely subtags. A malformed value is **deleted from the page**, not escaped or visible. Controls appear only on a note of the type that holds the `lesson` role, outside the `[folders] templates` directories; elsewhere a valid marker remains an invisible HTML comment. A device without a local voice for the passage's language uses the existing unavailable message; `und` requires a local default voice. Locality rests on the browser's report |
| `[[#Section]]` | **same-page link** | a heading in the current note takes the same id as its contents entry; an alias keeps its authored label. A missing section keeps its address, renders degraded, and draws a page diagnostic. In a transcluded excerpt the link names the source note. Same-note block references and embeds still draw only their display text; the judge does not check same-note links |
| `> [!quote] [[Note]]` | **plain text** | every callout shell's title is escaped, not parsed, including a neutral shell for an unknown type; a wikilink, an HTML tag, emphasis, a code span, a markdown link or an image there draws `callout.title_markup` — move the markup into the body |

For example, this fenced code block keeps every TeX backslash:

```text
a\,b\;c\{d\}e\\f
```

A callout opens with one word, in the language of the interface, that its type
decides. Without an authored title, the callout uses its own type name with
an initial capital (Tip, Bug, Faq). Titles are plain text. Markdown and
wikilinks work in a callout body. Other type identifiers, including names
with digits, hyphens or underscores, raise a diagnostic and use the neutral
note-style shell. Their titles stay literal, their opening block addresses
remain reachable, and the same type-derived default title applies.

| Opens with | Types |
|---|---|
| Note | `info` `note` `tip` `important` `hint` `abstract` `tldr` `summary` `todo` `success` `check` `done` `example` |
| Quote | `quote` `cite` |
| Warning | `warning` `caution` `attention` `danger` `error` `bug` `fail` `failure` `missing` |
| its title alone | `question` `help` `faq` |

### Figures

A figure is one self-contained `.html` file, embedded with `![[name.html]]`
(the extension in any case, never inferred from the bytes). It is shown in a
sandboxed frame. The rules an author writes to:

- **One file, nothing outside it.** Styles go in a `<style>` element, drawings
  in inline `<svg>` (a `<use href="#id">` inside the same file works), script in
  `<script>` elements. Nothing is loaded from any address: pictures, fonts,
  stylesheets and scripts named by address are blocked by the frame's policy,
  so they never arrive. Ordinary `<a href>` links are allowed.
- **Refused outright, so nothing of the figure is shown:** a nested frame
  (`iframe`, `frame`, `frameset`, `embed`, `object`, `fencedframe`, `portal`),
  `<link>`, `<base>`, a `<meta http-equiv>` other than `content-type`,
  `content-language` or `content-security-policy`, a `ping` or
  `attributionsrc` attribute, `<script src>`, an `on…` event attribute, a
  `javascript:` address anywhere in an attribute, a `<script type>` other than a
  classic or module script (no import maps, no speculation rules), a file over
  1 MiB, and bytes that are not UTF-8 (a UTF-16 byte order mark included). These
  hold inside `<noscript>`, `<template>`, `<svg>` and `<math>` too: the file is
  parsed the way a browser builds it, with script off and with script on.
- **Size.** `![[name.html|640x400]]` sets the width and a **fixed** height in
  pixels; the height is not a ratio, because text that reflows makes a figure
  taller as it narrows. Without a size the frame is as wide as the column and
  480 pixels high, never wider than the column. Leave headroom: wrapping
  depends on the reader's fonts. Any other text after `|` is the frame's title,
  which assistive technology reads; without one the title is the file name.
- **Without approval, no script runs.** CSS does the interaction: `:checked`,
  `:has()`, `<details>`, `light-dark()` with `color-scheme: light dark`. The
  frame follows the operating system's light or dark setting, not yomihon's own
  theme choice. A figure with scripts that nobody approved is shown without
  them, and a quiet line under it says so.
- **Approval is the owner's, at a terminal.** `yomihon approve-figure
  [--root <dir>] <path>` reads the file once, shows its size, SHA-256, every
  inline script in full, and the addresses and browser facilities its text
  names, and asks for the first 8 characters of the SHA-256. Any change to the
  file lapses the approval; `yomihon revoke-figure` withdraws it. Only inline
  script whose exact text was approved runs: no `eval`, no `new Function`, no
  script built at run time.
- **An agent never approves.** Do not run `approve-figure`, by any means (a
  pseudo-terminal included), and do not write or edit the approvals file it keeps outside the vault. Nothing
  stops a program running as the owner from doing either; this is a rule you
  keep, not a wall you meet. Tell the owner the path and let them read the
  scripts and decide.
- **An approved figure can reach the network** in the reader's browser, even
  though it loads nothing: the frame's policy closes every request the
  measured browsers could be made to send, but not a WebRTC peer, and not the
  connection a navigation or a created frame opens before its request is
  refused (see the threat model). Approve only what you would run.
- **Talking to the page (approved figures only).** The page sends
  `{type: 'yomihon-theme', theme: 'light' | 'dark'}` when the frame loads and
  whenever the reader changes the theme. A figure may report its height with
  `parent.postMessage({type: 'yomihon-figure-height', height: <pixels>}, '*')`;
  answer each theme message with it too, since the page may not have been
  listening when the figure first ran. The page takes a height only from the
  figure's own frame and keeps it between 48 and 8000 pixels.
- **Print** shows a stand-in with the figure's title and a link to its file,
  never the frame. There is no automatic fallback to a same-named `.svg`; embed
  a static drawing beside the figure if the printed page needs one.

## What a lesson asks its reader

A lesson that explains and then demonstrates has left the thinking to the
reader's discipline. So after a concept, give the reader one thing to do with
it before you explain it — predict what will happen, explain why it is so, or
decide between two courses — and write it in that order: the situation, then
their own judgement, then the reasons and the case that breaks them (情境 →
你的判斷 → 理由與反例). The prompt is open prose addressed to the reader; the
explanation and the counter-example sit in a `[!question]-` fold beneath it, so
the answer is a click away rather than a glance away. One real question per
concept, not a quiz per paragraph — a question whose answer is the sentence
above it teaches the reader to stop reading the questions.

Not everything is asked. A term to look up, knowledge the lesson assumes the
reader already brought, a table they will return to and read one row of: those
are read, not answered, and folding one is a door in front of a reference.

## Writing for the reader

A lesson is learned from and a report is checked, so they are written in
opposite orders: a lesson's headings are situations or questions and its answers
are folded; a report opens with its answer and its headings are conclusions.
`references/writing-for-the-reader.md` holds the rules for each, the few that
apply to every note, and what not to write. yomihon does not check them; a
second reader does.

## Being findable

Three filter keys:

`type:` · `draft:` · `folder:`

| Property | Behaviour |
|---|---|
| Case | **lowercase only.** `Type:lesson` is not a filter — it degrades to a literal token searched as text |
| Repeated key | **AND.** Two `type:` filters both have to hold, so they are jointly unsatisfiable rather than last-wins |
| Values | folded the same way matching folds text (NFC, fullwidth ASCII narrowed, Unicode simple case folding without multi-rune expansion). Values are not validated against the rules file. `folder:` matches at a `/` boundary after that fold |
| Unknown prefix | the term is searched as text rather than dropped |
| Quoting | `"…"`, `“…”`, `「…」`, `『…』` — at the start of a field, or straight after a recognised key and its colon. An opening quote with no partner is dropped |
| Indexed | title, aliases, frontmatter tags, the words the page shows, the names its links and embeds point at, and the vault-relative path are free-text searchable; a type is reachable only through its own filter, and `draft:true` or `draft:false` selects by the draft flag. An alias hit is filed with the title hits |
| Tag shorthand | Frontmatter tags also answer bare words and one leading `#` as tag shorthand. Every token must match the same declared tag. The answering tag is shown in its original spelling; queries against other fields keep their literal hashes. There is no `tag:` filter or note-head tag display |
| CJK | no segmenter: a folded literal substring, and a newline between two Han or Kana runes is dropped |
| Ranking | four fixed groups: title or alias, body, tag, then path. Only notes are indexed, not code or other files. Frontmatter tags rank below body hits; inline tags are not indexed as metadata. Inside a group, notes inside `[folders] checked` come before those outside, then vault reading order. A title that is exactly the query under that fold leads. There is no score |

## Courses: sequence is declared, never inferred

Two gates run before any of the grammar below, and both are silent when unmet —
the body can be perfect and nothing projects.

1. **The note's `type` must hold the `course` role** in the rules file
   (`[types.<name>] role = "course"`). A note whose type holds no such role
   answers nothing at `/courses/<its path>` and enters no count, whatever it
   contains. Maps are gated the same way by the `map` role.
2. **A map is not a course.** Maps, reports and ordinary notes do not read
   this syntax at all, and the marker does not show up on their pages either:
   it is stripped wherever it could have declared something, so it vanishes
   rather than turning into visible text. `references/courses.md` owns
   where that stripping reaches and the one heading it does not; a map's own
   grammar is `references/maps.md`.

Past those gates, the grammar is three values on a branch — closed and
case-sensitive, and exact about where they may be written:

    {sequence=primary}   {sequence=local}   {sequence=none}

`primary` is the main line and the only thing the course count takes. `local`
is a side branch, with its own order and no prev/next link to or from the main
line; the page counts it beside the course, never in it, and labels the way back
from its first lesson and the way on from its last. `none` leaves the
course entirely and still reads, and the course page lists its rows after the
last part.
Undeclared is unclassified, and unclassified projects nothing —
`course.role_missing`, the commonest fault there is.

Four habits carry most of it: declare a role on every branch that lists
lessons; open a lesson row with its `[[link]]` and put the commentary after it
(the course page prints it beside the lesson's name, as typed);
keep a side branch one level deep, hanging off the lesson it belongs to; and do
not rely on `check` for that last one, which it catches in some shapes and not
others.

Where the marker may be written, what each state produces, which rows count as
lessons, how to mark a lesson you have not written yet, and the shapes `check`
misses are all in `references/courses.md`. Read it before you build a
course, not after the count comes out wrong.

## Maps: grouping without ordering

A map is the other declared collection: a note whose type holds the `map` role
(`[types.<name>] role = "map"`), holding links grouped under headings rather than put
in order. It has branches, not lessons — no count of lessons, no prev/next, and
no sequence grammar.

The thing to know before writing one is that **`check` does not judge a map's
shape.** A heading whose links all point at nothing, or sit somewhere the
scanner does not read, disappears from the map. The Health page (`/health`)
lists it under "Index branches with no notes", and `/indexes` shows how many
branches are left; `check` says nothing. What counts as a branch, what counts as an entry, and what
listing a note on a map changes about `yomihon coverage` are in
`references/maps.md`.

## One note into a course, end to end

Writing a lesson is not joining a course, and a course is a note. Five steps,
in this order, and only the last is about the course:

1. **The filename**, because it is the key a `[[link]]` will be typed against,
   and the title is not.
2. **The frontmatter**, every key traced to the closed field list and to the
   rules file rather than chosen — `[fields] common` and the type's own `fields`
   for what may be written, `[fields] required` and the type's `required` for
   what must be there, `[enums]` for the values, the type's `slug_pattern` for
   the shape of the slug.
3. **The folder**, one `[folders] checked` names — because outside it the
   frontmatter rules judge nothing, and silence there is not a pass.
4. **The course's own type**, which has to hold the `course` role.
   This is the gate that fails most quietly: get it wrong and the note is fine,
   the page renders, and the course simply does not exist.
5. **One row on a branch that already declares its role**, opening with the
   lesson's `[[link]]` and nothing before it.

Then `yomihon check --root <vault> --format json <the lesson> <the path>`, and
it should print nothing at all.

Step 5 carries the fault most worth fearing **when you are adding a lesson**.
Put a word in front of the link — `- 第四課：[[L04 …]]` — and you get
`course.entry_noncanonical`: the row still reads, the link still works, the page
looks finished, and the course count silently drops back by one. (A different
fault carries that title for broken links; `references/names-and-links.md`
owns it.)

`references/worked-example.md` is this walk done for real against the vault
this repository ships — every rules file table it draws on, the counts before and
after, and the verbatim output of each way of getting it wrong.

## What goes wrong most

One mistake dominates, in four shapes: **yomihon could not place written content
in a course.** In descending order of how often it was hit in the vault this was
written against — a vault whose courses sit in a folder that gives them a
domain, which is what let the fourth fire there at all — `course.role_missing`,
`course.entry_noncanonical`, `course.entry_multi_target`, `course.disk_unlisted`. Each
is explained in `references/diagnostics.md`.

What they share is the reason they go unnoticed: the note reads correctly, the
link works, the page looks finished, and only a number somewhere else is wrong.
Nothing here is loud.

The last of the four deserves a warning of its own, because its name promises
more than it delivers. `course.disk_unlisted` is the one that would catch a lesson
you wrote and forgot to list, and on most vaults it never runs: the conditions
are narrow enough that `references/diagnostics.md` spends a paragraph on them,
and a vault whose courses span subjects — the normal case — never sees it at
all. **So an unlisted lesson is usually silent, and step 3 of the checklist
below is not something `check` will do for you.**

## Before calling a note done

1. `yomihon check --root <vault> --format json <path>` is quiet for your file,
   run with a binary the probe above called *proven*. Name the path you
   touched; the whole vault will have findings that are not yours.
2. `--deny warn --all` on that path exits 0. The threshold covers errors too,
   so one run says you invented no field, wrote no value the rules file does not
   declare, and left no branch undeclared — **of a note the schema rules
   reach**. If it is filed outside `[folders] checked` this proves none of that,
   and the repair is to move it, not to add a flag.
3. If the note is a lesson, a course lists it — in the same change.
4. If the note is a lesson, it asks the reader something before it tells them —
   a judgement about the lesson rather than a fault in it, which is why nothing
   checks it and nothing will.
5. If you added a branch, it carries a `{sequence=…}` declaration.
6. Every `[[link]]` resolves, or is deliberately a planned gap under a gap
   heading.
7. Someone who did not write it — a person, or another agent — has read it
   against `references/writing-for-the-reader.md`, because nothing else checks
   those rules.
8. **Look at the projection, because no command reports it.** Open the course
   at `/courses/<the path's path>` and the count is what you meant; a map you
   wrote is at `/indexes` with the branches you expected. A 404 or a number one
   short is the only sign of the quietest fault there is — a note whose type
   holds no `course` role.
