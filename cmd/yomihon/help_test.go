package main

import (
	"testing"
)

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
