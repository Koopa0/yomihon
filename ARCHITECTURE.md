# Architecture

[繁體中文](ARCHITECTURE.zh-TW.md)

yomihon turns a folder of Markdown into a local reading environment. Authors keep writing in their editor; yomihon builds navigation, search, courses, and diagnostics from those files. The reader's highlights, thoughts and questions are kept in one file for each computer under `reader-notes/.yomihon/marks/` in the vault, so that git carries them between computers; yomihon never edits, creates or deletes a note.

## 1. Reading model

![An editor maintains the vault; yomihon reads it, serves the browser, and keeps the reader's state: highlights, thoughts and questions in a machine file under reader-notes/ in the vault, the bookmark and the ledger in the user configuration.](docs/architecture/01-system-context.png)

The files remain authoritative. Derived views can be rebuilt, while the author's material and the reader's own state have different owners.

| Data | Owner and lifetime |
| --- | --- |
| Markdown, frontmatter, attachments, and lesson sidecars | The vault. Edited only outside yomihon; `draft: true` is the author's word that a note is unfinished. |
| `System/schemas/vault-schema.toml` | The vault's declarations: folders, note types and the role each plays, the fields a note may write, and output policies. |
| Reading generation | In-memory note bodies, link resolution, navigation, search, and diagnostics, replaced together. |
| Highlights, thoughts and questions | One machine file for each computer, `reader-notes/.yomihon/marks/<machine id>.jsonl`, in the vault; each computer writes only its own and reads the others'. |
| The bookmark, finished notes and the ledger | Application files in the local user's configuration directory, scoped to the vault. |
| Appearance and language preferences | Browser cookies; they change the interface, not the authored language or note contents. |

A wikilink cites a note, `based_on` declares a source, and a course puts units in order. These relationships are projected separately: a citation does not put a lesson into a course, and a reading mark never changes a note. The [site][site] combines these [generation projections][snapshot].

`cmd/yomihon` composes feature packages around `vault.Reader`, `snapshot.Store`, and a per-request `schema.Authority`. HTTP handlers render `templ` views. Assets are embedded; native JavaScript modules add browser interactions and use the vendored Mermaid renderer. Serving needs no database or asset build pipeline. [Dependencies][modules] and [assets][assets] define what the binary carries.

## 2. Vault and contract

### File identity

`vault.Reader` pins the selected directory with `os.Root`. A scanned entry carries its observed file and parent identities and belongs to the reader that produced it. Reads resolve through that capability rather than joining an arbitrary request path to a directory name. The exposed file handle permits reading, seeking, and closing, not writing.

Paths use Unicode NFC internally while retaining the filesystem's spelling for lookup. Symbolic links and special files are skipped; hidden paths are outside the scan. Of two filesystem names that normalize to the same path, the first in byte order is read and the other is skipped, because the reader cannot assign them distinct identities; a name that is not UTF-8 is skipped too. The health page and the check name each. A link alias shared by two notes is a different problem: both notes are read, and the link resolver reports both candidates. See [rooted reads][vault-reader] and [link resolution][graph].

A selected descriptor survives a rename, but does not freeze bytes another program writes through an open descriptor. File identity checks protect selection; they do not create a transaction across the folder.

### Declared capabilities

`internal/schema` reads the TOML contract and exposes the declarations used by navigation and validation. Features consume those declarations instead of maintaining independent lists of note types and fields. The template directories distinguish readable material from governed note instances; `folders.checked` limits what is judged without hiding other files from browsing.

| Rules file condition | Reading behavior |
| --- | --- |
| No rules file, and none above or inside the folder | Everything is read: courses, units, indexes and thoughts by the built-in type names, text search and link diagnostics. Nothing is withheld, so `check`, `coverage`, `exists` and `marks` answer for every note and say so first; `check` skips the checks that need note types. |
| Rules file cannot be loaded | Reading continues with a visible governance fault. |
| Rules file loads, but a policy is invalid | The affected capability is withheld rather than treating missing authority as permission. |
| Rules file bytes change after loading | Source-bound artifact and privacy authorities are revoked; restart loads the new declarations. |

The contract is loaded at startup, not hot-reloaded alongside notes. Policy checks can refuse a transiently unreadable source for one operation; observing changed bytes latches the old authority closed. This avoids combining old rules with a newly edited policy. Home, the courses, the indexes and My marks each say in their own body why the rules file could not be used, since it decides what they list. See [startup][site], [artifact authority][artifact-policy], and [privacy authority][privacy].

## 3. Reading generations

![A scan builds a candidate generation; publication swaps a pointer, while requests capture a published generation.](docs/architecture/02-reading-generations.png)

A scanner checks the vault about every two seconds. Unchanged file identities and metadata skip the expensive rebuild. A periodic full reread catches edits that preserve identity, mode, size, and modification time; such edits can otherwise remain unseen for about an hour.

A rebuild captures the required source bytes, parses notes and their common products, and derives the link graph, navigation, lexical index, lesson indexes, backlinks, and health findings. It publishes the result by swapping an `atomic.Pointer[Generation]`. Requests load a generation once and derive their reading views from it. Rendering an embedded note uses the captured body and resolver from that generation, not a fresh disk read. See [generation construction and publication][snapshot].

This is consistency between projections, not a point-in-time filesystem snapshot. Files are read in sequence, and a degraded generation may deliberately carry an older copy of an unreadable source. [Raw files][file-serving] are reopened for each request; the generation does not version every attachment.

### Incomplete reads

| Failure | Publication behavior |
| --- | --- |
| Initial build cannot read some sources | Publish the readable portion and identify the blocked sources. |
| A later build is incomplete | Initially retain the published generation and retry. |
| Three incomplete attempts since the last complete read | Publish readable updates, carrying previous copies of unreadable sources where available. |
| Scan fails | Keep the published generation; no candidate can safely replace it. |
| Cancellation aborts a build | Do not publish the unfinished candidate. |

Retries back off to a minute; a metadata-visible change can trigger an earlier attempt. The three-attempt threshold prevents one damaged file from indefinitely hiding new, readable notes elsewhere. `Freshness` reports blocked sources and the last complete read alongside the view being served.

`Generation.Capture` also captures artifact authority for the request. Freshness remains deliberately separate from immutable reading content: it reports the scanner's ongoing attempts and compares the page's content identity, a hash of every byte of the note, with the file on disk. See [request composition][site] and [freshness][note].

## 4. Rendering and links

![Captured note bodies and the link resolver feed the Markdown pipeline, producing HTML, anchors, and diagnostics.](docs/architecture/03-reading-pipeline.png)

The [rendering pipeline][render] protects code and comments, handles the vault's Markdown dialect, resolves links and embeds, and produces HTML through Goldmark and Chroma. It then assigns heading anchors, builds the table of contents, and resolves local asset URLs. `templ` supplies the surrounding reading interface. Authored HTML enters through an inert subset: ruby and folds survive, while executable and navigating markup is displayed as text.

The [resolver][graph] recognizes filename stems, filenames, paths, and frontmatter aliases, folded by NFC and case. A note's title is its first H1, else its frontmatter's `title`, and a display name, not an additional link key. Resolution returns a unique target, no target, or all ambiguous candidates. A title-only match can explain a broken link, but does not silently repair it. Fragment handling belongs to rendering rather than name lookup.

Transclusion stops after one level. An embed inside an excerpt becomes a link, bounding recursive and cyclic expansion. A missing requested section or block produces a diagnostic instead of widening the excerpt to the whole note. Footnotes receive region-specific identities when several bodies share a page. The rendered excerpt identities also let freshness checks notice changes in material the host note embeds.

Unreadable frontmatter, broken links, missing media, and unsupported rendering are different outcomes. Diagnostics stay next to the affected content; a highlighter failure falls back to escaped code rather than removing the note. The reader does not rewrite a source to make it parse.

## 5. Search and courses

### Lexical search

[`internal/lexical`][lexical] keeps original text for display and folded copies for matching. Queries scan these in-memory entries using deterministic substring matching and structured filters. Folding normalizes Unicode, simple case, and fullwidth ASCII; it also joins wrapped lines between Han, hiragana, or katakana characters. It is not stemming, translation, or semantic retrieval.

Titles, aliases, paths, and note text serve different retrieval roles. A note's text is read off its own page's HTML, block by block, so an excerpt shows the words the page shows and a result can lead to them; what a link points at is found but never shown. Instance-based filters respect artifact classification. A declared but unusable artifact policy produces a diagnostic, not a misleading empty result. The search handler captures its index and navigation together. The [query grammar][query] and [HTTP handler][search] share this index.

Precomputed folded text spends memory to reduce work during queries. Substring scanning keeps multilingual matching predictable without a tokenizer or index service; query cost still grows with the searchable corpus.

### Authored courses

The rules file identifies course and lesson types. `internal/sequence` owns the branch grammar; navigation, course pages, and command findings consume it.

| Branch role | Meaning |
| --- | --- |
| `primary` | The main line, in authored order, with its own lesson count and previous/next navigation. |
| `local` | An optional branch with its own sequence; it does not join the main line. |
| `none` | Reference material outside progression. |

Explicit roles prevent the reader from guessing whether a nested list is required study, an optional detour, or reference material. Lesson sidecars and concept sheets add authored practice and explanations; an unusable sidecar disables its panel rather than the course. The browser can hide furigana and read designated passages aloud through speech synthesis. The page explicitly selects a voice the browser reports as local, matching the passage's language and script, and says speech is unavailable without a match. There is no server-side model or speech service. Browser and operating-system voice behavior is outside the Go process's outbound-request boundary. See [course authoring][authoring], [sequence grammar][sequence], [course handler][course], [lesson projections][drill], and [browser lesson controls][lesson-js].

## 6. One writer in the vault

One thing in the vault is written by yomihon: the reader's own machine file, `reader-notes/.yomihon/marks/<machine id>.jsonl`. No endpoint and no command edits, creates, renames or removes anything else there. Notes, the contract, and attachments are written, renamed, and removed only by the author's own tools. The author's claims about a note stay in its frontmatter; the reader's reactions are kept in that one file and in the configuration directory (section 7). The scan always leaves out the top-level `reader-notes/` folder, so a mark is never read as a note, and a read creates nothing there. The one write a page's GET can make is, at most every few seconds, to put back into this computer's own file the marks that git took out of it before they were committed; a page that finds nothing missing writes nothing.

A note carries two states, and they belong to two people. The author's is the optional boolean `draft`. A note that writes `draft: true` is marked as a draft on its own page, in the sidebar, on its course, in the recent list, and in search, where `draft:true` filters by it; a note that leaves it out or writes `draft: false` is unmarked. A course head counts its main-line drafts. The My marks page reads the same field. yomihon never writes the flag: it changes only in the author's editor. The reader's is finished: the control at the end of a note sets it and takes it back, and a finished unit carries a sign in its course and in the sidebar. It is kept outside the vault, and nothing counts it.

[`internal/mark`][marks] is the only package that writes, in two places: the reader's own files under the platform's configuration directory, and this machine's file of marks in the vault. An [architecture check][archlock] reads every shipped Go package of this module with its types, on each system the release is built for, and fails on a use of any name of the standard library or of `golang.org/x/sys` that can change a file outside the two packages that write and `internal/mark/atomicfile`, which replaces a file whole for both and which no other package may name. A name is judged by what it resolves to, so another import name, a method value or a promoted method is the same name, and a variable that holds such a function counts as the function. What the check cannot read is refused outright: reflection, the template packages, cgo, `unsafe`, a linkname directive, a function with no body and a source file that is not Go. The modules the program links are not read: `go.mod` and `go.sum` pin them and `govulncheck` checks them. [`internal/mark/confdir`][confdir] changes files only inside a directory type that it alone makes and that each of its writes takes. That type is made only from a second one, the configuration directory, which in the program only `confdir.Platform` makes, from what the platform names and never from a path that is not absolute; the constructor tests use is refused by the same check in every shipped package, so a vault's root cannot be handed in its place. A folder that is that directory, holds it or is inside it is refused when it is opened and when it would join the list of vaults, compared by what the filesystem resolves each to, and compared again when a listed vault is read; a listed vault that overlaps it by then is not served, and stays listed until `yomihon vaults remove` takes it out. [`internal/mark/machinefile`][machinefile] writes one file in the vault, this computer's file of marks in `reader-notes/.yomihon/marks/`. It opens the vault again at the path it was opened from, refuses one that is no longer the same folder, looks at each of the three folders on the way and refuses a link or anything else that is not a folder, makes the ones that are missing, and replaces the file through a temporary one beside it. The architecture check lets it write only through the folder it was given, and its tests hold which file that is.

A mark is one line of JSON, whose format is [`internal/mark/machinemarks`][machinemarks]; the lines are read, changed and kept by [`internal/mark`][marks]. A machine file has one line for each mark, holding the whole of it and `at`, the time the value was written. The value that counts is the one with the latest `at`, of every computer; at the same time one that is not deleted comes before one that is, and then the larger machine id. A change is always written later than the latest value of the mark known here, so it counts over what the reader was looking at whatever the clocks of two computers say. A page sends back which value it was showing, and a change made on another than the one that counts is refused and told what is there, except that a later send of one edit follows an earlier one. A deletion is a value like any other: it keeps the words, so undo can bring them back, and being later it holds against an older copy of a file.

This computer keeps the same lines a second time outside the vault, in `ledger.jsonl` in the vault's directory under the configuration directory, and beside it `set-aside.jsonl`, which is only ever added to. The two together are the ledger. A write holds one lock, unites the ledger with this computer's file as the vault has it now, taking the newest of each mark, sets aside first whatever differs and loses, the lines it cannot read included, then replaces `ledger.jsonl`, and then the file in the vault. So a crash between any two steps, git taking uncommitted lines out of the vault, a merge done by hand, or a configuration directory that was copied to a second computer loses nothing: the next page that reads the marks writes back what the vault lacks, with nothing said to the reader and a line in the log. A value of this computer's own that another computer's hid, and that a change replaces, is set aside too.

A read opens the files of every computer, takes no lock and makes nothing. Another computer's file is untrusted: a file that is too long or not a regular file is passed over, and so is each line that is damaged or is not the shape of a mark (a path that leaves the vault, a field past its bound); git's conflict markers are read past; the log is told, and the other lines and files are shown. A file of another computer's is not read past its thousandth damaged line. An unreadable file of this computer's own in the vault is never replaced, and while it stays the marks are kept in the ledger; an unreadable ledger refuses every change. No page says that a mark has another value. `marks --export` puts every value of a mark through the privacy gate, those set aside among them, and leaves out whole a mark with one it refuses; the list `marks` prints asks it of the note, title and heading of each question, which are all it prints of one; the reading server answers the reader about their own marks and takes no gate. A write is refused when `reader-notes` is a link, is not a folder or cannot be written to; the reader is told only that the mark could not be kept, and why goes to the log. A file of marks holds up to 16 MiB; past that a new mark is refused. A reader without yomihon can read the files with `jq`; the command is in the [data inventory](docs/privacy/data-inventory.md).

## 7. Reader state

Highlights, thoughts and questions live in the vault, in the machine file of section 6, so that a `git pull` brings the marks of another computer. The bookmark, the finished notes and the ledger live outside it, under the local user's configuration directory, scoped by the resolved vault root. A mark records a note location and identity and the reader's own words, never an authored progress field or the note's prose. Different browsers using that local reader can share marks; appearance and interface language remain browser preferences.

Files are created on demand and replaced whole through a temporary sibling. A write is reported kept only once it is on stable storage: the sibling is synced before it is renamed over the file, and the directory after. A mark is kept once the ledger holds it, before the file in the vault is replaced. On Windows a rename that meets a file someone holds open is tried again a few times. A missing configuration directory disables mark controls without preventing reading, and so does a reader folder that cannot be written to. A damaged bookmark is treated as no bookmark; failures of the marks remain visible to the reader. See [composition][site], [mark storage][marks], and [preferences][preferences].

The reading page polls for freshness rather than treating its displayed text as a live editor buffer. Content identity distinguishes a changed note from a location that still refers to the same reading; transcluded identity covers changes in excerpts as well. Reading and keeping a place therefore have separate freshness requirements. See [note handling][note] and [rendered excerpt identity][render].

## 8. Commands and output privacy

![The vault contract's declarations feed the reading projections and the command judge; command output additionally passes privacy and source checks.](docs/architecture/05-contract-and-commands.png)

[`check`, `coverage`, and `exists`][commands] open the vault as independent read-only actions. They use the same parsing, resolution, and declaration semantics without calling the HTTP server or creating reader marks. [`marks`][marks-command] is the one command about the reader: it builds the same reading generation the server does, reads the marks without writing them, and lists what the My marks page lists, from the same selection.

| Command | Answer |
| --- | --- |
| `check` | Findings about frontmatter, links, paths, provenance, and course structure; configured deny rules determine failure. |
| `coverage` | A corpus summary, including concept coverage; it reports rather than gates. |
| `exists` | Whether the readable, permitted corpus contains a matching note. |
| `marks` | The questions and the thoughts that declare `draft: true`, newest first. |

A scoped `check` still constructs the whole-root graph before filtering findings. Incomplete input is not evidence of absence: `exists` may report a known match, but refuses a negative answer when unreadable sources could change it. `coverage` refuses a partial census. An existence answer is an observation, not a reservation against an editor creating a file afterwards. The [rule inventory][judge-rules] names each finding and its authority.

The contract's [`privacy.never_egress_dirs`][privacy] controls these command outputs; `marks` drops a withheld item before resolving anything about it, since an anchor is its heading's words. It does **not** hide those directories from the local reading interface. Commands require a rules file whose privacy authority is valid, or none at all, prepare their output, and revalidate authority before returning the payload; a rules file that has appeared by then withdraws the payload. If authority cannot be established, they refuse without quoting protected rules file contents into the output channel. [`internal/egress`][egress] is the one place that asks the rules file what it withholds, and the only way an output is made: a command opens a gate there, and only a payload that gate sealed after the output was assembled can be written. The [command boundary][adjudicate] separates payloads from tool failures.

Machine output is JSON Lines for `check` and `marks` and JSON for `coverage` and `exists`; terminal output defaults to the human view. Exit `1` means a configured gate or a negative existence result, while `2` means invalid invocation or a tool failure; `marks` never exits `1`, and refuses with `2` rather than list around a marks file or note it could not read. A finding alone does not imply exit `1` without a matching deny policy. Golden fixtures preserve output fields and reason strings for callers. External agents can consume these commands and edit through their own tools; yomihon neither runs a model nor repairs their output.

## 9. Browser boundary

Every HTTP listener binds to `127.0.0.1`; `YOMIHON_PORT` is the port the running yomihon holds, which a vault new to the list takes when no vault is on it; every other vault has a port of its own above it, and a vault keeps its port once it has one. A Host check rejects non-loopback names, and origin protection guards form submissions. Response policy is applied at the final header commit, including error and streaming paths. CSP, same-origin resource policy, and restricted browser permissions contain the reading interface. See [startup][main] and [origin policy][origin].

Vault files that are not notes, HTML included, pass through rooted selection. A text file reads as escaped source on its file page. Its raw bytes carry a sandbox policy that disables scripts, connections, forms, nested frames, and every external or embedded resource, leaving only inline style, and a markup document is delivered as a download rather than opened as a page. See [file serving][file-serving].

A figure — an `.html` file a note embeds with `![[name.html]]` — is the one vault document opened as a page, inside a frame with an opaque origin. Its route selects the file the way the raw route does, reads it once, and decides everything from those bytes: markup that would make the browser frame, fetch, or connect on its own is refused and none of the file is sent, and the rest is served under the same scriptless sandbox policy. Only a figure whose exact bytes the owner approved at a terminal gets a sandbox that admits scripts, with a `script-src` listing the hash of each inline script and no host. yomihon itself still makes no network request; an approved figure's scripts can reach the network in the browser through the residual channels the [threat model][threat-model] lists. See [figure inspection][figure] and [the approval record][marks].

Loopback and browser-origin defenses do not authenticate a local actor. Exposing this process through a public reverse proxy would require a different access and isolation design. Likewise, CLI output privacy is an application boundary, not an operating-system restriction on other programs reading the vault.

## 10. Resources and verification

The important workload is a changing library on a reader's machine: startup time, edit-to-visible delay, search latency, and memory while an old and a new generation coexist.

| Pressure | What to measure | Change to evaluate when the cost matters |
| --- | --- | --- |
| Repeated folder scans | File count, tree depth, idle I/O, scan duration. | Event notifications as a hint, retaining reconciliation for missed events. |
| Full rebuilds | Total source bytes, parse time, derived-index allocations, edit bursts. | Reuse unchanged parse products without publishing partially updated projections. |
| Generation overlap | Live heap during rebuild and long requests; retirement of old generations. | Reduce duplicate representations or expensive per-generation products. |
| Substring search | Corpus size, long and common queries, filters, snippet work. | Candidate indexes that preserve matching and snippet semantics. |
| Rich note rendering | Fences, highlighting, excerpts, tables, and browser Mermaid work. | Bound expensive work and cache only under complete content and dependency identities. |

A database or persistent index would add an invalidation and recovery protocol alongside externally editable files. It earns its place when measured rebuild or query costs justify that responsibility. A file watcher alone would not remove the need to reconcile lost events, renames, permissions, and identity changes.

The tests exercise the same boundaries: real filesystem and permission fixtures, concurrent snapshot reads, rendering and query cases, frozen command output, and browser behavior. Architecture checks constrain who may write vault files or interpret contract vocabulary. Their scope is defined by the checks; they are not a sandbox for arbitrary code. See [architecture checks][archlock], [snapshot tests][snapshot-package], [search tests][lexical-package], and [contribution checks][contributing].

Useful end-to-end experiments are:

| Experiment | Required observation |
| --- | --- |
| Edit a note and an embedded source while pages load | Each reading uses a published generation; freshness identifies changed material. |
| Make a source unreadable, add another note, then restore permissions | Retention, degraded publication, and recovery occur with visible blocked-source information. |
| Introduce NFC filename collisions and ambiguous aliases | A skipped path and a link ambiguity remain distinct diagnoses. |
| Change the contract during a command | Output is withheld when its source authority no longer holds. |
| Load hostile Markdown or an HTML file | Authored content cannot acquire the reading application's script or form authority. |
| Grow the vault and alternate edits with queries | Measure distributions for build time, visibility lag, search latency, and peak memory, not just note count. |

Shutdown closes request admission, stops the scanner, and waits for accepted handlers before releasing the rooted reader. See [site lifetime][site].

[site]: cmd/yomihon/site.go
[main]: cmd/yomihon/main.go
[modules]: go.mod
[assets]: internal/asset
[vault-reader]: internal/vault/reader.go
[snapshot]: internal/snapshot/snapshot.go
[snapshot-package]: internal/snapshot
[artifact-policy]: internal/schema/instance.go
[privacy]: internal/schema/privacy.go
[graph]: internal/graph/graph.go
[render]: internal/render/render.go
[lexical]: internal/lexical/lexical.go
[lexical-package]: internal/lexical
[query]: internal/lexical/query.go
[search]: internal/search
[sequence]: internal/sequence/sequence.go
[course]: internal/course
[drill]: internal/drill
[lesson-js]: assets/js/lesson.js
[authoring]: docs/authoring.md
[marks]: internal/mark/vaultmarks.go
[preferences]: internal/preference
[note]: internal/note/handler.go
[commands]: internal/judge/command.go
[adjudicate]: cmd/yomihon/adjudicate.go
[egress]: internal/egress
[marks-command]: cmd/yomihon/marks.go
[judge-rules]: docs/judge-rules.md
[origin]: internal/origin/origin.go
[file-serving]: internal/note/file.go
[archlock]: internal/archlock
[confdir]: internal/mark/confdir
[machinefile]: internal/mark/machinefile
[machinemarks]: internal/mark/machinemarks
[figure]: internal/figure/inspect.go
[threat-model]: docs/security/threat-model.md
[contributing]: CONTRIBUTING.md
