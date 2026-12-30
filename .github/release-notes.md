<!-- Goes above GitHub's generated notes when a release is published (see CONTRIBUTING). Edit it for each release; do not append to it. -->

Since v0.3.0, yomihon edits no note: the only thing it writes into a vault is what you marked while reading. The reading room is redrawn around reading, marking what you read, and handing those marks on. **If your vault has a rules file, read Upgrading first: one written for v0.3.0 is refused.**

## What is new

- **Mark what you read.** Select words to highlight them (`h`), mark them as a question (`q`), or write a thought beside them. "Mark as question" and "Write a thought" beside a section do the same for the whole section. A drill card can be marked as a question too. Every change can be undone and redone. The marks are kept in your vault, one file for each computer under `reader-notes/.yomihon/marks/`, so git carries them to your other computers.
- **Copy with its source.** `c` copies the selected passage as a Markdown quotation that names its note, its section and a link back. Code is copied as it is written.
- **My marks** holds everything you marked: questions, thoughts, highlights and what you resolved, newest first, by note, or oldest first. Each row leads to its passage, and the list copies as Markdown in one press.
- **Say a note is finished.** Press "Mark finished" at the end of a note, and it carries a check in its course and in the sidebar. Nothing is counted.
- **One bookmark you can move.** "Add bookmark" becomes "Move bookmark" once there is one, the desk removes it, and each of the two can be undone.
- **No note is written.** The status panel and `POST /status` are gone. Bookmarks, finished notes and figure approvals stay on this computer.
- **No rules file needed.** Courses, units and indexes are read from the type a note names, and `check`, `coverage`, `exists` and `marks` answer instead of refusing.
- **Several folders at once.** One running yomihon serves every folder you open, each at an address it keeps. `yomihon <dir>` adds one and prints its address, `yomihon vaults` lists them, and `yomihon vaults remove <name>` takes one out.
- **The page.** The sidebar is folded until you open it, and the header names the section you are in and opens the note's contents. Choose stone, washi or white paper, or dark. A note reopens where you last stopped; a setting turns that off. The interface follows your browser's language until you choose one. Press `?` for every key, named as it is on your keyboard, and `/` to search.
- **The end of a note** is one block: what to read beside it, its sources, the notes based on it, its prerequisites, and what `check` found in it.
- **The desk, search and the Health page** are redrawn. Your bookmark leads the desk, search answers under the field as you type and opens a note at the words it found, and a folder's README opens its page and is listed with its notes. Health says what is wrong with each note's frontmatter.
- **Markdown from elsewhere.** `<details>` folds. A Markdown link to a note counts as a citation, among the backlinks and on the Health page. TOML between `+++` lines no longer prints as text, and Note health says its fields were not read. `.markdown` files, and either ending in any letter case, are notes.
- **Drawings keep their size.** An SVG alone in its paragraph and a figure's frame scroll sideways on a narrow screen instead of shrinking until the words cannot be read.
- **Copy path** gives a note's full path with the line of the section you are reading (`…/mvcc.md:42`), for an editor that opens `path:line`.
- **What is read.** Paths your vault's `.gitignore` names, `node_modules` and Python environments are left out. A name that is not UTF-8, or that differs from another only in how its accents are encoded, is passed over and named on the Health page, and the rest of the folder reads. A home directory yomihon cannot write to no longer stops reading.
- **`yomihon check`** reports a Markdown link whose `#section` reaches nothing, names the rule, the file and the line of each finding, and reports frontmatter it cannot read in a folder with no rules file.
- **`yomihon marks`** replaces `left-open`, which still works. `--export` prints your highlights, thoughts and questions with your own words as Markdown; `--adopt <earlier path>` brings across what this computer kept for a folder that moved.
- **`yomihon --version`** says which build you are running.

## Upgrading

Stop every yomihon that is running before you start this one. An older yomihon and this one running over the same configuration directory do not keep each other's changes apart, so one can write away a mark the other just kept.

**Rewrite your rules file.** A `System/schemas/vault-schema.toml` written for v0.3.0 is refused whole. Until it is rewritten your notes still read, but courses, indexes and the journal are empty, and `check`, `coverage`, `exists` and `marks` exit 2. Start from this release's [`examples/vault/System/schemas/vault-schema.toml`](https://github.com/koopa0/yomihon/blob/main/examples/vault/System/schemas/vault-schema.toml) and carry your values over:

| v0.3.0 | Now |
| --- | --- |
| `schema_version` | removed |
| `[scan] knowledge_dirs`, `skip_basenames`, `no_frontmatter_is_legal`, `exclude_dirs` | `[folders] checked`, `skipped_files`, `frontmatter_optional`, `ignored` |
| `[artifacts] non_instance_dirs` | `[folders] templates` |
| `[navigation] journal_dir` | `[folders] journal` |
| `[navigation] path_types`, `map_types`, `answer_type` | `role = "course"`, `"map"`, `"thought"` in that type's `[types.<name>]` |
| `[enums] type` | one `[types.<name>]` table for each type |
| `[fields] known`, `lesson_only` | `[fields] common`, and `fields` in the lesson type's table |
| `[rules] slug_pattern` | `slug_pattern` in the type's table |
| `[rules] domain_equals_folder_under` | `[folders] domain_from` |
| `[enums.status]`, `[fields.status_group]`, `[[lifecycle]]`, `[supersession]`, `[rules] forbid_tag_with_slash` | removed |

**A note's fields are a closed list**: `type`, `aliases`, `draft`, `based_on`, `lang`, `created`, `slug`, `level`, `prerequisites`, `verified_on` and `verified_with`. `check` reports any other key as `schema.unknown_key`, `status`, `title`, `domain` and `topics` included. Write `draft: true` on an unfinished note and delete the rest: the title is the note's first `#` heading, and the domain is the folder it sits in.

**The authoring skill** updates only when you ask: run `claude plugin marketplace update yomihon` and `claude plugin update yomihon@yomihon`. The earlier skill writes fields this version reports as unknown.

Courses live at `/courses` and indexes at `/indexes`; the old addresses redirect.

For tools that read yomihon's output:

- Renamed judge rules: every `path.*` id is now `course.*` with the same ending (`path.role_missing` is `course.role_missing`), and `map.disk_mismatch` and `map.disk_unlisted` are `course.disk_mismatch` and `course.disk_unlisted`. A `--deny` that names an old id is refused with exit 2; write a `--baseline` made by an earlier version again.
- Removed judge rules: `schema.status_unreachable`, `schema.domain_folder`, `schema.legacy_tag`, `supersession.predecessor_not_archived`, `supersession.archived_navigation_target`. New: `schema.draft`, `provenance.alias_resolved`, and `schema.enum` on the derived domain.
- `yomihon marks` JSON (`left-open` before): a thought item has no `status`; `update_date` is now `create_date` and items sort by `created`.
- `coverage` JSON has no `unrouted`.
- Search: the `topic:` filter is removed and `status:` became `draft:`; `domain:` reads the derived domain.
- Exit codes: a folder that is missing or cannot be read is 2, not 1; `exists` with an empty target or one still in `[[ ]]` is 2, not 1; `marks` exits 0 and names the note on stderr when one note's frontmatter cannot be read.
- A folder named `version` needs `yomihon serve version` or `./version`.
- `exists` no longer compares `title_en`; the markdown report of `check` begins with frontmatter that holds only `type: report`.

## Platform limits

- The macOS binaries are not signed or notarised by Apple.
- The Linux and Windows binaries are x86-64 only. On another machine, install with Go.
- Obsidian's handling of a boolean `draft` property and of `aliases` on a note that was deleted has not been checked.
