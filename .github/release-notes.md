<!-- Goes above GitHub's generated notes when a release is published (see CONTRIBUTING). Edit it for each release; do not append to it. -->

Read a Markdown folder, leave a question beside a sentence and return to that passage from My marks. Your original notes stay untouched. Highlights, thoughts and questions live in `reader-notes/.yomihon/marks/`, one file per computer. Check who can read that folder before committing it to a shared repository.

[Desktop demo (17s)](https://github.com/Koopa0/yomihon/blob/v0.4.0/.github/media/reading-desktop.gif) · [Phone demo (19s)](https://github.com/Koopa0/yomihon/blob/v0.4.0/.github/media/reading-phone.gif) · [繁體中文說明](https://github.com/Koopa0/yomihon/blob/v0.4.0/README.zh-TW.md)

Both demos are silent browser recordings. The phone view uses simulated speech events and scripted text selection.

## Before upgrading from v0.3.0

Keep the old binary until you have saved the output of `yomihon left-open --root <dir> --format md` and noted where you stopped. v0.4.0 does not import the reading position and questions from `reader.json` and `uncertainty.json`. Recreate the places and questions you want to keep. Scripts should use `yomihon marks` in place of `left-open`.

If you use a rules file, adapt [the v0.4.0 example](https://github.com/Koopa0/yomihon/blob/v0.4.0/examples/vault/System/schemas/vault-schema.toml) to your own folder layout. Carry over your exclusions under `privacy.never_egress_dirs` and check them before exporting anything.

從 v0.3.0 升級前，請先用舊版保存 `left-open` 的輸出並記下閱讀位置。新版不會自動匯入舊的閱讀位置和疑問。若有規則檔，請依新版範例調整，匯出前重新核對隱私排除目錄。

## What is new

- **Read without losing your place.** A compact toolbar groups playback, speed and furigana above the dialogue. Skipping back keeps the current sentence below the player. The header shows the current section on wide screens. Search takes you back to a match even in the open note. When search results refresh, the keyboard stays on the link you chose if it is still present.
- **Return to the right quotation.** Marks use nearby text to distinguish repeated sentences. When a passage can no longer be located, the mark stays in the list. A failed save keeps your draft available to retry.
- **Mark what you read.** Select words to highlight them (`h`), mark them as a question (`q`), or write a thought beside them. "Mark as question" and "Write a thought" beside a section do the same for the whole section. A drill card can be marked as a question too. Every change can be undone and redone. The marks are kept in your vault, one file for each computer under `reader-notes/.yomihon/marks/`, so git carries them to your other computers.
- **Copy with its source.** `c` copies the selected passage as a Markdown quotation that names its note, its section and a link back. Code is copied as it is written.
- **My marks** lists your questions, thoughts, highlights and resolved marks. Sort by date or group by note. Each row leads to its passage, and the list copies as Markdown in one press.
- **Say a note is finished.** Press "Mark finished" at the end of a note to see a check in the course and sidebar.
- **One bookmark you can move.** Each device keeps one bookmark per vault. The reading desk shows it separately from the last reading position saved in this browser. You can move or remove the bookmark and undo either action.
- **No note is written.** The status panel is gone. The bookmark, finished notes and figure approvals stay on this computer.
- **No rules file needed.** Courses, units and indexes are read from the type a note names, and `check`, `coverage`, `exists` and `marks` answer instead of refusing.
- **Several folders at once.** One running yomihon serves every folder you open, each at an address it keeps. `yomihon <dir>` adds one and prints its address, `yomihon vaults` lists them, and `yomihon vaults remove <name>` takes one out.
- **The page.** The sidebar starts folded. Use the split-pane icon to show the course or folder. The settings offer stone, washi or white paper, or dark. A note reopens where you last stopped; a setting turns that off. The interface follows your browser's language until you choose one. Press `?` for every key, named as it is on your keyboard, and `/` to search.
- **The end of a note** lists each related note once, with a word for how it is related: a source, a prerequisite, a note based on this one, a note that links here. Then the way on to the next unit or file.
- **The desk, search and the Health page** are redrawn. Your bookmark leads the desk, search answers under the field as you type and opens a note at the words it found, and a folder's README opens its page and is listed with its notes. Health says what is wrong with each note's frontmatter.
- **Markdown from elsewhere.** `<details>` folds. A Markdown link to a note counts as a citation, among the backlinks and on the Health page. TOML between `+++` lines no longer prints as text, and Note health says its fields were not read. `.markdown` files, and either ending in any letter case, are notes.
- **Drawings keep their size.** An SVG alone in its paragraph and a figure's frame scroll sideways on a narrow screen instead of shrinking until the words cannot be read.
- **Copy path** gives a note's full path with the line of the section you are reading (`…/mvcc.md:42`), for an editor that opens `path:line`.
- **What is read.** Search finds notes only; code and other text files open from a link. Paths your vault's `.gitignore` names, `node_modules` and Python environments are left out. A name that is not UTF-8, or that differs from another only in how its accents are encoded, is passed over and named on the Health page, and the rest of the folder reads. A home directory yomihon cannot write to no longer stops reading.
- **`yomihon check`** reports a Markdown link whose `#section` reaches nothing, names the rule, the file and the line of each finding, and reports frontmatter it cannot read in a folder with no rules file. When several enum values have the wrong TOML type, it consistently reports the first field in name order.
- **`yomihon marks`** lists your open questions and thoughts for a program. `--export` prints your highlights, thoughts and questions with your own words as Markdown; `--adopt <earlier path>` brings across what this computer kept for a folder that moved.
- **A closed list of fields.** A note writes `type`, `aliases`, `draft`, `based_on`, `lang`, `created`, `slug`, `level`, `prerequisites`, `verified_on` and `verified_with`, with Obsidian's own `tags` and `cssclasses`; `check` reports any other. An unfinished note says `draft: true`.
- **`yomihon --version`** says which build you are running.

## Platform limits

- The macOS binaries are not signed or notarised by Apple.
- The Linux and Windows binaries are x86-64 only. On another machine, install with Go.
- Obsidian's handling of a boolean `draft` property and of `aliases` on a note that was deleted has not been checked.
