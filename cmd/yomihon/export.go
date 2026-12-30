package main

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/koopa0/yomihon/internal/egress"
	"github.com/koopa0/yomihon/internal/mark"
	"github.com/koopa0/yomihon/internal/mark/machinemarks"
	"github.com/koopa0/yomihon/internal/note"
	"github.com/koopa0/yomihon/internal/snapshot"
	"github.com/koopa0/yomihon/internal/ui/pages"
	"github.com/koopa0/yomihon/internal/wording"
)

// marks --export is the command that hands the reader's own words to a
// program: every mark, as a quotation of the place it is from and what the
// reader wrote there, in Markdown, to the standard output. The reader typing
// the flag is the consent, so there is no second switch. Without it the
// command never prints a word the reader wrote.
//
// It is built on the same gate as the list and does not share the list's
// refusal for a note it cannot read. That refusal is there because an unread
// note could be a thought still open; the export lists only what the machine
// files hold, and the gate asks only a path and words, so a note that cannot
// be read does not make its marks disappear.

const (
	// exportTitle is the one line of a heading the export has of its own. The
	// command line speaks English only, so these are not in the wording package;
	// the words of the groups, which a page copying a group says too, are.
	exportTitle = "# Marks"
	// exportNone is all an export of a vault with no marks says after its title.
	exportNone = "No marks."

	// exportIncomplete is the line for a marks file that could not be read,
	// said in place of a count, since a count would say how much sits where it
	// cannot be seen. The rest of the marks are still printed.
	exportIncomplete = "Some marks could not be read; this export may be incomplete."

	// The words of the other values of a mark. They say what a value is and when
	// it was written, and nothing of which computer wrote it.
	exportOtherOne   = "Other version:"
	exportOtherMany  = "Other versions:"
	exportDeleted    = "deleted."
	exportTimeLayout = "2006-01-02 15:04 UTC"
)

// stateWord is what a value of a mark is, in a line that lists the values.
func stateWord(m *machinemarks.Mark) string {
	if note.KindOf(m) == pages.MarkResolved {
		return "resolved question"
	}
	return string(m.Kind)
}

// exportedMark is one mark and the values of it that do not count: the other
// side of a conflict, and the values this computer set aside.
type exportedMark struct {
	mark   machinemarks.Mark
	others []machinemarks.Line
}

// exportMarks writes the export. notices are the lines that go to stderr beside
// it.
func (r *marksRequest) exportMarks(_ context.Context, v *openedVault) (data []byte, notices []string, err error) {
	store, err := mark.Open(r.configDir, v.source.Name())
	if err != nil {
		return nil, nil, errMarksUnreadable
	}
	x := &exporter{snap: v.snap, gate: v.gate, lang: wording.En, cite: note.Citer(v.snap, v.allowed, wording.En)}
	marks, incomplete, err := x.gather(mark.OpenVaultMarks(store, v.source, slog.New(slog.DiscardHandler)))
	if err != nil {
		return nil, nil, errMarksUnreadable
	}
	if v.gate.WithoutRules() {
		notices = append(notices, egress.NoRulesFile)
	}
	if incomplete {
		notices = append(notices, exportIncomplete)
	}
	// What a terminal would act on is made visible last, once Markdown's own
	// escapes are written.
	return []byte(egress.Text(x.write(marks))), notices, nil
}

// exporter writes the marks of one vault under its privacy gate.
type exporter struct {
	snap *snapshot.Generation
	gate *egress.Gate
	// lang is the language the export is written in: the command line speaks
	// English only, and a page that copies a group is handed the reader's.
	lang wording.Lang
	cite func(*machinemarks.Mark) (note.Citation, bool)
}

// citation is the mark as it is written out, and false when the gate withholds
// it: its note is in withheld ground, the words may be those of a withheld note
// it embeds, or its title, its section, the words the reader chose or the words
// they wrote spell withheld ground. The gate is asked of the path before anything
// is resolved from it, and of every text that would be printed.
func (x *exporter) citation(m *machinemarks.Mark) (note.Citation, bool) {
	cite, ok := x.cite(m)
	if !ok {
		return note.Citation{}, false
	}
	reading, _ := x.snap.Note(m.Path)
	for _, text := range []string{cite.Title, cite.Section, cite.Quote, cite.Words} {
		if text != "" && x.gate.Spells(text, reading.Body, x.snap) {
			return note.Citation{}, false
		}
	}
	return cite, true
}

// gather reads every mark the gate lets out, with the values of it that do
// not count, in the order the groups print them. A mark is withheld whole when
// any value of it is. incomplete says a file of marks could not be read in full.
func (x *exporter) gather(kept *mark.VaultMarks) (marks []exportedMark, incomplete bool, err error) {
	view, err := kept.View()
	if err != nil {
		return nil, false, err
	}
	setAside, asideErr := kept.SetAside()
	aside := map[string][]machinemarks.Line{}
	for i := range setAside {
		aside[setAside[i].ID] = append(aside[setAside[i].ID], setAside[i])
	}
	for _, values := range view.All() {
		all := slices.Concat(values, aside[values[0].ID])
		others := otherValues(all)
		if values[0].Deleted {
			others = wordsNotDeleted(&values[0], others)
		}
		if (values[0].Deleted && len(others) == 0) || x.withholds(all) {
			continue
		}
		marks = append(marks, exportedMark{mark: values[0].Mark, others: others})
	}
	slices.SortStableFunc(marks, func(a, b exportedMark) int {
		return cmp.Or(cmp.Compare(exportRank(&a.mark), exportRank(&b.mark)), a.mark.At.Compare(b.mark.At), strings.Compare(a.mark.ID, b.mark.ID))
	})
	return marks, len(view.Problems) > 0 || asideErr != nil, nil
}

// withholds says the gate keeps one of values in.
func (x *exporter) withholds(values []machinemarks.Line) bool {
	for i := range values {
		if _, ok := x.citation(&values[i].Mark); !ok {
			return true
		}
	}
	return false
}

// exportRank is where the group of a mark stands in an export: what the reader
// still has to answer comes first.
func exportRank(m *machinemarks.Mark) int { return slices.Index(pages.MarkKinds, note.KindOf(m)) }

// otherValues are the values of a mark that do not count, newest first, where
// values are all of it with the one that counts first. A value that says what an
// earlier one said, or what the mark says, is not said twice.
func otherValues(values []machinemarks.Line) []machinemarks.Line {
	others := slices.Clone(values[1:])
	slices.SortStableFunc(others, func(a, b machinemarks.Line) int { return machinemarks.Compare(&b, &a) })
	seen := map[string]bool{valueKey(&values[0].Mark): true}
	return slices.DeleteFunc(others, func(l machinemarks.Line) bool {
		key := valueKey(&l.Mark)
		defer func() { seen[key] = true }()
		return seen[key]
	})
}

// wordsNotDeleted is what an export prints of a deleted mark, which is nothing
// unless one of others says words the deletion does not carry: another computer
// may have written them before it knew of the deletion. The deletion is then
// printed first, as a value like them.
func wordsNotDeleted(deletion *machinemarks.Line, others []machinemarks.Line) []machinemarks.Line {
	others = slices.DeleteFunc(others, func(l machinemarks.Line) bool {
		return l.Deleted || l.Body == "" || l.Body == deletion.Body
	})
	if len(others) == 0 {
		return nil
	}
	return slices.Insert(others, 0, *deletion)
}

// valueKey is what a value says, for telling one that repeats another: its
// words and where it stands. A side that says the same words of another note,
// or of another place in the note, is where the mark stood on another
// computer, and is not said twice only when it stood in the same place.
func valueKey(m *machinemarks.Mark) string {
	if m.Deleted {
		return "deleted"
	}
	return fmt.Sprintf("%s\x00%t\x00%s\x00%s\x00%s", m.Kind, m.Resolved.IsZero(), m.Body, m.Path, m.Anchor)
}

// write is the export as the Markdown it is handed over as.
func (x *exporter) write(marks []exportedMark) string {
	var b strings.Builder
	b.WriteString(exportTitle + "\n\n" + wording.ExportLede.In(x.lang) + "\n")
	if len(marks) == 0 {
		b.WriteString("\n" + exportNone + "\n")
		return b.String()
	}
	for _, kind := range pages.MarkKinds {
		first := true
		for i := range marks {
			if note.KindOf(&marks[i].mark) != kind {
				continue
			}
			if first {
				b.WriteString("\n## " + kind.Heading().In(x.lang) + "\n")
				first = false
			}
			b.WriteString("\n" + x.entry(&marks[i]) + "\n")
		}
	}
	return b.String()
}

// entry is one mark: its citation, and the other values of it after. A deleted
// one is cited without the words it was deleted with.
func (x *exporter) entry(e *exportedMark) string {
	cite, ok := x.citation(&e.mark)
	if !ok {
		// The gate was asked of this mark when it was read, and nothing it
		// answers changes while one export is made.
		panic("main: a mark the gate let in is withheld")
	}
	if e.mark.Deleted {
		cite.Words = ""
	}
	text := note.Cite(&cite, x.lang, func(markdown string) string {
		return x.snap.Render(e.mark.Path, markdown, x.lang).HTML
	})
	if len(e.others) == 0 {
		return text
	}
	var b strings.Builder
	b.WriteString(text + "\n\n")
	heading := exportOtherMany
	if len(e.others) == 1 {
		heading = exportOtherOne
	}
	b.WriteString(heading + "\n")
	for i := range e.others {
		b.WriteString(x.otherLine(&e.others[i], &e.mark) + "\n")
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// otherLine is one value of a mark that does not count, as an item of a list:
// when it was written, what it is, where it stood when that is not where the
// mark stands, and the reader's words in it.
func (x *exporter) otherLine(v *machinemarks.Line, shown *machinemarks.Mark) string {
	line := "- " + v.Written.Format(exportTimeLayout) + ": "
	if v.Deleted {
		return line + exportDeleted
	}
	line += stateWord(&v.Mark) + "."
	if v.Path != shown.Path || v.Anchor != shown.Anchor {
		// The place is written as every place is, and the gate was asked of it
		// with the rest of the value when the mark was read.
		cite, ok := x.citation(&v.Mark)
		if !ok {
			panic("main: a value the gate let in is withheld")
		}
		place := note.Cite(&note.Citation{Title: cite.Title, Path: cite.Path, Section: cite.Section}, x.lang, func(markdown string) string {
			return x.snap.Render(v.Path, markdown, x.lang).HTML
		})
		line += " " + place
		if words := splitWords(v.Body); len(words) > 0 {
			line += "\n  " + strings.Join(words, "\n  ")
		}
		return line
	}
	words := splitWords(v.Body)
	if len(words) == 0 {
		return line
	}
	// Continuing lines are indented under the item, so that words that look like
	// a heading or a list are the item's own.
	return line + " " + strings.Join(words, "\n  ")
}

// splitWords is the lines of text, whichever way each one ends.
func splitWords(text string) []string {
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text)
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return nil
	}
	return lines
}
