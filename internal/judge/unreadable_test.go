package judge

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// sealedNote is the note of testdata/vault-unreadable nothing is read from. No
// other note cites it, and it cites none.
const sealedNote = "Concepts/golang/Sealed.md"

// panicsParsing stands for a parser that panics on one note.
func panicsParsing(path string) actionHooks {
	return actionHooks{parseNote: func(rel string, data []byte, marks plannedMarks) note {
		if rel == path {
			panic("injected parser panic")
		}
		return parseNoteWithMarks(rel, data, marks)
	}}
}

// TestAFileNothingWasReadFrom holds a run over such a file to one notice naming
// it, to silence from the rules that conclude something is nowhere, and to
// everything else it would have said. A note whose parse panics is one.
func TestAFileNothingWasReadFrom(t *testing.T) {
	t.Parallel()

	root := fixture(t, "vault-unreadable")
	whole := slices.DeleteFunc(findings(t, root), func(f Finding) bool { return f.Path == sealedNote })
	silent := []RuleID{RuleCourseDiskMismatch, RuleCourseDiskUnlisted, RuleLinkBroken, RuleLinkTitleNotAlias, RuleProvenanceUnresolved}
	for _, rule := range silent {
		if !slices.ContainsFunc(whole, func(f Finding) bool { return f.RuleID == rule }) {
			t.Errorf("the vault never trips %s, so nothing shows it falls silent", rule)
		}
	}
	want := append(said(slices.DeleteFunc(whole, func(f Finding) bool { return slices.Contains(silent, f.RuleID) })), "scan.unreadable")
	panicked, err := run(t.Context(), t, "check", root, "", panicsParsing(sealedNote), nil)
	if err != nil {
		t.Fatal(err)
	}
	seal(t, filepath.Join(root, filepath.FromSlash(sealedNote)))
	for cause, all := range map[string][]Finding{"injected parser panic": decode(t, panicked), "permission denied": findings(t, root)} {
		if diff := cmp.Diff(want, said(all), sorted); diff != "" {
			t.Errorf("%s (-want +got):\n%s", cause, diff)
		}
		for _, f := range all {
			if f.RuleID == RuleScanUnreadable && (f.Path != sealedNote || f.Severity != SeverityError || !strings.Contains(f.Evidence, cause)) {
				t.Errorf("notice = %+v, want the note and %q", f, cause)
			}
		}
	}

	// The notice outlasts a baseline that names it.
	first, _ := check(t, &CheckOptions{Root: root})
	base := filepath.Join(t.TempDir(), "baseline.jsonl")
	if err := os.WriteFile(base, []byte(first), 0o600); err != nil {
		t.Fatal(err)
	}
	left, _ := check(t, &CheckOptions{Root: root, Baseline: base})
	if got := said(decode(t, left)); !slices.Equal(got, []string{"scan.unreadable"}) {
		t.Errorf("against its own output as the baseline the run says %v, want the notice alone", got)
	}
	// A name found is found, whatever else could not be read.
	if out, exit := exists(t, &ExistsOptions{Root: root, Name: "Slice Header"}); exit != 0 || !strings.Contains(out, "Go Slice.md") {
		t.Errorf("exists of a name that is there = %s, exit %d", out, exit)
	}
	for _, command := range []string{"coverage", "exists"} {
		if _, err := run(t.Context(), t, command, fixture(t, "vault-unreadable"), "nothing", panicsParsing(sealedNote), nil); err == nil ||
			!strings.Contains(err.Error(), sealedNote) || !strings.Contains(err.Error(), "injected parser panic") {
			t.Errorf("%s = %v, want a refusal naming the note and the cause", command, err)
		}
	}
}

// TestNothingIsSaidOfWhatAnUnreadNoteHolds holds the addresses that lead into a
// note nothing was read from, or through one, to silence.
func TestNothingIsSaidOfWhatAnUnreadNoteHolds(t *testing.T) {
	t.Parallel()

	root := folder{sealed: []string{"Notes/Sealed.md", "Other/Twin.md"}, files: map[string]string{
		"Notes/Sealed.md": "", "Notes/Twin.md": "", "Other/Twin.md": "",
		"Notes/Relay.md": "![[Sealed]]\n\n[a](#absent)\n", "Notes/Relay2.md": "![[Relay3]]\n", "Notes/Relay3.md": "![[Relay2]] ![[Sealed]]\n",
		citing: "[[Sealed#Absent]] [[Sealed#^absent]] ![[Sealed#Absent]] [[Relay#Absent]] [a](Sealed.md#Absent) [b](Sealed.md#^absent) [c](Relay.md#Absent) [d](Relay2.md#^absent) [[Twin#Absent]]\n",
	}}.write(t)
	want := []string{"collision.name twin", "scan.unreadable", "scan.unreadable"}
	if diff := cmp.Diff(want, said(findings(t, root)), sorted); diff != "" {
		t.Errorf("(-want +got):\n%s", diff)
	}
	// Nor is another note's answer given for the one that could not be read.
	deeper := folder{sealed: []string{"Notes/Sealed.md"}, files: map[string]string{"Notes/Sealed.md": "", "Deep/Notes/Sealed.md": ""}}.write(t)
	if out, err := run(t.Context(), t, "exists", deeper, "Notes/Sealed.md", actionHooks{}, nil); err == nil {
		t.Errorf("exists = %s, want a refusal", out)
	}
}

// TestNamesThatCannotBeUsed holds a file whose name yomihon cannot carry to a
// finding of its own. It stops no command.
func TestNamesThatCannotBeUsed(t *testing.T) {
	t.Parallel()

	root := folder{files: map[string]string{
		"Notes/caf\u00e9.md": "", "Notes/cafe\u0301.md": "", "Notes/bad\xff.md": "", "Notes/ok.md": "",
	}}.write(t)
	if entries, err := os.ReadDir(filepath.Join(root, "Notes")); err != nil || len(entries) != 4 {
		t.Skipf("this file system does not keep the four names apart: %v", err)
	}
	all := findings(t, root)
	if got := said(all, "scan."); len(got) != 2 {
		t.Errorf("findings = %v, want one for each name", said(all))
	}
	for _, command := range []string{"coverage", "exists"} {
		if _, err := run(t.Context(), t, command, root, "ok", actionHooks{}, nil); err != nil {
			t.Errorf("%s refuses: %v", command, err)
		}
	}
}
