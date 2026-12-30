package vault

import (
	"os"
	"path/filepath"
	"testing"
)

const rulesPath = "System/schemas/vault-schema.toml"

// realPath is the folder rel of root as the reader names it, or nothing where
// rel is.
func realPath(t *testing.T, root, rel string) string {
	t.Helper()
	if rel == "" {
		return ""
	}
	resolved, err := filepath.EvalSymlinks(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

// A folder that is part of a vault is under that vault's rules, which may
// withhold some of it, so opening the folder alone has to find them. What might
// hold them counts as holding them.
func TestAncestorHoldsFindsTheRulesAFolderIsUnder(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct{ file, link, target, open, want string }{
		"in the folder above":                    {file: "v/" + rulesPath, open: "v/Diary", want: "v"},
		"two folders above":                      {file: "v/" + rulesPath, open: "v/Diary/2026", want: "v"},
		"in other letter cases":                  {file: "v/system/Schemas/VAULT-SCHEMA.TOML", open: "v/Diary", want: "v"},
		"a folder in the file's place":           {file: "v/" + rulesPath + "/inner.md", open: "v/Diary", want: "v"},
		"a file in the folder's place":           {file: "v/System", open: "v/Diary", want: "v"},
		"through a link":                         {file: "elsewhere/schemas/vault-schema.toml", link: "v/System", target: "elsewhere", open: "v/Diary", want: "v"},
		"beside the folder, not above":           {file: "v/" + rulesPath, open: "w"},
		"opened through a link in another place": {file: "v/" + rulesPath, link: "w/Diary", target: "v/Diary", open: "w/Diary", want: "v"},
		"linked to in a vault":                   {file: "v/" + rulesPath, link: "v/Diary", target: "w/Diary", open: "v/Diary", want: "v"},
		"another System folder":                  {file: "v/System/notes.md", open: "v/Diary"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			write(t, root, tt.file, "")
			if tt.link != tt.open {
				write(t, root, tt.open+"/a.md", "")
			}
			if tt.link != "" {
				write(t, root, tt.target+"/a.md", "")
				link(t, filepath.Join(root, tt.target), filepath.Join(root, tt.link))
			}
			got, err := open(t, filepath.Join(root, tt.open)).AncestorHolds(rulesPath)
			if want := realPath(t, root, tt.want); err != nil || got != want {
				t.Errorf("AncestorHolds = %q, %v, want %q", got, err, want)
			}
		})
	}
}

// A folder that cannot be listed is an error and not a no.
func TestAncestorHoldsOfAFolderThatCannotBeListed(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	write(t, root, "v/Diary/a.md", "")
	reader := open(t, filepath.Join(root, "v", "Diary"))
	forbid(t, filepath.Join(root, "v"), 0o111)
	if got, err := reader.AncestorHolds(rulesPath); err == nil {
		t.Errorf("AncestorHolds = %q, nil, want an error", got)
	}
}

// The other way round, a folder that holds a vault holds what that vault's
// rules withhold.
func TestHoldsBelowFindsAVaultInTheFolder(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		files        []string
		link, ignore string
		want         string
	}{
		"the folder itself":                 {files: []string{rulesPath}, want: "."},
		"a vault":                           {files: []string{"v/" + rulesPath}, want: "v"},
		"deep in the folder":                {files: []string{"a/b/c/" + rulesPath}, want: "a/b/c"},
		"in other letter cases":             {files: []string{"v/system/Schemas/VAULT-SCHEMA.TOML"}, want: "v"},
		"through a link":                    {files: []string{"elsewhere/schemas/vault-schema.toml"}, link: "v/System", want: "v"},
		"with the rules left out by a rule": {files: []string{"v/" + rulesPath}, ignore: "schemas/\n", want: "v"},
		"a vault in a vault":                {files: []string{"v/" + rulesPath, "v/Diary/inner/" + rulesPath}, want: "v"},
		"a file in the folder's place":      {files: []string{"v/System/schemas"}, want: "v"},
		"no rules":                          {files: []string{"v/System/notes.md"}},
		"in a folder no scan enters":        {files: []string{".hidden/" + rulesPath, "Skipped/" + rulesPath}, ignore: "Skipped/\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root, reader := vaultOf(t, tt.files...)
			write(t, root, ".gitignore", tt.ignore)
			if tt.link != "" {
				link(t, filepath.Join(root, "elsewhere"), filepath.Join(root, tt.link))
			}
			got, err := reader.HoldsBelow(t.Context(), rulesPath)
			if want := realPath(t, root, tt.want); err != nil || got != want {
				t.Errorf("HoldsBelow = %q, %v, want %q", got, err, want)
			}
		})
	}
}

func TestHoldsBelowOfAFolderThatCannotBeListed(t *testing.T) {
	t.Parallel()
	for _, folder := range []string{"v", "v/System", "v/Diary"} {
		t.Run(folder, func(t *testing.T) {
			t.Parallel()
			root, reader := vaultOf(t, "v/System/notes.md", "v/Diary/b.md")
			forbid(t, filepath.Join(root, filepath.FromSlash(folder)), 0)
			if got, err := reader.HoldsBelow(t.Context(), rulesPath); err == nil {
				t.Errorf("HoldsBelow = %q, nil, want an error", got)
			}
		})
	}
}

// The first look puts a watch on every later scan: a vault that comes to be in
// the folder while it is open is found when a scan enters it, and stays found.
func TestAWatchFindsWhatALaterScanEnters(t *testing.T) {
	t.Parallel()
	root, reader := vaultOf(t, "a.md")
	watched := func(when, want string) {
		t.Helper()
		if got, err := reader.Watched(); err != nil || got != want {
			t.Errorf("%s Watched = %q, %v, want %q", when, got, err, want)
		}
	}
	if held, err := reader.HoldsBelow(t.Context(), rulesPath); err != nil || held != "" {
		t.Fatalf("HoldsBelow = %q, %v, want none", held, err)
	}
	write(t, root, "Later/"+rulesPath, "")
	later := realPath(t, root, "Later")
	watched("before a scan", "")
	available(t, reader)
	watched("after it", later)
	if err := os.RemoveAll(later); err != nil {
		t.Fatal(err)
	}
	available(t, reader)
	watched("once it is gone", later)
}

func TestAWatchFailsWhereALaterScanCannotLook(t *testing.T) {
	t.Parallel()
	root, reader := vaultOf(t, "Later/a.md")
	reader.WatchFor(rulesPath)
	forbid(t, filepath.Join(root, "Later"), 0)
	available(t, reader)
	if held, err := reader.Watched(); err == nil {
		t.Errorf("Watched = %q, nil, want an error", held)
	}
}
