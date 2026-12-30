# Data inventory

What yomihon holds, derives, and emits. The product is a single-user local
process: it reads a vault and edits no note in it, writes into it only the
reader's own marks (one file for each computer, under `reader-notes/.yomihon/marks/`),
serves `127.0.0.1`, writes files of its own outside any vault — the reader's
bookmark and finished notes, a ledger of the marks and a record of approved figures — and
makes no network call of any kind. A figure the owner approved runs its scripts in the browser, where they
can reach the network; the threat model says through which channels. There is no telemetry, analytics, metrics or trace exporter,
crash reporter, account, or remote log sink, and no application-level
encryption at rest, backup, or secure erasure. Host disk encryption, vault
sync, and any repository remote are external, and must not be inferred from
this document.

| Data | Where it lives | How long | Who can reach it |
|---|---|---|---|
| Vault files — body, frontmatter, path, attachments, contract-private content | The vault, which stays the truth; yomihon never edits, renames or deletes one, and writes in the vault only the reader's own marks (next rows) | Vault and sync policy own it | The same OS account, and any client that can open the loopback port |
| `System/schemas/vault-schema.toml`, the machine authority | The vault; `internal/schema` is its only reader | Vault policy | As above |
| Parsed notes, rendered HTML, diagnostics, graph, search index | Process memory, rebuilt from the vault | Until the snapshot is replaced or the process exits | The process and the request being served |
| HTTP method, path, query, headers, mark forms; CLI flags and arguments | Request and output buffers | The request or action | The local caller |
| `slog` records: address, vault root, rules file state, scan and render failures; the marks directory's absolute path when reading or writing a file in it fails, and the note path the caller submitted when a bookmark is refused | stderr | Not persisted by yomihon | Whatever captures the terminal |
| The reader's highlights, thoughts and questions — `reader-notes/.yomihon/marks/<machine id>.jsonl` in the vault: one file of JSON lines for each computer, which that computer alone writes and the others only read. There is one line for each mark, holding the format number, when this value was written, which sitting of an edit it came from where there was one, and the mark: a random id, its kind, a note path, an anchor id, when it was made, a deleted flag, and, for a highlight, a question or a thought, the words the reader chose with a little of what stood on either side, the content identity of the note's bytes, the words the reader wrote, and when a question was resolved. A question marked on a whole section carries only the kind, id, path, anchor and times | The vault, in its own folder `reader-notes/`, which the scan leaves out; it is the one place yomihon writes in a vault. Git carries it to other computers when the reader commits and pushes | Until the reader deletes the mark, which stays in the file as a deleted line so that an older copy of the file does not bring it back; no expiry. Words that were committed stay in git history after they are deleted. A file past 16 MiB is neither written nor read. A crash can strand one temporary file in that folder, which the next write replaces | Whatever can read the vault: the same OS account, other computers that pull it, an agent or program given the vault. Another computer's lines are untrusted data and are drawn escaped. The local reading client receives marks, with the reader's words, over `GET /mark/{id}` and in the pages that draw them; `yomihon marks` writes the questions' path, anchor and time outside withheld ground to its caller, and `yomihon marks --export` writes the marks themselves, the reader's words among them, to its caller (below) |
| The reader's bookmark and finished notes — `progress.json` and, while it is written, `.progress.json.tmp` in the same per-vault directory, holding that vault's absolute path; the one bookmark, when there is one: a note path, an anchor id, a distance below it, the content identity of the bytes that were on screen, and when it was set; and the notes the reader has finished, each a note path and when. It is written when the reader adds, moves, removes or puts back the bookmark, says a note is finished or takes that back, and, when `yomihon marks --adopt` brings across what was kept for an earlier path, with the bookmark and finished notes found there | The platform's configuration directory, never the vault | Until the reader changes it or deletes the file; yomihon never expires one. A crash can strand the temporary file, holding that same content, which the next write replaces | The same OS account |
| The figure approvals — `figures.json` and, while it is written, `.figures.json.tmp` in the same per-vault directory. Each entry is a figure's vault path, the SHA-256 of the bytes approved, and when; the file also names the vault's absolute path. No figure content is copied | The platform's configuration directory, never the vault | Until `yomihon revoke-figure` removes an entry or the file is deleted; an approval stops applying, without being removed, the moment the figure's bytes change | The same OS account. The reading server reads it on each page and each frame request and never writes it; `approve-figure` and `revoke-figure` write it, owner-only, by sibling-file rename. `check`, `coverage` and `exists` never read it |
| The reader's list of vaults — `vaults.json` and, while it is written, `.vaults.json.tmp`, directly in `os.UserConfigDir()`/`yomihon`, beside the per-vault directories. For each vault the reader has opened: its id (the name of that vault's directory), its absolute path, the name it was last called (the title of its README only when the rules file lets that file be said, and the folder's name otherwise), when a page of it was last loaded (written at most once a minute) and the loopback port it is served on, which it keeps. An entry that cannot be used (a port that is not one, a path that is not a folder's, an id that is another vault's) is left out and the rest are read, each on the port it had. When the list is next rewritten, and when it could not be read at all, what it was is kept as `vaults.damaged.json` instead of being deleted: byte for byte when it was read, and renamed whole when it was too long or not a regular file. The next damaged list takes its place. The store is `internal/mark/vaults` | The platform's configuration directory, never the vault | Until `yomihon vaults remove` takes an entry out or the file is deleted; yomihon never expires one; a vault removed can be brought back only by the process that removed it, from memory. The damaged list stays until it is deleted. A crash can strand the temporary file, holding the same content, which the next write replaces | The same OS account. The running yomihon reads it when its size or modification time changes and writes it, owner-only, by sibling-file rename; `yomihon <dir>` and `yomihon vaults remove` write it, and `yomihon vaults` reads it |
| `vaults.lock`, in the same directory — an empty file that the operating system's lock is held on while the list is changed. It holds nothing and names no vault | The platform's configuration directory | Made by the first change and kept; the lock on it is let go when the change ends or the process holding it ends, a crash included | The same OS account. Made by whatever changes the list: the running yomihon, `yomihon <dir>` and `yomihon vaults remove` |
| `progress.lock`, `figures.lock` and `marks.lock`, in each per-vault directory — empty files that the operating system's lock is held on while `progress.json`, `figures.json`, or the ledger and this computer's file of marks in the vault are changed. Each holds nothing and names no vault | The platform's configuration directory | Made by the first change and kept; the lock on it is let go when the change ends or the process holding it ends, a crash included | The same OS account. Made by whatever changes those files: the running yomihon, `yomihon marks --adopt`, `yomihon approve-figure` and `yomihon revoke-figure` |
| The ledger — `ledger.jsonl` and `set-aside.jsonl`, in each per-vault directory. The first is exactly the lines this computer's file of marks in the vault should hold, the reader's words among them, replaced whole before that file is. The second is only added to: the lines a write was about to take out of the two files, which are a value that differed from the newest one and lost, a value another computer's hid and a change replaced, and a line that could not be read. The marks git took out of this computer's file are put back from the first, without a word to the reader | The platform's configuration directory, never the vault | Until the files are deleted; no expiry. `ledger.jsonl` holds up to 16 MiB; `set-aside.jsonl` has no cap, and past 16 MiB is added to and not read | The same OS account. Read and written by the reading server; `yomihon marks` reads them, and `--adopt` reads the earlier path's and writes this one's. They hold the reader's words, as the file in the vault does, and are not in the vault, so git neither carries nor removes them |
| The machine id — `machine-id` in each per-vault directory: 8 random hexadecimal digits, made at a vault's first mark. It is the name of this computer's file of marks in the vault. It is not derived from the host, the user or a path, and it names none of them | The per-vault directory of the configuration directory, and, as a file name, the vault | Until the file is deleted, when the next write makes a new one. A second computer that was given a copy of the configuration directory writes under the same id: nothing is lost, and where both changed one mark the older value is set aside | The same OS account for the file; whatever can read the vault for the name |
| `instance.json`, in the same directory — a running yomihon's record of itself: its process id, the starting port it holds and when it started | The platform's configuration directory | Until the process ends, which removes it; one a crash leaves names a process that is gone, and is ignored | The same OS account. Written by the running yomihon, read by `yomihon <dir>` to find it |
| A proposed thought note's frontmatter and `based_on` link | The response's read-only text field; the OS clipboard when the reader copies it; the `obsidian://new` URI when the reader chooses that handoff | The page lifetime; clipboard and external-editor policies own their copies | The local browser, clipboard, and selected editor |

- **The hover card sends a link's own fragment to the server.** A browser never puts a
  URL fragment in a request; the preview endpoint takes it as a `?section=` query so the
  card can cut at the section or block the link addressed. It stays in the same loopback
  request buffers as any other query and reaches no process yomihon starts.

About those rows:

- **An unreadable approvals file approves nothing.** A missing file is no
  approval; one that cannot be read or carries an unknown shape is reported,
  every figure is served without script, and no later approval replaces it.
- **The marks are the one thing of the reader's that lives in the vault.**
  The highlights, thoughts and questions are in
  `reader-notes/.yomihon/marks/<machine id>.jsonl`, one file for each
  computer. Each computer writes only its own file and reads the others', which
  git brings in; two computers never write one file. The scan always leaves out
  the top-level `reader-notes/`, so they are never listed or indexed as notes,
  and a read creates nothing there, except that a page that reads the marks may put back into this computer's own file, at most every few seconds, the marks git took out of it. A write is refused when `reader-notes` is a
  link, is not a folder or is read-only, and the reader is told only that the mark could not be kept; why goes to the log. yomihon
  never edits, creates or deletes a note of the reader's or an agent's; the only
  vault paths it writes are under `reader-notes/.yomihon/marks/`. A line it
  cannot read is passed over, and the log says so; one of this computer's own is
  set aside whole before its file is next written, and one of another computer's
  stays in that computer's file, which is not read past its thousandth such line.
  A mark that two
  computers edited differently keeps every value, never overwritten silently: the
  other computer's in its own file, and this computer's own that a later change
  replaces while hidden, set aside whole in the ledger first; the reader
  sees the newest and nothing says there
  is another. The file is the reader's words: committed to git, they
  stay in its history, and a program or agent that can read the vault can read
  them.
- **The rest of the reader's state stays outside the vault.** The directory
  name is a digest of the resolved absolute vault root, so two vaults keep
  separate files and the directory name spells no path. `progress.json`, the
  ledger and the machine id each sit there, and the files that name a vault name
  its absolute path. Nothing syncs or expires them. `check`, `coverage` and
  `exists` read none of it or of the marks.
  `yomihon marks` reads the marks and never writes them or the vault, except
  with `--adopt` (below). Every read of these files has a size cap, and a file
  longer than its cap is treated as one that cannot be read. Deleting the
  per-vault directory clears the bookmark, the finished notes, the ledger and
  the machine id, not the marks in the vault.
- **The ledger is this computer's own copy of the marks.** It is in the
  configuration directory, where git cannot take it back, and is written before
  the file in the vault; when git removes marks from this computer's own file,
  the next page that reads the marks writes them back, with nothing said to the
  reader and a line in the log. It is on the same computer as the vault, so it
  does not survive that computer's failure.
- **Reading the marks without yomihon.** The files are JSON lines, and the
  latest line of a mark is the one that counts. Run this in the vault's folder;
  Linux and Windows need `jq` installed:

```sh
jq -c -n -R '[inputs | fromjson? | select(type == "object" and .v == 1)]
| group_by(.id)[] | max_by([.at, .deleted != true])
| select(.deleted != true)' reader-notes/.yomihon/marks/*.jsonl
```

- **What a program that reads the files directly gets, with no export.** The
  privacy declaration binds what yomihon says, not what the account can read. A
  program or agent that can open the vault reads every mark's words, a
  question's included, from the machine files, and a mark the reader deleted
  stays there whole, its words with it, as a line marked deleted. The ledger in
  the configuration directory holds this computer's marks again and the values
  it set aside, and is read by any program of the same account. Such a program
  can also write a machine file, and yomihon reads what it wrote. Keeping the words from a program
  that reads files takes the operating system: another account, another
  working directory, permissions or a sandbox.

- **`yomihon marks --adopt <earlier path>` is the one command that writes the
  reader's own files.** The marks are in the vault and move with it. The
  bookmark, the finished notes and the ledger are in a directory named from the
  vault's path, so a vault that moved has none of them until they are brought
  across. The command reads what is kept for the earlier path and writes this
  vault's own. The marks are united the way a file of this computer's is: the
  newest of each stays, so what was marked here since the move is kept, and a
  value that loses is set aside. The bookmark comes across where there is none
  here, and the finished notes that are not here yet. A refusal brings nothing
  of any of them.
  Marks come only into the vault that holds the file they were written in,
  which a folder that moved does: the path is the caller's word, and another
  folder's marks, made under rules this one does not know, are refused, with
  nothing written and nothing printed of them. What is printed afterwards goes
  through this folder's own rules like any list. The earlier directory is only
  read, never changed. Marks of a folder that was cloned again, before the file
  they are in was ever committed, are refused by the same rule: copying that
  directory's `ledger.jsonl` into the clone as
  `reader-notes/.yomihon/marks/<its machine-id>.jsonl` brings them back. Where
  no mark was ever made at the earlier path there is no file to know the folder
  by: the bookmark and the finished notes are then taken on the caller's word,
  and refused while another folder is still at that path. Figure
  approvals are not carried: a permission about a folder's figures is given
  again in the new place. Run again, the command brings back a bookmark or a
  finished note that was cleared here since; a mark deleted here stays deleted.
- **`yomihon marks` hands the reader's marks to whoever runs it.** It lists
  each marked location — the note's path, the anchor and the words of the
  heading or drill card it names, the note's title, a wikilink,
  and the time the mark was made, in UTC — and each thought that still
  declares `draft: true`, with its path, title and the day its `created` field
  declares. A title is the note's first `#` heading, and is left out when there
  is none. No body text is included beyond the words of a heading or
  drill card and the title. The vault is scanned whole, withheld
  ground included, as every command scans it; an item whose path is under the
  contract's `never_egress_dirs` is left out before anything about it is
  resolved into the output, and so is a location whose heading or note title,
  or a thought whose title or `based_on`, names withheld ground. Words name
  withheld ground when they link there in any link syntax — a wikilink, an
  inline or reference link, an HTML `href`, read as plain text so that a code
  span or an escape hides nothing — or when they spell a withheld directory as
  a name followed by a slash: at the start or after a character that is not a
  letter or digit, once HTML character references and percent-escapes are
  decoded (repeatedly), format characters, variation selectors, other
  default-ignorable characters and combining marks are dropped, compatibility
  forms such as fullwidth letters and case are folded, and a backslash or a
  look-alike of the solidus is read as a slash. A letter of another script that
  only looks like a Latin one, such as Cyrillic `Р`, is not recognised. Plain
  words that only share a withheld note's file name are the author's own and
  are listed as written. A heading is looked up on the page without the
  withheld notes it embeds, so nothing they hold shows in an anchor. A location
  whose note or heading is gone is listed with its anchor left empty, since
  nothing is left to check the heading's words against; its path is the
  string recorded when the mark was made, which can name a note since renamed
  or one reached another way. Nothing says how much was left out: when no
  location is listed, stderr says only whether a marks file exists for the
  folder. A note or a folder that could not be read and that the rules let be
  said is named on stderr. There is no separate sensitivity level for marks:
  the contract's privacy declaration is the whole of the filter; a rules file
  without one makes the command refuse, and a folder with no rules file
  withholds nothing. What it writes is handled by the program that
  called it, usually an agent, and from there it can leave this machine
  through that agent's model provider — including when the reader was unsure
  of what. That is the caller's egress, not a request yomihon makes.
- **`yomihon marks --export` hands the reader's own words to whoever runs it.**
  It is the one way the command prints them, and typing the flag is the
  consent: there is no second switch, and without it no output of the command
  carries a word the reader wrote. It writes Markdown to standard output and
  nothing anywhere else. For each highlight, thought and question that is not
  deleted it writes the words the reader chose, the note's title and its path
  from the vault's root, the name of the section, and the words the reader
  wrote, grouped as open questions, thoughts, highlights and resolved
  questions; it names no vault, no folder on this machine, and no time of its
  own. Where the files hold other values of a mark, another computer's or an
  earlier one of this computer's that it set aside, it writes those too, each under
  its mark with the time it was written (in UTC) and its state, and a deleted
  one as `deleted.`; it does not say which computer wrote a value. A mark is
  written once, whatever number of files hold lines of it, and a value that
  repeats another is not written again. A deleted mark is left out, unless one of
  its other values says words the deletion does not carry, as when another
  computer wrote them before it knew of the deletion: it is then written with no
  words of its own, `deleted.` and those values under it. Text that the vault or another computer
  wrote and a terminal would act on (control characters, line separators,
  direction marks) is written out as `\uXXXX`, so the output cannot send an
  escape sequence to the terminal it is read on.
  The privacy declaration is the same as the list's, and its gate is asked of
  everything the command is about to write, before it is written: a mark whose
  note is under a `never_egress_dirs` directory is left out whole, and so is one
  whose note's title, section, chosen words or the reader's own words link to
  withheld ground or spell a withheld directory and a slash, as above, or whose
  chosen words are found only in a withheld note its own note embeds. Every
  value of a mark is asked: if one is withheld, the mark is left out whole, so
  the public side of a conflict does not reveal that a withheld one was there.
  Nothing says how much was left out, and the rules file is looked at again
  after the output is assembled, as for the list. The list refuses when a note
  it could not read may be a thought still open; the export does not read notes
  for that, so a note that cannot be read does not make its marks disappear,
  and they are written as they were kept. A file of marks that could not be
  read leaves the rest written and one line on stderr, without a count, saying
  the export may be incomplete. With no rules file, the line that nothing is
  withheld goes to stderr and the Markdown stays clean. The reader's words are
  Markdown of their own and are written as they are: the export keeps its own
  structure only for what it writes itself, so words that look like a heading
  are theirs. What the export writes is handled by the program that called it,
  usually an agent, and can leave this machine through that agent's model
  provider; that is the caller's egress, not a request yomihon makes.
- **A copy with its source leaves the page through the clipboard.** `GET
  /mark/{id}/copy`, `GET /marks/copy` and `POST /cite` write out a passage, the
  note it is in and the reader's words, in the shapes of the export, and keep
  nothing. What is copied is meant to be pasted somewhere else, so a note under a
  `never_egress_dirs` directory is refused by all three, its page draws no
  control for it, and the copy of the whole list leaves its marks out and says
  so. The words of a withheld note that a readable one embeds are held back the
  same way. A folder whose rules declare no `[privacy]` that can be read hands out
  nothing; a folder with no rules file withholds nothing. The gate is the note:
  unlike the export, it does not look for a withheld name inside the words of a
  note that may be copied, which are the words on the reader's own screen.
- **`GET /mark/{id}` and the pages that draw marks are not filtered.** The
  reading server hands a mark, one on a withheld note included, to any local
  client that asks, as it hands every note to the reading room; the privacy
  declaration binds the command line, not the loopback port. The page of a note
  names the open questions about it and about the concepts it can open in a
  sheet by path, anchor and id.
- **`GET /bookmark` is not filtered either.** It answers the note path, the
  anchor, the distance below it and the time of the bookmark, a withheld path
  included, to any local client that asks, and tells the browser not to keep the
  answer. A page shown again from a cache draws the
  place from it.
- **Questions promise a location, not recovery.** A renamed source,
  changed heading, or new sentence from an interactive control may leave the
  saved location unavailable or pointing at different content. There is no
  source identity, relocation, sentence reconstruction, or lossless recovery.
  The only backup is git, once the reader commits and pushes, and the local
  ledger. Deletion, `git clean` or a machine failure can lose marks that were
  never committed. A file of this computer's marks that cannot be read is said in
  the log and is not replaced by the next change. The marks and the
  bookmark are in separate files, so damage to one does not cost the other.
- **Nothing is request-logged.** Note bodies and raw search queries never reach
  a log. A failed query records its byte count and filter keys.
- **A local reader may see any vault file, private paths included**, because
  local reading is the product. Agent output is filtered instead: the
  contract's `[privacy]` never-egress directories are scanned so links resolve,
  and never described. An `exists` report on a name, including a vault path or
  path suffix, may carry a bare `withheld` flag, naming no path, field, or
  value.
- **The withholding is by folder name, as the commands find it when they look.**
  A withheld note given a second name by a hard link in another folder is read
  as that folder's note. A folder with no rules file of its own is walked twice,
  once for a rules file inside it and once for its notes, and both walks look
  for one in each folder they enter; a rules file written into a folder after
  the second walk has passed it is not seen by that run.
- **`obsidian://open` links and the Copy path control carry the note's
  absolute path inside the page.** Following a link hands that URI to the local
  Obsidian application. Pressing the control writes the path, with the line of
  the section being read, to the OS clipboard, or shows it for copying by hand
  where the browser refuses. No network request is made.
- **The optional thought handoff belongs to the external editor.** Copying the
  proposed Markdown or choosing `obsidian://new` passes frontmatter and a source
  link, not a copy of the source body. The editor owns any note it creates;
  yomihon does not create or complete a vault note through this handoff.
- **Downstream copies belong to the caller.** A pipeline that consumes stdout
  owns what it keeps, and local deletion cannot recall it. Real-vault
  evaluation artifacts and agent reports stay vault-sensitive whoever created
  them; only content-free aggregates may be committed or quoted.
- **Owner and incident path:** Koopa. Stop the affected flow, preserve minimal
  evidence privately, assess local and repository copies, and report through
  `.github/SECURITY.md`.

The withholding applies to the agent-facing commands only: the HTTP reading room serves the owner every note, including those under `never_egress_dirs` (2026-09-04, #149; details in the threat model).

## Optional thought notes

The "Leave a thought" handoff requires an explicit role in the vault's own
`System/schemas/vault-schema.toml`. Give one of its note types the `thought`
role, and list `based_on` among that type's fields, which the role requires.
For a vault that declares a type named `thought`, the table is:

```toml
[types.thought]
role = "thought"
fields = ["based_on"]
```

This setting is optional and has no default. A contract that gives no type the
role, or one that cannot be used, keeps the handoff unavailable; an ordinary
document and a lesson use the same mechanism. Installing yomihon does not
modify the reader's private contract or add a new note type. The vault owner
makes this opt-in edit.

The proposed Markdown is frontmatter of three fields and nothing else: `type`,
the type that holds the role; `draft: true`; and a `based_on:
"[[source#section]]"` link when opened for a section, or a source-only link for
a whole document. It carries no title, because a note's title is its first
heading and the file name it is saved under. The thought stays on the My marks page
until they remove `draft: true` in their editor. A
field the contract also requires of the type is not proposed; `yomihon check`
reports it missing after the reader saves the note. There are no prompt
excerpts, before/after templates, or required-field pickers. The reader's
editor owns the template, words, remaining fields, and save operation.

## Read-aloud

A passage read aloud is handed to the browser's speech synthesis with an
explicitly selected voice: one the browser reports as running on this device
(`localService === true`), matching the passage's language and script. An
authored `und` passage requires a local default voice. When no such voice is
available, the page says speech is unavailable and hands over nothing. It
never selects a voice marked as remote or leaves the choice to the browser.
This boundary rests on the browser's report; it does not independently verify
the browser or operating system's speech service.

## Browser state

Cookies, session storage and local storage hold the reading choices, where the
reader had the left rail, how tall the diagrams on a page came out, and where
the reader last stopped in each note. Eleven cookies carry the choices, and the
server writes every one of them at `/preferences`. Every one but the interface language is
also written by the page's own script when a choice is picked, under the same
name and for the same year, so a choice made with script and one made without
expire together. The language is the exception: its words are the server's,
and nothing but the server writes it. Three `sessionStorage` keys carry the
rail, one carries the diagram heights, and one for each note read in the tab
carries how far down it was left.

| Kept in the browser | What it holds | How long |
|---|---|---|
| `yomihon_lang` | Which language the interface speaks, `zh-Hant` or `en` | A year from the last write |
| `yomihon_theme` | The desk, `light` or `dark`; no value leaves the system's own setting deciding | A year from the last write |
| `yomihon_textsize` | The text size, `m`, `l` or `xl` | A year from the last write |
| `yomihon_font` | The typeface, `serif`, `sans` or `kai`; no value is the serif face as well | A year from the last write |
| `yomihon_ruby` | Whether furigana show, `on` or `off` | A year from the last write |
| `yomihon_paper` | The light theme's paper, `stone`, `washi` or `white`; no value is stone, and dark ignores it | A year from the last write |
| `yomihon_rail` | Whether the left column stands beside the text or is folded away on wide windows, `open` or `collapsed`; no value folds it. Where the column is a drawer, whether the drawer is open is never written here | A year from the last write |
| `yomihon_sectionbuttons` | When the buttons beside each section are drawn, `always` or `hover`; no value shows them on hover | A year from the last write |
| `yomihon_marks` | Whether the reader's own marks are drawn in the text and beside it, `show` or `hide`; no value shows them | A year from the last write |
| `yomihon_shortcuts` | Whether single-key shortcuts answer, `on` or `off` | A year from the last write |
| `yomihon_position` | Whether a note opens where the reader last stopped in it, `on` or `off`; no value leaves it on | A year from the last write |
| `yomihon.nav` | Which folders of the left rail the reader opened or closed, one true-or-false each | Until the tab closes |
| `yomihon.nav.filter` | The text the reader typed into the rail's filter box, kept as typed so a narrowing survives opening a note | Until the tab closes |
| `yomihon.railTop` | How far the left rail was scrolled when a page was left, and which rail it was scrolled in — a course's own vault path, or the kind of rail — so the next page of the same rail starts where it was | Until the tab closes |
| `yomihon.diagramHeights` | How tall each diagram came out when it was drawn, under a short hash of its source, and the window width and reading choices it was measured in, so a page the reader comes back to holds each diagram at that height before it is drawn again | Until the tab closes |
| `yomihon.left` and the note's address | How far down the note was when the reader left it, in pixels, so that Back returns them there after the marks made since are drawn | Until the tab closes |
| `yomihon.recentSearches` | In `localStorage`: the words of the reader's last five searches, newest first, one each; the search panel's Clear removes them | Until the reader clears them |
| `yomihon.positions` | In `localStorage`: where the reader last stopped in each of the last 200 notes they read, newest last. Each entry is the vault's id, the note's path inside the vault, the id of the heading the reader's eyes were under and how far below it | Until the reader turns the setting off or clears it |

- **The cookies go to the loopback listener and nowhere else.** Each carries
  `Path=/` and `SameSite=Lax`, and is deliberately neither `Secure` nor
  `HttpOnly`: the server is loopback HTTP by design, and the script that
  re-syncs a page revived from the back/forward cache has to read the value to
  compare it against the document it revived. Any script the page already runs
  can therefore read them. A cookie is scoped by host rather than by port, so
  anything else served from `127.0.0.1` to the same browser can read them too —
  the same local surface the threat model already accepts.
- **The recent searches are sent nowhere.** `localStorage` is never attached
  to a request, and nothing reads the list but the search panel and the search
  page, which show it back to the reader. It holds at most five entries, a
  repeated search moves to the front instead of standing twice, and it stays
  until the reader clears it. The words are whatever the reader typed, so
  they may name a person or a subject; a browser's own "clear site data"
  removes them too.
- **The places are kept in this browser's storage for this address, and
  nowhere else.** `yomihon.positions` is in `localStorage`, which is never
  attached to a request, so the server never learns where anyone stopped. A
  browser keeps one store for each address: `127.0.0.1` and `localhost` are two
  stores, a place kept at one is not found at the other, and a private window
  or a cleared site starts with none. Each entry names the vault by its id as
  well as the note by its path, because a vault that is removed gives its port
  to the next vault opened and a path alone would hand that vault's note of the
  same name an old place; the id is derived from where the vault is and spells
  none of it. An entry holds no text of a note, but the path and the heading's
  id are the vault's own names and may say what the reader was studying. The
  list holds the last 200 notes and drops the one read longest ago. It is
  written when the reader stops scrolling and when the page is hidden or left,
  and a note read from its top keeps no entry. The setting `yomihon_position`
  turns it off, and turning it off removes the whole list; a page drawn while
  it is off removes it as well, which is how the choice reaches a browser that
  made it where no script ran. The bookmark is another place and this does
  not touch it: the server keeps it, in the configuration directory, when the
  reader presses for it.
- **The session keys are sent nowhere at all.** `sessionStorage` is never
  attached to a request: the rail's state, its scroll position, the filter
  text, the diagram heights and how far down each note was left stay in the tab
  holding them and go when it closes.
- **`yomihon.nav.filter` holds the reader's own words.** Every other entry in
  the table is a value yomihon offered and the reader picked; the filter box
  keeps what they typed, as they typed it, which is usually part of the name of
  a note or folder they were looking for. `yomihon.recentSearches` is the other:
  the last five searches, as typed. yomihon writes no note title or body
  there. The vault names it keeps are the paths that say which course or folder a
  rail's open or scrolled state belongs to, and in `yomihon.positions` the paths
  and heading ids of the notes most recently read. All of it clears — the
  settings page's return to defaults drops the cookies, and the browser's
  own controls drop everything in the table.

No hosted reader exists for a user's own vault; a vault stays on the machine
that reads it. One public instance exists over this repository's own sample
notes, reached through a proxy, and the threat model describes what it accepts.
A remote database, vector service, telemetry sink, or cloud backup is absent
and unauthorized. Adding one is a new decision needing an updated threat model
and inventory, not a configuration question.
