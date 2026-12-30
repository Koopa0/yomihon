package pages

import (
	"slices"
	"strconv"

	"github.com/a-h/templ"

	"github.com/koopa0/yomihon/internal/wording"
)

// DeskMarks is how many marks the desk has room for: two rows of two, side by
// side.
const DeskMarks = 4

// MarkKind is what a row of the reader's marks is, and the closed set the list
// can be narrowed to.
type MarkKind string

const (
	// MarkQuestion is a question the reader has not resolved.
	MarkQuestion MarkKind = "question"
	// MarkThought is what the reader wrote beside a passage or a section, and
	// a note of the reader's own that is still a draft.
	MarkThought MarkKind = "thought"
	// MarkHighlight is a passage with nothing written beside it.
	MarkHighlight MarkKind = "highlight"
	// MarkResolved is a question the reader has resolved.
	MarkResolved MarkKind = "resolved"
)

// MarkKinds is every kind, in the order the choices are drawn.
var MarkKinds = []MarkKind{MarkQuestion, MarkThought, MarkHighlight, MarkResolved}

// ParseMarkKind reads the kind a request asked for. A word outside the set, and
// no word at all, is every kind.
func ParseMarkKind(value string) MarkKind {
	if slices.Contains(MarkKinds, MarkKind(value)) {
		return MarkKind(value)
	}
	return ""
}

// noun names the kind on a row.
func (k MarkKind) noun() wording.Phrase {
	switch k {
	case MarkQuestion:
		return wording.QuestionKind
	case MarkThought:
		return wording.ThoughtKind
	case MarkHighlight:
		return wording.HighlightKind
	case MarkResolved:
		return wording.ResolvedKind
	default:
		panic("pages: unknown MarkKind: " + string(k))
	}
}

// Heading names a group of marks of the kind in a text that is handed out.
func (k MarkKind) Heading() wording.Phrase {
	switch k {
	case MarkQuestion:
		return wording.ExportOpenQuestions
	case MarkThought:
		return wording.ExportThoughts
	case MarkHighlight:
		return wording.ExportHighlights
	case MarkResolved:
		return wording.ExportResolvedQuestions
	default:
		panic("pages: unknown MarkKind: " + string(k))
	}
}

// MarkOrder is how the list of marks is ordered, and the closed set a request
// may name. It is never remembered: the list opens newest first every time.
type MarkOrder string

const (
	// MarksNewest puts the most recently made first. It is the order the list
	// opens in.
	MarksNewest MarkOrder = "newest"
	// MarksByNote keeps together everything that came from one note: the marks
	// made in it and the thoughts written from it.
	MarksByNote MarkOrder = "source"
	// MarksOldest puts the longest-standing first.
	MarksOldest MarkOrder = "oldest"
)

// MarkOrders is every order, in the order the choices are drawn.
var MarkOrders = []MarkOrder{MarksNewest, MarksByNote, MarksOldest}

// ParseMarkOrder reads the order a request asked for. A word outside the set
// leaves the list in the order it opens in.
func ParseMarkOrder(value string) MarkOrder {
	if slices.Contains(MarkOrders, MarkOrder(value)) {
		return MarkOrder(value)
	}
	return MarksNewest
}

// MarksView is the page of the reader's marks.
type MarksView struct {
	Sidebar Sidebar
	List    MarkList
	// Fault is why the rules file could not say which notes belong in the list.
	Fault Fault
	// MarkRoutes is where a mark is read, changed and copied.
	MarkRoutes string
	Kind       MarkKind
	Order      MarkOrder
}

// MarkList is the reader's marks as the page and the desk list them. It states
// no count: how many there are is not a debt the page presents.
type MarkList struct {
	// Lede is the one sentence that says what the list holds.
	Lede string
	// Empty is what it says when it holds nothing.
	Empty string
	// Fault is why the marks cannot be read. The list is then not empty; it is
	// not known.
	Fault  string
	Groups []MarkGroup
	// Changeable says the marks can be changed from here.
	Changeable bool
	// Withheld says a mark listed here is in a note the rules keep from being
	// handed out, so that copying the list leaves it out.
	Withheld bool
}

// empty reports whether the list holds no row.
func (l *MarkList) empty() bool { return len(l.Groups) == 0 }

// copyable reports whether a row of the list can be copied.
func (l *MarkList) copyable() bool {
	return slices.ContainsFunc(l.Groups, func(g MarkGroup) bool {
		return slices.ContainsFunc(g.Items, func(m MarkItem) bool { return m.Copyable })
	})
}

// MarkGroup is a run of rows: all of them where the list runs by date, and those
// of one note where it is ordered by note.
type MarkGroup struct {
	// Note names the note the group is of, and leads to it when Href is set.
	// Both are empty for a list that is not grouped.
	Note     string
	Href     string
	Language string
	Items    []MarkItem
}

// MarkItem is one row: a mark the reader made in a note, or a thought of the
// reader's own that is a note and still a draft.
type MarkItem struct {
	// ID is the mark's, and is empty for a note.
	ID   string
	Kind MarkKind
	// When is the day the mark was made, or the note says it was created.
	When string
	// Href is where the row leads: to the words of the mark, or to its section.
	// It is empty where the note is gone.
	Href string
	// Quote is the passage the mark stands on, empty for a whole section.
	Quote string
	// Title names the note, and Place the section in it, in its own language.
	// Title is left empty under a heading that says it.
	Title string
	Place RowPlace
	// Opening is the first sentence of the section, or of the thought, as the
	// note reads now, where the row has no passage to show.
	Opening string
	// Words are the reader's own.
	Words string
	// Lost says what of the mark's place is no longer there, in words.
	Lost string
	// Draft says the row is a note that declares itself unfinished.
	Draft bool
	// Sources are the notes a thought declares it came from.
	Sources []MarkSource
	// Language is the note's own declared BCP 47 tag, empty where it declares
	// none.
	Language string
	// Copyable is whether the row can be copied with its source: the rules may
	// keep its note from being handed out.
	Copyable bool
}

// MarkSource is a note a thought declares it came from, and the place in it when
// the declaration names one.
type MarkSource struct {
	Text     string
	Href     string
	Language string
}

// rowAttrs states what kind of thing a row is, so a check names the kind by what
// it is rather than by words that change with the language, and marks the row as
// the desk's or the page's own, as every other row is.
func (m *MarkItem) rowAttrs(onDesk bool) templ.Attributes {
	attrs := templ.Attributes{"data-mark-kind": string(m.Kind)}
	if m.ID != "" {
		attrs["data-mark-row"] = m.ID
	}
	if onDesk {
		attrs["data-desk-item"] = true
	} else {
		attrs["data-index-row"] = true
	}
	return attrs
}

// quoteRunes is how much of a passage a row shows. The rest is one press away.
const quoteRunes = 280

// Choices is a closed set offered as a group of buttons that submit the page's
// own address, so it works with no script and remembers nothing.
type Choices struct {
	// Name is the query field the buttons set.
	Name string
	// Label names the group.
	Label string
	// Kept is what the page is already asked for by the other groups, sent
	// along so that choosing in one does not drop the choice in another.
	Kept    [][2]string
	Members []Choice
}

// Choice is one member of a set of choices, and whether it is the one in force.
type Choice struct {
	Value   string
	Text    string
	Pressed bool
}

func (v *MarksView) kinds(lang wording.Lang) Choices {
	c := Choices{Name: "kind", Label: wording.MarkKindLabel.In(lang), Members: []Choice{{Text: wording.MarkKindAll.In(lang), Pressed: v.Kind == ""}}}
	for _, kind := range MarkKinds {
		text := kind.noun()
		if kind == MarkResolved {
			// Beside "Question" the state alone says which questions these are.
			text = wording.MarkKindResolved
		}
		c.Members = append(c.Members, Choice{Value: string(kind), Text: text.In(lang), Pressed: kind == v.Kind})
	}
	if v.Order != MarksNewest {
		c.Kept = append(c.Kept, [2]string{"order", string(v.Order)})
	}
	return c
}

func (v *MarksView) orders(lang wording.Lang) Choices {
	words := map[MarkOrder]wording.Phrase{MarksNewest: wording.MarkOrderNewest, MarksByNote: wording.MarkOrderNote, MarksOldest: wording.MarkOrderOldest}
	c := Choices{Name: "order", Label: wording.MarkOrderLabel.In(lang)}
	for _, order := range MarkOrders {
		c.Members = append(c.Members, Choice{Value: string(order), Text: words[order].In(lang), Pressed: order == v.Order})
	}
	if v.Kind != "" {
		c.Kept = append(c.Kept, [2]string{"kind", string(v.Kind)})
	}
	return c
}

// MarksCopyAddress is where the text of the list is asked for.
const MarksCopyAddress = MarksAddress + "/copy"

func (v *MarksView) copyAddress() string {
	if v.Kind == "" {
		return MarksCopyAddress
	}
	return MarksCopyAddress + "?kind=" + string(v.Kind)
}

func pressed(c Choice) string { return strconv.FormatBool(c.Pressed) }
