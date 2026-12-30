package main

import (
	"slices"
	"strings"
	"testing"
)

// TestTheRetiredCommandNameStaysAnAliasOfMarks holds the compatibility of the
// command's old name for the scripts and agent instructions that still call it:
// it dispatches to the same command with the same arguments and prints the same
// help, however the help is asked for.
func TestTheRetiredCommandNameStaysAnAliasOfMarks(t *testing.T) {
	t.Parallel()

	command, args := dispatch([]string{"left-open", "--root", "vault"})
	if command != "marks" || !slices.Equal(args, []string{"--root", "vault"}) {
		t.Errorf("dispatch(left-open --root vault) = %q, %q, want marks, [--root vault]", command, args)
	}

	want, handled, err := helpRequest([]string{"marks", "--help"})
	if err != nil || !handled || !strings.Contains(want, "Usage: yomihon marks") {
		t.Fatalf("helpRequest(marks --help) = %q, %v, %v, want the marks usage", want, handled, err)
	}
	for _, asked := range [][]string{{"left-open", "--help"}, {"left-open", "-h"}, {"help", "left-open"}} {
		got, handled, err := helpRequest(asked)
		if err != nil || !handled {
			t.Errorf("helpRequest(%q) = handled %v, error %v, want it answered", asked, handled, err)
			continue
		}
		if got != want {
			t.Errorf("helpRequest(%q) differs from the help of marks:\n%s", asked, got)
		}
	}
}

// Help asked for part way through a command is that command's, and reading a
// folder is serve. What follows -- is a name and not a request.
func TestHelpAskedForPartWayThroughACommandIsAnswered(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	for _, test := range []struct {
		args  []string
		topic string
	}{
		{[]string{"check", "--root", "notes", "--help"}, "check"},
		{[]string{"marks", "--root", "notes", "-h"}, "marks"},
		{[]string{"vaults", "remove", "--help"}, "vaults"},
		{[]string{"help", "vaults", "remove"}, "vaults"},
		{[]string{folder, "--help"}, "serve"},
	} {
		text, handled, err := helpRequest(test.args)
		if err != nil || !handled || text != commandHelp[test.topic] {
			t.Errorf("helpRequest(%q) = %.40q, %v, %v; want the help of %s", test.args, text, handled, err, test.topic)
		}
	}
	for _, args := range [][]string{{"exists", "--", "--help"}, {"exists", "help"}, {"chekc", "--help"}} {
		if text, handled, err := helpRequest(args); handled || err != nil {
			t.Errorf("helpRequest(%q) = %.40q, %v, %v; want it left to the command", args, text, handled, err)
		}
	}
}
