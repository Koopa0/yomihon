package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/koopa0/yomihon/internal/mark"
	"github.com/koopa0/yomihon/internal/mark/confdir"
	"github.com/koopa0/yomihon/internal/mark/machinemarks"
	"github.com/koopa0/yomihon/internal/schema"
)

const secretPlan = "Private/Secret plan.md"

func earlierMarks() []machinemarks.Mark {
	return []machinemarks.Mark{
		question("Source.md", "chapter", 1),
		question(secretPlan, "hidden-heading", 2),
		question("Private/Gone.md", "lost", 3),
		{Kind: machinemarks.Thought, Path: secretPlan, Body: "SECRET thought", At: marksDay(4)},
		{Kind: machinemarks.Thought, Path: "NotHere.md", Body: "ELSEWHERE", At: marksDay(4)},
	}
}

// TestMarksAdoptBringsAcrossWhatThisFolderHoldsAndNeitherWithholds follows the
// marks into the folder's own files and out of both commands: what the earlier
// folder withholds stays behind even where this one has no rules.
func TestMarksAdoptBringsAcrossWhatThisFolderHoldsAndNeitherWithholds(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, rules  string
		earlierStays bool // and has rules of its own
		holdsPlan    bool
	}{
		{"a folder that moved", marksContract, false, true},
		{"another folder with the same rules", marksContract, true, true},
		{"another folder, into one with no rules", "", true, true},
		{"another folder, into one that has not the note", "", true, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root, configDir := t.TempDir(), t.TempDir()
			writeFile(t, root, "Source.md", "# Source\n\n## Chapter\n\nwords\n")
			if tt.rules != "" {
				writeFile(t, root, schema.ContractRelPath, tt.rules)
			}
			if tt.holdsPlan {
				writeFile(t, root, secretPlan, "# Secret plan\n\n## Hidden heading\n\nwords\n")
			}
			var earlier string
			if tt.earlierStays {
				resolved, err := filepath.EvalSymlinks(t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				earlier = resolved
				writeFiles(t, earlier, map[string]string{schema.ContractRelPath: marksContract, "Source.md": "# Source\n", secretPlan: "# Secret plan\n", "NotHere.md": "# Not here\n"})
				keep(t, earlier, configDir, earlierMarks()...)
			} else {
				earlier = leftForAFolderThatMoved(t, configDir, earlierMarks()...)
			}
			vaultBefore, configBefore := vaultState(t, root), vaultState(t, configDir)

			got := runMarksCommand(t, root, configDir, "--adopt", earlier, "--format=json")
			if got.exit != 0 || !strings.Contains(got.stderr, adoptedNotice) || strings.Count(got.stdout, "\n") != 1 || !strings.Contains(got.stdout, `"path":"Source.md","anchor":"chapter"`) {
				t.Fatalf("marks --adopt = %+v, want the one question on Source.md", got)
			}
			var said strings.Builder
			said.WriteString(got.stdout + got.stderr + runMarksCommand(t, root, configDir, "--export").stdout)
			after := vaultState(t, root)
			for rel := range after {
				if rel != "." && !strings.HasPrefix(rel, "reader-notes") {
					continue
				}
				if strings.HasSuffix(rel, ".jsonl") {
					data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel))) // #nosec G304 -- a test's own path
					if err != nil {
						t.Fatal(err)
					}
					said.Write(data)
				}
				delete(after, rel)
			}
			for _, word := range []string{"SECRET", "ELSEWHERE", "Secret plan", "hidden-heading", "Gone", "NotHere"} {
				if strings.Contains(said.String(), word) {
					t.Errorf("%q came across:\n%s", word, said.String())
				}
			}
			delete(vaultBefore, ".")
			assertSameVault(t, vaultBefore, after)
			configAfter := vaultState(t, configDir)
			for rel, was := range configBefore {
				if strings.HasSuffix(rel, ".jsonl") && configAfter[rel] != was {
					t.Errorf("adopting changed %s, which was kept for the earlier path", rel)
				}
			}
		})
	}
}

func TestMarksAdoptRefusesWhatItCannotAdoptWithoutNamingAPath(t *testing.T) {
	t.Parallel()
	root, configDir := thoughtsFolder(t)
	earlier := leftForAFolderThatMoved(t, configDir, earlierMarks()...)
	recorded, err := mark.Open(confdir.At(configDir), earlier)
	if err != nil {
		t.Fatal(err)
	}
	if err = recorded.SetFinished("Source.md", true); err != nil {
		t.Fatal(err)
	}
	progress, err := os.ReadFile(filepath.Join(recorded.Dir(), "progress.json"))
	if err != nil {
		t.Fatal(err)
	}
	// keptAs leaves a record for a folder that is not there.
	keptAs := func(name, content string) string {
		path := filepath.Join(t.TempDir(), name)
		store, openErr := mark.Open(confdir.At(configDir), path)
		if openErr != nil {
			t.Fatal(openErr)
		}
		writeFile(t, store.Dir(), "progress.json", content)
		return path
	}
	unruled, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, unruled, schema.ContractRelPath, "not a rules file")
	own, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	before := vaultState(t, configDir)
	for _, tt := range []struct {
		path string
		want error
	}{
		{keptAs("damaged", "not a file this wrote"), errAdoptUnreadable},
		{keptAs("copied", string(progress)), errAdoptOther},
		{unruled, errAdoptRules},
		{"earlier/vault", errAdoptRelative},
		{own, errAdoptOwn},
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
