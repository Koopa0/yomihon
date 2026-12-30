package vault

import (
	"path/filepath"
	"testing"
)

func TestTildeSpellsAPathUnderHomeTheWayTheReaderWritesIt(t *testing.T) {
	parent := t.TempDir()
	home := filepath.Join(parent, "home")
	link(t, parent, home)
	resolved, err := filepath.EvalSymlinks(parent)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct{ home, path, want string }{
		{home, filepath.Join(home, "notes", "vault"), filepath.Join("~", "notes", "vault")},
		{home, filepath.Join(resolved, "vault"), filepath.Join("~", "vault")},
		{home, home, "~"},
		{resolved, resolved + "2", resolved + "2"},
		{resolved, filepath.Dir(resolved), filepath.Dir(resolved)},
		{home, filepath.Join("notes", "vault"), filepath.Join("notes", "vault")},
		{home, "", ""},
		{"", parent, parent},
		{"relative", parent, parent},
	} {
		t.Setenv("HOME", tt.home)
		t.Setenv("USERPROFILE", tt.home)
		if got := Tilde(tt.path); got != tt.want {
			t.Errorf("with the home directory %q, Tilde(%q) = %q, want %q", tt.home, tt.path, got, tt.want)
		}
	}
}
