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
		"bytes.\n",
	vaultsCommand: "Usage: yomihon " + vaultsCommand + " [--format json|human]\n" +
		"       yomihon " + vaultsCommand + " " + removeVerb + " [--format json|human] <name|path>\n" +
		"\n" +
		"Lists the vaults you have opened: each one's name, folder and address.\n" +
		removeVerb + " takes one out of the list and answers with it. Its marks stay where they\n" +
		"are, and are there when the folder is read again. A folder is added by\n" +
		"reading it: yomihon <dir>.\n" +
		"\n" +
		"Both write JSON when the output is not a terminal, and text when it is;\n" +
		"--format decides instead of the terminal.\n" +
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
		"A path inside a directory the rules file withholds is refused, since an\n" +
		"empty answer would read as a clean one.\n" +
		"\n" +
		"When folders.checked names directories, the frontmatter rules judge only\n" +
		"the notes in them, and a finding that touches nothing in them is reported\n" +
		"only with --all. A withheld path is never reported, even with --all.\n" +
		"\n" +
		"Writes one JSON object per line when the output is not a terminal, and a\n" +
		"human summary when it is. --format decides instead of the terminal.\n" +
		"\n" +
		"A file that could not be read is reported as scan.unreadable, an error, and\n" +
		"the rest is judged. The rules that say something is nowhere in the vault\n" +
		"are silent for that run, since that file may hold it.\n" +
		"A folder that cannot be listed stops the command, since what lies in it is\n" +
		"unknown. The folder is named, unless the rules file withholds it.\n" +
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
		"When folders.checked names directories, only the notes in them are\n" +
		"counted. A withheld path is never reported.\n" +
		"\n" +
		"A file that could not be read stops this command, since a count without it\n" +
		"would be wrong.\n" +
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
		"Where a file could not be read, the command exits 2 rather than say that no\n" +
		"note has the name.\n" +
		"\n" +
		"A note in a directory the rules file withholds is not described, neither its\n" +
		"path nor what matched, but it still counts as existing: the exit is 0.\n",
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
		"The bookmark and the finished notes are kept on this computer, under the\n" +
		"folder's path. For a folder that moved, --adopt takes the absolute path it\n" +
		"had and brings them across with the marks made here, before the list is made.\n" +
		"Marks are taken only where this folder holds the file they were written in,\n" +
		"which one that moved does. Where nothing was marked, the bookmark and the\n" +
		"finished notes are taken on your word, unless another folder is still at that\n" +
		"path. What was kept for the earlier path stays, so running it again brings\n" +
		"back a bookmark or a finished note you have cleared since. Without --adopt\n" +
		"this command writes nothing.\n" +
		"\n" +
		"Nothing in a directory the rules file withholds is listed, nor an item whose\n" +
		"title or heading links there or spells the directory's name and a slash.\n" +
		"Nothing says how much was left out. When no question is listed, one line on\n" +
		"stderr says only whether a marks file was found. A rules file has to declare\n" +
		"[privacy] before anything is listed; without a rules file nothing is withheld.\n" +
		"\n" +
		"A folder of marks, a note or a folder that cannot be read stops this command,\n" +
		"and so does a templates entry in the rules file that cannot be used. A file of\n" +
		"marks read only in part, and a note whose frontmatter cannot be read or that\n" +
		"is larger than 1 MiB, do not: the rest is listed and one line on stderr says\n" +
		"so.\n" +
		"\n" +
		"Exits 0 with the list, an empty one included, and 2 when the command itself\n" +
		"could not run, a note or a folder that could not be read included.\n" +
		"\n" +
		"--export is the one way this command prints what you wrote. It writes every\n" +
		"highlight, thought and question as Markdown to standard output, for you to\n" +
		"hand to another program: the words you chose, a link to the note relative to\n" +
		"the vault's root, and your own words, grouped as open questions, thoughts,\n" +
		"highlights and resolved questions. A mark whose files hold other versions of\n" +
		"it, from another computer or set aside on this one, is printed with each of\n" +
		"them, and a deleted one only where one of those says words it was not\n" +
		"deleted with. It takes no --format and no --adopt. The rules file withholds\n" +
		"what it withholds from the list; a note that cannot be read does not stop it,\n" +
		"and its marks are printed as they were kept.\n",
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
