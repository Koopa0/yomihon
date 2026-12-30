package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/koopa0/yomihon/internal/egress"
	"github.com/koopa0/yomihon/internal/judge"
	"github.com/koopa0/yomihon/internal/mark"
	"github.com/koopa0/yomihon/internal/mark/confdir"
	"github.com/koopa0/yomihon/internal/mark/machinemarks"
	"github.com/koopa0/yomihon/internal/note"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/snapshot"
	"github.com/koopa0/yomihon/internal/vault"
	"github.com/koopa0/yomihon/internal/wording"
)

// The command that hands a program what the reader has left open: the
// questions they marked and have not resolved, and the thoughts that still
// declare draft: true. My marks shows these among the reader's other marks. The
// command's name, and the names and values of its output fields, are gathered
// here so that renaming any of them is one edit: the command line's own words
// are decided when the command that needs them is.
//
// It is the one command that is about the reader rather than the vault. It
// reads the reader's marks, which the vault's machine files hold, and writes
// nothing anywhere, except when it is given --adopt, which writes this
// computer's machine file in the vault and the reader's own files for this
// folder under the configuration directory, and nothing else.
const (
	openCommand = "marks"

	openKindLocation = "location"
	openKindThought  = "thought"

	// The values of a location's lost field: its note is gone, or the note is
	// there and the location the anchor named is not.
	openLostNote     = "note"
	openLostLocation = "location"
)

// openLocation is one marked location as the output carries it. The JSON keys
// are this command's wire words, declared once here beside the kinds above.
type openLocation struct {
	Kind string `json:"kind"`
	Path string `json:"path"`
	// Anchor is left out for a mark on the whole note. For a lost location it
	// is present and empty: an anchor is its heading's words made into an id,
	// and with the heading or the note gone nothing is left to tell whether
	// those words cited withheld ground.
	Anchor     *string `json:"anchor,omitempty"`
	AnchorText string  `json:"anchor_text,omitempty"`
	Title      string  `json:"title,omitempty"`
	Wikilink   string  `json:"wikilink,omitempty"`
	Lost       string  `json:"lost,omitempty"`
	// CreateTime is when the reader marked it, in RFC 3339.
	CreateTime string `json:"create_time"`
}

// openThought is one thought note as the output carries it. Its based_on is
// deliberately absent: the source it cites is a second path, and the list
// answers about the thought alone.
type openThought struct {
	Kind     string `json:"kind"`
	Path     string `json:"path"`
	Title    string `json:"title,omitempty"`
	Wikilink string `json:"wikilink,omitempty"`
	// CreateDate is the date the note's own frontmatter declares it was
	// created on, never a moment yomihon observed.
	CreateDate string `json:"create_date,omitempty"`
}

var (
	// errOpenMarksUnreadable is the whole answer about marks that are there and
	// cannot be read. The machine's own error names an absolute path, which
	// spells the home directory, so it is not repeated.
	errOpenMarksUnreadable = errors.New(
		`the marks for this folder cannot be read; nothing was listed`)

	// errOpenScan is what a scan that could not complete answers with. The
	// scan's own error can name a path in withheld ground, so it is not
	// repeated.
	errOpenScan = errors.New("vault scan failed")

	// errOpenTemplates is the whole answer about a rules file whose list of
	// template folders cannot be honoured. Which notes are templates is then
	// unknown, so one could be listed as a thought. The entry at fault is not
	// repeated: what the rules file wrote stays in it.
	errOpenTemplates = errors.New(
		"the rules file names a template folder that cannot be used, so which notes are templates is unknown; nothing was listed. " +
			"Correct templates in " + schema.ContractRelPath)

	// errOpenRoot is the whole answer about a root that cannot be opened. The
	// machine's own error spells the absolute path, or where a link points,
	// so it is not repeated.
	errOpenRoot = errors.New("this folder cannot be opened as a vault; nothing was listed")
)

// The refusals of --adopt. Each is fixed text that names no path: the one it
// was given is the caller's own, and the directory it looked in spells the
// home directory, so neither is repeated.
var (
	errOpenAdoptRelative   = errors.New("--adopt takes the folder's earlier path, as an absolute path; nothing was adopted")
	errOpenAdoptOwn        = errors.New("the path given to --adopt is this folder's own; nothing was adopted")
	errOpenAdoptNothing    = errors.New("no marks are kept for the path given to --adopt; nothing was adopted")
	errOpenAdoptOther      = errors.New("what is kept for the path given to --adopt records another folder; nothing was adopted")
	errOpenAdoptFull       = errors.New("what is kept for the path given to --adopt does not fit beside the marks kept for this folder; nothing was adopted")
	errOpenAdoptUnreadable = errors.New("what is kept for the path given to --adopt cannot be read; nothing was adopted")
	errOpenAdoptRules      = errors.New("the rules of the folder at the path given to --adopt cannot be read, so what they withhold is unknown; nothing was adopted")
	errOpenAdoptFailed     = errors.New("the marks for the path given to --adopt could not be adopted")
)

// openAdoptedNotice is the one line said of an adoption that went through. It
// carries no count: how many marks were brought across would say how many sit
// on notes this folder withholds or has not got.
const openAdoptedNotice = "adopted what was kept for the earlier path, where this folder holds the notes"

// The lines that say why the list holds no marked location. They go to
// stderr, so stdout stays the data alone, and each says only what was
// observed. A file that lists nothing here has one line whatever the reason,
// so that marks all in withheld ground read the same as marks all cleared.
const (
	openNoMarksFileNotice = `no question is listed; there is no marks file for this folder`
	openNoMarksNotice     = `no question is listed from the marks file for this folder`

	// openMarksIncomplete is the line for a file of marks, or a line of one, that
	// could not be read: the questions of the rest are still listed.
	openMarksIncomplete = `some marks could not be read; this list may be incomplete`
)

// openRequest is one resolved invocation of the command.
type openRequest struct {
	root      string
	configDir confdir.ConfigDir
	// noConfigDir is why no configuration directory was resolved, when none
	// was: the marks cannot be found, and a list without them is incomplete.
	noConfigDir string
	// adopt is the path this folder had before it moved, when the marks kept for
	// that path are to be brought across before the list is made.
	adopt  string
	format outputFormat
	// export says the reader asked for their own words: the marks with what they
	// wrote, as Markdown. It is the one way this command prints them.
	export bool
	// afterRules runs once the rules are read and before the vault is read for
	// the list. Nothing in production sets it; a test puts a rules file where
	// the list is about to be read from.
	afterRules func()
	// afterAssemble runs once the output is assembled and before the authority
	// it was assembled under is checked again. Nothing in production sets it;
	// a test drives a contract change through that moment with it.
	afterAssemble func()
}

// runOpenThoughts parses and runs the command, writing the list to stdout and
// anything said about it to stderr. It exits 0 with a list, even an empty one,
// and 2 when it refuses; it never exits 1, which another command spends on a
// gate.
func runOpenThoughts(ctx context.Context, args []string, cfg config, stdout, stderr io.Writer, stdoutIsTerminal bool) int {
	request, err := parseOpenArgs(args, stdoutIsTerminal)
	if err != nil {
		return commandError(stderr, err)
	}
	request.configDir, request.noConfigDir = cfg.configDir, cfg.noConfigDir
	return request.run(ctx, stdout, stderr)
}

func parseOpenArgs(args []string, stdoutIsTerminal bool) (openRequest, error) {
	parsed, err := parseCommandArgs(args)
	if err != nil {
		return openRequest{}, err
	}
	switch {
	case parsed.all:
		return openRequest{}, errors.New(openCommand + " does not accept --all")
	case len(parsed.deny) > 0:
		return openRequest{}, errors.New(openCommand + " does not accept --deny")
	case parsed.baseline != "":
		return openRequest{}, errors.New(openCommand + " does not accept --baseline")
	case len(parsed.positionals) > 0:
		return openRequest{}, errors.New(openCommand + " takes no positional arguments")
	case parsed.export && parsed.adopt != "":
		return openRequest{}, errors.New("--export writes nothing and does not accept --adopt")
	case parsed.adopt != "" && !filepath.IsAbs(parsed.adopt):
		return openRequest{}, errOpenAdoptRelative
	case parsed.export && parsed.format != nil:
		return openRequest{}, errors.New("--export writes Markdown and does not accept --format")
	}
	if refusal := refuseMarkdown(openCommand, parsed.format); refusal != nil {
		return openRequest{}, refusal
	}
	if parsed.root == "" {
		if parsed.root, err = os.Getwd(); err != nil {
			return openRequest{}, fmt.Errorf("resolve working directory: %w", err)
		}
	}
	format := resolveFormat(parsed.format, stdoutIsTerminal)
	return openRequest{root: parsed.root, adopt: parsed.adopt, format: format, export: parsed.export}, nil
}

// rulesRead calls the test's seam between the rules and the list when it set one.
func (r *openRequest) rulesRead() {
	if r.afterRules != nil {
		r.afterRules()
	}
}

func (r *openRequest) run(ctx context.Context, stdout, stderr io.Writer) int {
	payload, notices, err := r.produce(ctx)
	if err != nil {
		return commandError(stderr, err)
	}
	if _, err := payload.WriteTo(stdout); err != nil {
		return commandError(stderr, fmt.Errorf("write output: %w", err))
	}
	for _, notice := range notices {
		_, _ = fmt.Fprintf(stderr, "yomihon: %s\n", notice) //nolint:errcheck // the output is already written; a failing stderr has no second channel
	}
	return 0
}

// produce is the sealed output of the request, and the lines to say beside it
// on stderr: the list, or with --export the reader's marks and their words.
func (r *openRequest) produce(ctx context.Context) (payload egress.Payload, notices []string, err error) {
	if r.export {
		return r.exportMarks(ctx)
	}
	return r.list(ctx)
}

// list builds the payload under the privacy gate and seals it, which looks at
// the rules file again once the payload exists. notices are the lines that say
// the earlier path's marks were brought across before the list was made, why no
// marked location is listed, that some marks could not be read, and which notes
// the list could not place.
func (r *openRequest) list(ctx context.Context) (payload egress.Payload, notices []string, err error) {
	opened, err := r.openVault(ctx)
	if err != nil {
		return egress.Payload{}, nil, err
	}
	source, snap, gate, allowed := opened.source, opened.snap, opened.gate, opened.allowed
	defer func() {
		if closeErr := source.Close(); closeErr != nil && err == nil {
			payload, notices, err = egress.Payload{}, nil, errOpenScan
		}
	}()
	if incomplete := openIncomplete(snap, allowed); incomplete != nil {
		return egress.Payload{}, nil, incomplete
	}
	adopted, err := r.adoptEarlier(ctx, source, snap, allowed)
	if err != nil {
		return egress.Payload{}, nil, err
	}
	if adopted {
		notices = append(notices, openAdoptedNotice)
	}
	kept, err := r.marks(source)
	if err != nil {
		return egress.Payload{}, nil, err
	}
	entries := openEntries(snap, gate, kept.questions, allowed)
	if r.afterAssemble != nil {
		r.afterAssemble()
	}
	data, err := encodeOpen(entries, r.format)
	if err != nil {
		return egress.Payload{}, nil, err
	}
	if gate.WithoutRules() && r.format != formatJSON {
		data = append([]byte(egress.NoRulesFile+"\n"), data...)
	}
	// The list was assembled under the rules file read at the start. If it
	// changed since, what it withholds may have changed with it, so the list
	// is handed over only while that same source still stands.
	payload, err = gate.Seal(data)
	if err != nil {
		return egress.Payload{}, nil, err
	}
	if notice := openNotice(entries, kept.stored); notice != "" {
		notices = append(notices, notice)
	}
	if kept.incomplete {
		notices = append(notices, openMarksIncomplete)
	}
	return payload, append(notices, openUnplaced(snap, allowed)...), nil
}

// openedVault is a vault read under the privacy gate: what both the list and
// the export begin with.
type openedVault struct {
	// source is open, and the caller closes it.
	source  *vault.Reader
	gate    *egress.Gate
	snap    *snapshot.Generation
	allowed func(string) bool
}

// openVault opens the folder, reads the rules file for the gate and scans the
// vault within the rules' boundary. On an error nothing is left open.
func (r *openRequest) openVault(ctx context.Context) (*openedVault, error) {
	source, err := vault.Open(r.root)
	if err != nil {
		return nil, errOpenRoot
	}
	gate, err := egress.Open(ctx, source, judge.LinkTargets)
	if err != nil {
		closeRefused(source)
		return nil, err
	}
	r.rulesRead()
	rules := gate.Rules()
	source.SetBoundary(rules.ScanBoundary())
	// The generation logs what it reads by path, private ground included, and
	// this face's stderr goes to the program that called it. Nothing it would
	// say is this command's answer, so it says it to no one.
	store, err := snapshot.New(ctx, source, slog.New(slog.DiscardHandler), rules, rules.Governance())
	if err != nil {
		closeRefused(source)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, errOpenScan
	}
	snap := store.Current().Capture()
	return &openedVault{source: source, gate: gate, snap: snap, allowed: gate.Readable(snap)}, nil
}

// closeRefused closes source for a command that is already refusing, whose
// refusal is the one told.
func closeRefused(source *vault.Reader) {
	_ = source.Close() //nolint:errcheck // the command is already refusing, and says why
}

// openNotice is the line for a list that holds no location, decided on what
// is listed rather than on what the marks file holds: a count taken before
// the withheld marks were left out would say they are there.
func openNotice(entries []openEntry, stored bool) string {
	switch {
	case slices.ContainsFunc(entries, func(e openEntry) bool { return e.location != nil }):
		return ""
	case !stored:
		return openNoMarksFileNotice
	default:
		return openNoMarksNotice
	}
}

// openIncomplete refuses a list that could be missing a thought it has no way
// to tell the reader about: templates that cannot be told from notes, a note
// the scan saw and could not read, or a folder it could not enter. An empty answer would read as nothing left open. What is
// in withheld ground is passed over in silence, so whether it could be read
// changes neither the answer nor the exit.
func openIncomplete(snap *snapshot.Generation, allowed func(string) bool) error {
	// A rules file that changed since it was read is the gate's to refuse.
	if templates := snap.ArtifactPolicy().Claim(); !templates.Trustworthy() && templates.Reason() == schema.ReasonUnstated {
		return errOpenTemplates
	}
	for _, blocked := range snap.Freshness().Blocked {
		// A path the scan could not go into is the one it lists no file for.
		_, isFile := snap.Entry(blocked.Path)
		if (isFile && !vault.IsMarkdown(blocked.Path)) || !allowed(blocked.Path) {
			continue
		}
		if !isFile {
			return fmt.Errorf("%s could not be listed, so whether it holds a thought still open is unknown; nothing was listed", escapeTerminal(blocked.Path))
		}
		return fmt.Errorf("%s could not be read, so whether it is a thought still open is unknown; nothing was listed", escapeTerminal(blocked.Path))
	}
	return nil
}

// The lines that name the notes the list cannot place: the reader's questions
// are listed whatever one note's frontmatter says, so a note that may be a
// thought still open is named beside them.
const (
	openUnplacedFrontmatter = "frontmatter that could not be read, so not listed if a thought still open: "
	openUnplacedOversize    = "larger than 1 MiB and not read, so not listed if a thought still open: "
	openUnplacedName        = "a name that cannot be read, so no thought still open is listed from it: "
)

// openUnplaced is a line for each reason a note outside withheld ground may be
// a thought the list leaves out: its type and draft flag are what would say,
// and they could not be read, the note is over the size that is read, or its
// name, or a folder's on the way to it, is not one the scan can read.
// Rules that give no type the thought role leave no thought to miss.
func openUnplaced(snap *snapshot.Generation, allowed func(string) bool) []string {
	if snap.NavigationRoles().AnswerType() == "" {
		return nil
	}
	policy := snap.ArtifactPolicy()
	held := func(rel string) bool { return allowed(rel) && !policy.IsNonInstance(rel) }
	var unread []string
	for _, file := range snap.Files() {
		if rel := file.Path(); vault.IsMarkdown(rel) && held(rel) && unreadableThought(snap, rel) {
			unread = append(unread, escapeTerminal(rel))
		}
	}
	oversize, unnamed := openPassedOver(snap, held)
	var lines []string
	for _, reason := range []struct {
		says  string
		notes []string
	}{
		{openUnplacedFrontmatter, unread},
		{openUnplacedOversize, oversize},
		{openUnplacedName, unnamed},
	} {
		if len(reason.notes) > 0 {
			lines = append(lines, reason.says+strings.Join(reason.notes, ", "))
		}
	}
	return lines
}

// openPassedOver is what the scan left unread among what held admits: the notes
// over the size that is read, and the names that cannot be. Such a name may be a
// folder's, which has no note's ending. A link is no note of this folder's.
func openPassedOver(snap *snapshot.Generation, held func(string) bool) (oversize, unnamed []string) {
	for _, skipped := range snap.Skipped() {
		if !held(skipped.Path) {
			continue
		}
		switch {
		case skipped.Kind == vault.SkipNotUTF8, skipped.Kind == vault.SkipSameName:
			unnamed = append(unnamed, escapeTerminal(skipped.Path))
		case skipped.Kind == 0 && vault.IsMarkdown(skipped.Path):
			oversize = append(oversize, escapeTerminal(skipped.Path))
		}
	}
	return oversize, unnamed
}

// unreadableThought reports whether the note at rel may be a thought still open
// that its frontmatter does not say. A type that is not text leaves whether it
// is a thought unknown; a draft flag that is not a boolean on a thought leaves
// whether it is open so.
func unreadableThought(snap *snapshot.Generation, rel string) bool {
	reading, ok := snap.Note(rel)
	if !ok {
		return false
	}
	if reading.FrontmatterDiagnostic != "" || reading.FrontmatterUnclosed || snap.NotText(rel, "type") {
		return true
	}
	thought := schema.NormalizeWord(reading.Type) == snap.NavigationRoles().AnswerType()
	return thought && snap.NotBoolean(rel, schema.DraftField)
}

// adoptEarlier brings the marks, the bookmark and the finished notes kept for
// the folder's earlier path across to this folder, each only where this folder's
// scan holds the note and the gate lets it be read. The gate's own readable
// test is the one asked, so a note in withheld ground is refused here as it is
// refused in the list: what another folder's marks say of ground this folder
// withholds, or of notes it has not got, never becomes part of this folder's
// output.
func (r *openRequest) adoptEarlier(ctx context.Context, source *vault.Reader, snap *snapshot.Generation, allowed func(string) bool) (adopted bool, err error) {
	vaultRoot := source.Name()
	if r.adopt == "" {
		return false, nil
	}
	if r.configDir.IsZero() {
		reason := cmp.Or(r.noConfigDir, "the environment names none")
		return false, fmt.Errorf(`no configuration directory, so the marks for the earlier path cannot be found: %s; nothing was adopted`, reason)
	}
	// Adopting writes this folder's marks, into a configuration directory that
	// must not be inside the folder, nor the folder inside it: it is refused
	// unless the two are known to be apart.
	if notApart := r.configDir.Classify(r.root); notApart != nil {
		return false, fmt.Errorf("%w; nothing was adopted", notApart)
	}
	allowedThere, err := earlierRules(ctx, r.adopt)
	if err != nil {
		return false, err
	}
	store, err := mark.Open(r.configDir, vaultRoot)
	if err != nil {
		return false, errOpenAdoptFailed
	}
	kept := mark.OpenVaultMarks(store, source, slog.New(slog.DiscardHandler))
	adoptErr := kept.Adopt(ctx, r.adopt, func(rel string) bool {
		_, held := snap.Note(rel)
		return held && allowed(rel) && allowedThere(rel)
	})
	err = errors.Join(adoptErr, kept.Close())
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, mark.ErrOwnPath):
		return false, errOpenAdoptOwn
	case errors.Is(err, mark.ErrNothingKept):
		return false, errOpenAdoptNothing
	case errors.Is(err, mark.ErrOtherVault):
		return false, errOpenAdoptOther
	case errors.Is(err, mark.ErrEarlierUnreadable):
		return false, errOpenAdoptUnreadable
	case errors.Is(err, mark.ErrUnreadable):
		return false, errOpenMarksUnreadable
	case errors.Is(err, mark.ErrInvalid):
		return false, errOpenAdoptFull
	default:
		return false, errOpenAdoptFailed
	}
}

// earlierRules is what the rules file of the folder at the earlier path lets be
// said, when one is still there: a folder that was copied rather than moved
// keeps the rules its marks were made under, and what they withhold is not
// brought into a folder that withholds nothing. With no folder there, or none
// with rules of its own, there is nothing more to ask.
func earlierRules(ctx context.Context, earlier string) (allowed func(rel string) bool, err error) {
	everything := func(string) bool { return true }
	source, err := vault.Open(earlier)
	if errors.Is(err, fs.ErrNotExist) {
		return everything, nil
	}
	if err != nil {
		return nil, errOpenAdoptRules
	}
	defer closeRefused(source)
	gate, err := egress.Open(ctx, source, judge.LinkTargets)
	switch {
	case err == nil:
		return gate.Allows, nil
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case errors.Is(err, egress.ErrUnavailable):
		return nil, errOpenAdoptRules
	default:
		return everything, nil
	}
}

// keptQuestions is what the reader's marks say to the list.
type keptQuestions struct {
	questions []machinemarks.Mark
	// stored tells no marks from marks that were all taken away.
	stored bool
	// incomplete says some marks could not be read.
	incomplete bool
}

// marks reads the reader's marked locations for this vault, never writing a
// file: the vault's machine files are read, and nothing is made.
func (r *openRequest) marks(source *vault.Reader) (kept keptQuestions, err error) {
	if r.configDir.IsZero() {
		reason := cmp.Or(r.noConfigDir, "the environment names none")
		return keptQuestions{}, fmt.Errorf(`no configuration directory, so the marks for this folder cannot be found: %s; nothing was listed`, reason)
	}
	store, err := mark.Open(r.configDir, source.Name())
	if err != nil {
		return keptQuestions{}, errOpenMarksUnreadable
	}
	reader := mark.OpenVaultMarks(store, source, slog.New(slog.DiscardHandler))
	defer func() {
		if closeErr := reader.Close(); closeErr != nil && err == nil {
			kept, err = keptQuestions{}, errOpenMarksUnreadable
		}
	}()
	view, err := reader.View()
	if err != nil {
		return keptQuestions{}, errOpenMarksUnreadable
	}
	kept.incomplete = view.Incomplete()
	kept.stored = kept.incomplete || view.MachineID() != "" || len(view.Entries(mark.AllMarks)) > 0
	if kept.questions, err = reader.Questions(); err != nil {
		return keptQuestions{}, errOpenMarksUnreadable
	}
	return kept, nil
}

// openEntry is one listed item: exactly one of its two fields is set.
type openEntry struct {
	location *openLocation
	thought  *openThought
}

// openEntries is the shelf's own selection, each item kept only when its path
// is allowed. That gate runs before the item is resolved any further: a
// location's anchor is its heading's words made into an id, so resolving one
// in withheld ground and then hiding the heading would still have said it.
func openEntries(snap *snapshot.Generation, gate *egress.Gate, kept []machinemarks.Mark, allowed func(string) bool) []openEntry {
	var entries []openEntry
	for _, item := range snap.MarkItems(markedQuestions(kept)) {
		if !allowed(item.Path()) {
			continue
		}
		if item.Note != nil {
			if thought, ok := openThoughtEntry(snap, gate, item.Note, allowed); ok {
				entries = append(entries, openEntry{thought: &thought})
			}
			continue
		}
		if location, ok := openLocationEntry(snap, gate, item.Question); ok {
			entries = append(entries, openEntry{location: &location})
		}
	}
	return entries
}

func openThoughtEntry(snap *snapshot.Generation, gate *egress.Gate, reading *snapshot.Reading, allowed func(string) bool) (openThought, bool) {
	// A thought citing withheld ground is withheld whole: the citation is the
	// shelf's own row text, and leaving it out would still list a thought whose
	// title is often its source's name.
	title := snap.DeclaredTitle(reading.RelPath)
	if !snap.BasedOnWithin(reading.RelPath, allowed) || gate.Spells(title, reading.Body, snap) {
		return openThought{}, false
	}
	entry := openThought{
		Kind: openKindThought, Path: reading.RelPath, Title: title,
		Wikilink: note.NoteWikilink(snap, reading.RelPath),
	}
	if !reading.Created.IsZero() {
		entry.CreateDate = reading.Created.Format(time.DateOnly)
	}
	return entry, true
}

func openLocationEntry(snap *snapshot.Generation, gate *egress.Gate, kept *snapshot.MarkedQuestion) (openLocation, bool) {
	// The command speaks English, so a card with no pattern of its own is named
	// in the English the page would use.
	located := note.LocateMark(snap, kept.RelPath, kept.Anchor, wording.En)
	reading, _ := snap.Note(kept.RelPath)
	title := ""
	if located.Lost != note.LostNote {
		title = snap.DeclaredTitle(kept.RelPath)
	}
	for _, words := range []string{title, located.AnchorText} {
		if words != "" && gate.Spells(words, reading.Body, snap) {
			return openLocation{}, false
		}
	}
	entry := openLocation{
		Kind:       openKindLocation,
		Path:       kept.RelPath,
		Title:      title,
		CreateTime: kept.At.UTC().Format(time.RFC3339),
	}
	var anchor string
	switch located.Lost {
	case note.LostNothing:
		anchor = kept.Anchor
		entry.AnchorText = located.AnchorText
		entry.Wikilink = located.Wikilink
	case note.LostNote:
		entry.Lost = openLostNote
	case note.LostLocation:
		entry.Lost = openLostLocation
	default:
		panic("main: unknown Loss: " + located.Lost.String())
	}
	if kept.Anchor != "" {
		entry.Anchor = &anchor
	}
	return entry, true
}

func encodeOpen(entries []openEntry, format outputFormat) ([]byte, error) {
	switch format {
	case formatJSON:
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		for _, entry := range entries {
			var err error
			if entry.location != nil {
				err = enc.Encode(entry.location)
			} else {
				err = enc.Encode(entry.thought)
			}
			if err != nil {
				return nil, fmt.Errorf("encode the list: %w", err)
			}
		}
		return buf.Bytes(), nil
	case formatHuman:
		var b strings.Builder
		for _, entry := range entries {
			if entry.location != nil {
				b.WriteString(humanLocationLine(entry.location))
			} else {
				b.WriteString(humanThoughtLine(entry.thought))
			}
		}
		return []byte(b.String()), nil
	default:
		panic(fmt.Sprintf("main: unknown outputFormat: %d", int(format)))
	}
}

// The terminal view's own words. A thought that declares no date shows a run
// as wide as a date, so the columns still line up; a location whose note, or
// whose location in the note, is gone says which.
const (
	humanOpenDateless     = "----------"
	humanOpenNoteLost     = "(note not found)"
	humanOpenLocationLost = "(location not found)"
)

// humanLocationLine is one location as a person at a terminal reads it: the
// day it was marked, the kind, the path, then what names the location.
func humanLocationLine(e *openLocation) string {
	line := fmt.Sprintf("%s  %-8s  %s", e.CreateTime[:len(time.DateOnly)], e.Kind, escapeTerminal(e.Path))
	switch {
	case e.AnchorText != "":
		line += "  " + escapeTerminal(e.AnchorText)
	case e.Anchor != nil && *e.Anchor != "":
		line += "  #" + escapeTerminal(*e.Anchor)
	}
	switch e.Lost {
	case openLostNote:
		line += "  " + humanOpenNoteLost
	case openLostLocation:
		line += "  " + humanOpenLocationLost
	}
	return line + "\n"
}

// humanThoughtLine is one thought as a person at a terminal reads it: its
// declared date, the kind, the path and its title.
func humanThoughtLine(e *openThought) string {
	date := cmp.Or(e.CreateDate, humanOpenDateless)
	line := fmt.Sprintf("%s  %-8s  %s", date, e.Kind, escapeTerminal(e.Path))
	if e.Title != "" {
		line += "  " + escapeTerminal(e.Title)
	}
	return line + "\n"
}

// escapeTerminal makes text one line a terminal shows as written: a C0 or C1
// control, DELETE, a Unicode line or paragraph separator, a direction mark
// (LRM, RLM, ALM), or a direction embedding, override or isolate is written as a visible escape — \n, \r and
// \t by name, any other as \u and four hex digits, as JSON writes them —
// rather than handed to the terminal to act on. A path, a title and a heading
// are the vault's words, and the view must not let them forge a line or send
// an escape sequence.
func escapeTerminal(text string) string {
	if !strings.ContainsFunc(text, actsOnTerminal) {
		return text
	}
	var b strings.Builder
	for _, r := range text {
		switch {
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case actsOnTerminal(r):
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func actsOnTerminal(r rune) bool {
	return vault.EndsALine(r) || r == 0x200e || r == 0x200f || r == 0x061c ||
		(r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069)
}

// markedQuestions is the reader's questions as the list of marks reads them.
func markedQuestions(kept []machinemarks.Mark) []snapshot.MarkedQuestion {
	marked := make([]snapshot.MarkedQuestion, 0, len(kept))
	for i := range kept {
		marked = append(marked, snapshot.MarkedQuestion{RelPath: kept[i].Path, Anchor: kept[i].Anchor, At: kept[i].At})
	}
	return marked
}
