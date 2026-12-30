# Names, and why a `[[link]]` misses

**The question this answers:** what does yomihon key a note by, what does a
`[[wikilink]]` resolve against, and what do I do about the four ways it fails?

This is the part of the dialect where generic Obsidian knowledge will let you
down, so it is worth reading rather than assuming.

## See the keys for yourself

The entry point states the rule. Here is the experiment that shows it, which
you can run in a minute against `examples/vault`. Put these nine links in a new
note under `Notes/` **with no frontmatter block at all** — that vault's rules file
writes `frontmatter_optional = true`, so an unframed note draws nothing and
the only findings left are about the links — and run `check` over it:

```markdown
1. [[The rules file]]
2. [[The rules file.md]]
3. [[Notes/The rules file]]
4. [[Notes/The rules file.md]]
5. [[tHe RuLeS fIlE]]
6. [[The Rules File]]
7. [[  The rules file  ]]
8. [[vault-schema]]
9. [[The schema]]
```

`check` prints exactly one finding, for the ninth link. (Give that note
frontmatter that leaves out `type` instead and you will also collect a
`schema.required` for it, which is a true answer to a different question.) Eight
resolve: lines 1–4 are the four forms of the note's location; 5–7 are the same
key after the fold — trimmed, NFC, compared without regard to case; 8 is one of
the aliases that note declares in its frontmatter (`aliases: [vault-schema,
An older approach]`; the last is the name of a note that was
deleted and replaced by this one). Only the ninth is a name no file answers to.

Two consequences are easy to miss. Because the fold happens before the
comparison, two files whose names differ only in case collide with each other
on any filesystem, not only on a case-insensitive one. And nearly every note in
this example vault is titled exactly what it is filed under, which is why
nothing above shows the title trap. A note's title is its first `#` heading,
else the `title` in its frontmatter, else its file name, so
link `Maps/Japanese here.md` by its heading, `[[日文閱讀]]`, and you get
`link.title_not_alias`, a finding that names the note you meant and offers the
two repairs.

A note is a file ending in `.md` or `.markdown`, in any letter case, and its
name without the extension is a key either way. `Plan.md` beside
`Plan.markdown` therefore share the key `plan`: `[[Plan]]` is ambiguous, and
`[[Plan.markdown]]` is not.

## Parent folders can distinguish a filename

The four location keys and aliases are checked first, as one union: an exact
alias or full path wins even when deeper paths end the same way. Only when no
key claims a slash-containing target does yomihon try complete path suffixes,
using the same trim, NFC and case fold.

| Written target | Captured files | Answer |
|---|---|---|
| `Atlas/README` or `Atlas/README.md` | `Notes/Projects/Atlas/README.md` | that canonical note path |
| `Projects/Atlas/README` | `Notes/Projects/Atlas/README.md` | that canonical note path |
| `Atlas/README` | `A/Atlas/README.md`, `B/Atlas/README.md` | ambiguous; no file is chosen |
| `Atlas/README` | `Notes/NotAtlas/README.md` | no match; a complete `/` boundary is required |
| `Atlas/chart.svg` | `Assets/Atlas/chart.svg` | that resource; its extension is required |

This does not clean `..`, collapse doubled slashes, decode percent escapes,
convert backslashes or fold fullwidth letters. A title remains outside link
resolution. A suffix is a lookup fallback, not a new alias or collision key.

`yomihon exists` keeps its wider metadata answers: filename, title (the first
`#` heading, else the `title` in the frontmatter, never the file name standing in
for one) and aliases. A slash
query also uses the shared location resolver;
a readable public note with no existing exact field row gets `field: "path"`,
with both `path` and `value` holding its canonical full captured path. An
existing alias row stays an alias. Resources and unreadable paths participate
in selection but produce no note row. A denied readable match contributes only
`withheld: true`; near matches remain near matches, and an incomplete corpus
still cannot authorize a negative answer.

## The three answers

A name resolves to exactly one file, to several, or to none. yomihon never
picks between several:

| Outcome | What the page shows | What `check` says |
|---|---|---|
| one file | an ordinary link | nothing |
| several | nothing is linked; the name is marked ambiguous and the candidates are listed in place | original key collisions produce `collision.name`, once for the whole collision and only when some `[[link]]` or `![[embed]]` is written against the shared name, with every path in `collision_members`; suffix fallback adds no collision keys, so a link several path suffixes match is `link.broken` |
| none | the link is marked where it sits, with the reason | `link.broken` — or `link.title_not_alias` when the name is some note's title |

Two notes declaring the same alias is `collision.alias`, and has the same
effect: the alias resolves to nothing at all, because an alias that two notes
answer to names neither.

The repairs, in the order to try them: give the note a name unique in the
vault; add an `aliases` entry when a second spelling genuinely should work;
use enough parent folders to distinguish a suffix, or link by full
vault-relative path when a generic name is unavoidable. Check that no existing
key or alias claims the spelling first.

## Fragments

A target may carry a display label, a section, or a block address. They are
split in a fixed order — `|` first, then `#`, then `^` — so a label containing
a `#` behaves the way you would want and not the other way round.

| Written | What happens when the fragment misses |
|---|---|
| `[[Note\|shown words]]` | — |
| `[[Note#Heading]]` | the note still links **and the address is kept**: the rendered link is `…/Note.md#heading`, pointing at an anchor that is not there. `link.section_missing`, with `resolved_to` naming the note, unless the note embeds one that is withheld or could not be read: the heading may be in there, and the check does not say |
| `[[Note#^block-id]]` | the fragment is **withdrawn**: the rendered link is `…/Note.md` with nothing after it, and leads to the whole note. `link.block_missing` |
| `[shown](Note.md#Heading)`, `[shown](#Heading)` | read by the same lookup as `[[Note#Heading]]`, so the heading's words, GitHub's spelling and `#^block-id` all land; one that misses keeps its address, and `link.section_missing` or `link.block_missing`, said where the two rows above say them |

That asymmetry is deliberate and is worth remembering, because the two failures
look identical in the source and behave differently in the browser.

A note's own headings become anchors with CJK intact; a repeated heading slug
gets `-2`, `-3` appended until it is free.

`[[Note#Parent#Child]]` names Child beneath Parent, rather than a heading
called `Parent#Child`. Earlier names must occur among the child's active
ancestors in order; intermediate headings and skipped levels are allowed.
The link uses the child's actual page id, including a suffix when that name
already occurs elsewhere. A repeated complete path takes the first match.
`![[Note#Parent#Child]]` cuts that child's source section, with the same
top-level heading boundaries as a single-name embed. An absent path keeps the
existing missing-section diagnostic. Empty path segments retain the literal
single-name reading, including a heading whose text ends in `#`. Within a
note, `[[#Parent#Child]]` reads the same way against that note's own headings.

### What a block address is, exactly

The id after the caret uses `[A-Za-z0-9-]`, as in Obsidian; anything else stays text,
and a link to it reports `link.block_missing`. You end a line with `^my-id`,
and the id is `^my-id`, caret included. So the link is `[[Note#^my-id]]` — one
caret, not two, and the `#^` is not a doubling. The three near-misses each fail
in their own way, and one run tells them apart:

| Written in the link | What happens |
|---|---|
| `[[Note#^my-id]]` | resolves to the line ending `^my-id` |
| `[[Note#my-id]]` | read as a **section** name, not a block: `link.section_missing`, because no heading is called *my-id* |
| `[[Note#^^my-id]]` | `link.block_missing` — the message names the address it looked for, `^^my-id` |

A line ending in a bare `my-id` with no caret is not addressable at all. And
the caret can only be written in some places: it works at the end of a heading,
an ordinary paragraph, and a **callout's body line**; it is refused on a
recognised callout's own opening line and on a table row, where `check` answers
`link.block_missing` however the link is spelled.

## Embeds

`![[Note]]` pulls the note's body in, and `![[Note#Heading]]` only that
section. Embedding is one level deep: an embed inside an embedded note is not
expanded further. An embed whose section or block is not found shows nothing of
the note — a notice names the address that failed and links the note —
reporting `embed.section_missing` or `embed.block_missing`.

For a picture, `![[pic.png|300]]` declares its width and
`![[pic.png|300x200]]` declares width and height in whole pixels. Any other
nonempty alias, such as `![[pic.png|some alt]]`, is its alternative text;
a size or absent alias keeps the filename as alternative text. A local
Markdown image uses `![alt|300](pic.png)` or `![alt|300x200](pic.png)`:
only a valid final size suffix comes off its alternative text. An ordinary
pipe in Markdown alternative text stays text. The reading column caps image
width. Width and height remain HTML dimension hints; after the image loads,
automatic height keeps its natural aspect ratio, including when the hints
declare a different ratio.
Note embeds keep their existing alias behavior. Remote images remain explicit
links and are never loaded.

## Links that are not wikilinks

A plain Markdown link resolves only against the folder of the note that wrote
it. The pathname is percent-decoded exactly once, then dot segments are cleaned
and Unicode is normalized to NFC. Captured membership is exact and
case-sensitive. Root, basename and suffix matches, titles and aliases do not
stand in for the authored relative path. The raw query and fragment retain
their authored spelling; encoded delimiters remain filename characters.

An existing Markdown note target leads to `/notes/`; an existing resource leads
to `/raw/`. Embedded bodies use their own source directory. A Markdown link to
a note is a citation of it: the note lists the one that links to it, and the
Health page does not call it a note no other note links to. It does not place a
lesson on a course, or a note on a map; those rows are wikilinks.

The page and `check` diagnose valid relative Markdown-note paths only. A missing
target draws `link.broken.path`; a valid note path climbing out of the vault
retains its informational finding. Malformed escapes, non-note resources and
site-absolute paths remain outside that diagnostic domain. Findings retain the
authored target spelling, line and fingerprint. Private source findings are filtered before full or scoped CLI output; target
authorization and scan exclusions precede membership. An unrelated private
same-named file does not influence a local reference. Remote destinations are
never fetched. Backticked `Notes/Some note.md` tokens retain their separate
root-or-note-relative rule; percent-encoded code tokens remain outside it. A
code span with whitespace whose first word holds no `/` is a quoted command line
(`git show main:docs/design.md`) and is not judged, so a missing path whose first
folder name has a space is not reported either.

Spaces matter to whether CommonMark parses a link:

| Written | On the page | What `check` says |
|---|---|---|
| `[label](Nothing here.md)` | **not a link** — the whole thing stays as literal text | nothing, because there is no link to judge |
| `[label](<Nothing here.md>)` | label with a missing-target explanation | `link.broken.path` |
| `[label](Nothing%20here.md)` | label with a missing-target explanation | `link.broken.path`, keeping `Nothing%20here.md` as its target |

The latter two resolve identically when a unique file exists. Malformed percent
escapes are left as the Markdown renderer emits them and are not diagnosed.

A bare `http://`, `https://` or `ftp://` address (and a `www.` one) links only
where the Markdown renderer expects an address to begin. Anywhere else it stays
plain text, and `check` has nothing to report because no link was written. In
Chinese and Japanese notes the usual positions, right after `：` or `（`, are
the ones that fail:

| Written just before the address | On the page |
|---|---|
| start of the line | a link |
| an ASCII space, or one of `* _ ~ (` | a link |
| a code span, bold text or another link, with nothing between | a link |
| `：` `，` `、` `。` `（` `）` `「` | plain text |
| CJK text, directly | plain text |
| an ASCII `:` or `,` | plain text |
| a tab, U+00A0 or U+3000 | plain text |
| `<` and `>` around the address | a link, in every position above |

What follows the address does not matter: `https://example.com）後文` links the
address without the `）`. Write `來源：<https://example.com>` rather than
`來源：https://example.com`.

## Naming a link as owed rather than broken

A vault is written forward. You link a concept from where it belongs long
before the file exists, and that link is tracked, not broken. Two ways to say
so, and both drop the finding from `warn` to `info`:

**Under a heading containing a gap word.** The softening runs from that heading
down to the next heading at the same or a higher level, and the names listed
under it become planned names for the whole vault. A list row names its entry
in plain text or as `[[links]]`, and a task row's `[ ]` or `[x]` is not part
of the name. The finding
changes its `evidence` as well as its severity, to *a tracked forward-reference
(under a gap heading or listed as a planned concept)*.

**Beside a gap word on an ordinary line.** Every `[[name]]` written on that same
line is marked planned across the vault. A bare name with no brackets is not
collected.

Three things about this that a reader gets wrong:

- **The words are not built in.** They are `[rules] planned_gap_marks` and
  `[rules] planned_inline_marks` in your rules file. A rules file that omits them is
  loaded with defaults — `缺口 待補 待寫 待整理 待建` for headings, `待整理 待建
  下一課` for lines — which is why they look like product behaviour. A rules file
  that overrides them softens on entirely different words, and one that writes
  an empty list softens nothing. Check yours before relying on a word.
- **A heading word must begin the heading or follow a space or punctuation
  mark; what comes after it does not matter.** The character before the word
  must be the edge of the heading, a space, or punctuation (`【` `：` `、` `（`
  and the like). `## 缺口帳` and `## 【待補】清單` open a gap section;
  `## 產品化缺口與事故` does not, because 缺口 follows an ideograph there and
  is prose, not a mark. Every occurrence is tried, so a buried first one does
  not hide a bounded later one. A heading where the characters only appear
  inside a longer word is not a gap, and the links beneath it keep their
  warning. A heading that starts with a mark word is a gap section even when it
  names a topic, such as `## 缺口分析的方法`: the links under it silently drop
  to `info`, which `--deny warn` does not catch.
  The one-line rule (`planned_inline_marks`) is still a plain substring match:
  a word that sits inside a longer word on an ordinary line still softens that
  line's links.
- **A course entry is softened by position and never by name.** Listing a name
  under a gap heading marks it planned for every ordinary link in the vault —
  but a course that promises that same note still reports `warn`, because a
  course is answered where the course made the promise. Putting the entry
  *inside* a gap branch of the path itself does soften it, to `info`;
  [`courses.md`](courses.md) owns how a course declares a gap.

## If a link is missing and you cannot see why

Work down this order, because the cheap causes are the common ones: is the
target spelled the way the *file* is spelled, not the way the note is titled?
Does any other file in the vault claim the same name under the fold? Is the
thing after `#` a heading that really exists? And — the one people reach for
last — is the link under a heading whose wording has quietly made it a planned
gap, so the finding you are looking for was downgraded to `info` and your
`--deny warn` never saw it?
