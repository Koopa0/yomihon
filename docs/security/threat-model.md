# Threat and trust model

A design and test-selection input, not proof of a deployment. The boundary is a
single-user local process with an unauthenticated HTTP listener hard-coded to
`127.0.0.1`; exposing it through a proxy, tunnel, container port, or
non-loopback bind is unsupported. The four walls hold: nothing written into
the vault except the reader's own marks, loopback only, one schema source,
report and never repair. The reader's highlights, thoughts and questions are
kept in one machine file for each computer in the vault, under
`reader-notes/.yomihon/marks/`; the bookmark, the ledger and the rest are kept
in files of yomihon's own outside the vault.

## What is protected

| Asset | Required property |
|---|---|
| Vault files, contract-private paths included | Confidential outside the local reader; never silently repaired. |
| `System/schemas/vault-schema.toml` | Sole machine authority for the folders it checks, the note types and their roles, the template directories and the privacy capability; missing, invalid or stale authority fails closed. |
| Vault bytes | Written only in `reader-notes/.yomihon/marks/`: yomihon opens no other vault file for writing, renames or removes nothing else in the vault, and creates nothing else there. No note, no contract and no attachment is ever changed. |
| The reader's folder and this machine's file in the vault | `reader-notes/.yomihon/marks/<machine id>.jsonl`, written only by the computer whose id names it, and only through `internal/mark/machinefile`. A path that leaves the vault, a link or a file that is not a folder or a regular file where the folder or the file should be is never followed or written. The marks in it are the reader's words, and an agent or a program that can read the vault can read and change them; anything that arrives in it from another computer is untrusted data. |
| The reader's own marks | Highlights, thoughts and questions are kept in the machine files above; the bookmark and the finished notes are kept outside the vault, replaced whole or not at all. `marks` reads the marks without writing them, except with `--adopt`, which brings what was kept for an earlier path into this vault's own files, its file of marks in the vault among them, and leaves the earlier directory as it was; it answers under the same privacy declaration as the other agent-facing commands. `marks --export` is the only way the reader's own words are printed: it writes nothing, refuses `--adopt`, and asks the privacy gate of every value of a mark it is about to print, a conflict's other sides and the values this computer set aside included. The bookmark and the marks are in separate files, and one that cannot be read is left as it is. With `--adopt` marks are taken only into the vault that holds the file they were written in. The path is the caller's word, and another folder's ledger holds every mark of that folder, those on ground its rules withhold among them, so any other is refused whole, with nothing written. Where nothing was marked at the path, the bookmark and the finished notes are taken on the caller's word, unless another folder is still there. Marks have no backup or recovery guarantee. A change is reported kept only once the copy outside the vault and its directory are synced to durable storage; the file in the vault is replaced after it, and is written again by a later page where that failed. |
| Agent-facing results | Contract-private paths neither appear in nor influence results, with one exception: `exists` answers whether a caller-supplied name, including a vault path or path suffix, is taken, disclosing that bit and nothing else. |
| Browser authority | Authored vault bytes stay display input, never first-party script, navigation, form, frame, or automatic remote-resource authority. A figure runs in an opaque-origin frame: unapproved, it runs no script and the browser fetches nothing it names on its own; approved, it runs exactly its approved inline scripts and still holds no first-party authority. |
| Figure approvals | Kept outside the vault, owner-only, replaced whole; written only by the approval commands at a terminal, never over HTTP. Unreadable or malformed approvals are no approval. An approval names exact bytes and lapses on any change. |

## Who is trusted

Koopa is the sole user and security owner: no account system, session, role, or
token exists. The local browser and any process that can open the loopback port
are equally unauthenticated — loopback is not authentication, and browser
cross-origin protection is not a local-process access control. The vault author
supplies untrusted bytes; being in the vault grants no browser authority, and
nothing grants write authority over the vault's notes. A same-UID process sits inside the host trust base, and owner-only
modes and identity rechecks prevent accidents and many races, not a malicious
process that can already read the vault. OS, browser and filesystem are trusted.

## Where the boundaries are enforced

| Boundary | Enforcement |
|---|---|
| Network | `cmd/yomihon` creates only `127.0.0.1:<port>`. Requests are bounded in header size and read/write/idle time; final responses carry same-origin CORP, a nonce-bound CSP, `nosniff`, `no-referrer`, and DNS-prefetch refusal. |
| Rendered vault data | Only bare `ruby`, `rt`, `rp`, `br`, `kbd`, `sub`, `sup`, `mark` and `u` are admitted as authored HTML; only `ruby`, `rt` and `rp` may carry `lang=`. A `details`, bare or `open`, and a bare `summary` become a fold only when opened and closed in one container, and the page writes that markup itself. Other tags or attributes remain escaped text. Raw markup uses scriptless sandbox or escaped-source boundaries, and is served as a download rather than opened as a page, because a link element can ask the browser for a page outside the sandbox's reach; remote Markdown images become user-activated links. A figure is the one markup document opened as a page; see the figures section below. |
| Process to vault | `vault.Reader` and `os.Root` pin the selected root, and the pin is read-only. `internal/mark` is the one package that writes: the reader's own files under the platform's configuration directory through `internal/mark/confdir`, the ledger among them, and this machine's file of marks in the vault through `internal/mark/machinefile`, which opens a root of its own from the pinned path and writes only once that root is the same directory as the pin. A test reads every shipped package of this module with its types, on each system the release is built for, and fails on a use of a name of the standard library or of `golang.org/x/sys` that changes the filesystem outside `internal/mark/confdir`, `internal/mark/machinefile` and `internal/mark/atomicfile`, which replaces a file for those two and which nothing else may name, and on what it cannot read: reflection, the template packages, cgo, `unsafe`, a linkname directive, a function with no body and a source file that is not Go. The second is the only code that may write inside a vault. Which file it writes is held by its own tests: the first write makes `reader-notes/.yomihon/marks/` and this machine's own `<machine id>.jsonl` and nothing else, a write leaves every other file as it was, and each folder on the way is refused if it is a link or not a folder. Files other machines wrote come through git and are untrusted input: a file that is too long, or is a link, a folder or a pipe, is passed over, and so is each line that does not have the shape of a mark (a path that leaves the vault, a field past its bound, a highlight with words of its own, a thought with none); git's conflict markers are read past. One such file neither stops a read nor hides another machine's marks. Anyone who can write the vault can write a valid line, which is the same trust the notes themselves have. The commands ask the privacy gate of every value of a mark, the values this computer set aside among them, and leave out the whole mark when it refuses one. The reading server asks none: it answers the reader, at their own browser on the loopback, about marks they made. A folder that is the configuration directory, holds it or is inside it is refused at the start, when it would join the list of vaults, and by `yomihon marks --adopt`, `approve-figure` and `revoke-figure`, each before anything is written: the two are resolved through every link and `..` and compared directory by directory with `os.SameFile`, so another case of a name on a filesystem that ignores case, a link, or a second spelling of a drive is the same directory. A listed vault is compared again before it is served and when it is read: one that overlaps by then is not served, is reported once, and stays listed for `yomihon vaults remove`, and one that cannot be compared when it is read is not read. A folder that cannot be compared at the start is read with nothing kept, as with no configuration directory, and the three commands refuse it. Paths are vault-relative and normalized before privileged use. |
| Contract to privileged action | `internal/schema` derives capability from the exact contract source. Agent output fails closed without valid authority. |
| Adding a bookmark | `internal/mark` writes `progress.json` under the platform's configuration directory, never into the vault, through `internal/mark/confdir`, the one place that writes there. A reading page sends `PUT /bookmark`, described in the next row, which is capped at 4 KiB and holds each field to a fixed shape. The path must be vault-relative, in NFC, valid UTF-8 and free of control characters, and a place is accepted only for a path that is a readable note in the current snapshot. The anchor must be valid UTF-8 and id-shaped, at most 256 bytes. The offset is an integer within one document and the identity a 64-digit lowercase hex digest. Only the note is looked up; the anchor is held to its shape, since it reaches the desk only inside an address and never as text. Ordinary notes fit this shape, but the list of those that do not is not closed. A reading page still offers the control, and pressing it answers 422, when the note's own file name holds a control character (a tab or a line break, which Linux and macOS allow), or when the nearest anchor above the reader is a block address holding a character an id cannot (such as `/`, `?`, `#`, a quote, `<` or `>`) or a heading id longer than 256 bytes. The refusal of such a file name is deliberate, so that a path which is not one line of text is never stored; such an anchor is refused with every anchor out of its shape. The file is written to a sibling temporary name, synced, and renamed over, the directory is synced; the bookmark is reported kept only when all of that succeeded. `GET /bookmark` answers the note, the anchor, the distance below it and the time of the place kept now, or no content, marked `no-store`, and writes nothing; it never sends the content identity. It is the reader's — an agent never calls it. |
| Setting, putting back and clearing the bookmark, and finishing a note | `PUT /bookmark` sets the vault's one bookmark and answers the one it replaced, `DELETE /bookmark` clears it and answers it, and `PUT` and `DELETE /finished/{path...}` say a note is finished or is not and answer no content. `GET /finished` answers the paths of the finished notes, is not to be stored, and writes nothing. Each of the others writes only through `internal/mark` into `progress.json`. A body must be `application/json` (anything else is 415), is capped at 4 KiB, may carry no field the route does not name and no second value, and every field is held to the stored shape and bounds. The note must be readable in the current snapshot. The time is the server's, in UTC to the millisecond, unless a bookmark is put back, when it is the one the page was handed, brought to UTC and the millisecond, and may not be a minute ahead of this machine's clock. A page that puts one back says which bookmark it expects to replace, by its time or as none, and the store checks that under its lock: where another page has changed the bookmark since, the answer is 409 and nothing is written, so an undo cannot overwrite a later move. A note finished twice keeps the first time. Clearing the bookmark, and saying a note is not finished, do not ask the vault, so the bookmark in a note that is gone, and the entry of a finished note that is gone, can still be cleared; only the shape of the names is held. A file that cannot be read is answered with a failure and left as it is. An agent never calls these routes. |
| Keeping, changing, removing and putting back a mark | `POST /mark` keeps a highlight, a question or a thought, `GET /mark/{id}` reads a mark with what the page has read of it, `PUT /mark/{id}` puts a deleted one back, `PATCH /mark/{id}` resolves a question or changes a question's or a thought's words, and `DELETE /mark/{id}` deletes one. Each writes only through `internal/mark` into this machine's file of marks in the vault, a file separate from the bookmark's. A body must be `application/json` (anything else is 415, which is all a page of another origin can send without the preflight the cross-origin protection refuses), is capped at 64 KiB, may carry no field the route does not name and no second value, and every field is held to the stored shape and bounds. The id in the address is checked against the 32 lowercase hex digits the store issues before anything is looked up, so a request for any other spelling of an id is 404 and reads nothing. A new mark is kept only in a note that is readable in the current snapshot, at an anchor that note renders (an empty anchor names the note as a whole), only while this machine's file has room for it, and, for a quote, only if the quote is among the words of the page the reader sees (the text of the sanitised HTML), so the route does not store words the note never had; the time and the note's content identity are made by the server. A change says which value of the mark the page showed; one made on another than the latest is answered 409 with what is there now and nothing is written, unless it is a later send of the edit that made the latest, so an edit does not silently overwrite another computer's. A delete keeps the mark's words in its line, which is what putting it back is made from, and is allowed whether or not the note is still there. Writes are serialized within the serving process and with any other process over the same vault by the vault lock, and each is reported kept only once the ledger is synced to durable storage. A write the reader folder cannot take (a link, not a folder, read-only) is answered 422, saying only that the mark could not be kept, with the reason in the log, and a read creates nothing, except that a page that reads the marks may, at most every few seconds, put back into this computer's own file the marks git took out of it, from the ledger. A mark on a note the privacy declaration withholds is kept, because it is the reader's own; what the declaration withholds is what leaves for an agent, and no route here sends a mark's words anywhere but back to the page that sent them, as JSON. A file that cannot be read is answered with a failure and left as it is. An agent never calls these routes. |
| Copying a passage or a mark with its source | `GET /mark/{id}/copy`, `GET /marks/copy` and `POST /cite` answer plain text for the page to put on the clipboard, and write nothing. `POST /cite` is capped at 256 KiB, may carry no field the route does not name, and answers only for a readable note of the current snapshot. All three ask the contract's `[privacy]` for the note and answer 403, or leave the note out of the list, where it is withheld or the policy cannot be read, and so for a passage found on the page only with the withheld notes it embeds; the page draws no control that would be refused. The text is the reader's to paste, and yomihon sends it nowhere. |
| External thought-note handoff | `internal/schema` reads the optional `thought` role a note type may hold in its `[types.<name>]` table, and accepts it only on a type that lists `based_on`. The role is read once when the server starts, like the `course` and `map` roles; withdrawing the declaration takes effect at the next start. In a folder with a rules file, a page of its own offers derived frontmatter (`type`, `draft: true` and a `based_on` link) for copying or an explicit external-editor action. The reader's editor creates and saves the note; the server writes no note into the vault. No private contract is installed or amended automatically. |

`YOMIHON_PORT` is the only environment value this program names, held to a
mechanically tested allowlist that refuses every other read through `os`,
`syscall` or `os/user`; the bind host is not configurable, and the vault
root comes from an argument or the working directory. One more value reaches it
without being named: `os.UserConfigDir` reads `HOME`, and `XDG_CONFIG_HOME`
where the platform has one, inside the standard library, so the allowlist
cannot see the key. That call decides where the reader's marks are kept, and
the same test refuses it anywhere but the one file of `internal/mark/confdir`
that makes the configuration directory, which the command calls at startup — a
guard that stayed green over a widened surface would be worse than none. A
directory the platform names that is not an absolute path is refused there, so
it cannot be read against the folder being served; the command then runs with
no configuration directory, as it does when the environment names none, and
the server's log and `yomihon marks` say why. The home directory is read a
second way, `os.UserHomeDir`, in the one file of `internal/vault` that spells a
path under it as `~/…` for a person; the same test refuses it anywhere else,
and the read changes how a path is written and nothing the program does.
Search queries are capped at 4,096 bytes and reject control characters. A rules file over 16 KiB is
refused before it is decoded; within that bound the worst one costs a few seconds and a gigabyte
of memory when it is read. Go dependencies are pinned by
`go.mod`/`go.sum` and checked by `govulncheck`; the tests above read this module's code and not theirs.
Redistributed assets carry their LICENSE files inside `assets/` (fonts/LICENSE.txt, js/mermaid/LICENSE).

`[privacy] never_egress_dirs` binds the agent-facing output contract — `check`,
`coverage`, `exists`, `marks`, `marks --export` — and not the reading room. Measured on `examples/vault`'s
`Diary`: the CLI withholds even the name (`{"matches":[],"withheld":true}`),
while over HTTP the note's body reaches `/raw`, `/notes` and `/preview` and its
name reaches six doors; only Home, `/courses` and `/reports` are clean. The
declaration therefore governs what yomihon says to a program, not what a
process on this machine can read; loopback cannot tell a person's browser from
an agent's `curl`, and a local agent reads the files directly anyway: the machine files of marks hold every mark's words, a deleted mark's included, and the ledger outside the vault holds this computer's again. Binding
the reading room too would be a separate decision (2026-09-04, #149).
A command looks at the rules file before it reads a note and once more when its
output is assembled, and in a folder with none it also looks, both times, for one
in the folders above and in every folder a scan enters. An output is given only
where the two looks agree. A rules file that came and was gone again between them
is not seen.

## Figures

A figure is an `.html` file a note embeds with `![[name.html]]`, shown in a
frame. It exists because the owner ruled on 2026-11-12 to allow two tiers of
interactive figure, with security held as follows. No domain is trusted and
no figure loads anything from any domain, so a domain that changes hands, is
compromised, or redirects elsewhere has nothing to load into a figure. That is
about what comes in. An approved figure can still send data out, to any host,
through the residual channels below.

| Tier | When | Frame | Response policy |
|---|---|---|---|
| Scriptless | Every figure, unless the next row holds | `sandbox=""`, `referrerpolicy="no-referrer"`, `allow=""` | The raw-file sandbox, unchanged: `default-src 'none'`, no script, no connection, no frame, no image, font or media, inline style only |
| Scripted | The figure has inline script **and** the SHA-256 of the bytes just read is in the owner's approvals | `sandbox="allow-scripts"`, never `allow-same-origin`, `allow-forms`, `allow-popups*`, `allow-modals` or `allow-top-navigation*` | The same policy with `sandbox allow-scripts` and `script-src` listing one `'sha256-…'` per inline script, computed by the server from the parse; no host, no `'unsafe-inline'`, no `'unsafe-eval'`, no `'strict-dynamic'` |

The reading page's own policy keeps `frame-src 'self'`, and the frame's
document route answers GET only, sends no `Content-Disposition`, and reads the
file once: the digest, the tier, the script hashes and the bytes sent all come
from that one read. The figure handler itself never redirects. The router in
front of it answers a path that is not clean — a `..` segment or a doubled
slash — with a 307 to the clean path on the same origin; no address tried
(`..//evil.com`, a backslash, `///evil.com`) produced a redirect off it. The
browser applies the narrower of the frame attribute and the response policy,
so a page drawn before a file changed can only err towards running less.

A figure is framed only on its own note's page. Every other page that shows a
note's words — a hover card, a course's opening, the concept sheets a lesson
carries, the compare page, the listening page — draws each figure as its
stand-in, with no frame, so an approval runs a figure where its note is read
and never where its reader only passed a link to it or read another note. A
note embedded in another with `![[…]]` shows its own embeds as links, so a
figure in it is not framed either. Search results, backlinks and source cards
carry text, not a note's rendered body.

**Refused at serve time.** The bytes are parsed with a spec tree builder twice,
with scripting off (so `<noscript>` content is markup, as the scriptless frame
builds it) and on, and every node is visited, `template`, `svg` and `math`
content included. A figure is refused, and none of it sent, for a nested frame
(`iframe`, `frame`, `frameset`, `embed`, `object`, `fencedframe`, `portal`),
`<link>`, `<base>`, a `<meta http-equiv>` other than `content-type`,
`content-language` or `content-security-policy`, a `ping` or `attributionsrc`
attribute, a script with `src` or `href`, a script type other than classic or
module, an `on…` attribute, `javascript:` in any attribute, more than 1 MiB, or
bytes that are not UTF-8 text. Measured with the raw policy and no refusal,
Chrome 157 opened a TCP connection for a static `<iframe src>` and for one
inside `<noscript>`, and Safari 27.2 opened one for a static
`<link rel=preconnect>`; with the refusal, neither browser saw any traffic.

**Measured.** Chrome 157.0.8103.78 (headless, with its local-network checks
off so the loopback stand-in behaves as a remote host would) and Safari 27.2
(windowed, driven by a page of its own), both on macOS 27.2, against the real
route, with a listener per channel logging HTTP requests, TCP connections and
UDP packets:

- *Scriptless figures:* no request, no connection and no packet in either
  browser, for pictures, `srcset`, posters, media, `<input type=image>`, SVG
  `image` and external `use`, CSS `@import`, `url()`, `@font-face`, cursors,
  `image-set()` and list images, and an unclicked link and form. A figure with
  scripts and no approval ran none of them, framed either way.
- *Approved figures, closed in both browsers:* `fetch`, XHR, `sendBeacon`,
  `Image`, WebSocket, EventSource, workers, script by address, `import()`, CSS
  by script, `FontFace`, `window.open`, form submission, `ping`, media and
  `object`/`embed` by script, and a same-origin address that redirects outside.
  `eval`, `new Function`, `setTimeout` with a string, injected inline script,
  `javascript:` addresses, event attributes, `data:` scripts, and a `srcdoc`
  child's script of any other text did not run. Dropping one hash from the
  policy stopped exactly that script.
- *Approved figures, residual (accepted for approved figures only — the owner's
  ruling of 2026-11-12, below; the weaker browser holds for both):* a WebRTC peer sends UDP to its STUN address (both
  browsers); a navigation the figure starts — by `location`, a refresh it
  inserts, or a link it clicks — opens a TCP connection with no HTTP request
  (Chrome; Safari opened none); a frame the figure creates opens one (Chrome);
  a `<link rel=preconnect>` the figure inserts opens one, and so does a link
  with `target=_blank` it clicks (Safari). A connection to a host name is
  preceded by a DNS lookup that names the host to whoever resolves it; that is
  inferred and not measured, since the measurement used IP literals. Widening the page's `frame-src` to `*` let each navigation's
  request through in both browsers, which is the control that shows
  `frame-src 'self'` is what closes it.
- A `srcdoc` child the figure creates inherits the frame's policy, so it runs a
  script only when its text is byte for byte one the owner approved.

**The residuals are accepted** (owner's ruling, 2026-11-12). Chrome 157 does
not recognise a CSP `webrtc` directive and offers no permission to switch
WebRTC off, so an approved figure's script can send arbitrary data to any host
and port over WebRTC, and — inferred, not measured — with an endpoint of its
own it could read replies as well. The TCP
residuals carry less: a connection opens and no request follows, so what leaves
is a host name, a port and a timing, and nothing comes back. Closing them would
leave what an approved figure can do unchanged while WebRTC stays open. So an
approved figure is treated as able to send anything anywhere, and approving one
means trusting its exact bytes with that.

The standing browser probe `.github/e2e/figure-boundary.mjs` repeats the
Chrome rows on every run and turns red on any HTTP request, and on any
connection or packet outside the residuals it names. Safari has no standing
probe. Its rows come from two runs, on two builds of this change, of a
throwaway harness that is not in this repository; a Safari change is not
caught.

**Approval.** `yomihon approve-figure` reads the file once, prints every inline
script in full from that read — with control (Unicode Cc) and format (Cf,
zero-width and text-direction characters among them) characters and line and
paragraph separators (Zl, Zp) shown as escapes, and a new line started after
each character JavaScript ends a line at, so the terminal draws the code that
runs, line for line — and pins the
digest of exactly those bytes once the person types its first 8 characters
back. What the owner reads is what is approved; a change after the read lapses
the approval. The 8 characters confirm attention; they are not a lock.

What approval does **not** defend against is a program running as the owner.
The command asks for a character device other than the null device on its
input and output, which stops an answer piped in and nothing more: any program
with the owner's shell — a coding agent included — can approve, by allocating
a terminal of its own (the `script` command does) or by writing `figures.json`
directly, as the probe does. That is outside this model, like any same-UID
process. What is defended: HTML nobody approved runs no script, and an approval
binds the exact bytes it was given. The authoring skill tells agents never to
run `approve-figure` or write `figures.json` for the owner; that is a rule of
conduct, not a boundary. The public instance holds no approvals, so it serves
only scriptless figures.

## Reader marks in the vault

The reader's highlights, thoughts and questions are the one thing yomihon writes into a vault, which makes `reader-notes/.yomihon/marks/` the one place where vault content can be changed by this program, and a place git, other computers and other programs can change too. What is held, and where:

| Threat | What holds |
|---|---|
| A path or a link that leads a write out of the folder: a `reader-notes` that is a link, is not a folder or is read-only; a link or a folder where a file belongs; a mark whose path leaves the vault | Each folder on the way is looked at and refused if it is a link, wherever it points, or not a folder, and the write goes through a root that cannot leave the vault and is held to be the same directory as the pin. The scan always leaves out the top-level `reader-notes/`, so a mark is never read as a note, and a read creates nothing (a page that reads the marks may put back this computer's own marks that git took out, which writes only inside the checks above). A mark's path is held to a vault-relative shape, and a line whose path leaves the vault is passed over as a damaged one. A program of the same account that swaps a folder for a link between the look and the write can still lead it to another folder of the vault, and could write there itself. |
| Lines another computer brought in through git, or another program wrote: a forged or damaged line, conflict markers, an oversize file, a file that is a link, a folder or a pipe | The files of other computers are untrusted data, never instructions. Each line is read only if its shape and bounds are right; the rest are passed over, and that is said in the log and not to the reader, so one file neither stops a read nor hides another computer's marks. A file is not read past its thousandth such line, so that one made of nothing else does not hold up every page. Every value is drawn escaped, as text, and none is read as markup, a path to open or a command. Anyone who can write the vault can write a valid line, which is the same trust the notes have, and the reader's words in a mark are readable by whatever can read the vault. |
| A tampered or damaged ledger | The ledger is outside the vault, in the configuration directory. A line of it is held to the same shape and bounds as one read from the vault, so it cannot name a path that leaves the vault; one that cannot be read is set aside whole by the next write. A ledger that cannot be read at all refuses every change, and the marks are shown from the vault. A same-UID process that rewrites the ledger is inside the host trust base. |
| A race between processes, or between two routes: two yomihon processes on one vault, a retry, two tabs | A write holds the vault's lock, `marks.lock` in the configuration directory, and reads the files again under it. A change says which value of the mark the page showed; one made on another than the latest is answered 409 with what is there now and writes nothing, so a resolve or a delete sent from an older page loses no one's words. A mark that two computers edited differently keeps every value: the other computer's stays in that computer's own file, which this one never writes, and a value of this computer's own that a change replaces while it is hidden is first set aside whole in the ledger. The reader is shown the newest value, and no page or route answer says there is another. |
| A crash or a kill between the steps of a write | What is lost from the files is set aside first, then the ledger is replaced and synced, and then the file in the vault, so a file that was not written, or was taken away, is written again from the ledger by the next change or by the next page that reads the marks. Each file is replaced whole through a temporary one of a fixed name, which the next write replaces if a crash left it. |
| Git, or the reader, removing marks that were never committed (`git stash`, `git clean`, `git reset --hard`, a checkout) | The ledger keeps this computer's marks outside the working tree, and the next page that reads the marks writes back the ones missing from this computer's own file, with nothing said to the reader and a line in the log. This is a local convenience, not a backup: the ledger is on the same computer as the vault. |
| A second computer with a copy of this one's configuration | Both write one file under one id, and git brings each the other's. A write keeps the newest of each mark from the ledger and from the file as it is, a conflicted merge included, and sets aside a value that differs and loses, so neither computer's marks are lost. |
| `yomihon marks --export` carrying the reader's words, or a withheld note's, to whoever runs it | The flag is the reader's consent and without it no output of `marks` carries a word the reader wrote. Every note path is asked of the privacy gate before anything about it is resolved, and the title, the section, the chosen words and the reader's own words are asked too (`Gate.Spells`), so a mark in withheld ground, or one whose text links to or spells withheld ground, is left out whole and nothing says it was. Marks are placed on the page without the withheld notes it embeds, so a mark on their words is left out too, and the anchor of a readable heading does not tell what they hold. Every value of a mark is asked, a conflict's other side and a value this computer set aside included: one that is withheld takes the mark with it. The gate does not read notes, so a note that cannot be read does not make the command refuse, and a mark on it is printed as it was kept. A rules file that is damaged or without `[privacy]`, or one that lies above or inside another folder's, is refused as the list is; a folder with no rules file withholds nothing and says so on stderr; and the rules file is looked at again once the output is assembled. Text that comes from the vault or from another computer is written with control characters, line separators and direction marks as visible escapes, so it cannot act on the terminal; the text that is quoted is fenced when a quotation block would draw it as something else, and no quote, title, path or section can leave the shape of the citation: a quote that holds `<`, `[`, `]` or `&` is fenced too, since a consumer that draws more than the page does would read them as markup, and a path that starts with a scheme, a host, the root or a backslash is written after `./`, so a mark's path that another computer wrote is never a link to anywhere but the vault, and `#`, `?` and `%` in a path are percent escapes, so a note named `C#` is linked whole and not as `C` with a fragment. `--export` refuses `--adopt`, which writes. Not covered: the reader's own words, which are Markdown, and the display text of a link to withheld ground (an alias, or the words of a Markdown link), which is the public note's own text and which the gate leaves as written for the list too, so that a quote of it is printed without the address; and what the program that was handed the output does with it. |
| A page of another origin, or a rebinding of a name to the loopback address, asking for a write | The whole reading site is wrapped in `http.NewCrossOriginProtection`, which refuses a cross-origin write, and `origin.LoopbackOnly`, which refuses a request whose host is not the loopback address, so a rebinding is refused too; the write routes also take only `application/json` (anything else is 415), under a body cap. Neither is authentication of a local client: any process that can reach the loopback port can write marks. |
| Growth: a file that never stops growing, or a vault flooded with marks | A file of marks is written up to 16 MiB; past that a new mark is refused and the reader is told the mark could not be kept. A file of another computer past that is passed over, and each field of a mark has a bound. |

## The one public instance

This repository operates one public instance, `yomihon.koopa0.dev`, over the
sample notes committed under `examples/vault` and nothing else. The README
links it from the front page.

It is not a supported way to run yomihon, and nothing above is relaxed for it:
the binary still creates only `127.0.0.1:<port>`, the bind host is still not
configurable, and exposing the listener through a proxy or a non-loopback bind
is still unsupported. What stands in front of that listener is an operator's
decision taken outside this repository.

What that instance accepts:

- **An unauthenticated reader** over notes that are already public in this
  repository. No account, session, or token exists there either.
- **Shared reader marks, bounded, wherever those routes are exposed.** There
  is no per-visitor mark store: the bookmark belongs to the serving machine and
  vault, outside the vault directory, and the marks are the machine file of the
  served vault, in its `reader-notes/.yomihon/marks/`. Whether that folder can be
  written to there, and whether the hourly restore of the sample notes also
  clears it, are set outside this repository, and nothing here relies on either.
  What a visitor can add to the two is bounded differently.
  The marks are bounded by their guards: the place must exist in the
  served vault (a readable note and an anchor it renders), a quote must be among
  the words of the page, a thought's words are a visitor's text of at most 64 KiB
  a mark, the machine file holds at most 16 MiB, and path and anchor must be
  valid UTF-8 (so a request cannot make the file unreadable). A visitor's
  words are drawn escaped and are never markup.
  The bookmark file holds one value that replaces itself, so it cannot grow.
  Its path must be a readable note in the served vault and carry no control
  character, so a path that names no note is refused with 422 and what Home
  prints as text for the place is the vault's own, never a visitor's words. Its
  anchor is visitor-chosen text, bounded by its shape (up to 256 bytes,
  id-shaped, valid UTF-8) and shown only inside an address; the offset and the
  identity are a bounded integer and a 64-digit hex string. A visitor can still
  point the shared Home row at any note the vault holds. Invalid UTF-8 is refused
  there so that a value is not silently rewritten to U+FFFD on its way into the
  file; the file stays readable either way. Whether an anonymous instance should
  accept marks at all remains the owner's decision.

The mutable exposure is the bounded shared reader marks; the note content is
already public and nothing a visitor does changes it. A second instance, or one over any vault
that is not `examples/vault`, is a new decision.

## What is not defended

- An approved figure's residual channels above: a figure can send data to a
  WebRTC peer, and open connections that a network observer sees. Approval is
  of the bytes, not of what they intend; the report the approval command prints
  is a reading aid, not a boundary.
- A link the reader clicks inside a scriptless figure opens a TCP connection
  to its address before the page's `frame-src` refuses the request (measured
  in Chrome; not measured in Safari). Links are not refused: a reader's click
  is the reader's act.
- Keyboard operation of a figure and screen-reader behaviour inside one were
  not measured in Safari.

- What the Go modules yomihon links do inside. `go.mod` and `go.sum` pin
  their versions and `govulncheck` reports known vulnerabilities in them, but
  no check reads their code: a dependency that wrote a file, read the
  environment or opened a connection would not be caught by the tests that
  hold this module's own code to those boundaries.
- No rate limit, connection quota, or handler concurrency limit, and no
  whole-vault ceiling: repeated requests consume CPU and descriptors, and a
  pathological vault can exhaust scan, render or index resources.
- No authentication of a direct local client, and no isolation from a malicious
  same-UID process. A machine with untrusted local users is outside the model.
- No encryption at rest, secure deletion, or backup and restore.
- No recovery of lost questions, detection of changed source content,
  relocation after a file or heading moves, or reconstruction of a selected
  sentence. Deleting the machine files clears those marks, and git can take
  back what was never committed; the ledger restores this computer's own, but it
  is on the same computer, so a machine failure may lose them. Its independence
  from `progress.json` means damage to one does not cost the other.
- Repeated `exists` queries enumerate which names, including vault paths or
  path suffixes, answer from withheld directories, one caller-supplied name at
  a time. Accepted, because every
  alternative answer manufactures a concrete harm: a duplicate note under a
  private name, or links written against a name the page renders ambiguous.

## Response

Koopa owns severity. Treat suspected private-content egress, a write-boundary
bypass, or non-loopback exposure as high, and keep the report private under
`.github/SECURITY.md` until a regression lock and a patch exist. Where the listener
was exposed, stop the process and treat every reachable vault response as
disclosed: no access log is complete enough to prove otherwise. Any new network
egress of any kind is a new decision, not a configuration flag.
