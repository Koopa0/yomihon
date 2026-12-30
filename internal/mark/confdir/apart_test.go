package confdir

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestClassifyTellsAFolderApartFromTheConfigurationDirectory: what yomihon keeps
// would be written into a folder that overlaps it.
func TestClassifyTellsAFolderApartFromTheConfigurationDirectory(t *testing.T) {
	t.Parallel()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"Home/.config/yomihon/vault", "Home/.config/notes", "Home/.config2", "Home/notes", "elsewhere/.config"} {
		if err = os.MkdirAll(filepath.Join(base, filepath.FromSlash(dir)), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err = os.WriteFile(filepath.Join(base, "file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	links := map[string]string{"tohome": "Home", "elsewhere/tonotes": "Home/notes", "dangling": "gone"}
	for link, target := range links {
		if err = os.Symlink(filepath.Join(base, target), filepath.Join(base, link)); err != nil {
			t.Skipf("no symbolic links here: %v", err)
		}
	}
	const unknown = -1 // an error that is no overlap
	for _, tt := range []struct {
		configDir, folder string
		want              Overlap
	}{
		{"Home/.config", "Home/notes", 0},
		{"Home/.config", "Home/.config2", 0},
		{"Home/.config", "Home/.config", FolderIsIt},
		{"Home/.config", "Home/notes/../.config/", FolderIsIt},
		{"Home/.config", "Home", FolderHoldsIt},
		{"Home/.config", ".", FolderHoldsIt},
		{"Home/.config", "Home/.config/notes", FolderIsInside},
		{"Home/.config", "Home/.config/yomihon/vault", FolderIsInside},
		{"Home/.config", "tohome", FolderHoldsIt},
		{"tohome/.config", "Home", FolderHoldsIt},
		{"tohome/.config", "Home/.config/notes", FolderIsInside},
		// The system goes up from where the link leads, not from where it stands.
		{"elsewhere/tonotes/../.config", "Home", FolderHoldsIt},
		{"elsewhere/tonotes/../.config", "elsewhere", 0},
		// It is not there yet, and is where it will be made.
		{"Home/.new/deeper", "Home", FolderHoldsIt},
		{"Home/.new/deeper", "Home/notes", 0},
		{"Home/.config", "gone", unknown},
		{"Home/.config", "dangling", unknown},
		{"Home/.config", "HOME", FolderHoldsIt},
	} {
		configDir, folder := base+"/"+tt.configDir, base+"/"+tt.folder // not joined, which would clean them
		if _, err = os.Stat(folder); tt.folder == "HOME" && err != nil {
			continue // this filesystem tells the two names apart
		}
		err = At(filepath.FromSlash(configDir)).Classify(filepath.FromSlash(folder))
		got := Overlap(0)
		if overlap, ok := errors.AsType[*OverlapError](err); ok {
			got = overlap.How
		} else if err != nil {
			got = unknown
		}
		if got != tt.want {
			t.Errorf("the folder %s and the configuration directory %s overlap as %d (%v), want %d", tt.folder, tt.configDir, got, err, tt.want)
		}
	}
	if err = (ConfigDir{}).Classify(base); err != nil {
		t.Errorf("Classify with no configuration directory = %v, want apart", err)
	}

	// What cannot be looked at is not apart.
	chmodFor(t, filepath.Join(base, "Home"), 0o000)
	if err = At(filepath.Join(base, "Home", ".config")).Classify(filepath.Join(base, "elsewhere")); err == nil {
		t.Error("Classify of a configuration directory that cannot be looked at = nil, want an error")
	}
}
