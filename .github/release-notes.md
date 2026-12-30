<!-- Goes above GitHub's generated notes when a release is published (see CONTRIBUTING). Edit it for each release; do not append to it. -->

yomihon edits no note: the only thing it writes into a vault is what you marked while reading. The reading room is redrawn around reading, marking what you read, and handing those marks on.

This version reads nothing v0.3.0 kept, and refuses a rules file written for it. If you tried v0.3.0, start from this release's [`examples/vault/System/schemas/vault-schema.toml`](https://github.com/koopa0/yomihon/blob/main/examples/vault/System/schemas/vault-schema.toml).

## What is new

- **Mark what you read.** Select words to highlight them (`h`), mark them as a question (`q`), or write a thought beside them. "Mark as question" and "Write a thought" beside a section do the same for the whole section. A drill card can be marked as a question too. Every change can be undone and redone. The marks are kept in your vault, one file for each computer under `reader-notes/.yomihon/marks/`, so git carries them to your other computers.
- **Copy with its source.** `c` copies the selected passage as a Markdown quotation that names its note, its section and a link back. Code is copied as it is written.
- **My marks** holds everything you marked: questions, thoughts, highlights and what you resolved, newest first, by note, or oldest first. Each row leads to its passage, and the list copies as Markdown in one press.
- **Say a note is finished.** Press "Mark finished" at the end of a note, and it carries a check in its course and in the sidebar. Nothing is counted.
- **One bookmark you can move.** "Add bookmark" becomes "Move bookmark" once there is one, the desk removes it, and each of the two can be undone.
- **No note is written.** The status panel is gone. The bookmark, finished notes and figure approvals stay on this computer.
- **No rules file needed.** Courses, units and indexes are read from the type a note names, and `check`, `coverage`, `exists` and `marks` answer instead of refusing.
- **Several folders at once.** One running yomihon serves every folder you open, each at an address it keeps. `yomihon <dir>` adds one and prints its address, `yomihon vaults` lists them, and `yomihon vaults remove <name>` takes one out.
- **The page.** The sidebar is folded until you open it, and in a wide window the header names the section you are in and opens the note's contents. The settings offer stone, washi or white paper, or dark. A note reopens where you last stopped; a setting turns that off. The interface follows your browser's language until you choose one. Press `?` for every key, named as it is on your keyboard, and `/` to search.
- **The end of a note** lists each related note once, with a word for how it is related: a source, a prerequisite, a note based on this one, a note that links here. Then the way on to the next unit or file.
- **The desk, search and the Health page** are redrawn. Your bookmark leads the desk, search answers under the field as you type and opens a note at the words it found, and a folder's README opens its page and is listed with its notes. Health says what is wrong with each note's frontmatter.
- **Markdown from elsewhere.** `<details>` folds. A Markdown link to a note counts as a citation, among the backlinks and on the Health page. TOML between `+++` lines no longer prints as text, and Note health says its fields were not read. `.markdown` files, and either ending in any letter case, are notes.
- **Drawings keep their size.** An SVG alone in its paragraph and a figure's frame scroll sideways on a narrow screen instead of shrinking until the words cannot be read.
- **Copy path** gives a note's full path with the line of the section you are reading (`…/mvcc.md:42`), for an editor that opens `path:line`.
- **What is read.** Search finds notes only; code and other text files open from a link. Paths your vault's `.gitignore` names, `node_modules` and Python environments are left out. A name that is not UTF-8, or that differs from another only in how its accents are encoded, is passed over and named on the Health page, and the rest of the folder reads. A home directory yomihon cannot write to no longer stops reading.
- **`yomihon check`** reports a Markdown link whose `#section` reaches nothing, names the rule, the file and the line of each finding, and reports frontmatter it cannot read in a folder with no rules file.
- **`yomihon marks`** lists your open questions and thoughts for a program. `--export` prints your highlights, thoughts and questions with your own words as Markdown; `--adopt <earlier path>` brings across what this computer kept for a folder that moved.
- **A closed list of fields.** A note writes `type`, `aliases`, `draft`, `based_on`, `lang`, `created`, `slug`, `level`, `prerequisites`, `verified_on` and `verified_with`, with Obsidian's own `tags` and `cssclasses`; `check` reports any other. An unfinished note says `draft: true`.
- **`yomihon --version`** says which build you are running.

## Platform limits

- The macOS binaries are not signed or notarised by Apple.
- The Linux and Windows binaries are x86-64 only. On another machine, install with Go.
- Obsidian's handling of a boolean `draft` property and of `aliases` on a note that was deleted has not been checked.
