# yomihon

[繁體中文](README.zh-TW.md) · [Quick start](#quick-start) ·
[Commands](#commands) · [Where to look](#where-to-look)

Read a folder of Markdown files locally in your browser without modifying the
notes. Leave highlights, thoughts, or questions beside any passage and return to
them from My marks. Try the shared [example vault](examples/README.md) at
[yomihon.koopa0.dev][demo] (reset hourly).

![yomihon desktop reading view showing a lesson with a tabbed Contents and Library sidebar](.github/media/reading-en.png)

## Quick start

Download a binary for macOS, Linux x86-64, or Windows x86-64 from
[Releases][releases], or install with Go 1.27 or newer:

```sh
go install github.com/koopa0/yomihon/cmd/yomihon@latest
```

Serve any folder of `.md` or `.markdown` files and open the printed `127.0.0.1`
address:

```sh
yomihon ~/notes
```

-   If macOS blocks an unsigned release binary, clear its quarantine flag:
    `xattr -d com.apple.quarantine "$(command -v yomihon)"`.
-   To explore the bundled Go and Japanese sample courses, clone this repository
    and run `yomihon examples/vault`.

## Commands

-   `yomihon [<dir>]`: serve a folder locally; each folder keeps its own
    address.
-   `yomihon vaults` and `yomihon vaults remove <name>`: list or remove
    registered folders.
-   `yomihon check [--root <dir>]`: check links and frontmatter.
-   `yomihon marks [--export]`: list open questions and drafts, or export all
    marks as Markdown.
-   `yomihon approve-figure <path>` and `yomihon revoke-figure <path>`: control
    script execution for embedded HTML figures.

## Where to look

-   [Make a course](docs/authoring.md) covers courses, units, branches, and the
    optional `System/schemas/vault-schema.toml` rules file.
-   [Architecture](ARCHITECTURE.md) covers components, data flow, and storage.
-   [Data inventory](docs/privacy/data-inventory.md) and
    [threat model](docs/security/threat-model.md) cover local-only boundaries,
    per-computer marks in `reader-notes/.yomihon/marks/`, and figure isolation.
-   [Judge rules](docs/judge-rules.md) lists validation rules checked by
    `yomihon check`.
-   [Authoring skills](skills/README.md) provides instructions for agents
    writing yomihon notes.
-   [Contributing](CONTRIBUTING.md) covers local development and `make verify`.
-   [Security policy](.github/SECURITY.md) covers vulnerability reporting and
    binary provenance verification.

## Status and license

Pre-1.0 (`v0.1.0`); interfaces may change before `v1.0.0`. Report defects in
[Issues][issues]. Released under the [MIT License][license].

[demo]: https://yomihon.koopa0.dev
[issues]: https://github.com/koopa0/yomihon/issues
[license]: LICENSE
[releases]: https://github.com/koopa0/yomihon/releases
