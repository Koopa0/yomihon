package note_test

import (
	"testing"

	"github.com/koopa0/yomihon/internal/mark"
	"github.com/koopa0/yomihon/internal/mark/machinemarks"
	"github.com/koopa0/yomihon/internal/note"
	"github.com/koopa0/yomihon/internal/wording"
)

// The routes that change marks and the bookmark ask these two what a note is.
func TestOnlyANoteAReaderCanOpenHasPlacesAndWords(t *testing.T) {
	const source = "---\ntype: lesson\n---\n# Title\n\n## Part\n\nWords.\n"
	reader := note.New(sources(t, writeNotes(t, map[string]string{"Source.md": source, "Source.txt": "text\n"}), rules(t)))
	for place, want := range map[[2]string]bool{
		{"Source.md", ""}: true, {"Source.md", "title"}: true, {"Source.md", "part"}: true,
		{"Source.md", "nowhere"}: false, {"Source.md", "slot-pattern-1"}: false, {"Missing.md", ""}: false, {"../Source.md", ""}: false,
	} {
		if got := reader.HasPlace(place[0], place[1]); got != want {
			t.Errorf("HasPlace(%q, %q) = %v, want %v", place[0], place[1], got, want)
		}
	}
	words, ok := reader.Reading("Source.md", wording.En)
	if !ok || words.Identity != identityOf(source) {
		t.Errorf("Reading() = %+v, %v; want the identity of every byte of the note", words, ok)
	}
	holds(t, "the words of the note", words.Text, "Part", "Words.")
	lacks(t, "the words of the note", words.Text, "type:")
	for _, rel := range []string{"Missing.md", "../Source.md", "", "Source.txt", "/Source.md"} {
		if got, ok := reader.Reading(rel, wording.En); ok {
			t.Errorf("Reading(%q) = %+v, want no note", rel, got)
		}
	}
}

// A selection in the browser leaves a reading aid out, so the words a mark is
// found in leave it out too.
func TestAQuoteAcrossRubyIsFoundInTheWordsOfThePage(t *testing.T) {
	reader := note.New(sources(t, writeNotes(t, map[string]string{"Snow.md": "抜けると<ruby>雪国<rp>(</rp><rt>ゆきぐに</rt><rp>)</rp></ruby>であった。\n\n<ruby>東<rt>とう</rt>京<rt>きょう</rt></ruby>と<ruby>仮名</ruby>を読む。\n"}), nil))
	words, _ := reader.Reading("Snow.md", wording.En)
	for quote, want := range map[string]mark.Status{
		"抜けると雪国であった。": mark.Found, "国であった": mark.Found, "東京と仮名を": mark.Found, "雪国ゆきぐにであった": mark.Changed,
	} {
		got := mark.Locate(words.Text, nil, &machinemarks.Mark{Kind: machinemarks.Highlight, Path: "Snow.md", Quote: quote})
		if got.Status != want || want == mark.Found && words.Text[got.Start:got.End] != quote {
			t.Errorf("the quote %q is %v at %q, want %v", quote, got.Status, words.Text[got.Start:got.End], want)
		}
	}
}

func TestAMarkIsNamedByItsPlaceInTheLanguageOfTheNote(t *testing.T) {
	from := sources(t, writeNotes(t, map[string]string{
		"Writing/L.md": "---\ntype: lesson\nlang: zh-Hant\nslug: l\n---\n## Ledger\n\nThe heading. More.\n",
		"System/slots/l.yaml": "lesson: L\nslug: l\ntitle: L\npatterns:\n  - id: p1\n    template: \"{A}\"\n    gloss_zh: \"{A}\"\n    slots:\n" +
			"      A: {label_zh: \"甲\", color: topic, fills: [{jp: 一, reading: いち, zh: 一}, {jp: 二, reading: に, zh: 二}]}\n  - id: p2\n    template: \"\"\n    gloss_zh: \"\"\n    slots: {}\n",
	}), rules(t))
	from.Marks = func() ([]machinemarks.Mark, error) {
		marks := []machinemarks.Mark{}
		for _, anchor := range []string{"ledger", "slot-pattern-1", "slot-pattern-2"} {
			marks = append(marks, machinemarks.Mark{Kind: machinemarks.Question, Path: "Writing/L.md", Anchor: anchor})
		}
		return marks, nil
	}
	h := handlerOf(from)
	for _, target := range []string{"/", "/marks"} {
		holds(t, target, page(t, h, target, inEnglish), `lang="zh-Hant">Ledger</span>`, `lang="ja">A</span>`, `lang="en">drill card 2</span>`, `href="/notes/Writing/L.md#slot-pattern-2"`)
	}
}
