package main

import (
	"fmt"

	"github.com/koopa0/yomihon/internal/judge"
)

// parseFormat maps a --format value to its format, reporting false for a value
// that is none of json, human or md.
func parseFormat(s string) (judge.Format, bool) {
	switch s {
	case "json":
		return judge.FormatJSON, true
	case "human":
		return judge.FormatHuman, true
	case "md":
		return judge.FormatMarkdown, true
	default:
		return 0, false
	}
}

// resolveFormat picks the output format: an explicit flag wins; otherwise the
// machine format for a pipe and the human format for a terminal, so an agent
// reading a pipe gets JSON and a person at a terminal gets the readable view.
func resolveFormat(explicit *judge.Format, isTTY bool) judge.Format {
	if explicit != nil {
		return *explicit
	}
	if isTTY {
		return judge.FormatHuman
	}
	return judge.FormatJSON
}

// refuseMarkdown is the refusal for --format md on a command that has no
// markdown view.
func refuseMarkdown(command string, explicit *judge.Format) error {
	if explicit != nil && *explicit == judge.FormatMarkdown {
		return fmt.Errorf("%s does not accept --format md; use json or human", command)
	}
	return nil
}
