package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"

	"github.com/koopa0/yomihon/internal/asset"
	"github.com/koopa0/yomihon/internal/course"
	"github.com/koopa0/yomihon/internal/mark"
	"github.com/koopa0/yomihon/internal/mark/approval"
	"github.com/koopa0/yomihon/internal/mark/confdir"
	"github.com/koopa0/yomihon/internal/mark/machinemarks"
	"github.com/koopa0/yomihon/internal/nav"
	"github.com/koopa0/yomihon/internal/note"
	"github.com/koopa0/yomihon/internal/origin"
	"github.com/koopa0/yomihon/internal/preference"
	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/report"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/search"
	"github.com/koopa0/yomihon/internal/shell"
	"github.com/koopa0/yomihon/internal/snapshot"
	"github.com/koopa0/yomihon/internal/ui/layouts"
	"github.com/koopa0/yomihon/internal/vault"
	"github.com/koopa0/yomihon/internal/wording"
)

// readingSite is the production HTTP composition and the snapshot scanner it
// serves. Keeping listener lifecycle out of this type lets acceptance tests
// drive the exact production handler without opening the command's port.
type readingSite struct {
	handler http.Handler
	// snapshots outlives construction for the acceptance run that stops the
	// scanner and then reads the published generation directly, so every
	// request it makes is answered from one frozen generation. No route
	// through the handler yields that generation — the handler returns HTML —
	// and that run is selected by a build constraint the ordinary test command
	// compiles but never executes, so "delete it and see what breaks" reports
	// nothing here and is wrong.
	snapshots *snapshot.Store
	source    *vault.Reader
	// kept holds the reader folder open for the marks; it is let go before the
	// vault is, and is nil where the process has nowhere to keep marks.
	kept      *mark.VaultMarks
	cancel    context.CancelFunc
	watchers  sync.WaitGroup
	requestMu sync.Mutex
	closing   bool
	requests  sync.WaitGroup
	closeOnce sync.Once
	closeErr  error
}

// logPolicyFaults says why a contract that loaded still could not be used. The
// adjudication commands withhold the reason because their output is written
// for a program to read; this log is written on the operator's own machine
// about a file they wrote, so it carries the reason in full. A policy that was
// read cleanly earns no line: a warning on every start is one nobody reads.
func logPolicyFaults(log *slog.Logger, contract *schema.Contract) {
	for _, fault := range []struct {
		capability string
		diagnostic string
	}{
		{"privacy", contract.PrivacyPolicy().Diagnostic()},
		{"artifact", contract.ArtifactPolicy().Diagnostic()},
	} {
		if fault.diagnostic == "" {
			continue
		}
		log.Warn("rules file policy unavailable",
			"capability", fault.capability, "reason", fault.diagnostic)
	}
}

// newReadingSite composes the reading server. configDir is where this
// platform keeps a program's own files: the marks a reader leaves and the
// figures the owner approved live under it, in a directory of this vault's
// own, and nowhere in the vault itself. Only serving builds one. The
// adjudication commands answer about the vault, never about the reader, and
// never open this; marks answers about the reader without it, reading the
// question marks through mark.Store, and the two figure commands open it to
// approve and revoke.
func newReadingSite(ctx context.Context, root string, configDir confdir.ConfigDir, log *slog.Logger) (*readingSite, error) {
	source, err := vault.Open(root)
	if err != nil {
		return nil, fmt.Errorf("open vault source: %w", err)
	}
	return composeReadingSite(ctx, source, configDir, log, nil)
}

// composeReadingSite builds the site over a vault already opened, and owns it
// from here: a failure closes it. The first read is reported into progress,
// which a nil value leaves unwatched. The serving command opens the vault
// itself so that it can say which folder it is before the read has finished.
func composeReadingSite(ctx context.Context, source *vault.Reader, configDir confdir.ConfigDir, log *slog.Logger, progress *snapshot.Progress) (_ *readingSite, resultErr error) {
	defer func() {
		if resultErr != nil {
			resultErr = errors.Join(resultErr, source.Close())
		}
	}()

	contract, err := schema.LoadReader(ctx, source)
	var governance schema.Governance
	switch {
	case schema.ContractAbsent(err):
		// A folder that carries no contract is not a folder in trouble. It has
		// no contract to govern it, which is the ordinary shape of any
		// directory yomihon is pointed at, so it is reported as the fact it is.
		log.Info("no rules file",
			"path", schema.ContractRelPath)
		contract = nil
		governance = schema.Ungoverned()
	case err != nil:
		// A contract that exists and cannot be read is the opposite case: this
		// folder claimed governance and then failed to deliver it. Carrying that
		// distinction past startup is what keeps the two folders from rendering
		// the same page.
		log.Warn("rules file unavailable", "error", err)
		contract = nil
		governance = schema.Unreadable(err)
	default:
		log.Info("rules file loaded")
		logPolicyFaults(log, contract)
		governance = contract.Governance()
		// The contract was read through this reader, so its scan boundary is
		// known only now, before the first scan.
		source.SetBoundary(contract.ScanBoundary())
	}

	authority := func() schema.Authority { return schema.CaptureAuthority(contract, governance) }
	store, err := snapshot.New(ctx, source, log, contract, governance, snapshot.WithProgress(progress))
	if err != nil {
		return nil, err
	}
	// Each face is handed one closure that answers with everything that face
	// reads from the current generation, captured together. Two calls could
	// straddle a rebuild, and a page assembled from two generations states
	// things about a vault that never existed at once.
	// The opened object and its startup name stay fixed even when the selecting
	// path changes. The scanner reports that divergence separately.
	vaultName := shell.VaultName(source.Name())
	// The marks a reader leaves are kept for the root the vault capability was
	// actually taken on, which is the resolved absolute path rather than the
	// one typed on the line: two spellings of one folder are one vault and
	// must not be given two files.
	//
	// With no configuration directory there is nowhere to keep one. The
	// reading room opens anyway, without the route that would store a place
	// and without the control that would offer to: a page inviting a reader to
	// keep something this process cannot keep is worse than one that does not
	// ask.
	keptPlace := func() (mark.Bookmark, bool) { return mark.Bookmark{}, false }
	markAddress := ""
	questionAddress := ""
	var allMarks func() ([]machinemarks.Mark, error)
	var finished func() map[string]bool
	var figureApproved func(string, [sha256.Size]byte) (render.Approval, error)
	var marks *mark.Store
	var kept *mark.VaultMarks
	// The folder was compared with the configuration directory when it was
	// mounted, and may have been put back, or a link to it changed, since. It
	// is compared again, and its site is built only when the two are apart: a
	// process that keeps things in that directory reads no folder that overlaps
	// it or cannot be told apart from it. A folder that could not be compared at
	// the start reaches here with no configuration directory, which is apart
	// from every folder.
	if notApart := configDir.Classify(source.Name()); notApart != nil {
		return nil, notApart
	}
	if !configDir.IsZero() {
		if marks, err = mark.Open(configDir, source.Name()); err != nil {
			return nil, fmt.Errorf("name the reader's marks: %w", err)
		}
		approvals, approvalsErr := approval.Open(configDir, source.Name())
		if approvalsErr != nil {
			return nil, fmt.Errorf("name the figure approvals: %w", approvalsErr)
		}
		kept = mark.OpenVaultMarks(marks, source, log)
		keptPlace = bookmarkFrom(marks, log)
		markAddress = mark.BookmarkPath
		questionAddress = mark.QuestionPath
		allMarks = kept.All
		finished = finishedFrom(marks, log)
		// Approvals are read, never written, by the reading server: only the
		// approval command at a terminal writes them. A page and a frame ask
		// on every request, so an approval or a revocation needs no restart.
		figureApproved = figureApprovalFrom(approvals)
		store.ApproveFiguresBy(figureApproved)
	} else {
		log.Warn("no reading place can be kept; the reading room is unaffected",
			"reason", "the environment named no configuration directory")
	}

	// Every page that draws the library states how many marks the reader has,
	// which only the marks can say, so the shell it draws from is
	// projected here with that count.
	libraryShell := func(captured schema.Authority, snap *snapshot.Generation) nav.Shell {
		projected := shell.Project(vaultName, captured, snap)
		projected.Marks = note.MarkCount(snap, allMarks)
		return projected
	}
	searchProvider := func() search.RequestSnapshot {
		snap := store.Current().Capture()
		return search.RequestSnapshot{Index: snap.Search(), Shell: libraryShell(authority(), snap), Roles: snap.NavigationRoles()}
	}

	// The course face reads the kept place too — its cover opens at the lesson
	// the reader left off in — so it is captured with the generation the rest of
	// that page is drawn from rather than asked for separately.
	pathProvider := func() course.RequestSnapshot {
		snap := store.Current().Capture()
		captured := authority()
		kept, marked := keptPlace()
		var done map[string]bool
		if finished != nil {
			done = finished()
		}
		return course.RequestSnapshot{
			Shell:      libraryShell(captured, snap),
			Generation: snap,
			Authority:  captured,
			Kept:       kept,
			Marked:     marked,
			Finished:   done,
		}
	}

	mux := http.NewServeMux()
	readers := note.New(&note.Sources{
		Source:          source,
		Contract:        contract,
		VaultName:       vaultName,
		Authority:       authority,
		Snapshot:        store.Current,
		Bookmark:        keptPlace,
		MarkAddress:     markAddress,
		QuestionAddress: questionAddress,
		Marks:           allMarks,
		Finished:        finished,
		Kept:            kept,
		FigureApproved:  figureApproved,
		Log:             log,
	})
	readers.Register(mux)
	if marks != nil {
		mark.NewHandler(marks, kept, readers, log).Register(mux)
	}
	preference.New(&preference.Dependencies{Log: log}).Register(mux)
	search.NewHandler(searchProvider, log).Register(mux)
	course.New(pathProvider, log).Register(mux)
	report.New(func() report.Request {
		snap := store.Current().Capture()
		return report.Request{Generation: snap, Shell: libraryShell(authority(), snap)}
	}, log).Register(mux)
	asset.Register(mux)

	crossOrigin := http.NewCrossOriginProtection()
	crossOrigin.SetDenyHandler(http.HandlerFunc(readers.CrossOriginDenied))
	handler := layouts.VaultNamed(func() string {
		return store.Current().Capture().VaultTitle(vaultName)
	}, crossOrigin.Handler(readers.LocalizedRouter(mux)))
	watchCtx, cancel := context.WithCancel(ctx)
	site := &readingSite{
		handler:   origin.LoopbackOnly(handler),
		snapshots: store,
		source:    source,
		kept:      kept,
		cancel:    cancel,
	}
	site.watchers.Go(func() { site.snapshots.Run(watchCtx) })
	return site, nil
}

// bookmarkFrom reads the bookmark kept for reading outside any course. A file
// that cannot be read is logged and answers no bookmark: the page asks on the
// reader's behalf, and there is nowhere to continue from.
func bookmarkFrom(marks *mark.Store, log *slog.Logger) func() (mark.Bookmark, bool) {
	return func() (mark.Bookmark, bool) {
		kept, found, err := marks.Bookmark(mark.NoCourse)
		if err != nil {
			log.Warn("read the bookmark", "directory", marks.Dir(), "error", err)
			return mark.Bookmark{}, false
		}
		return kept, found
	}
}

// finishedFrom reads the notes the reader has finished. A file that cannot be
// read is logged and answers none, as the bookmark's does.
func finishedFrom(marks *mark.Store, log *slog.Logger) func() map[string]bool {
	return func() map[string]bool {
		held, err := marks.FinishedNotes()
		if err != nil {
			log.Warn("read the finished notes", "directory", marks.Dir(), "error", err)
		}
		finished := make(map[string]bool, len(held))
		for i := range held {
			finished[held[i].RelPath] = true
		}
		return finished
	}
}

// figureApprovalFrom reads where an approval stands from the approvals file.
func figureApprovalFrom(approvals *approval.Store) func(string, [sha256.Size]byte) (render.Approval, error) {
	return func(rel string, sum [sha256.Size]byte) (render.Approval, error) {
		approved, lapsed, err := approvals.Approved(rel, sum)
		switch {
		case err != nil:
			return render.Unapproved, err
		case approved:
			return render.Approved, nil
		case lapsed:
			return render.Lapsed, nil
		default:
			return render.Unapproved, nil
		}
	}
}

func (site *readingSite) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	origin.Protect(http.HandlerFunc(site.serveHTTP)).ServeHTTP(w, r)
}

// serveHTTP admits a request only while its reading capabilities remain open.
// The public entry wraps admission too, so refusals carry the browser policy.
func (site *readingSite) serveHTTP(w http.ResponseWriter, r *http.Request) {
	site.requestMu.Lock()
	if site.closing {
		site.requestMu.Unlock()
		http.Error(w, wording.ServerStopping.In(origin.Language(r)), http.StatusServiceUnavailable)
		return
	}
	site.requests.Add(1)
	site.requestMu.Unlock()
	defer site.requests.Done()

	site.handler.ServeHTTP(w, r)
}

func (site *readingSite) close() error {
	if site == nil {
		return nil
	}
	site.closeOnce.Do(func() {
		// Closing the admission gate before Wait prevents a concurrent Add from
		// racing with Wait when no request has entered yet. Requests already in
		// flight keep their rooted capabilities until their handlers return,
		// even when http.Server.Shutdown has reached its deadline.
		site.requestMu.Lock()
		site.closing = true
		site.requestMu.Unlock()
		if site.cancel != nil {
			site.cancel()
		}
		site.watchers.Wait()
		site.requests.Wait()
		if site.kept != nil {
			site.closeErr = errors.Join(site.closeErr, site.kept.Close())
		}
		if site.source != nil {
			site.closeErr = errors.Join(site.closeErr, site.source.Close())
		}
	})
	return site.closeErr
}
