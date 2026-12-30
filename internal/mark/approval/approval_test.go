package approval_test

import (
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/koopa0/yomihon/internal/mark/approval"
	"github.com/koopa0/yomihon/internal/mark/confdir"
)

var approvedAt = time.Date(2026, 11, 12, 9, 0, 0, 0, time.UTC)

// newStore is a store with nothing in it, its configuration directory, and the
// file it keeps there.
func newStore(t *testing.T) (store *approval.Store, config, file string) {
	t.Helper()
	config = t.TempDir()
	dir, err := confdir.VaultDir(confdir.At(config), "/vaults/notes")
	if err != nil {
		t.Fatal(err)
	}
	if store, err = approval.Open(confdir.At(config), "/vaults/notes"); err != nil {
		t.Fatal(err)
	}
	return store, config, dir.Join("figures.json")
}

// A figure runs its scripts only as the bytes the reader looked at, in the
// place where they were.
func TestAnApprovalIsOfExactBytesInOnePlace(t *testing.T) {
	t.Parallel()
	store, config, _ := newStore(t)
	first, edited := sha256.Sum256([]byte("draw()")), sha256.Sum256([]byte("draw() "))
	revoke := func(want bool) {
		t.Helper()
		if revoked, err := store.Revoke("Figures/a.html"); err != nil || revoked != want {
			t.Errorf("Revoke = %v, %v, want %v", revoked, err, want)
		}
	}
	approve := func(sum [sha256.Size]byte) {
		t.Helper()
		if err := store.Approve("Figures/a.html", sum, approvedAt); err != nil {
			t.Fatal(err)
		}
	}
	reads := func(path string, sum [sha256.Size]byte, want, wantLapsed bool) {
		t.Helper()
		if ok, lapsed, err := store.Approved(path, sum); err != nil || ok != want || lapsed != wantLapsed {
			t.Errorf("Approved(%s, %x) = %v, %v, %v; want %v, %v", path, sum[:4], ok, lapsed, err, want, wantLapsed)
		}
	}
	reads("Figures/a.html", first, false, false)
	revoke(false)
	if made, err := os.ReadDir(config); err != nil || len(made) != 0 {
		t.Errorf("asking made %v, %v", made, err)
	}
	approve(first)
	reads("Figures/a.html", first, true, false)
	reads("Figures/a.html", edited, false, true)
	reads("Figures/b.html", first, false, false)
	approve(edited)
	reads("Figures/a.html", edited, true, false)
	reads("Figures/a.html", first, false, true)
	revoke(true)
	reads("Figures/a.html", edited, false, false)
	revoke(false)
}

func TestApprovalsThatCannotBeReadApproveNothingAndAreKept(t *testing.T) {
	t.Parallel()
	entry := func(path, sum string) string {
		return `{"path":"` + path + `","sha256":"` + sum + `","time":"2026-11-12T09:00:00Z"}`
	}
	file := func(entries ...string) string {
		return `{"version":1,"vault":"/v","approvals":[` + strings.Join(entries, ",") + `]}`
	}
	sum := [sha256.Size]byte{}
	digest := strings.Repeat("0", 64)
	for name, data := range map[string]string{
		"not JSON":             "{",
		"a later version":      `{"version":2,"vault":"/v","approvals":[]}`,
		"no list":              `{"version":1,"vault":"/v"}`,
		"an unknown field":     `{"version":1,"vault":"/v","approvals":[],"yes":true}`,
		"two values":           file() + " {}",
		"a digest in capitals": file(entry("a.html", digest), entry("b.html", strings.Repeat("A", 64))),
		"a digest that is not": file(entry("a.html", digest), entry("b.html", strings.Repeat("g", 64))),
		"a path out of it":     file(entry("a.html", digest), entry("../b.html", digest)),
		"a path twice":         file(entry("a.html", digest), entry("a.html", digest)),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store, _, path := newStore(t)
			if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte(data), 0o600)); err != nil {
				t.Fatal(err)
			}
			if ok, _, err := store.Approved("a.html", sum); ok || !errors.Is(err, approval.ErrUnreadable) {
				t.Errorf("Approved = %v, %v; want false, ErrUnreadable", ok, err)
			}
			if err := store.Approve("a.html", sum, approvedAt); !errors.Is(err, approval.ErrUnreadable) {
				t.Errorf("Approve = %v; want ErrUnreadable", err)
			}
			if after, err := os.ReadFile(path); err != nil || string(after) != data { // #nosec G304 -- the path is under t.TempDir
				t.Errorf("the file was replaced by %q, %v", after, err)
			}
		})
	}
}

func TestApproveRefusesAPathItCouldNotReadBack(t *testing.T) {
	t.Parallel()
	store, _, _ := newStore(t)
	if err := store.Approve("../up.html", sha256.Sum256(nil), approvedAt); !errors.Is(err, approval.ErrInvalid) {
		t.Errorf("Approve = %v, want ErrInvalid", err)
	}
	if held, err := store.List(); err != nil || len(held) != 0 {
		t.Errorf("List() = %v, %v; want none", held, err)
	}
}
