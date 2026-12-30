package main

import (
	"fmt"
	"strings"
)

const topLevelHelp = `Usage:
  yomihon [<dir>]                    read a folder
  yomihon serve [<dir>]              the same, for a folder named like a command

About the vault:
  yomihon check [<path>...]          report broken links and frontmatter problems
  yomihon coverage                   count the concepts an index lists, and those none does
  yomihon exists <name>              say whether a note already has this name

About the reader:
  yomihon ` + marksCommand + `                      list your questions and draft thoughts; --export prints your words
  yomihon ` + vaultsCommand + `                     list the vaults you have opened
  yomihon ` + vaultsCommand + ` ` + removeVerb + ` <name|path>  take one out of that list
  yomihon ` + approveFigureCommand + ` <path>      let a figure's scripts run
  yomihon ` + revokeFigureCommand + ` <path>       stop them again

  yomihon ` + versionCommand + `                    print which yomihon this is

A command that reads a folder reads the one you are in, or the one --root <dir> names.
Use "yomihon <command> --help" for the rest of what a command takes.
`

var commandHelp = map[string]string{
	"serve": "Usage: yomihon [<dir>]  —  or  yomihon serve [<dir>]\n" +
		"\n" +
		"Reads the folder named on the line, or the one you are standing in.\n" +
		"yomihon serve --root <dir> reads the same folder as yomihon serve <dir>.\n" +
		"Serves it on 127.0.0.1:$YOMIHON_PORT (default " + defaultPort + ").\n" +
		"\n" +
		"A folder you read joins the list of vaults, each on a port of its own, the\n" +
		"first on the one above and the others above that. While a yomihon is\n" +
		"running, yomihon <dir> gives it the folder and prints the folder's address.\n" +
		"Where the list cannot be written the folder is read on its own.\n" +
		"\n" +
		"A file larger than 1 MiB is not read as characters: the page names the\n" +
		"bytes. An in-place rewrite that keeps the same\n" +
		"inode, mode, size and mtime can stay stale for about an hour; an ordinary\n" +
		"save that changes size or mtime rebuilds at once.\n",
	vaultsCommand: "Usage: yomihon " + vaultsCommand + " [--format json|human]\n" +
		"       yomihon " + vaultsCommand + " " + removeVerb + " <name|path>\n" +
		"\n" +
		"Lists the vaults you have opened: each one's name, folder and address.\n" +
		"Writes a JSON array when the output is not a terminal, and a table when it\n" +
		"is; --format decides instead of the terminal.\n" +
		"\n" +
		removeVerb + " takes one out of the list. Its marks stay where they are, and are there\n" +
		"when the folder is read again. A folder is added by reading it: yomihon <dir>.\n" +
		"\n" +
		"Both work with or without a running yomihon. One that serves a vault goes on\n" +
		"serving it after it is removed, until you stop yomihon.\n",
	versionCommand: "Usage: yomihon " + versionCommand + "\n" +
		"\n" +
		"Prints the version of this yomihon and the system it was built for, as\n" +
		"yomihon --version does. A build made between two releases gives its commit.\n",
	"check": "Usage: yomihon check [--root <dir>] [--format json|human|md] [--all] [--deny <severity|rule-id>]... [--baseline <file>] [path...]\n" +
		"\n" +
		"--root is the vault to judge; without it, the folder you are standing in is\n" +
		"the vault. A [path...] is not a second way to say that: each one narrows the\n" +
		"judging to part of that vault and is written the way the vault spells it,\n" +
		"relative to its root — \"Notes\" or \"Notes/topic.md\". With none, the whole\n" +
		"vault is judged.\n" +
		"\n" +
		"  yomihon check --root ~/vault              the whole vault\n" +
		"  yomihon check --root ~/vault Notes        one folder of it\n" +
		"\n" +
		"A path inside a directory the rules withhold from agent-facing output\n" +
		"is refused rather than judged: that ground is scanned, but nothing from it\n" +
		"can be reported, and an empty answer would read as a clean verdict.\n" +
		"\n" +
		"When folders.checked names directories, the frontmatter schema rules\n" +
		"judge those files; a file outside them is still scanned for links, but is\n" +
		"not held to the schema. When the list is omitted or empty, every note is\n" +
		"held to the schema.\n" +
		"\n" +
		"The default check keeps findings that touch that same layer; --all restores\n" +
		"findings that only touch paths outside it. Privacy is a different cut: a\n" +
		"withheld path is never reported, even with --all.\n" +
		"\n" +
		"Writes one JSON object per line when the output is not a terminal, and a\n" +
		"human summary when it is. --format decides instead of the terminal.\n" +
		"\n" +
		"A file the scan saw and the read could not open is reported as an error\n" +
		"finding named scan.unreadable, and the rest of the vault is judged. The\n" +
		"rules that conclude something is nowhere in the vault report nothing for\n" +
		"that run, since the file nobody read may hold it, and the finding says so.\n" +
		"In a folder with no rules file, a folder inside it that cannot be listed\n" +
		"stops the command and is named: a rules file may lie there.\n" +
		"\n" +
		"Exits 0 when nothing named by --deny was found, 1 when something was, and\n" +
		"2 when the command itself could not run. Findings alone do not fail the\n" +
		"command: without --deny it reports and exits 0, an unreadable file\n" +
		"included.\n",
	"coverage": "Usage: yomihon coverage [--root <dir>] [--format json|human]\n" +
		"\n" +
		"Writes a compact JSON object when the output is not a terminal, and a\n" +
		"human summary when it is; --format decides instead of the terminal.\n" +
		"\n" +
		"When folders.checked names directories, only that layer is tallied.\n" +
		"A concept or index outside it cannot change a public concept's mount\n" +
		"state. When the list is omitted or empty, the whole vault is counted.\n" +
		"A withheld path is never reported.\n" +
		"\n" +
		"A census is an answer about the whole vault, so a file the read could not\n" +
		"open stops this command where it lets check report and go on: there is no\n" +
		"count that means \"except for the part I could not read\".\n" +
		"\n" +
		"Exits 0 — coverage reports state, it never gates — and 2 when the\n" +
		"command itself could not run, an unreadable file included.\n",
	"exists": "Usage: yomihon exists [--root <dir>] [--format json|human] <name>\n" +
		"\n" +
		"Writes a compact JSON object when the output is not a terminal, and a\n" +
		"human answer when it is; --format decides instead of the terminal.\n" +
		"\n" +
		"A name is compared with each note's file name, path, title and aliases, in\n" +
		"any letter case; near_matches lists the notes whose name is the same but\n" +
		"for its width, such as fullwidth letters, and is not an answer.\n" +
		"\n" +
		"Exits 0 when a note for the name exists and 1 when none does, so a\n" +
		"caller can gate a write-if-absent on the exit code alone; 2 when the\n" +
		"command itself could not run, an empty name or one written as [[Start]]\n" +
		"included.\n" +
		"\n" +
		"A note that answers still answers when some other file could not be read.\n" +
		"\"None does\" is the answer that needs the whole vault, so where a read\n" +
		"failed it is refused with 2 rather than given, and nothing gates a write\n" +
		"on an absence nobody could establish.\n" +
		"\n" +
		"A note inside a directory the rules withhold from agent-facing output\n" +
		"is never described here — no path, no matched field. It still answers:\n" +
		"the exit stays 0, so a write-if-absent gated on it does not create a\n" +
		"second note under a withheld note's own name.\n",
	marksCommand: "Usage: yomihon " + marksCommand + " [--root <dir>] [--format json|human] [--adopt <earlier path>] [--export]\n" +
		"\n" +
		"Lists the marks in a vault: the questions you marked, and your thoughts that\n" +
		"still declare draft: true — newest first, as My marks shows them.\n" +
		"\n" +
		"Marks are in the vault, under reader-notes/.yomihon/marks/, one file for each\n" +
		"computer, and go where the vault goes. A mark whose note or heading is gone is\n" +
		"still listed, with lost saying which and its anchor left empty; nothing here\n" +
		"removes it. A mark in a folder the rules leave out of the scan is not listed.\n" +
		"\n" +
		"Writes one JSON object per line when the output is not a terminal, and a\n" +
		"human list when it is; --format decides instead of the terminal.\n" +
		"\n" +
		"The bookmark and the notes finished are kept on this computer instead, with\n" +
		"a copy of what this computer has marked, found by the folder's path as it is\n" +
		"spelled, so a folder that moved has none of them. --adopt takes the path it\n" +
		"had, as an absolute path spelled as it was, and brings them across before the\n" +
		"list is made, but only what is on a note this folder holds and the rules let\n" +
		"be read. Where a folder still stands at the earlier path, its rules are asked\n" +
		"as well. What was kept for the earlier path is not changed or removed. Running\n" +
		"it again brings back a bookmark or a finished note cleared here since, and\n" +
		"not a mark removed here. It is the one thing this command writes: this\n" +
		"computer's own file of marks in the vault, and the reader's own configuration\n" +
		"directory.\n" +
		"\n" +
		"Nothing under a directory the rules withhold from agent-facing output\n" +
		"is listed, nor an item whose title or heading links there in any link\n" +
		"syntax or spells a withheld directory's name and a slash, read past case,\n" +
		"fullwidth forms, character references, percent-escapes, and characters\n" +
		"that draw nothing or only mark another. A look-alike letter of another\n" +
		"script is not recognised. Plain words that only share a withheld note's\n" +
		"file name are listed as written.\n" +
		"Nothing says how much was left out. When no question is listed, one line\n" +
		"on stderr says only whether a marks file was found. A folder with no rules\n" +
		"file withholds nothing; a rules file has to declare [privacy] before anything\n" +
		"is listed.\n" +
		"\n" +
		"A list that leaves out what could not be read would read as complete, so a\n" +
		"reader folder that cannot be read stops this command, and so does a note or a\n" +
		"folder outside withheld ground that could not be. Where one file of marks\n" +
		"could not be read in full, the rest is listed and one line on stderr says the\n" +
		"list may be incomplete. A note there whose frontmatter\n" +
		"could not be read, or one larger than 1 MiB, may be a thought still open: the\n" +
		"list is given without it, and one line on stderr names it. A templates entry\n" +
		"in the rules file that cannot be used stops it too, since a template could\n" +
		"then be listed as a thought.\n" +
		"\n" +
		"Exits 0 with the list, an empty one included, and 2 when the command itself\n" +
		"could not run, a note or a folder that could not be read included.\n" +
		"\n" +
		"--export is the one way this command prints what you wrote. It writes every\n" +
		"highlight, thought and question as Markdown to standard output, for you to\n" +
		"hand to another program: the words you chose, a link to the note relative to\n" +
		"the vault's root, and your own words, grouped as open questions, thoughts,\n" +
		"highlights and resolved questions. A mark that two computers changed\n" +
		"differently is printed with every version, and so are the values this\n" +
		"computer set aside. It takes no --format and no --adopt, and writes nothing.\n" +
		"The rules apply as they do to the list; a note this command could not read\n" +
		"does not stop it, and its marks are printed as they were kept. When a file\n" +
		"of marks could not be read, the rest is printed and one line on stderr says\n" +
		"export may be incomplete.\n",
	approveFigureCommand: "Usage: yomihon " + approveFigureCommand + " [--root <dir>] <path>\n" +
		"\n" +
		"Approves one figure, by its exact bytes, to run its scripts on the reading\n" +
		"page. <path> is the .html file as the vault spells it, relative to its root,\n" +
		"such as \"Notes/figures/replication.html\".\n" +
		"\n" +
		"Shows what it is about to approve, then asks you to type the first 8\n" +
		"characters of its SHA-256. The record is kept on this machine, outside the\n" +
		"vault. Any change to the file, one byte included, lapses the approval, and the\n" +
		"figure goes back to running without its scripts.\n" +
		"\n" +
		"An approved figure's scripts run in your browser and can reach the network;\n" +
		"yomihon itself still makes no network request.\n" +
		"\n" +
		"Needs a person at a terminal: when standard input or output is not a\n" +
		"terminal it approves nothing. Exits 0 when the figure was approved, 1 when\n" +
		"you did not confirm or there is nothing to approve, and 2 when the command\n" +
		"itself could not run.\n",
	revokeFigureCommand: "Usage: yomihon " + revokeFigureCommand + " [--root <dir>] <path>\n" +
		"\n" +
		"Removes the approval for one figure, so its scripts stop running the next\n" +
		"time its page is loaded. The file itself is not touched. A figure with no\n" +
		"approval is reported as such, and the command still exits 0.\n" +
		"\n" +
		"Exits 0, and 2 when the command itself could not run.\n",
}

// helpRequest answers a request for help: --help or -h anywhere before a --, or
// the word help before a command. A command answers with its own help, and a
// folder with that of reading one.
func helpRequest(args []string) (text string, handled bool, err error) {
	if len(args) == 0 {
		return "", false, nil
	}
	topic, byWord := args, args[0] == "help"
	switch {
	case byWord:
		topic = args[1:]
	case !asksForHelp(args):
		return "", false, nil
	}
	if len(topic) == 0 || strings.HasPrefix(topic[0], "-") {
		return topLevelHelp, true, nil
	}
	command, _ := dispatch(topic)
	if text, ok := commandHelp[command]; ok {
		return text, true, nil
	}
	if byWord {
		return "", true, fmt.Errorf("unknown help topic %q", topic[0])
	}
	return "", false, nil
}

func asksForHelp(args []string) bool {
	for _, arg := range args {
		switch arg {
		case "--":
			return false
		case "--help", "-h":
			return true
		}
	}
	return false
}
