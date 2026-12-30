package judge

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/koopa0/yomihon/internal/egress"
	"github.com/koopa0/yomihon/internal/vault"
)

// errVaultScan is what an observation that could not be made answers with.
// It and the withheld variants below sit beside the code that chooses between
// them: how much an observation may say about what it could not read.
var errVaultScan = errors.New("vault scan failed")

// errWithheldUnreadable is the whole answer about a file the contract keeps out
// of agent-facing output. The caller is told the command has none; which file
// and what the machine said about it would describe ground the rules file closed.
// The sentence is fixed, so every such file and cause reads the same.
var errWithheldUnreadable = errors.New(
	"vault scan failed: a file under a directory this vault's rules file withholds from agent-facing output could not be read; naming it or the reason would describe ground the rules file closed",
)

// moment is a point in a run at which the folder may have changed under it.
type moment int

const (
	rulesRead moment = iota
	scanned
	answered
)

// action is one complete, pinned observation used by a judge command. The
// reader, contract authority, file membership, and parsed notes all belong to
// the same selected vault directory.
type action struct {
	reader *vault.Reader
	// reached is told each moment. Only a test sets it, to change the folder
	// then.
	reached   func(moment)
	scan      vault.Scan
	authority scanAuthority
	notes     []note
	resources []string
	// unreadable are the files the scan listed and the read could not open.
	// They are the observation's own account of where it has a hole, which
	// decides both what may still be concluded from it and what each command
	// is willing to answer at all.
	unreadable []unreadableEntry
}

// unreadableEntry is one file the scan listed and the read could not open: the
// path the scan gave it, and the machine's own account of what stopped, kept
// as the error so a refusal built from it wraps it.
type unreadableEntry struct {
	path  string
	cause error
}

// partialCorpus reports whether this observation has a hole in it. A rule whose
// verdict rests on something being absent cannot be reached over one, and a
// command whose whole answer is such a verdict cannot be given at all.
func (a *action) partialCorpus() bool {
	return len(a.unreadable) > 0
}

// unreadableRefusal is the refusal a command gives instead of an answer it
// cannot stand behind. It names the first file the reads stopped on, in scan
// order.
func (a *action) unreadableRefusal() error {
	first := a.unreadable[0]
	return entryUnreadable(first.path, first.cause, a.authority)
}

// judgeVault runs one command: it opens root, observes it whole, and hands the
// observation to answer, whose bytes leave only through end.
func judgeVault(ctx context.Context, root string, reached func(moment), answer func(a *action) (stdout []byte, exit int, err error)) (egress.Payload, int, error) {
	reader, err := vault.Open(root)
	if err != nil {
		// Opening the folder fails before one vault byte is read, so there is
		// nothing observed to withhold, and the folder and the reason are
		// already the reader's: the folder they typed and the machine's answer
		// about it, which is what a mistyped directory needs to be corrected.
		return egress.Payload{}, 0, fmt.Errorf("%w: %w", errVaultScan, err)
	}
	if reached == nil {
		reached = func(moment) {}
	}
	a := &action{reader: reader, reached: reached}
	var stdout []byte
	exit := 0
	if err = a.observe(ctx); err == nil {
		stdout, exit, err = answer(a)
	}
	a.reached(answered)
	payload, err := a.end(stdout, err)
	if err != nil {
		return egress.Payload{}, 0, err
	}
	return payload, exit, nil
}

func (a *action) observe(ctx context.Context) (err error) {
	if a.authority, err = loadScanAuthority(ctx, a.reader); err != nil {
		return err
	}
	a.reached(rulesRead)
	a.reader.SetBoundary(a.authority.contract.ScanBoundary())
	if a.scan, err = a.reader.ScanComplete(ctx); err != nil {
		return scanStopped(err, a.authority)
	}
	a.authority.scan = a.scan
	a.reached(scanned)
	if err := a.readNotes(ctx); err != nil {
		return err
	}
	// A judgement needs something to be about. Where every read failed there is
	// nothing in hand to judge, and the caller is owed the refusal rather than a
	// page whose every line says the same thing under an exit code that reads as
	// success. A root taken away under the run arrives here too, since a read
	// through it then fails for every file at once.
	if len(a.notes) == 0 && a.partialCorpus() {
		return a.unreadableRefusal()
	}
	return nil
}

// readNotes reads every Markdown file the scan listed into a note, and files
// everything else as a resource. A file that could not be opened, or whose
// parse panicked, is the same hole in the observation: nothing was read from
// it, so nothing is judged from it and the rules that answer from the whole
// vault stand down. A read that voids the observation ends it.
func (a *action) readNotes(ctx context.Context) error {
	marks := plannedMarksFrom(a.authority.contract)
	domains := a.authority.contract.Domains()
	for _, entry := range a.scan.Files() {
		relPath := entry.Path()
		if !vault.IsMarkdown(relPath) || a.authority.contract.SkipsBasename(relPath) {
			a.resources = append(a.resources, relPath)
			continue
		}
		data, err := a.reader.ReadFile(ctx, entry)
		if err != nil {
			if readVoidsTheObservation(ctx, err) {
				return entryUnreadable(relPath, err, a.authority)
			}
			a.unreadable = append(a.unreadable, unreadableEntry{path: relPath, cause: err})
			continue
		}
		parsed, err := parseContained(relPath, data, marks)
		if err != nil {
			a.unreadable = append(a.unreadable, unreadableEntry{path: relPath, cause: err})
			continue
		}
		parsed.domain = domains.Of(relPath)
		a.notes = append(a.notes, parsed)
	}
	return nil
}

// parseContained runs one note's parse and turns a panic inside it into the
// error that note is reported unreadable with, so one file a parser cannot
// survive costs that file rather than the run. Every panic is contained,
// runtime errors included: an unhashable map key or a nil dereference inside a
// parser is what this is for.
func parseContained(rel string, data []byte, marks plannedMarks) (parsed note, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			parsed = note{}
			err = fmt.Errorf("panic while parsing this note: %v", rec)
		}
	}()
	return parseNote(rel, data, &marks), nil
}

// readVoidsTheObservation reports whether a failed read ended the observation
// rather than holed it. Two do. A cancelled run is over, and every read left in
// the walk would fail the same way, so reporting them would turn a caller
// hanging up into a report. A path that no longer names what the scan observed
// says the folder changed identity underneath this run — a note deleted,
// replaced, or moved out from under its parent all arrive this way — which
// makes every finding already collected a statement about a vault that is not
// there; the pinned root exists to catch exactly that, and downgrading it to a
// note about one file would spend it.
//
// Everything else the machine reports is about one file that is still the file
// the scan saw — a permission taken away, a device that would not answer — and
// the rest of the vault is there to be judged.
func readVoidsTheObservation(ctx context.Context, readErr error) bool {
	return ctx.Err() != nil || errors.Is(readErr, vault.ErrSourceChanged)
}

// entryUnreadable names a file a read stopped on and the reason the machine
// gave. It is what every command says when it has no answer to give about the
// file: the two whose whole answer is a verdict about something being absent —
// a census of what nothing points at, and an answer that no note carries a
// name — because a corpus with a hole in it supports neither; all three when
// the read failure ended the observation rather than holing it, or when nothing
// at all could be read. The check command otherwise reports such a file at the
// weight of the gravest thing it has and goes on judging what it did read.
//
// The path comes from the scan entry, not from the error, whose own path names
// one component.
func entryUnreadable(relPath string, cause error, authority scanAuthority) error {
	if !authority.gate.Allows(relPath) {
		return errWithheldUnreadable
	}
	return fmt.Errorf("vault scan failed: %s: %w", relPath, cause)
}

// scanStopped names the path a scan stopped on, when the failure carries one.
// A scan walks the whole folder, so the path is recovered from the error; the
// privacy policy canonicalizes what it is asked, so a decomposed spelling still
// resolves to the directory the contract declared. A cause that names nothing
// keeps the bare refusal rather than inventing a path to go looking with.
func scanStopped(cause error, authority scanAuthority) error {
	pathErr, ok := errors.AsType[*fs.PathError](cause)
	if !ok || !nameableVaultPath(pathErr.Path) {
		return errVaultScan
	}
	if !authority.gate.Allows(pathErr.Path) {
		return errWithheldUnreadable
	}
	return fmt.Errorf("vault scan failed: %w", pathErr)
}

// nameableVaultPath reports whether a path recovered from a failure names one
// thing inside the vault, which is what the contract can be asked about. A walk
// failing on the folder itself reports "." and one failing before it starts may
// report nothing usable; asking about either would refuse for unanswerability
// and read as though the operator's own vault root were private.
func nameableVaultPath(relPath string) bool {
	return relPath != vaultRoot && !strings.Contains(relPath, `\`) && fs.ValidPath(relPath)
}

// end closes the observation and makes stdout its payload, or passes on why the
// run failed. The rules file is looked at again either way: the output was made
// under the rules the run began with, and a failure may name a file that they
// have closed since, so a run that fails says no more about the folder than one
// that succeeds. Rules that were never read have nothing to be asked again, and
// their own refusal is what the caller is owed.
func (a *action) end(stdout []byte, cause error) (payload egress.Payload, err error) {
	switch {
	case cause == nil:
		payload, err = a.authority.gate.Seal(stdout)
	case a.authority.gate == nil:
		err = cause
	default:
		err = cmp.Or(a.authority.gate.Check(), cause)
	}
	if closeErr := a.reader.Close(); closeErr != nil {
		err = errors.Join(err, fmt.Errorf("%w: %w", errVaultScan, closeErr))
	}
	return payload, err
}
