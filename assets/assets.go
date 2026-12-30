// Package assets embeds yomihon's small, fixed set of vendored and
// hand-written client-side files. This file — not internal/asset — is
// where the go:embed directive has to live: an embed pattern can only
// reach files at or below the declaring .go file's own directory (no
// "../"), and this repo's static-asset directory convention
// (assets/{css,js,fonts}) fixes assets/ at the module root, not under
// internal/. internal/asset
// reads Files at package init to build its fixed, closed name→content
// registry; it never reads this package's contents at request time.
package assets

import "embed"

// Files holds:
//
//   - js/*.js — yomihon's hand-written native client modules. yomihon.js is
//     the sole entry; every other file owns one product concept.
//
//   - js/mermaid/ — the vendored mermaid@11.15.0 ES-module runtime.
//     mermaid's published ESM build is itself code-split: dist/mermaid.esm.min.mjs
//     is a ~28KB facade whose dynamic import() calls pull in
//     dist/chunks/mermaid.esm.min/*.mjs (one file per diagram type plus
//     shared chunks, ~3.1MB total) on demand. Vendoring only the facade
//     would leave every real diagram broken at runtime (a 404 on its
//     first dynamic import) — a "few-MB ballpark" size expectation
//     actually anticipates this once you account for the full chunk
//     tree, not just the entry file. The whole tree
//     (js/mermaid/mermaid.esm.min.mjs + js/mermaid/chunks/mermaid.esm.min/*.mjs,
//     source maps excluded — dev-only, no runtime benefit) is vendored
//     here, directory structure preserved exactly, so the entry module's
//     relative imports resolve the same way under internal/asset's
//     /static/ route as they do in mermaid's own dist/ layout.
//     The facade receives its served-byte version through the page import map;
//     relative chunk imports retain their content-hashed filenames.
//     Source: https://cdn.jsdelivr.net/npm/mermaid@11.15.0/dist/ (fetched
//     2026-07-02; update by re-fetching a newer @<version> from the same
//     path, then regenerate js/mermaid/SHA256SUMS from LICENSE and the
//     complete .mjs inventory).
//
//   - css/reset.css, css/fonts.css, css/tokens.css, css/components.css — the
//     hand-written stylesheets: the vendored reset, the self-hosted
//     @font-face rules, the design tokens, and the product's components;
//     css/art.css is the generated one, after them.
//     internal/asset joins them in that order, once, into the one
//     stylesheet it serves at /static/app.css, rewriting registered static
//     references to their byte-versioned URLs before hashing; no build step
//     generates or minifies it, so `go build ./...` needs no prior css step.
//
//   - brand/yomihon-mark.svg — the canonical, hand-authored brand mark, which
//     the header and the README draw. brand/yomihon-mark-on-paper.svg is the
//     same two paths on a paper-coloured rounded tile, for the places a stylesheet
//     cannot give the mark a ground: the favicon and the README under a dark
//     colour scheme. Its mark paths are the canonical ones, byte for byte, and
//     a test holds them to that; nothing else is drawn twice.
//
//   - icons/ and art/ — the design team's delivered pictograms, stills, end
//     ornament and endpaper tiles, each cut and reduced to a black mask whose
//     alpha is the ink. .github/art-import/main.go makes them from sources
//     that are not in version control, and css/art.css, which it also makes,
//     names each one for a page to ask for. A checksum list in each directory
//     holds what is committed.
//
//   - fonts/ — the self-hosted woff2 (Geist, Geist Mono, Newsreader),
//     served at /static/fonts/*.woff2 by fonts.css's @font-face, so no
//     request ever leaves the machine.
//
//go:embed js/yomihon.js js/codecopy.js js/preferences.js js/drawer.js js/rail.js js/runninghead.js js/sidebar.js js/rail-filter.js js/contents.js js/finished.js js/freshness.js js/langform.js js/search.js js/shortcuts.js js/shown.js js/diagrams.js js/lesson.js js/list.js js/mark.js js/marks.js js/marks-layer.js js/marks-list.js js/marks-send.js js/marks-status.js js/marks-text.js js/positions.js js/recent.js js/preview.js js/thought.js js/question.js js/mermaid css/reset.css css/fonts.css css/tokens.css css/components.css css/art.css fonts icons art brand/yomihon-mark.svg brand/yomihon-mark-on-paper.svg
var Files embed.FS
