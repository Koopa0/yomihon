package mark_test

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/mark"
	"github.com/koopa0/yomihon/internal/mark/machinemarks"
)

func TestAMarkOfASectionStandsWhereItsSectionDoes(t *testing.T) {
	t.Parallel()
	for anchor, want := range map[string]mark.Placement{
		"first":   {Status: mark.SectionOnly, SectionThere: true},
		"":        {Status: mark.SectionOnly, SectionThere: true},
		"removed": {Status: mark.Changed},
	} {
		if diff := cmp.Diff(want, mark.Locate("some text", []string{"first"}, &machinemarks.Mark{Anchor: anchor})); diff != "" {
			t.Errorf("a mark of the section %q (-want +got):\n%s", anchor, diff)
		}
	}
}

// Each text shows in brackets where the mark is, and has none where it is not
// placed: a wrong place is worse than none, so words that occur at several
// places, or that were edited, are placed only where what stood around them
// says which place is theirs.
func TestAMarkOfWordsStandsWhereTheWordsAre(t *testing.T) {
	t.Parallel()
	const before, after = "A send on a channel", "until a receiver is ready."
	const same = "The rest of the paragraph stays put. "
	for name, tt := range map[string]struct {
		text                 string
		quote, before, after string
		exact                bool
	}{
		"words that occur once":                    {"A channel. [A send blocks] here.", "A send blocks", "", "", true},
		"broken into lines elsewhere":              {"Before   it\nstarts, [a channel\thands  a value]\nover.", "a channel hands a value", "", "", true},
		"among bytes that are no text":             {"before \xff\xfe [the words] \xc3 after", "the words", "", "", true},
		"one of many, told by what is before it":   {"| 甲 | 可能 |\n| 乙 | [可能] |\n| 丙 | 可能 |", "可能", "乙 |", "|", true},
		"one of many, told by what is after it":    {"See the note. [See] the table.", "See", "", "the table", true},
		"one of many, the others alike":            {"A: [See]. B: See. B: See.", "See", "A:", "", true},
		"many, with nothing to tell by":            {"See the note. See the table.", "See", "", "", false},
		"many, with the same around each":          {"| 甲 | 可能 |\n| 乙 | 可能 |", "可能", " | ", " |", false},
		"many, two of them alike and the best":     {"A: See. B: See. B: See.", "See", "B:", "", false},
		"edited, between what stood around them":   {before + " [pauses and waits] " + after, "blocks", before, after, false},
		"edited, with only the nearest still so":   {"New. " + strings.Repeat(same, 3) + before + " [waits] " + after + " " + same + "New.", "blocks", "Old. " + strings.Repeat(same, 3) + before, after + " " + same + "Old.", false},
		"deleted":                                  {before + " " + after, "blocks", before, after, false},
		"edited, and what was before them":         {"A send on a queue waits " + after, "blocks", before, after, false},
		"edited, and what was after them":          {before + " waits until somebody listens.", "blocks", before, after, false},
		"edited, with only one side known":         {before + " waits " + after, "blocks", before, "", false},
		"too much between for an edit":             {before + " " + strings.Repeat("an essay ", 60) + after, "blocks", before, after, false},
		"edited, with two places around like that": {before + " waits " + after + "\n" + before + " yields " + after, "blocks", before, after, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			start, end := strings.Index(tt.text, "["), strings.Index(tt.text, "]")-1
			want := mark.Placement{Status: mark.Found, Start: start, End: end, Exact: tt.exact, SectionThere: true}
			if start < 0 {
				want = mark.Placement{Status: mark.Changed, SectionThere: true}
			}
			text := strings.NewReplacer("[", "", "]", "").Replace(tt.text)
			m := &machinemarks.Mark{Anchor: "first", Quote: tt.quote, Before: tt.before, After: tt.after}
			if diff := cmp.Diff(want, mark.Locate(text, []string{"first"}, m)); diff != "" {
				t.Errorf("Locate in %q (-want +got):\n%s", text, diff)
			}
			want.SectionThere = false
			if diff := cmp.Diff(want, mark.Locate(text, []string{"second"}, m)); diff != "" {
				t.Errorf("Locate with the section gone (-want +got):\n%s", diff)
			}
		})
	}
}

// Every stretch of a note, marked with the words that stood around it, is found
// where it was made, whatever else in the note looks like it.
func TestEveryStretchOfANoteIsFoundWhereItWasMade(t *testing.T) {
	t.Parallel()
	text := "A channel is typed; a send blocks until a receiver is ready, and a receive blocks until a value is sent.\n\n" +
		"通道有型別；傳送會等到有接收者，接收會等到有值送來。\n\n" +
		"Closing a channel tells receivers that no more values will come; a send on a closed channel panics."
	runes := []rune(text)
	const quoteLength, context = 12, 24
	for i := 0; i+quoteLength <= len(runes); i += 3 {
		quote := string(runes[i : i+quoteLength])
		start := len(string(runes[:i])) + len(quote) - len(strings.TrimLeft(quote, " \n"))
		want := mark.Placement{Status: mark.Found, Start: start, End: start + len(strings.TrimSpace(quote)), Exact: true, SectionThere: true}
		m := &machinemarks.Mark{Quote: quote, Before: string(runes[max(0, i-context):i]), After: string(runes[i+quoteLength : min(len(runes), i+quoteLength+context)])}
		if diff := cmp.Diff(want, mark.Locate(text, nil, m)); diff != "" {
			t.Fatalf("Locate %q (-want +got):\n%s", quote, diff)
		}
	}
}
