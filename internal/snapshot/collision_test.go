package snapshot

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/vault"
)

// One name as a Linux keyboard writes it, and the same name as a macOS-to-Linux
// copy or a git checkout leaves it. They print as one glyph.
const (
	collidingComposed   = "Notes/\u304c.md"
	collidingDecomposed = "Notes/\u304b\u3099.md"

	notUTF8 = "\x93\xfa.md"
)

// A name the reader cannot use costs its own file and nothing else: what is
// written beside it is published, the generation is whole, so nothing retries
// it, and the page that reports the folder says which name to change. It is
// reported as soon as it is there, though no file of the generation changed.
func TestANameThatCannotBeReadHoldsNothingElseBack(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeNote(t, root, collidingDecomposed, "---\ntype: concept\n---\nfirst\n")
	contract := testContract(t, root)
	store := buildStore(t, openReader(t, root), discardLogger(), contract)

	writeNote(t, root, collidingComposed, "---\ntype: concept\n---\nsecond\n")
	if entries, err := os.ReadDir(filepath.Join(root, "Notes")); err != nil || len(entries) != 2 {
		t.Skipf("this filesystem folds the two spellings into one: %d entries, %v", len(entries), err)
	}
	want := []Skipped{{
		Path: collidingComposed, Reason: vault.SkipSameName.String(), Kind: vault.SkipSameName,
		Spelled: collidingComposed, Kept: collidingDecomposed,
	}}
	store.rescan(t.Context())
	if diff := cmp.Diff(want, store.Current().Skipped()); diff != "" {
		t.Errorf("Skipped() once the twin is there (-want +got):\n%s", diff)
	}

	if err := os.WriteFile(filepath.Join(root, "Notes", notUTF8), []byte("x"), 0o600); err == nil {
		want = append([]Skipped{{Path: "Notes/%93%FA.md", Reason: vault.SkipNotUTF8.String(), Kind: vault.SkipNotUTF8}}, want...)
	}
	writeNote(t, root, "Notes/Fresh.md", "---\ntype: concept\n---\nfresh\n")
	store.rescan(t.Context())

	current := store.Current()
	if _, ok := current.Note("Notes/Fresh.md"); !ok {
		t.Error("a note written beside the names is not published")
	}
	if diff := cmp.Diff(want, current.Skipped()); diff != "" {
		t.Errorf("Skipped() (-want +got):\n%s", diff)
	}
	if store.retry || !current.Freshness().Complete {
		t.Errorf("retry = %t, Freshness() = %+v, want a whole generation nothing retries", store.retry, current.Freshness())
	}

	fresh, err := New(t.Context(), openReader(t, root), discardLogger(), contract, contract.Governance())
	if err != nil {
		t.Fatalf("New over the same folder: %v", err)
	}
	if diff := cmp.Diff(want, fresh.Current().Skipped()); diff != "" {
		t.Errorf("Skipped() of a store started on the folder (-want +got):\n%s", diff)
	}
}
