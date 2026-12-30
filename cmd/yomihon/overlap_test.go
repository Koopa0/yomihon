package main

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/koopa0/yomihon/internal/mark/confdir"
	"github.com/koopa0/yomihon/internal/mark/machinemarks"
	"github.com/koopa0/yomihon/internal/mark/vaults"
)

// What yomihon keeps is written under the configuration directory, so a folder
// that overlaps it would be written into by being read. confdir's own tests
// hold which folders overlap; these hold that every way in asks.

const overlapSays = "the configuration directory where yomihon keeps your marks"

func TestAFolderThatOverlapsTheConfigurationDirectoryIsRefusedAtTheStart(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	writeFile(t, home, "Note.md", "# Note\n")
	configDir := filepath.Join(home, ".config")
	inside := filepath.Join(configDir, "notes")
	writeFile(t, inside, "Note.md", "# Note\n")
	link := filepath.Join(t.TempDir(), "notes")
	if err := os.Symlink(home, link); err != nil {
		link = home
	}
	before := vaultState(t, home)
	for _, root := range []string{home, link, inside, configDir} {
		for _, port := range []string{"0", strconv.Itoa(someFreePort(t))} {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			cfg := &config{root: root, port: port, configDir: confdir.At(configDir)}
			err := serveVault(ctx, cancel, slog.New(slog.DiscardHandler), cfg, io.Discard)
			cancel()
			if operatorFault(err) == nil || !strings.Contains(err.Error(), overlapSays) {
				t.Errorf("starting on %s, port %s = %v, want the refusal", root, port, err)
			}
		}
	}
	assertSameVault(t, before, vaultState(t, home))
}

func TestAnOverlappingFolderIsNotGivenToTheRunningYomihon(t *testing.T) {
	t.Parallel()
	configDir, start := t.TempDir(), someFreePort(t)
	startRunning(t, configDir, newVaultFolder(t), start).address(t)
	inside := filepath.Join(configDir, "notes")
	writeFile(t, inside, "Note.md", "# Note\n")
	if _, err := giveTo(t, configDir, inside, start, true, time.Second); operatorFault(err) == nil || !strings.Contains(err.Error(), overlapSays) {
		t.Errorf("giving the running yomihon a folder inside the configuration directory = %v, want the refusal", err)
	}
	assertListLength(t, configDir, 1)
}

// listOverlapping puts a folder inside the configuration directory into the
// list, which is what a list written before the folder was moved there holds.
func listOverlapping(t *testing.T, configDir string, start int) (inside string, entry vaults.Entry) {
	t.Helper()
	inside = filepath.Join(configDir, "notes")
	writeFile(t, inside, "Note.md", "# Note\n")
	elsewhere := t.TempDir()
	entry = addVault(t, elsewhere, inside, start)
	data, err := os.ReadFile(filepath.Join(elsewhere, "yomihon", "vaults.json")) // #nosec G304 -- the test's own temporary directory
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, configDir, "yomihon/vaults.json", string(data))
	return inside, entry
}

func TestAListedFolderThatOverlapsIsNotServedAndStaysListed(t *testing.T) {
	t.Parallel()
	configDir, start := t.TempDir(), someFreePort(t)
	inside, entry := listOverlapping(t, configDir, start)
	r := startRunning(t, configDir, newVaultFolder(t), start)
	r.address(t)
	if r.host.find(entry.ID) != nil {
		t.Error("a folder inside the configuration directory is served")
	}
	if portFree(t.Context(), start) {
		t.Errorf("the starting port %d is not held, so a second yomihon would not find this one", start)
	}
	r.host.sync(t.Context(), true)
	r.host.sync(t.Context(), true)
	if told := strings.Count(r.log.String(), "not serving a vault in the list"); told != 1 || !strings.Contains(r.log.String(), overlapSays) {
		t.Errorf("the host said %d times that it does not serve the folder, want once and why", told)
	}
	assertListLength(t, configDir, 2)
	if exit, _, stderr := runVaultsCommand(t, configDir, false, removeVerb, inside); exit != 0 {
		t.Errorf("yomihon vaults remove = %d: %s", exit, stderr)
	}
}

func TestAListedFolderThatComesBackOverlappingIsNotRead(t *testing.T) {
	t.Parallel()
	configDir, start := t.TempDir(), someFreePort(t)
	inside, entry := listOverlapping(t, configDir, start)
	if err := os.RemoveAll(inside); err != nil {
		t.Fatal(err)
	}
	r := startRunning(t, configDir, newVaultFolder(t), start)
	r.address(t)
	writeFile(t, inside, "Note.md", "# Note\n")
	eventually(t, "the folder put back to be refused when it is read", func() bool {
		status, body, _ := ask(t, addressOf(entry.Port), nil)
		return status == http.StatusServiceUnavailable && strings.Contains(body, `data-nothing="unreadable"`) && strings.Contains(r.log.String(), overlapSays)
	})
	if _, err := os.Stat(filepath.Join(configDir, "yomihon", entry.ID)); r.wasRead(&entry) || !os.IsNotExist(err) {
		t.Errorf("the folder was read = %t, and what is kept of it: %v", r.wasRead(&entry), err)
	}
}

func TestACommandThatWritesRefusesAnOverlappingFolder(t *testing.T) {
	t.Parallel()
	root, _ := approvalVault(t)
	writeFile(t, root, "Source.md", "# Source\n\n## Chapter\n\nwords\n")
	configDir := filepath.Join(root, ".config")
	for _, command := range []string{approveFigureCommand, revokeFigureCommand} {
		if exit, _, errOut := runApproval(t, root, configDir, true, "", command, "Figures/moving.html"); exit != 2 || !strings.Contains(errOut, overlapSays) {
			t.Errorf("yomihon %s = exit %d, %q; want 2 and the refusal", command, exit, errOut)
		}
	}
	if _, err := os.Stat(configDir); !os.IsNotExist(err) {
		t.Errorf("a figure command made the configuration directory inside the folder: %v", err)
	}
	earlier := resolved(t, t.TempDir())
	keep(t, earlier, configDir, machinemarks.Mark{ID: markID(1), Kind: machinemarks.Question, Path: "Source.md", Anchor: "chapter", At: marksDay(1)})
	before := vaultState(t, root)
	if got := runMarksCommand(t, root, configDir, "--adopt", earlier); got.exit != 2 || !strings.Contains(got.stderr, overlapSays) {
		t.Errorf("yomihon marks --adopt = exit %d, %q; want 2 and the refusal", got.exit, got.stderr)
	}
	assertSameVault(t, before, vaultState(t, root))
}

func TestAConfigurationDirectoryThatCannotBeComparedKeepsNothing(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("Windows reads a name below a file as one that is not there")
	}
	base := t.TempDir()
	writeFile(t, base, "home", "a file")
	writeFile(t, base, "notes/Note.md", "# Note\n")
	root, configDir := filepath.Join(base, "notes"), confdir.At(filepath.Join(base, "home", ".config"))
	if site, err := newReadingSite(t.Context(), root, configDir, slog.New(slog.DiscardHandler)); err == nil {
		t.Errorf("a site was built over a folder that could not be told apart from the configuration directory (closed: %v)", site.close())
	}
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	var out, logged lockedBuffer
	cfg := &config{root: root, port: strconv.Itoa(someFreePort(t)), configDir: configDir}
	if err := serveVault(ctx, cancel, slog.New(slog.NewTextHandler(&logged, nil)), cfg, &out); err != nil || !printedAddress.MatchString(out.String()) {
		t.Errorf("serving = %v, printed %q; want the folder read", err, out.String())
	}
	if !strings.Contains(logged.String(), "no configuration directory; reading is unaffected") {
		t.Errorf("the log does not say that nothing is kept:\n%s", logged.String())
	}
}
