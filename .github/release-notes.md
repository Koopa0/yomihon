<!-- Goes above GitHub's generated notes when a release is published (see CONTRIBUTING). Edit it for each release; do not append to it. -->

Initial release of yomihon (`v0.1.0`), a local single-user Markdown reader. Original notes stay untouched; reader marks live under `reader-notes/.yomihon/marks/` (one file per computer).

-   **Reading room:** wikilinks, callouts, footnotes, tables, Mermaid diagrams, syntax-highlighted code, Japanese ruby furigana, light/dark/system themes, and three paper tones.
-   **Navigation:** 52px vector header, tabbed Contents and Library sidebar on desktop, and a 3-slot bottom navigation dock on phones.
-   **Marks and courses:** highlights (`h`), questions (`q`), thoughts, citation copy (`c`), margin notes, movable per-vault bookmark, inline concept sheets, and Japanese sentence read-aloud controls.
-   **CLI:** `yomihon <dir>`, `vaults`, `check`, `coverage`, `exists`, `marks [--export]`, and `approve-figure` / `revoke-figure`.

## Platform notes

-   macOS binaries are unsigned; run `xattr -d com.apple.quarantine "$(command -v yomihon)"` if Gatekeeper blocks first launch.
-   Prebuilt Linux and Windows binaries target x86-64; on other architectures, install with Go 1.27 or newer.
