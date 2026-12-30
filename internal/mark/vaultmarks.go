package mark

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/koopa0/yomihon/internal/mark/machinemarks"
	"github.com/koopa0/yomihon/internal/vault"
)

// What a page is told about whether the reader's folder in the vault can be
// written to. The empty word is that it can: the control to mark something is
// drawn only then.
const (
	WritableOK = ""
	// WritableNotAFolder is something that is not a folder where the folder is.
	WritableNotAFolder = "not_a_folder"
	// WritableLink is a link standing where the folder is, which is refused
	// wherever it points.
	WritableLink = "link"
	// WritableReadOnly is a folder its owner may not write in.
	WritableReadOnly = "read_only"
)

// AllMarks is the gate every read of these marks is made under: every mark. The
// reader is the owner of them, and the server answers them at their own
// browser, on the loopback, about marks they made; the privacy rules the vault
// declares keep an agent's notes out of what a command prints, which is the
// gate the export puts on its own reads.
func AllMarks(*machinemarks.Mark) bool { return true }

// VaultMarks is the reader's highlights, thoughts and questions as the vault
// keeps them: the machine files under reader-notes/ and the ledger beside the
// other files of the vault's configuration directory. The folder is opened when
// it is first asked for and again after a failure, so that a vault whose reader
// folder cannot be used still opens for reading, and one that is mended is
// written to without a restart.
type VaultMarks struct {
	store  *Store
	source *vault.Reader
	log    *slog.Logger

	mu    sync.Mutex
	marks *machinemarks.Marks
	// said is what the log last said of each topic of the state of the files, so
	// that a state that stays is said once and not at every page.
	said map[string]string
	// mendedAt is when the last mend began.
	mendedAt time.Time
}

// OpenVaultMarks names the marks of the vault source holds, whose directory under
// the configuration directory is store's. It reads and writes nothing.
func OpenVaultMarks(store *Store, source *vault.Reader, log *slog.Logger) *VaultMarks {
	if store == nil || source == nil || log == nil {
		panic("mark: OpenVaultMarks requires a Store, a vault and a logger")
	}
	return &VaultMarks{store: store, source: source, log: log}
}

// Marks is this machine's hand on the marks. It is an error when the reader
// folder cannot be entered: it is a link, or not a folder, or moved.
func (vm *VaultMarks) Marks() (*machinemarks.Marks, error) {
	vm.mu.Lock()
	defer vm.mu.Unlock()
	if vm.marks != nil {
		return vm.marks, nil
	}
	marks, err := machinemarks.Open(vm.source, vm.store.dir, vm.log)
	if err != nil {
		return nil, fmt.Errorf("open the reader folder: %w", err)
	}
	vm.marks = marks
	return marks, nil
}

// View reads the marks of every machine, which writes nothing and makes no
// folder. It is an error where the reader folder cannot be entered: the marks
// there are not known, which is not the same as none.
func (vm *VaultMarks) View() (*machinemarks.View, error) {
	marks, err := vm.Marks()
	if err != nil {
		return nil, err
	}
	return marks.View()
}

// Writable says whether the reader folder can be written to, in the words a page
// carries: empty when it can, else why not. It writes nothing and makes
// nothing. A refusal the folder's mode does not show, such as an access list or
// a mount that is read only, is not seen here; the write that is refused
// says so when it is made.
func (vm *VaultMarks) Writable() string {
	marks, err := vm.Marks()
	if err == nil {
		readOnly, askErr := marks.ReadOnly()
		if askErr == nil {
			if readOnly {
				return WritableReadOnly
			}
			return WritableOK
		}
		err = askErr
	}
	switch {
	case errors.Is(err, machinemarks.ErrLink):
		return WritableLink
	case errors.Is(err, machinemarks.ErrNotAFolder):
		return WritableNotAFolder
	default:
		return WritableReadOnly
	}
}

// Questions is the questions the reader has open: the ones that are not
// resolved.
func (vm *VaultMarks) Questions() ([]machinemarks.Mark, error) {
	return vm.kept(func(m *machinemarks.Mark) bool {
		return m.Kind == machinemarks.Question && m.Resolved.IsZero()
	})
}

// Live is the marks of one note.
func (vm *VaultMarks) Live(rel string) ([]machinemarks.Mark, error) {
	return vm.kept(func(m *machinemarks.Mark) bool { return m.Path == rel })
}

// All is every mark.
func (vm *VaultMarks) All() ([]machinemarks.Mark, error) { return vm.kept(AllMarks) }

// kept is the marks the reader has kept and not deleted that want asks for, in
// the order they were made. A conflict is shown as the value that counts, so a
// page that draws these draws what the newest of the writers wrote. An error says
// the marks cannot be read.
func (vm *VaultMarks) kept(want func(*machinemarks.Mark) bool) ([]machinemarks.Mark, error) {
	view, err := vm.View()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnreadable, err)
	}
	var out []machinemarks.Mark
	for _, e := range view.Entries(AllMarks) {
		if m := e.Mark(); !m.Deleted && want(&m) {
			out = append(out, m)
		}
	}
	return out, nil
}

// mendEvery is the least time between two mends in one process. A page that
// reads the marks is drawn many times a minute, and each mend reads every
// machine file; the marks git takes out of the working tree are put back at the
// next page after this long, not at each page.
const mendEvery = 5 * time.Second

// Mend puts back, without being asked and without a word to the reader, what git
// took out of this machine's file before it was committed: the marks the local
// backup holds and the vault does not. It is called as a page that reads the
// marks is drawn, at most once in mendEvery, and writes only when something is
// missing and the reader folder can be written to; a page that finds nothing
// missing writes nothing, so a page that reads the marks writes into the vault
// only here. What it cannot mend, a file another program changed or that cannot
// be read, is left as it is and said to the log, once for as long as it stays
// so: the reader is not told of it here.
func (vm *VaultMarks) Mend() {
	vm.mu.Lock()
	now := time.Now()
	if !vm.mendedAt.IsZero() && now.Sub(vm.mendedAt) < mendEvery {
		vm.mu.Unlock()
		return
	}
	vm.mendedAt = now
	vm.mu.Unlock()

	marks, err := vm.Marks()
	if err != nil {
		vm.say("folder", fmt.Sprintf("unusable: %v", err), "the reader folder cannot be used: no mark is shown and none is kept", "error", err)
		return
	}
	vm.say("folder", "", "")
	view, err := marks.View()
	if err != nil {
		vm.say("read", fmt.Sprintf("unreadable: %v", err), "the reader's marks cannot be read", "error", err)
		return
	}
	vm.say("read", "", "")
	vm.say("files", edgeState(view), "the reader's marks have a state this machine cannot show or use",
		"other_computers_damaged", view.Damaged(), "own_damaged", view.DamagedOwn(),
		"unreadable_files", view.Unreadable(), "own_file_unreadable", view.OwnUnreadable(),
		"later_format_lines", view.Newer(),
		"ledger_changed", view.LedgerChanged(), "configuration_copied", view.IDRetired())
	missing := view.Missing()
	if missing == 0 {
		vm.say("missing", "", "")
		return
	}
	if why := vm.Writable(); why != WritableOK {
		vm.say("missing", "unwritable:"+why, "marks are missing from the vault and cannot be put back: the reader folder cannot be written to", "missing", missing, "why", why)
		return
	}
	// Mend is the vault's, not the page's that happened to call it: what it puts
	// back is put back whether or not that page is still waiting.
	if _, err = marks.Restore(context.Background()); err != nil {
		vm.say("missing", "failed:"+err.Error(), "marks are missing from the vault and could not be put back", "missing", missing, "error", err)
		return
	}
	vm.say("missing", "", "")
	vm.log.Info("put back marks that were no longer in the vault", "marks", missing)
}

// edgeState names the states of the files that the reader is not told of, empty
// when there is none, so that the log says a state when it changes.
func edgeState(v *machinemarks.View) string {
	if !v.Incomplete() && v.DamagedOwn() == 0 && !v.IDRetired() {
		return ""
	}
	return fmt.Sprintf("%d/%d/%d/%d/%d/%t/%t", v.Damaged(), v.DamagedOwn(), v.Unreadable(), v.Newer(), v.LedgerChanged(), v.OwnUnreadable(), v.IDRetired())
}

// say logs a state of one topic at Warn the first time it is seen and again only
// when it changes; an empty state is none and is not said.
func (vm *VaultMarks) say(topic, state, msg string, args ...any) {
	vm.mu.Lock()
	changed := vm.said[topic] != state
	if vm.said == nil {
		vm.said = map[string]string{}
	}
	vm.said[topic] = state
	vm.mu.Unlock()
	if changed && state != "" {
		vm.log.Warn(msg, args...)
	}
}

// Close lets the folder go. It is called once, after the last request.
func (vm *VaultMarks) Close() error {
	vm.mu.Lock()
	defer vm.mu.Unlock()
	if vm.marks == nil {
		return nil
	}
	err := vm.marks.Close()
	vm.marks = nil
	return err
}
