# Turning a list of notes into a course

**The question this answers:** how does a list of links become a course with
counts, a main line and prev/next — and why is mine projecting nothing?

One tangle of words first, because it is unavoidable and nothing else
reconciles it. A note whose `type` the rules file gives the `course` role is what
a vault may call a **study path**, its own word for it. The page that renders it
is served under `/courses/`, its rules are named `course.*` —
`course.disk_mismatch` and `course.disk_unlisted` among them, which are about
the course's relationship with the files on disk — and the prose here calls the
result a **course**. One thing; yomihon's word for it is course.

The principle under all of it: **sequence is declared, never inferred.** yomihon
reads no ordering out of heading wording, list punctuation or indentation. When
it cannot determine a projection it keeps the prose, stops, and reports.
Nothing is flattened as a guess.

## Before the grammar: the two silent gates

The entry point states them — the note's type has to hold the `course` role in
the rules file, and no other kind of note reads this syntax. Two things about
them are worth seeing concretely, because they decide what you observe when a
course does not appear.

**The failure is a 404, not a bad page.** A note whose type holds no `course`
role answers nothing at `/courses/<its path>`. Give no type the `course` or
`map` role and the whole vault has no study paths and no maps — the server
reports `paths=0 maps=0` at startup and `check` says nothing at all, because
none of this is a fault in any note.

**"Does not read it" does not mean "shows it".** Put `## A part
{sequence=primary}` in a map and the page renders the heading *A part*. This
file owns where that stripping reaches, because it is not "everywhere": the
marker is removed from every heading **H2 through H6** and from every list row,
in any note, whether or not the note is a study path. It has not become plain
text — it has vanished, which is a quieter failure than being visible would be,
and it is why a marker in the wrong kind of note leaves no trace to notice.

The one place it survives is an **H1**, which opens no branch in any note and
so has no declaration to remove: `# Heading {sequence=primary}` renders with
the marker sitting in the heading, braces and all. In a study path that also
draws `course.role_misplaced`; in a map or an ordinary note it draws nothing, and
the visible braces are the only sign.

## The marker

Three values, closed and case-sensitive:

```
{sequence=primary}   {sequence=local}   {sequence=none}
```

There is no other key. It is read at the end of the row's or heading's **own
first line**, trailing whitespace allowed, in exactly two places:

- **a heading, H2 through H6** — declaring the branch that heading opens;
- **a list row that has a child list beneath it** — declaring the child group
  that list forms. Its parent is the enclosing list item structurally, not the
  nearest lesson above it.

Written anywhere else in a study path — a paragraph, a blockquote, a table, a
row's continuation paragraph — it is reported `course.role_misplaced` rather than
ignored. To write *about* the syntax inside a vault note, put it in a code
span, a fence, or `%%…%%`, where it is quoted rather than written.

The exact form matters, and the failures differ:

| Written | Outcome |
|---|---|
| `{sequence=primary}` | the marker |
| `{sequence= primary }` | the marker — space around the value is fine |
| `{sequence=primary}` + trailing spaces or a tab | the marker |
| `{sequence=Primary}` | not a value: `course.role_invalid`, and the branch is then undeclared, so `course.role_missing` too |
| `{ sequence=primary}` | not a marker at all — `course.role_missing` only, with no hint that you nearly wrote one |
| `{sequence=primary} {sequence=local}` | `course.role_duplicate`, and the branch is then undeclared, so `course.role_missing` too |
| the marker on the line *below* the heading | `course.role_misplaced`, and `course.role_missing` for the heading it was meant for |
| `# Heading {sequence=primary}` | H1 opens no branch: `course.role_misplaced`, and the marker is the one that stays visible — see above |

A recognised marker is stripped from the displayed name and the source bytes
are untouched. A child branch does not inherit its parent's role.

### A side branch is three levels, not two

This is where the grammar is most often misread, and the two findings that
catch the misreading say so in words that only make sense once you have seen
the shape. A side branch hanging off a lesson needs **its own row** between the
lesson and the lessons in the branch:

```markdown
- [[L02 Add a rules file]]                                 ← the lesson row
    - If your notes are not all in English {sequence=local}   ← the branch's own row
        - [[L03 Mark a paragraph to be read aloud]]      ← the branch's lessons
```

The marker goes on the middle row, which is "the row that opens" the list below
it. Put it on the lesson row instead and you get `course.role_on_entry` — one row
trying to be both a lesson and a branch heading — and the list under it is then
`course.local_orphan`, hanging from nothing the grammar accepts. Leave the middle
row out and the nested list declares nothing: `course.role_missing`, whose message
asks you to "declare `{sequence=local}` on the row that opens it", meaning that
middle row and not the lesson.

The branch's own lessons need no further declaration; the list they sit in is
the branch, and it was declared one line above.

Indentation for a nested branch may be tabs or spaces; two spaces and four both
nest as you would expect.

## Which rows become lessons

A row is a lesson when the first visible thing after its list marker is one
`[[link]]` — bold or italic around it is fine — and the row names no second
note outside its nested lists. Commentary goes **after** the link. A second
link in a paragraph below the row, still inside the same list item, counts as a
second target and refuses the row.

Ordered and unordered rows are the same row, and order is source order.

Never a lesson, and silently so: a checkbox row, an embed `![[…]]`, a bare
same-file anchor `[[#Section]]`, and any link inside code or `%%…%%`. Note that
`[[Note#Heading]]` and `[[Note#^id]]` **do** count — they resolve to the note.

A lesson row that appears before any heading has opened a branch belongs to no
part of the course: `course.entry_outside_branch`. Any heading from H2 to H6
opens a branch, so a path built entirely out of H3s is perfectly valid — it is
the first branch-opening heading that matters, not the first H2.

## The five branch states

| State | Condition | Progression | Reported |
|---|---|---|---|
| `primary` | declared | main line; consecutive primary groups join end to end in declared order | no |
| `local` | declared | within its own group only | no |
| `none` | declared | none | no |
| unclassified | an undeclared nested list, or a heading that lists a lesson row and carries no readable marker | none | yes — `course.role_missing` |
| structural | a heading that lists no lesson row and carries no marker | not applicable | no |

Declaring `none` is a legitimate authored answer and draws nothing; forgetting
to declare is not.

Under a branch declared `none`, an undeclared child is quiet rather than
reported — and a child that declares itself `primary` or `local` there is
`course.role_conflict`, because it cannot take part in a course its parent left.

## What the states produce

- **The course count takes `primary` only.** Every place the extent is shown —
  the paths index, the reading rail, the syllabus header — reads that one
  number.
- **A `local` group carries its own order and its own count beside it.** It
  numbers from one.
- **A `none` group leaves the course entirely** — the count, prev/next, and the
  note's own sense of which course it belongs to. Its prose still reads on the
  note page.
- **A child group rolls into its parent's count when both are `primary` or
  structural, and only then.** A `local` child never does — it shows its own
  number instead, because folding a side branch into the total would print a
  figure no walk matches.
- **`primary` and `local` never link to each other through prev/next.** The
  lesson after the one a side branch hangs from is the next main-line lesson;
  the side branch does not rejoin the main line's steps. The pages say where a
  branch hangs without making it a step: the branch's first lesson offers a
  labelled way back to the lesson it hangs from, its last a labelled way on to
  the main line's next lesson that can be opened (or to the contents, where it
  hangs from the last), and the lesson it hangs from points at it in one quiet
  line.
- **An unresolved entry in a primary group still counts** toward the planned
  total, so a course can promise eight lessons while seven exist. Prev/next
  simply steps over it and joins the resolved entries on either side. That
  joining never crosses from one role to another, so a trailing unresolved entry
  leaves the lesson before it with no next lesson at all.

## Nesting, and the shape the check will not catch

A `primary` branch may nest under another `primary`. A `primary` inside a
`local`, and a `local` inside a `local`, have no place in the main line's
order.

Those last two are reported — `course.role_nested_primary` and
`course.nesting_too_deep` — **when the outer side branch is a nested list row**.
Declared with headings instead, the same shapes pass `check` in silence and
project badly: a path whose H2 is `{sequence=local}` and whose H3 inside it is
also `{sequence=local}` reports nothing, shows a count beside each branch, and
reads **0 lessons** overall, because nothing in it is on the main line.

So the working rule is not "the check will tell me". It is: **a study path has
one main line declared with `primary`, and a side branch is one level deep,
hanging off the lesson it belongs to.** If your course count is 0 or is smaller
than the lessons you can see on the page, this is the first thing to look at.

## A complete example

Eight lessons, a side branch hanging from the third, and a routine block that
stays out of navigation:

```markdown
## 主線 {sequence=primary}

1. [[L01 器材認識]]
2. [[L02 咖啡豆基礎]]
3. [[L03 研磨]]
    - 進階選修(卡住才讀) {sequence=local}
        1. [[磨豆機校正基礎]]
        2. [[粒徑分布判讀]]
        3. [[校正實作]]
4. [[L04 水溫]]
5. [[L05 注水手法]]
6. [[L06 比例與時間]]
7. [[L07 品飲]]
8. [[L08 常見問題排除]] *(尚未撰寫)*

## 日常練習 {sequence=none}

- [[注水練習]]:空壺練 10 分鐘
- [[沖煮記錄]]:每天沖一杯,把參數記下來
```

The course reads 8 lessons. The side branch shows as three, hanging under L03.
L04 follows L03, because the container is L03's child and L04 is its sibling.
L07 has no next lesson, because L08 is unwritten. The routine block is out of
the course — no count, no prev/next, not in the rail — and reads normally on
its own page; the course's page lists its rows after the last part, under the
block's own heading, each with the words written after its link.

That example is deliberately not clean: `check` reports one
`course.disk_mismatch` for L08, and `--deny warn` on it exits 1. The italic
*(尚未撰寫)* is a note to a human and means nothing to yomihon. The next
section is how you say it in a way the gate accepts.

## A lesson row is judged by the course rules, not the link rules

A row that yomihon accepted as a lesson row is no longer an ordinary link as
far as `check` is concerned. Point one at a name nothing answers to and the
finding is `course.disk_mismatch` — *course links [[…]] but it resolves to
nothing* — and not `link.broken`, and not `link.title_not_alias` even when the
name is exactly some note's title. A study path that promises a
note is answered where the course made the promise.

That swap is only for the entry rows. A link in the same note's prose is judged
the way it would be anywhere: write a dead `[[name]]` into a paragraph of a
study path and you get `link.broken` at that line, in the same run.

## Listing a lesson you have not written yet

A lesson a path lists and the vault does not have is `course.disk_mismatch`. To
say it is owed rather than missing, put it under a heading carrying one of your
rules file's gap words — the defaults are in
[`names-and-links.md`](names-and-links.md), along with the substring trap that
makes this the most expensive accident in the dialect. The heading still needs
its own `{sequence=…}` declaration, for example `## 缺口 {sequence=primary}`.

Softening a course entry works by **position** — the entry physically inside
the gap section — and not by name. Listing a name elsewhere as planned does not
excuse a course from answering what it promised.

## The rules this grammar reports

Twelve, all warnings, and [`diagnostics.md`](diagnostics.md) carries what each
one means. They are `course.role_missing`, `course.role_invalid`,
`course.role_duplicate`, `course.role_conflict`, `course.role_nested_primary`,
`course.role_misplaced`, `course.role_on_entry`, `course.nesting_too_deep`,
`course.local_orphan`, `course.entry_noncanonical`, `course.entry_multi_target` and
`course.entry_outside_branch`.

Two of those describe shapes not covered above. `course.role_on_entry` is one row
trying to be both a lesson and a branch heading — a row that opens with its
link and also carries a marker; give the branch its own row above the list it
opens. `course.local_orphan` is a side branch with nothing to hang from: the row
it nests under has to be an accepted lesson row, so hanging one under a
checkbox row, a noncanonical row or a multi-target row orphans it while the
parent row still looks fine to a reader.

To gate on course structure, run `check` with `--deny warn --all` on the path
you touched. `--all` restores course findings that touch nothing inside
`[folders] checked`, which the default report drops;
[`diagnostics.md`](diagnostics.md) says what it does not do.
