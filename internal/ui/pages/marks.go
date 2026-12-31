package pages

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/a-h/templ"

	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/wording"
)

// The reader's own marks as a reading page draws them: the passage wrapped in a
// <mark>, and beside its paragraph the note that holds the words. The server
// draws both on arrival and again for the answer to every change, so a page that
// has just made a mark and a page that arrives with it are the same page.

// MarkNote is one mark of the reader's as the page draws it.
type MarkNote struct {
	ID string
	// Kind is "highlight", "thought" or "question".
	Kind string
	// Words are the reader's own words, which a highlight has none of.
	Words string
	// Quote is the passage the mark stands on, as it was when the mark was made.
	Quote string
	// Resolved is a question the reader has answered.
	Resolved bool
	// Section is a mark of a whole place, which Anchor names: a section, a drill
	// card, or the note itself where Anchor is empty. It has no passage to be
	// drawn on.
	Section bool
	Anchor  string
	// Changed is a mark whose passage is not in the note any more.
	Changed bool
	// Day is when the mark was made.
	Day  time.Time
	Lang wording.Lang
}

// Name is how the mark is named to a screen reader: the state first, then the
// first words of what it says, or the place a mark with no words is about.
func (m *MarkNote) Name() string {
	said := openingOf(cmp.Or(m.Words, m.Quote, m.place()), 20)
	switch {
	case m.Kind == "question" && m.Resolved:
		return fmt.Sprintf(wording.MarksNameResolvedFmt.In(m.Lang), said)
	case m.Kind == "question":
		return fmt.Sprintf(wording.MarksNameQuestionFmt.In(m.Lang), said)
	case m.Kind == "thought":
		return fmt.Sprintf(wording.MarksNameThoughtFmt.In(m.Lang), said)
	default:
		return fmt.Sprintf(wording.MarksNameHighlightFmt.In(m.Lang), said)
	}
}

// MarkNoteID is the id of the note of a mark.
func MarkNoteID(id string) string { return "mn-" + id }

// MarkPassageID is the id of the passage a mark stands on, where a list of the
// marks leads.
func MarkPassageID(id string) string { return "mark-" + id }

// HasNote is whether the mark stands in the margin: a highlight on a passage is
// drawn in the text alone.
func (m *MarkNote) HasNote() bool {
	return m.Kind != "highlight" || m.Changed
}

// openingOf is the first n characters of s with every run of white space made
// one space, and a mark where it was cut.
func openingOf(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return strings.TrimSpace(string([]rune(s)[:n])) + "…"
}

// markState is the state of a mark as the stylesheet reads it: a question that
// is answered is no longer one that is open.
func (m *MarkNote) markState() string {
	if m.Kind == "question" && m.Resolved {
		return "resolved"
	}
	return m.Kind
}

// Span is the wrappers of the mark's passage: the first piece carries what a
// keyboard and a screen reader meet the mark by, and every other piece only
// belongs to it.
func (m *MarkNote) Span(start, end int) render.Span {
	attrs := `class="y-mark" data-mark="` + html.EscapeString(m.ID) + `" data-kind="` + html.EscapeString(m.Kind) + `" data-state="` + html.EscapeString(m.markState()) + `"`
	first := `<mark id="` + html.EscapeString(MarkPassageID(m.ID)) + `" ` + attrs + ` tabindex="0" aria-label="` + html.EscapeString(m.Name()) + `">`
	return render.Span{Start: start, End: end, First: first, Rest: `<mark ` + attrs + `>`}
}

// NoteHTML is the mark's note as markup, or empty where it has none.
func (m *MarkNote) NoteHTML(ctx context.Context) (string, error) {
	if !m.HasNote() {
		return "", nil
	}
	var b bytes.Buffer
	if err := markNote(m).Render(ctx, &b); err != nil {
		return "", fmt.Errorf("drawing the note of mark %s: %w", m.ID, err)
	}
	return b.String(), nil
}

// opening is what stands in the note in place of words: the first words of the
// passage a question with none stands for.
func (m *MarkNote) opening() string {
	return fmt.Sprintf(wording.MarksOfThePassageFmt.In(m.Lang), openingOf(m.Quote, 16))
}

// place names what a mark of a whole place is about.
func (m *MarkNote) place() string {
	switch {
	case !m.Section:
		return ""
	case m.Anchor == "":
		return wording.WholeSource.In(m.Lang)
	case isSlotPattern(m.Anchor):
		return wording.SlotMachineLabel.In(m.Lang)
	default:
		return wording.MarksWholeSection.In(m.Lang)
	}
}

// leads are what stands before the day: that the question is answered, that the
// mark is of a whole place and which.
func (m *MarkNote) leads() []string {
	var out []string
	if m.Kind == "question" && m.Resolved {
		out = append(out, wording.MarksResolvedLead.In(m.Lang))
	}
	if m.Section {
		out = append(out, m.place()+" ·")
	}
	return out
}

// markAttrs gives the script that keeps the marks where to send them and the
// words it says in the reader's language. A page that draws marks it cannot
// change gets the words alone.
func markAttrs(v *NoteView, lang wording.Lang) templ.Attributes {
	if !v.MarksOn {
		return nil
	}
	words, err := json.Marshal(markStrings(lang))
	if err != nil {
		// A fixed table of strings cannot fail to encode.
		panic("pages: the words of the marks do not encode: " + err.Error())
	}
	attrs := templ.Attributes{"data-marks-strings": string(words)}
	if v.MarkRoutes != "" {
		attrs["data-marks-endpoint"] = v.MarkRoutes
		attrs["data-marks-path"] = v.RelPath
	}
	if v.Copyable {
		attrs["data-marks-cite"] = CiteAddress
	}
	return attrs
}

// CiteAddress is where a page asks for a selected passage as text with its
// source.
const CiteAddress = "/cite"

// markListAttrs is markAttrs for the page that lists the marks.
func markListAttrs(v *MarksView, lang wording.Lang) templ.Attributes {
	words, err := json.Marshal(markStrings(lang))
	if err != nil {
		panic("pages: the words of the marks do not encode: " + err.Error())
	}
	return templ.Attributes{"data-marks-strings": string(words), "data-marks-endpoint": v.MarkRoutes}
}

// markStrings is every sentence the script says, by the name it asks for it.
func markStrings(lang wording.Lang) map[string]string {
	in := func(p wording.Phrase) string { return p.In(lang) }
	return map[string]string{
		"hiddenShow": in(wording.MarksHiddenShow), "show": in(wording.MarksShow),
		"undo": in(wording.MarksUndo), "undone": in(wording.MarksUndoneFmt),
		"nothingToUndo": in(wording.MarksNothingToUndo), "cannotUndo": in(wording.MarksCannotUndo),
		"notUndone": in(wording.MarksNotUndoneFmt), "notKept": in(wording.MarksNotKeptFmt),
		"markNotKept": in(wording.MarksMarkNotKeptFmt), "notDeleted": in(wording.MarksNotDeletedFmt),
		"alreadyAsked": in(wording.MarksAlreadyAsked), "askedWithWords": in(wording.MarksAskedWithWords), "selectFirst": in(wording.MarksSelectFirst),
		"askedUndo": in(wording.MarksAskedUndo), "nowThought": in(wording.MarksNowThought),
		"nowHighlight": in(wording.MarksNowHighlight), "cancelled": in(wording.MarksCancelled),
		"notCancelled": in(wording.MarksNotCancelledFmt), "confirmCancel": in(wording.MarksConfirmCancel), "highlightKept": in(wording.MarksHighlightKept),
		"deleted": in(wording.MarksDeleted), "pressEscFirst": in(wording.MarksPressEscFirst),
		"ambiguous": in(wording.MarksAmbiguous), "composing": in(wording.MarksComposing),
		"sectionNeedsWords": in(wording.MarksSectionNeedsWords), "editing": in(wording.MarksEditing),
		"optional": in(wording.MarksOptional), "wholeSection": in(wording.MarksWholeSection),
		"wholeNote": in(wording.WholeSource), "drill": in(wording.SlotMachineLabel), "passage": in(wording.MarksOfThePassageFmt),
		"words": in(wording.MarksWords), "done": in(wording.MarksDone), "cancel": in(wording.MarksCancel),
		"retry": in(wording.MarksRetry), "edit": in(wording.MarksEdit), "resolve": in(wording.MarksResolve),
		"reopen": in(wording.MarksReopen), "ask": in(wording.MarksAskAbout), "more": in(wording.MarksMore),
		"toThought": in(wording.MarksToThought), "toHighlight": in(wording.MarksToHighlight),
		"delete": in(wording.MarksDelete), "whatHighlight": in(wording.MarksWhatHighlight),
		"whatQuestion": in(wording.MarksWhatQuestion), "whatWords": in(wording.MarksWhatWords),
		"whatThought": in(wording.MarksWhatThought), "whatToHighlight": in(wording.MarksWhatToHighlight),
		"whatResolve": in(wording.MarksWhatResolve), "whatReopen": in(wording.MarksReopen), "whatCancel": in(wording.MarksCancel),
		"redo": in(wording.MarksRedo), "cannotRedo": in(wording.MarksCannotRedo), "kept": in(wording.MarksKept), "nowLit": in(wording.MarksNowLit),
		"whatDelete":    in(wording.MarksWhatDelete),
		"reasonTooLong": in(wording.MarksReasonTooLong), "reasonNotWrite": in(wording.MarksReasonNotWrite),
		"reasonLimit": in(wording.MarksReasonLimit), "reasonNoAnswer": in(wording.MarksReasonNoAnswer), "reasonChanged": in(wording.MarksReasonChanged), "reasonGone": in(wording.MarksReasonGone),
		"theirWords": in(wording.MarksTheirWords), "useMine": in(wording.MarksUseMine), "keepTheirs": in(wording.MarksKeepTheirs),
		"nameHighlight": in(wording.MarksNameHighlightFmt), "writeThought": in(wording.MarksWriteThought), "actions": in(wording.MarksActions),
		"copy": in(wording.MarksCopy), "copied": in(wording.MarksCopied), "copiedSome": in(wording.MarksCopiedSome),
		"notCopied": in(wording.MarksNotCopied), "notChanged": in(wording.MarksNotChangedFmt), "nowResolved": in(wording.MarksNowResolved),
	}
}
