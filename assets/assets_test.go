package assets

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// What was fetched or generated is not edited by hand, and each directory of it
// lists the checksums that say so.
func TestCommittedFilesMatchTheirChecksumLists(t *testing.T) {
	t.Parallel()
	beside := map[string]bool{"SHA256SUMS": true, "README.md": true, "LICENSE.txt": true}
	for _, dir := range []string{"icons", "art", "fonts", "js/mermaid"} {
		listed, err := Files.ReadFile(dir + "/SHA256SUMS")
		if err != nil {
			t.Fatal(err)
		}
		var held strings.Builder
		err = fs.WalkDir(Files, dir, func(name string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || beside[path.Base(name)] {
				return err
			}
			data, err := Files.ReadFile(name)
			fmt.Fprintf(&held, "%x  %s\n", sha256.Sum256(data), strings.TrimPrefix(name, dir+"/"))
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if diff := cmp.Diff(string(listed), held.String()); diff != "" {
			t.Errorf("%s (-listed +committed):\n%s", dir, diff)
		}
	}
}

// The binary is what is handed on, so the notices the licences ask for have to
// be inside it.
func TestVendoredFilesCarryTheirLicences(t *testing.T) {
	t.Parallel()
	for file, notice := range map[string]string{
		"fonts/LICENSE.txt":  "SIL OPEN FONT LICENSE",
		"js/mermaid/LICENSE": "The MIT License",
		"css/reset.css":      "Copyright (c) Tailwind Labs, Inc.",
	} {
		text, err := Files.ReadFile(file)
		if err != nil || !strings.Contains(string(text), notice) {
			t.Errorf("%s does not carry %q (%v)", file, notice, err)
		}
	}
}

// An icon is drawn by a rule that names it, and one without a rule is a blank
// square on a button.
func TestEveryIconHasTheRuleThatDrawsIt(t *testing.T) {
	t.Parallel()
	css, err := Files.ReadFile("css/art.css")
	if err != nil {
		t.Fatal(err)
	}
	icons, err := fs.Glob(Files, "icons/*.png")
	if err != nil || len(icons) == 0 {
		t.Fatalf("there are no icons (%v)", err)
	}
	for _, icon := range icons {
		name := strings.TrimSuffix(path.Base(icon), ".png")
		if want := ".y-icon[data-icon='" + name + "'] {\n  mask-image: url('/static/" + icon + "');"; !strings.Contains(string(css), want) {
			t.Errorf("art.css has no rule drawing %s", icon)
		}
	}
}
