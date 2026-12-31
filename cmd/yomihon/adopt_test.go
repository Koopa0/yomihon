package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/koopa0/yomihon/internal/mark"
	"github.com/koopa0/yomihon/internal/mark/confdir"
	"github.com/koopa0/yomihon/internal/mark/machinemarks"
	"github.com/koopa0/yomihon/internal/schema"
)

const withheldNote = "Private/Secret plan.md"

var adoptedFiles = map[string]string{
	schema.ContractRelPath: marksContract,
	"Source.md":            "# Source\n\n## Chapter\n\nwords\n",
	withheldNote:           "# Secret plan\n\n## Hidden heading\n\nwords\n",
}

func earlierMarks() []machinemarks.Mark {
	return []machinemarks.Mark{
		question(withheldNote, "hidden-heading", 2),
		question("Source.md", "chapter", 1),
		question("Private/Gone.md", "lost", 3),
		{Kind: machinemarks.Thought, Path: withheldNote, Body: "SECRET thought", At: marksDay(4)},
	}
}

func TestMarksAdoptBringsAcrossWhatAFolderThatMovedHadAndNamesNoWithheldNote(t *testing.T) {
	t.Parallel()
	configDir := t.TempDir()
	root, earlier := movedFolder(t, configDir, adoptedFiles, earlierMarks()...)
	vaultBefore, configBefore := vaultState(t, root), vaultState(t, configDir)
	first := runMarksCommand(t, root, configDir, "--adopt", earlier, "--format=json")
	if first.exit != 0 || !strings.Contains(first.stderr, adoptedNotice) || strings.Count(first.stdout, "\n") != 1 || !strings.Contains(first.stdout, `"path":"Source.md","anchor":"chapter"`) {
		t.Fatalf("marks --adopt = %+v, want the one question on Source.md", first)
	}
	said := first.stdout + first.stderr + runMarksCommand(t, root, configDir, "--export").stdout
	for _, word := range []string{"SECRET", "Secret plan", "hidden-heading", "Gone", "lost"} {
		if strings.Contains(said, word) {
			t.Errorf("%q of a withheld note was printed:\n%s", word, said)
		}
	}
	held, err := openMarks(t, root, configDir).All()
	if err != nil || len(held) != len(earlierMarks()) {
		t.Errorf("the folder holds %d marks, %v; want all %d", len(held), err, len(earlierMarks()))
	}
	after := vaultState(t, root)
	for rel := range vaultBefore {
		if rel == "." || strings.HasPrefix(rel, "reader-notes") {
			delete(vaultBefore, rel)
		}
	}
	for rel := range after {
		if rel == "." || strings.HasPrefix(rel, "reader-notes") {
			delete(after, rel)
		}
	}
	assertSameVault(t, vaultBefore, after)
	configAfter := vaultState(t, configDir)
	for rel, was := range configBefore {
		if strings.HasSuffix(rel, ".jsonl") && configAfter[rel] != was {
			t.Errorf("adopting changed %s, which was kept for the earlier path", rel)
		}
	}
	if again := runMarksCommand(t, root, configDir, "--adopt", earlier, "--format=json"); again != first {
		t.Errorf("adopting twice = %+v, want %+v", again, first)
	}
}

func TestMarksAdoptRefusesWhatItCannotAdoptWithoutNamingAPath(t *testing.T) {
	t.Parallel()
	configDir := t.TempDir()
	root, _ := movedFolder(t, configDir, adoptedFiles, earlierMarks()...)
	storeOf := func(path string) *mark.Store {
		store, err := mark.Open(confdir.At(configDir), path)
		if err != nil {
			t.Fatal(err)
		}
		return store
	}
	damaged := filepath.Join(t.TempDir(), "damaged")
	writeFile(t, storeOf(damaged).Dir(), "progress.json", "not a file this wrote")
	other, still := resolved(t, t.TempDir()), resolved(t, t.TempDir())
	writeFiles(t, other, adoptedFiles)
	keep(t, other, configDir, earlierMarks()...)
	if err := storeOf(still).SetFinished("Source.md", true); err != nil {
		t.Fatal(err)
	}
	before := vaultState(t, configDir)
	for _, tt := range []struct {
		path string
		want error
	}{
		{damaged, errAdoptUnreadable},
		{other, errAdoptOther},
		{still, errAdoptStillThere},
		{"earlier/vault", errAdoptRelative},
		{resolved(t, root), errAdoptOwn},
		{filepath.Join(t.TempDir(), "never"), errAdoptNothing},
	} {
		assertMarks(t, "marks --adopt "+filepath.Base(tt.path), runMarksCommand(t, root, configDir, "--adopt", tt.path), marksResult{exit: 2, stderr: "yomihon: " + tt.want.Error() + "\n"})
	}
	after := vaultState(t, configDir)
	for rel, was := range before {
		if strings.HasSuffix(rel, ".json") && after[rel] != was {
			t.Errorf("a refusal changed %s", rel)
		}
	}
}

func resolved(t *testing.T, path string) string {
	t.Helper()
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return path
}
