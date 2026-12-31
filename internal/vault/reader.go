package vault

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

// ErrSourceChanged means the filesystem object a vault entry selected is no
// longer the object at that path. It is reported only where an earlier
// observation exists to compare against, so it always describes a change
// someone made, never a path that was never there.
var ErrSourceChanged = errors.New("vault entry no longer names the observed file")

// ErrNotRegular means a path exists but holds something other than readable
// bytes where readable bytes are required.
var ErrNotRegular = errors.New("vault path is not a regular file")

// ErrNotDirectory means a component in the middle of a path exists but is not a
// directory, so the walk cannot descend through it. It is distinct from
// [ErrNotRegular], which a plain file standing there would be misdescribed by.
var ErrNotDirectory = errors.New("vault path component is not a directory")

// ErrSymbolicLink means a path is a symbolic link. The pinned root never
// follows one, because a link is the one name that can point at bytes the
// reader never chose to expose. This is a refusal, not an accident, and it is
// named separately so a log can show the refusal happening.
var ErrSymbolicLink = errors.New("vault path is a symbolic link")

// Spelled writes a vault path for a person who has to tell it from its twin.
// Two names that differ only in normalization print identically — a composed
// が and a decomposed か + U+3099 are the same glyph on every screen — so a
// path holding anything beyond ASCII is followed by the same path in escapes,
// where the two no longer look alike.
func Spelled(raw string) string {
	quoted := strconv.Quote(raw)
	if escaped := strconv.QuoteToASCII(raw); escaped != quoted {
		return quoted + " (" + escaped + ")"
	}
	return quoted
}

// Reader pins one selected vault directory for the lifetime of an action.
// Paths exposed to callers are NFC-normalized; filesystem lookup retains the
// original directory-entry spelling in Entry.
type Reader struct {
	name         string
	selectedPath string
	root         *os.Root
	// boundary is what the vault's contract keeps out of the scan. The contract
	// is itself read through this Reader, so the boundary cannot be known when
	// the Reader opens and is installed once the contract has been read.
	boundary atomic.Pointer[Boundary]
}

// Entry is an opaque reference to one regular file as a Reader observed it.
// Path is the canonical path used by policy and output; raw is the spelling the
// filesystem holds, which the file is looked up by.
type Entry struct {
	reader *Reader
	raw    string
	path   string
	info   fs.FileInfo
}

// Path returns the NFC, slash-form vault-relative identity of e.
func (e Entry) Path() string { return e.path }

// Size returns the observed size of e.
func (e Entry) Size() int64 { return e.info.Size() }

// ModTime returns the observed modification time of e.
func (e Entry) ModTime() time.Time { return e.info.ModTime() }

// Diagnostic records one nested path that an available scan could not observe.
type Diagnostic struct {
	path string
	err  error
}

// Path returns the canonical vault-relative path associated with d. The root
// is represented by ".".
func (d Diagnostic) Path() string { return d.path }

// Err returns the observation error associated with d.
func (d Diagnostic) Err() error { return d.err }

// SkipDiagnostic records one path the scan saw plainly and did not index, with
// the reason it is not one of the vault's files. It is not a Diagnostic: a
// diagnostic is a path the scan could not observe at all, and a complete scan
// fails on one, whereas a skipped path was read without trouble and is simply
// not something this vault can hold a note in. A vault that organises by
// symbolic link loses notes here, so the skip is recorded rather than passed
// over in silence.
type SkipDiagnostic struct {
	path string
	kind SkipKind
	// spelled and kept are set for SkipSameName alone.
	spelled, kept string
}

// SkipKind is why a path the scan saw is not one of the vault's files. It is a
// closed set, and this package owns it: the words below reach an external
// consumer through the judging commands, where they are part of a finding's
// frozen bytes, so a second spelling anywhere else would change what that
// consumer reads.
//
// A symbolic link has its own member because it is the one an author makes on
// purpose and expects to be read. The rest share a member: a socket and a
// device file are the same news to a reader and take the same repair.
type SkipKind uint8

const (
	// SkipSymlink is a symbolic link, whose target this reader never follows.
	SkipSymlink SkipKind = iota + 1
	// SkipNotRegular is anything else a note cannot be read out of: a socket,
	// a device file, a named pipe.
	SkipNotRegular
	// SkipNotUTF8 is a file or folder whose name is not UTF-8, which no address
	// and no link can write.
	SkipNotUTF8
	// SkipSameName is a file or folder whose name differs from that of one
	// beside it only in Unicode normalization, so both would answer to one
	// path. The first in byte order is the one read.
	SkipSameName
)

// String is the phrase the scan reports this kind by. It is part of what the
// judging commands emit, so these strings are frozen.
func (k SkipKind) String() string {
	switch k {
	case SkipSymlink:
		return "symbolic link"
	case SkipNotRegular:
		return "not a regular file"
	case SkipNotUTF8:
		return "name is not UTF-8"
	case SkipSameName:
		return "name differs from another only in Unicode normalization"
	}
	return "unknown"
}

// Path returns the canonical vault-relative path that was not indexed. A name
// that is not UTF-8 is given with the bytes that are not text, and % and \, as
// percent escapes, so the path is text wherever it is shown.
func (s SkipDiagnostic) Path() string { return s.path }

// SameName returns the two names of a [SkipSameName] as the filesystem spells
// them: the one passed over and the one read in its place. They print alike;
// [Spelled] is how a message tells them apart. Both are empty for other kinds.
func (s SkipDiagnostic) SameName() (spelled, kept string) { return s.spelled, s.kept }

// Kind returns why the path is not one of the vault's files.
func (s SkipDiagnostic) Kind() SkipKind { return s.kind }

// Scan is an immutable observation of one Reader's file domain.
type Scan struct {
	state *scanState
}

type scanState struct {
	boundary Boundary
	rootName string
	rootInfo fs.FileInfo
	files    []Entry
	entries  map[string]Entry
	contains map[string]struct{}
	problems []Diagnostic
	skipped  []SkipDiagnostic
	// leftOut holds the topmost folders and the single files the walk passed
	// over by a rule of its own: the built-in folder names and the vault's
	// .gitignore. They are kept so a link into one is told apart from a link
	// to a file that is gone.
	leftOut map[string]struct{}
}

// leaves reports whether canonicalPath is a path the walk left out by rule,
// or lies beneath a folder it did.
func (s *scanState) leaves(canonicalPath string) bool {
	for i := range canonicalPath {
		if canonicalPath[i] != '/' {
			continue
		}
		if _, ok := s.leftOut[canonicalPath[:i]]; ok {
			return true
		}
	}
	_, ok := s.leftOut[canonicalPath]
	return ok
}

// Files returns the observed regular files in canonical path order.
func (s Scan) Files() []Entry {
	return slices.Clone(s.state.files)
}

// Entry returns the regular file with canonicalPath. Non-canonical paths do
// not match.
func (s Scan) Entry(canonicalPath string) (Entry, bool) {
	entry, ok := s.state.entries[canonicalPath]
	return entry, ok
}

// OutsideScan reports whether relPath lies beyond what this scan looked at:
// beyond the dot-name rule every scan follows, beyond the directories the
// boundary in force when it ran excluded, and beyond what the walk left out by
// its own rules, the built-in folder names and the vault's .gitignore. It is
// the question [OutsideScan] answers, put to the scan that actually ran. A zero
// Scan looked at nothing and applies the dot-name rule alone.
func (s Scan) OutsideScan(relPath string) bool {
	if s.state == nil {
		return OutsideScan(relPath)
	}
	return s.state.boundary.OutsideScan(relPath) || s.state.leaves(relPath)
}

// Contains reports whether canonicalPath was observed as a directory or a
// regular file. Non-canonical paths do not match.
func (s Scan) Contains(canonicalPath string) bool {
	_, ok := s.state.contains[canonicalPath]
	return ok
}

// Problems returns the nested paths an available scan could not observe,
// sorted by path and then by the observation error's text, so two scans of
// the same trouble report it in the same order.
func (s Scan) Problems() []Diagnostic {
	return slices.Clone(s.state.problems)
}

// Skipped returns the paths the scan observed and did not index, sorted by
// path and then by kind, so two scans of the same folder report them in the
// same order. Both scan kinds record these: a skipped path is a fact about the
// folder, not a failure of the reading.
func (s Scan) Skipped() []SkipDiagnostic {
	return slices.Clone(s.state.skipped)
}

// SameFiles reports whether s and other observed the same rooted file domain:
// every regular file's path, spelling and [sameFile], the paths passed over, and
// the paths the walk left out by rule. An edit to the vault's .gitignore can
// change the last while every file stays the same, and a scan that answers from
// them has then changed.
func (s Scan) SameFiles(other Scan) bool {
	return s.state != nil && other.state != nil &&
		s.state.rootName == other.state.rootName && sameObject(s.state.rootInfo, other.state.rootInfo) &&
		slices.Equal(s.state.skipped, other.state.skipped) &&
		maps.Equal(s.state.leftOut, other.state.leftOut) &&
		slices.EqualFunc(s.state.files, other.state.files, func(a, b Entry) bool {
			return a.raw == b.raw && sameFile(a.info, b.info)
		})
}

// ResolveRoot is the one spelling of a vault's folder: absolute, cleaned and
// followed through every symlink. selected is the path before the symlinks are
// followed. A folder reached by two paths is one vault, so whatever names a
// vault, its marks directory included, names it by resolved.
func ResolveRoot(root string) (selected, resolved string, err error) {
	absolute, err := filepath.Abs(root)
	if err != nil {
		return "", "", fmt.Errorf("open vault root: %w", err)
	}
	selected = filepath.Clean(absolute)
	resolved, err = filepath.EvalSymlinks(selected)
	if err != nil {
		return "", "", fmt.Errorf("open vault root: %w", err)
	}
	return selected, resolved, nil
}

// Open pins root and returns its read capability.
func Open(root string) (*Reader, error) {
	selected, absolute, err := ResolveRoot(root)
	if err != nil {
		return nil, err
	}
	opened, err := os.OpenRoot(absolute)
	if err != nil {
		return nil, fmt.Errorf("open vault root: %w", err)
	}
	return &Reader{name: absolute, selectedPath: selected, root: opened}, nil
}

// SetBoundary installs the directories the vault's contract keeps out of every
// later scan. Entries already scanned are unaffected. The Reader scans the
// whole vault under the dot-name rule until this is called.
func (r *Reader) SetBoundary(b Boundary) {
	r.boundary.Store(&b)
}

func (r *Reader) currentBoundary() Boundary {
	if b := r.boundary.Load(); b != nil {
		return *b
	}
	return Boundary{}
}

// RootIdentity compares the originally selected lookup path to the directory
// object pinned at startup. Same is meaningful only without an observation error.
type RootIdentity struct {
	SelectedPath string
	OpenedName   string
	Same         bool
}

// ObserveRoot checks whether the selected path still names the pinned directory.
// OpenedName remains the startup name; it does not discover a renamed pathname.
func (r *Reader) ObserveRoot() (RootIdentity, error) {
	identity := RootIdentity{SelectedPath: r.selectedPath, OpenedName: r.name}
	opened, err := r.root.Stat(".")
	if err != nil {
		return identity, fmt.Errorf("observe vault root: stat opened directory: %w", err)
	}
	selected, err := os.Stat(r.selectedPath)
	if err != nil {
		return identity, fmt.Errorf("observe vault root: stat selected path: %w", err)
	}
	identity.Same = os.SameFile(opened, selected)
	return identity, nil
}

// Name returns the clean, resolved path selected when the Reader was opened.
func (r *Reader) Name() string {
	return r.name
}

// HasObsidianFolder reports whether the vault root holds an .obsidian
// directory, the mark of a vault Obsidian has opened. The folder is read
// through the pinned root, never by joining the selected path again. A browser
// cannot tell whether a URL scheme has a handler, so the folder is the only
// evidence that a link into Obsidian can be answered at all.
func (r *Reader) HasObsidianFolder() bool {
	info, err := r.root.Stat(".obsidian")
	return err == nil && info.IsDir()
}

// SameRoot reports whether other refers to the directory pinned by r. Both
// identities come from the already-open directory objects; the pathname that
// originally selected either object is not consulted.
func (r *Reader) SameRoot(other *os.Root) (bool, error) {
	selected, err := r.root.Stat(".")
	if err != nil {
		return false, fmt.Errorf("compare vault root: stat reader root: %w", err)
	}
	candidate, err := other.Stat(".")
	if err != nil {
		return false, fmt.Errorf("compare vault root: stat other root: %w", err)
	}
	return os.SameFile(selected, candidate), nil
}

// Close releases the pinned vault directory.
func (r *Reader) Close() error {
	return r.root.Close()
}

// ScanAvailable observes every usable regular entry that is neither dot-named,
// nor under a directory the boundary excludes, nor left out by the vault's
// .gitignore or the built-in folder names. Nested paths that cannot be
// observed are recorded as problems while usable neighbors remain available.
// Root errors and cancellation fail the scan without returning a partial value.
func (r *Reader) ScanAvailable(ctx context.Context) (Scan, error) {
	return r.scan(ctx, false, nil)
}

// ScanComplete observes every regular entry that is neither dot-named, nor
// under a directory the boundary excludes, nor left out by the vault's
// .gitignore or the built-in folder names. Any observation error fails the scan
// without returning a partial value.
func (r *Reader) ScanComplete(ctx context.Context) (Scan, error) {
	return r.scan(ctx, true, nil)
}

// scan walks the vault. A complete scan ends at the first path it cannot
// observe. entered, when it is given, is asked of every directory the walk
// enters, and an error from it ends the walk, fs.SkipAll without failing it.
func (r *Reader) scan(ctx context.Context, complete bool, entered func(dir string) error) (Scan, error) {
	if err := ctx.Err(); err != nil {
		return Scan{}, err
	}
	rootInfo, err := r.root.Stat(".")
	if err != nil {
		return Scan{}, fmt.Errorf("list pinned vault: %w", err)
	}
	boundary := r.currentBoundary()
	walk := sourceWalk{
		reader:   r,
		boundary: boundary,
		complete: complete,
		entered:  entered,
		seen:     make(map[string]string),
		contains: map[string]struct{}{".": {}},
		leftOut:  make(map[string]struct{}),
	}
	rules, err := r.readIgnoreRules(ctx)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return Scan{}, ctxErr
		}
		if problem := walk.problem(ignoreFile, err); problem != nil {
			return Scan{}, fmt.Errorf("read vault ignore rules: %w", problem)
		}
	}
	walk.ignore = rules
	if err := walk.list(ctx, r.root, "."); err != nil && !errors.Is(err, fs.SkipAll) {
		return Scan{}, fmt.Errorf("list pinned vault: %w", err)
	}
	slices.SortFunc(walk.entries, func(a, b Entry) int {
		return strings.Compare(a.path, b.path)
	})
	slices.SortFunc(walk.problems, func(a, b Diagnostic) int {
		if byPath := strings.Compare(a.path, b.path); byPath != 0 {
			return byPath
		}
		return strings.Compare(a.err.Error(), b.err.Error())
	})
	slices.SortFunc(walk.skipped, func(a, b SkipDiagnostic) int {
		if byPath := strings.Compare(a.path, b.path); byPath != 0 {
			return byPath
		}
		if byKind := int(a.kind) - int(b.kind); byKind != 0 {
			return byKind
		}
		return strings.Compare(a.spelled, b.spelled)
	})
	entries := make(map[string]Entry, len(walk.entries))
	for _, entry := range walk.entries {
		entries[entry.path] = entry
	}
	return Scan{state: &scanState{
		boundary: boundary,
		rootName: r.name,
		rootInfo: rootInfo,
		files:    walk.entries,
		entries:  entries,
		contains: walk.contains,
		problems: walk.problems,
		skipped:  walk.skipped,
		leftOut:  walk.leftOut,
	}}, nil
}

type sourceWalk struct {
	reader   *Reader
	boundary Boundary
	ignore   ignoreRules
	complete bool
	entered  func(dir string) error
	seen     map[string]string // the raw name each canonical path is read under
	contains map[string]struct{}
	leftOut  map[string]struct{}
	entries  []Entry
	problems []Diagnostic
	skipped  []SkipDiagnostic
}

// list reads the directory raw, held open as dir, and every one inside it. A
// directory is listed through the one that holds it and never by its path, on
// which something may since have become a link to another place in the vault.
func (w *sourceWalk) list(ctx context.Context, dir *os.Root, raw string) error {
	if w.entered != nil {
		if err := w.entered(raw); err != nil {
			return err
		}
	}
	names, err := fs.ReadDir(dir.FS(), ".")
	if err != nil {
		return w.problem(raw, pathErrorAt(raw, err))
	}
	for _, d := range names {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := w.visit(ctx, dir, path.Join(raw, d.Name()), d); err != nil {
			return err
		}
	}
	return nil
}

func (w *sourceWalk) visit(ctx context.Context, dir *os.Root, raw string, d fs.DirEntry) error {
	if hiddenName(d.Name()) {
		return nil
	}
	canonical := NormalizeNFC(raw)
	if w.passesOver(raw, canonical, d) {
		return nil
	}
	if !utf8.ValidString(raw) {
		w.skipped = append(w.skipped, SkipDiagnostic{path: escapedPath(raw), kind: SkipNotUTF8})
		return nil
	}
	info, err := dir.Lstat(d.Name())
	if err != nil {
		return w.problem(raw, pathErrorAt(raw, err))
	}
	if skipped, ok := w.unusable(raw, canonical, info); ok {
		w.skipped = append(w.skipped, skipped)
		return nil
	}
	w.seen[canonical] = raw
	w.contains[canonical] = struct{}{}
	if !info.IsDir() {
		w.entries = append(w.entries, Entry{reader: w.reader, raw: raw, path: canonical, info: info})
		return nil
	}
	child, err := openSeen(dir, raw, info)
	switch {
	case err == nil:
		return errors.Join(w.list(ctx, child, raw), child.Close())
	case w.entered != nil:
		// What is asked of every directory has no answer for this one.
		return err
	default:
		return w.problem(raw, err)
	}
}

// unusable reports the path as passed over when no note can be read out of it
// or another entry was already read under its name. The walk meets the names of
// a directory in byte order, so which of two is read does not turn on the
// filesystem's own order.
func (w *sourceWalk) unusable(raw, canonical string, info fs.FileInfo) (SkipDiagnostic, bool) {
	if !info.IsDir() && !info.Mode().IsRegular() {
		return SkipDiagnostic{path: canonical, kind: skipKind(info.Mode())}, true
	}
	if kept, taken := w.seen[canonical]; taken {
		return SkipDiagnostic{path: canonical, kind: SkipSameName, spelled: raw, kept: kept}, true
	}
	return SkipDiagnostic{}, false
}

// escapedPath is raw, whose last name is not UTF-8, as text: the bytes of that
// name that are not, and the two characters an escape would be mistaken for,
// are written as percent escapes. The folders above it are known to be text,
// since a folder that is not is never entered.
func escapedPath(raw string) string {
	dir, name := path.Split(raw)
	var b strings.Builder
	for i := 0; i < len(name); {
		c, size := utf8.DecodeRuneInString(name[i:])
		if (c == utf8.RuneError && size == 1) || c == '%' || c == '\\' {
			fmt.Fprintf(&b, "%%%02X", name[i])
		} else {
			b.WriteString(name[i : i+size])
		}
		i += size
	}
	return NormalizeNFC(dir + b.String())
}

// skipKind says which member of the closed set a directory entry falls in.
func skipKind(mode fs.FileMode) SkipKind {
	if mode&os.ModeSymlink != 0 {
		return SkipSymlink
	}
	return SkipNotRegular
}

func (w *sourceWalk) problem(raw string, err error) error {
	if raw == "." || w.complete {
		return err
	}
	w.problems = append(w.problems, Diagnostic{path: NormalizeNFC(raw), err: err})
	return nil
}

// Lookup resolves one canonical vault-relative path without reading its bytes.
func (r *Reader) Lookup(relPath string) (Entry, error) {
	if relPath == "." || !fs.ValidPath(relPath) || relPath != NormalizeNFC(relPath) {
		return Entry{}, errors.New("invalid vault entry path")
	}
	return r.observe(relPath)
}

// Refresh observes what e's path names now, at its original filesystem spelling
// under this Reader's pinned root, so a live surface sees an atomic local edit
// without reopening the root. A link, a path that is no regular file, or an
// Entry from another Reader fails closed.
func (r *Reader) Refresh(e Entry) (Entry, error) {
	if e.reader != r {
		return Entry{}, errNotOwned
	}
	return r.observe(e.raw)
}

var errNotOwned = errors.New("entry does not belong to vault reader")

// observe is the entry of the regular file raw as it stands now.
func (r *Reader) observe(raw string) (Entry, error) {
	dir, info, err := r.at(raw)
	if err != nil {
		return Entry{}, err
	}
	if err := dir.Close(); err != nil {
		return Entry{}, err
	}
	return Entry{reader: r, raw: raw, path: NormalizeNFC(raw), info: info}, nil
}

// at looks at the regular file raw and returns it with the directory that holds
// it, open, for the caller to close.
func (r *Reader) at(raw string) (*os.Root, fs.FileInfo, error) {
	dir, err := r.root.OpenRoot(".")
	if err != nil {
		return nil, nil, err
	}
	for end := range len(raw) {
		if raw[end] != '/' {
			continue
		}
		child, enterErr := enter(dir, raw[:end])
		if err = errors.Join(enterErr, dir.Close()); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				// An absent folder means the caller's whole path is absent, so
				// the error names what the caller asked for.
				err = pathErrorAt(raw, err)
			}
			return nil, nil, err
		}
		dir = child
	}
	info, err := dir.Lstat(path.Base(raw))
	switch {
	case err != nil:
		err = pathErrorAt(raw, err)
	case !info.Mode().IsRegular():
		err = refuse(raw, info.Mode(), false)
	default:
		return dir, info, nil
	}
	return nil, nil, errors.Join(err, dir.Close())
}

// enter opens the directory raw, which stands in dir, and refuses a link there.
func enter(dir *os.Root, raw string) (*os.Root, error) {
	info, err := dir.Lstat(path.Base(raw))
	if err != nil {
		return nil, pathErrorAt(raw, err)
	}
	if !info.IsDir() {
		return nil, refuse(raw, info.Mode(), true)
	}
	return openSeen(dir, raw, info)
}

// openSeen opens the directory raw, which was seen in dir as info. Opening
// follows a link that stays inside the vault, so what was opened is compared.
func openSeen(dir *os.Root, raw string, info fs.FileInfo) (*os.Root, error) {
	child, err := dir.OpenRoot(path.Base(raw))
	if err != nil {
		return nil, sinceObserved(pathErrorAt(raw, err))
	}
	opened, err := child.Stat(".")
	if err == nil && !sameObject(info, opened) {
		err = ErrSourceChanged
	}
	if err != nil {
		return nil, errors.Join(err, child.Close())
	}
	return child, nil
}

// ReadFile reads e through this Reader.
func (r *Reader) ReadFile(ctx context.Context, e Entry) ([]byte, error) {
	return r.read(ctx, e, math.MaxInt64)
}

// ReadPrefix reads at most n bytes from the beginning of e through this
// Reader. A negative n is invalid.
func (r *Reader) ReadPrefix(ctx context.Context, e Entry, n int64) ([]byte, error) {
	if n < 0 {
		return nil, fmt.Errorf("read vault entry prefix: %w", fs.ErrInvalid)
	}
	return r.read(ctx, e, n)
}

func (r *Reader) read(ctx context.Context, e Entry, limit int64) ([]byte, error) {
	file, err := r.open(ctx, e)
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(file, limit))
	// A file written into while it was read gave neither the old words nor the
	// new ones.
	after, statErr := file.Stat()
	if err = errors.Join(err, statErr, file.Close()); err != nil {
		return nil, fmt.Errorf("read vault entry: %w", err)
	}
	if !sameFile(e.info, after) {
		return nil, ErrSourceChanged
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return data, nil
}

// OpenFile opens e through this Reader. The handle keeps to the file that was
// opened when its path comes to name another, and like any open file it does
// not freeze bytes that something else writes into it.
func (r *Reader) OpenFile(ctx context.Context, e Entry) (io.ReadSeekCloser, error) {
	file, err := r.open(ctx, e)
	if err != nil {
		return nil, err
	}
	return file, nil
}

// open opens e if its path still names the file that was observed.
func (r *Reader) open(ctx context.Context, e Entry) (*os.File, error) {
	if e.reader != r {
		return nil, errNotOwned
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	dir, now, err := r.at(e.raw)
	if err != nil {
		return nil, sinceObserved(err)
	}
	if !sameFile(e.info, now) {
		return nil, errors.Join(ErrSourceChanged, dir.Close())
	}
	file, err := dir.Open(path.Base(e.raw))
	if err = errors.Join(err, dir.Close()); err != nil {
		return nil, sinceObserved(pathErrorAt(e.raw, err))
	}
	// As with a directory, a link may have taken the place that was looked at.
	opened, err := file.Stat()
	if err == nil && !sameFile(e.info, opened) {
		err = ErrSourceChanged
	}
	if err != nil {
		return nil, errors.Join(err, file.Close())
	}
	return file, nil
}

// sameFile reports whether two looks at a file saw one object with the same
// mode, size and time. A write that keeps all of them goes unseen.
func sameFile(a, b fs.FileInfo) bool {
	return sameObject(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

func sameObject(a, b fs.FileInfo) bool {
	return os.SameFile(a, b) && a.Mode() == b.Mode()
}

// refuse names why a present path cannot be used at the position it occupies.
// The symbolic-link test comes first because a link is neither a regular file
// nor a directory, and wantDir separates the two positions so a plain file
// standing where a directory belongs is not called "not a regular file".
func refuse(raw string, mode fs.FileMode, wantDir bool) error {
	refusal := &fs.PathError{Op: "lookup", Path: raw, Err: ErrNotRegular}
	switch {
	case mode&fs.ModeSymlink != 0:
		refusal.Err = ErrSymbolicLink
	case wantDir:
		refusal.Err = ErrNotDirectory
	}
	return refusal
}

// sinceObserved is what an error says of a path a file was observed at: when
// nothing is there now, or something a note cannot be read out of, the file
// changed. Any other error means the machine could not answer, and stays itself.
func sinceObserved(err error) error {
	for _, change := range []error{fs.ErrNotExist, ErrSymbolicLink, ErrNotRegular, ErrNotDirectory} {
		if errors.Is(err, change) {
			return ErrSourceChanged
		}
	}
	return err
}

// pathErrorAt restates a filesystem error against the vault-relative path the
// caller named, which an error met at a folder on the way to it does not say.
func pathErrorAt(raw string, err error) error {
	if pathErr, ok := errors.AsType[*fs.PathError](err); ok {
		return &fs.PathError{Op: pathErr.Op, Path: raw, Err: pathErr.Err}
	}
	return err
}

// hiddenName reports whether one directory-entry name is hidden from the scan.
func hiddenName(name string) bool {
	return strings.HasPrefix(name, ".")
}

// OutsideScan reports whether relPath lies beyond what a scan ever looks at, so
// a caller can tell "I looked and it was not there" apart from "I never looked".
// A judgement about such a path cannot rest on the scan, which holds no
// evidence either way.
func OutsideScan(relPath string) bool {
	for i, segment := range strings.Split(relPath, "/") {
		if hiddenName(segment) || (i == 0 && readerFolder(segment) && strings.Contains(relPath, "/")) {
			return true
		}
	}
	return false
}
