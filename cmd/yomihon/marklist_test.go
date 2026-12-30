package main

import (
	"log/slog"
	"strings"
	"testing"

	"github.com/koopa0/yomihon/internal/mark/confdir"
	"github.com/koopa0/yomihon/internal/schema"
)

func TestTheMarksPageListsMarksAndThoughtsStillOpenNewestFirst(t *testing.T) {
	t.Parallel()
	root, configDir := thoughtsFolder(t)
	writeFiles(t, root, map[string]string{
		"Outside/Alternate.md":  thoughtNote("Outside the layer", 8),
		"Inside/Older.md":       thoughtNote("Older thought", 2),
		"Templates/Template.md": thoughtNote("A template", 9),
		"Inside/Done.md":        strings.Replace(thoughtNote("Done note", 9), "draft: true", "draft: false", 1),
		"Inside/Invalid.md":     strings.Replace(thoughtNote("Invalid flag", 9), "draft: true", "draft: \"true\"", 1),
		"Inside/WrongRole.md":   strings.Replace(thoughtNote("Wrong role", 9), "reflection", "other", 1),
	})
	const stray = "Visit example dot com for free prizes.md"
	keep(t, root, configDir, question("Source.md", "chapter", 7), question(stray, "", 6))
	site := openReadingSite(t, root, confdir.At(configDir), slog.New(slog.DiscardHandler))

	page := readingPage(t, site, "/marks")
	at := 0
	for _, want := range []string{"Outside the layer", "/notes/Source.md#chapter", stray, "Older thought", "Open thought"} {
		next := strings.Index(page[at:], want)
		if next < 0 {
			t.Fatalf("the marks page does not list %q after what is newer:\n%s", want, words(page))
		}
		at += next
	}
	home := homeBlock(t, readingPage(t, site, "/"), "marks")
	for address, list := range map[string]string{"/marks": page, "/": home} {
		rows := map[string]int{"/marks": 5, "/": 4}[address]
		if got := strings.Count(list, "data-mark-kind"); got != rows {
			t.Errorf("GET %s lists %d, want %d", address, got, rows)
		}
		if !strings.Contains(list, "Note not found") || strings.Contains(list, `href="/notes/Visit`) {
			t.Errorf("GET %s does not say that the note of a mark is gone, or links to it", address)
		}
		for _, closed := range []string{"A template", "Done note", "Invalid flag", "Wrong role"} {
			if strings.Contains(list, closed) {
				t.Errorf("GET %s lists %q, which is not a thought still open", address, closed)
			}
		}
	}
}

func TestMarksThatCannotBeReadAreNotAnEmptyList(t *testing.T) {
	t.Parallel()
	for _, rules := range []string{"", "not a rules file"} {
		files := map[string]string{"LooksLikeOne.md": thoughtNote("Never guessed", 1)}
		if rules != "" {
			files[schema.ContractRelPath] = rules
		}
		if page := readingPage(t, siteOf(t, files), "/marks"); !strings.Contains(page, "No marks yet") || strings.Contains(page, "Never guessed") {
			t.Errorf("with rules %q the page guesses at a thought, or does not say there are none", rules)
		}
		files["reader-notes"] = "not a folder"
		site := siteOf(t, files)
		for _, address := range []string{"/", "/marks"} {
			if page := readingPage(t, site, address); !strings.Contains(page, "Marks cannot be read right now") || strings.Contains(page, "No marks yet") {
				t.Errorf("with rules %q GET %s does not say the marks cannot be read", rules, address)
			}
		}
	}
}
