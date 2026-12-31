<h1><picture><source media="(prefers-color-scheme: dark)" srcset="assets/brand/yomihon-mark-on-paper.svg"><img src="assets/brand/yomihon-mark.svg" width="36" height="36" alt="" aria-hidden="true"></picture> yomihon</h1>

English | [繁體中文](README.zh-TW.md)

[![CI](https://github.com/koopa0/yomihon/actions/workflows/ci.yml/badge.svg)](https://github.com/koopa0/yomihon/actions/workflows/ci.yml)
[![Go](https://img.shields.io/github/go-mod/go-version/koopa0/yomihon?style=flat)](go.mod)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue?style=flat)](LICENSE)

**Read a folder of Markdown like a book.** Leave a question beside a sentence and come back to it from My marks. The reading desk remembers where you stopped in this browser.

<picture>
  <source media="(max-width: 640px)" srcset=".github/media/reading-en-phone.png">
  <img src=".github/media/reading-en.png" alt="A lesson on adding a rules file, with its example and a folded answer below the question.">
</picture>

[Desktop screenshot](.github/media/reading-en.png) · [Phone screenshot](.github/media/reading-en-phone.png)

[Bookmarking and search on desktop (17s)](.github/media/reading-desktop.gif) · [Leaving a question and returning to the sentence on a phone (19s)](.github/media/reading-phone.gif)

Both silent GIFs show the Traditional Chinese interface. The phone recording uses simulated speech and text selection.

yomihon runs locally and leaves your notes unchanged. It saves your highlights, thoughts and questions in `reader-notes/.yomihon/marks/`, one file per computer. If you track that folder with Git, anyone who can read the repository can read those marks.

yomihon itself makes no network requests. An embedded HTML figure runs scripts only after you approve that exact file. The browser does not fetch the resources it references automatically. Clicking a link can still open a connection before the page blocks it. Scripts in an approved figure can send data anywhere.

## Try it

[yomihon.koopa0.dev](https://yomihon.koopa0.dev) runs the [example vault](examples/README.md) from this repository. Visitors share one copy of the notes. It is restored every hour.

## Install

> [!IMPORTANT]
> **Upgrading from v0.3.0?** Before replacing the old binary, save the output of `yomihon left-open --root <dir> --format md` and note where you stopped. v0.4.0 does not import your old reading position or questions. If you use a rules file, adapt the [new example](examples/vault/System/schemas/vault-schema.toml) to your vault and check `privacy.never_egress_dirs` before exporting. Update scripts that used `left-open` to use `yomihon marks`.

[Download a binary](https://github.com/koopa0/yomihon/releases/latest) from the latest release, or install with Go 1.27 or newer:

```sh
go install github.com/koopa0/yomihon/cmd/yomihon@latest
```

`@latest` installs the latest release; `@main` installs the development head, which is what this page describes.

Each release has a binary for macOS (Apple silicon and Intel), Linux x86-64 and Windows x86-64; on another machine, install with Go. On macOS and Linux, make the file you downloaded executable and put it on your `PATH` as `yomihon`:

```sh
chmod +x yomihon_*
sudo mv yomihon_* /usr/local/bin/yomihon
```

The binaries are not signed by Apple. If macOS refuses to open yours, run `xattr -d com.apple.quarantine /usr/local/bin/yomihon`. On Windows, rename the file to `yomihon.exe`.

The example vault comes with the source, not the binary. Take it from the source of the version you installed: the release's source archive, or a clone of this repository at its tag.

## Use

```sh
yomihon ~/notes
```

Then open the address it prints, <http://127.0.0.1:9610> for your first folder. Each folder you open keeps its own address and is served again next time; `yomihon vaults` lists them, and `yomihon vaults remove <name>` takes one out.

yomihon reads any folder of Markdown (`.md` and `.markdown` files) as it is, with courses, units and indexes read from the type a note names. A rules file, `System/schemas/vault-schema.toml`, adds validation to `yomihon check` and decides what `check`, `coverage`, `exists` and `marks` withhold. `yomihon examples/vault` opens a vault that has one to copy. If an agent writes your notes, point it at [`skills/`](skills/) first.

To turn your notes into a course, follow [Make a course](docs/authoring.md). It covers the starter rules file, lesson files, the main line and an optional side branch.

## What it does

- **Read.** Wikilinks, callouts, footnotes, tables, Mermaid diagrams, code and ruby render as written. Settings offer light, dark or the system's appearance, three papers, three text sizes, and serif, sans serif or Kaiti type. The reading desk links to the last reading position this browser saved as you scrolled. Use "Add bookmark" to save a separate place. Each vault has one bookmark per device, and "Move bookmark" changes it.
- **Mark.** Select a passage and choose "Mark as question" to flag it. Use "Add to question" to add words to the same mark. "Highlight or write" highlights first. Cancelling the thought leaves the highlight. The buttons beside a heading act on the whole section. My marks links back to the source.
- **Learn.** A course lists its parts, ticks the lessons you say are finished and links the lessons before and after the one you are on. A side branch is optional reading. Furigana can be hidden. A Japanese passage the author marks in a lesson can be read aloud. The example vault has [a Go concurrency course](examples/vault/Notes/Books/Go%20並行入門.md) and [two Japanese dialogue lessons](examples/vault/Notes/Books/在圖書館讀日文.md).
- **Find.** Search works in English, Chinese and Japanese. A note's sections stand in the sidebar, and the notes that cite it close the text. An index lists the notes under one subject.
- **Reports.** Markdown reports written directly in `System/reports/` are listed newest first by the day in their `created` field, or the date their file name begins with, each by its title. They are tied together by the links they carry.
- **Check.** The Health page lists links between notes that point at nothing, and notes no other note links to. `yomihon check` lists broken links and frontmatter problems in a terminal.
- **Hand your marks on.** Copy a passage, or the whole list, as Markdown that names the note and section it is from. `yomihon marks` lists your questions and your thoughts that still declare `draft: true`, newest first, so an agent can read them. Nothing under a directory your rules file withholds is listed. `yomihon marks --export` prints your highlights, thoughts and questions with the words you wrote, as Markdown to hand to another program; without it your words are never printed.

The interface is available in English and Traditional Chinese. A note keeps the language it was written in.

## Status

Under development; expect the interface to change before the first stable release. Defects go to [Issues](https://github.com/koopa0/yomihon/issues), security problems to [GitHub's private advisory form](https://github.com/koopa0/yomihon/security/advisories/new).

## Licence

yomihon is released under the [MIT licence](LICENSE).
