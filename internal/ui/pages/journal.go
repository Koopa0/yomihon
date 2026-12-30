package pages

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/koopa0/yomihon/internal/nav"
	"github.com/koopa0/yomihon/internal/wording"
)

// journalMode is the journal's name for the page it is drawn on, stamped on the
// markup the way the other organisations stamp theirs.
const journalMode = "journal"

// monthLayout is a month in the notation the vault writes its days in.
const monthLayout = "2006-01"

// Month is one calendar month, which is the unit the journal is read in.
type Month struct {
	year  int
	month time.Month
}

// MonthOf is the month a moment falls in.
func MonthOf(at time.Time) Month {
	year, month, _ := at.Date()
	return Month{year: year, month: month}
}

// ParseMonth reads a month from the address, and refuses anything that is not
// exactly a year and a month in ISO 8601 notation.
func ParseMonth(value string) (Month, bool) {
	at, err := time.Parse(monthLayout, value)
	if err != nil {
		return Month{}, false
	}
	return MonthOf(at), true
}

// String writes the month the way the address carries it.
func (m Month) String() string {
	return m.first().Format(monthLayout)
}

// Holds reports whether an ISO 8601 calendar date falls in this month.
func (m Month) Holds(day string) bool {
	return day != "" && strings.HasPrefix(day, m.String()+"-")
}

// Shift is the month a given number of months away, forward or back.
func (m Month) Shift(months int) Month {
	return MonthOf(m.first().AddDate(0, months, 0))
}

// Label names the month in the reader's language.
func (m Month) Label(lang wording.Lang) string {
	return fmt.Sprintf(wording.MonthFmt.In(lang), m.year, wording.MonthNames[m.month-1].In(lang))
}

// first is the first day of the month.
func (m Month) first() time.Time {
	return time.Date(m.year, m.month, 1, 0, 0, 0, 0, time.UTC)
}

// days is how many days this month has.
func (m Month) days() int {
	return m.Shift(1).first().AddDate(0, 0, -1).Day()
}

// monthOfDay is the month an ISO 8601 calendar date falls in.
func monthOfDay(day string) (Month, bool) {
	if len(day) < len(monthLayout) {
		return Month{}, false
	}
	return ParseMonth(day[:len(monthLayout)])
}

// weekColumns is how many days a week has.
const weekColumns = len(wording.WeekdayNames)

// weekdayColumn is which of the seven columns a day falls in, counting from
// Monday, as ISO 8601 does.
func weekdayColumn(day time.Weekday) int {
	return (int(day) + 6) % weekColumns
}

// MonthLink is one step out of the month being read, or empty where there is
// none.
type MonthLink struct {
	Text string
	Href string
}

// DayEntry is one journal entry in its day's square.
type DayEntry struct {
	Text     string
	Href     string
	Language string
}

// DayCell is one square of the month. Number and Date are empty for the squares
// before the month began and after it ended. Href and Name are the entry called
// by its day alone, which the day's own number opens; the others stand under it
// by name.
type DayCell struct {
	Number  string
	Date    string
	Href    string
	Name    string
	Entries []DayEntry
}

// MonthGrid is the month as a calendar, with the way out on either side.
type MonthGrid struct {
	Caption  string
	NavLabel string
	Weekdays []string
	Weeks    [][]DayCell
	Earlier  MonthLink
	Later    MonthLink
}

// JournalView is the journal opened at one month: a calendar, that month's
// entries as rows, and under every month the entries that wrote no day. Fault is
// why the journal could not be read.
type JournalView struct {
	// Sidebar is the column beside the page, or the drawer it is where the page
	// has no column.
	Sidebar Sidebar
	Count   string
	Title   string
	Lede    string
	Fault   Fault
	Grid    MonthGrid
	Entries Shelf
	Undated Shelf
}

// JournalOpensAt is the month the journal opens on: this one when it holds an
// entry, otherwise the newest that does. entries are newest first.
func JournalOpensAt(entries []nav.JournalEntry, current Month) Month {
	if len(entries) == 0 || slices.ContainsFunc(entries, func(e nav.JournalEntry) bool { return current.Holds(e.Date) }) {
		return current
	}
	if newest, ok := monthOfDay(entries[0].Date); ok {
		return newest
	}
	return current
}

// NewJournalIndex builds the journal at one month from every entry, newest
// first: the steps out of the month are answered from the rest.
func NewJournalIndex(entries []nav.JournalEntry, month Month, closure nav.Closure, lang wording.Lang, articleLang ArticleLanguageFor) JournalView {
	var inMonth, undated []nav.JournalEntry
	for _, entry := range entries {
		switch {
		case month.Holds(entry.Date):
			inMonth = append(inMonth, entry)
		case entry.Date == "":
			undated = append(undated, entry)
		}
	}
	view := JournalView{
		Count: plural(len(entries), wording.JournalCountOne, wording.JournalCountMany, lang),
		Title: wording.Journal.In(lang),
		Lede:  wording.JournalIndexLede.In(lang),
		Grid:  newMonthGrid(inMonth, entries, month, lang, articleLang),
		Entries: Shelf{
			Empty: monthEmptySentence(entries, lang),
			Rows:  journalRows(inMonth, articleLang),
		},
		Undated: Shelf{
			Title: wording.JournalUndatedTitle.In(lang),
			Rows:  journalRows(undated, articleLang),
		},
	}
	view.Fault = FaultOf(lang, closure.Claim())
	withholdJournal(&view, closure)
	return view
}

// monthEmptySentence tells a vault with no journal from a month nobody wrote in.
func monthEmptySentence(entries []nav.JournalEntry, lang wording.Lang) string {
	if len(entries) == 0 {
		return wording.JournalIndexEmpty.In(lang)
	}
	return wording.JournalMonthEmpty.In(lang)
}

// journalRows lays entries out as rows, each leading with its day where it has
// one.
func journalRows(entries []nav.JournalEntry, articleLang ArticleLanguageFor) []Row {
	rows := make([]Row, 0, len(entries))
	for _, entry := range entries {
		rows = append(rows, Row{
			When:     entry.Date,
			Text:     nameBeyondTheDay(entry),
			Href:     notesHref(entry.RelPath),
			Language: rowLanguage(articleLang, entry.RelPath),
		})
	}
	return rows
}

// nameBeyondTheDay is what an entry's name says that the day beside it does not:
// nothing for "2026-07-10", and "walk" for "2026-07-10 - walk". A name that leads
// with some other day keeps it, since the two disagreeing is the author's to see.
func nameBeyondTheDay(entry nav.JournalEntry) string {
	rest, dated := strings.CutPrefix(entry.Title, entry.Date)
	if !dated || entry.Date == "" {
		return strings.TrimSpace(entry.Title)
	}
	return strings.TrimSpace(strings.TrimLeft(rest, " \u3000-–—―_.,:;/|·・，、。：；｜～~"))
}

// newMonthGrid lays the month out as whole weeks, so each column stays under its
// own weekday however the month begins and ends.
func newMonthGrid(inMonth, all []nav.JournalEntry, month Month, lang wording.Lang, articleLang ArticleLanguageFor) MonthGrid {
	byDay := make(map[string]DayCell, len(inMonth))
	for _, entry := range inMonth {
		cell, text := byDay[entry.Date], nameBeyondTheDay(entry)
		if text == "" && cell.Href == "" {
			cell.Href, cell.Name = notesHref(entry.RelPath), entry.Title
		} else {
			cell.Entries = append(cell.Entries, DayEntry{
				Text:     cmp.Or(text, entry.Title),
				Href:     notesHref(entry.RelPath),
				Language: rowLanguage(articleLang, entry.RelPath),
			})
		}
		byDay[entry.Date] = cell
	}

	weekdays := make([]string, 0, weekColumns)
	for _, name := range wording.WeekdayNames {
		weekdays = append(weekdays, name.In(lang))
	}

	cells := make([]DayCell, 0, weekColumns*6)
	for range weekdayColumn(month.first().Weekday()) {
		cells = append(cells, DayCell{})
	}
	for day := 1; day <= month.days(); day++ {
		date := month.first().AddDate(0, 0, day-1).Format(time.DateOnly)
		cell := byDay[date]
		cell.Number, cell.Date = strconv.Itoa(day), date
		cells = append(cells, cell)
	}
	for len(cells)%weekColumns != 0 {
		cells = append(cells, DayCell{})
	}
	var weeks [][]DayCell
	for week := range slices.Chunk(cells, weekColumns) {
		weeks = append(weeks, week)
	}

	return MonthGrid{
		Caption:  month.Label(lang),
		NavLabel: wording.JournalMonthsNav.In(lang),
		Weekdays: weekdays,
		Weeks:    weeks,
		Earlier:  monthStep(all, month, earlier, lang),
		Later:    monthStep(all, month, later, lang),
	}
}

// The two directions out of a month.
const (
	earlier = -1
	later   = 1
)

// monthStep is the nearest month on one side of this one that holds an entry,
// as a link named for that month, or nothing.
func monthStep(all []nav.JournalEntry, from Month, direction int, lang wording.Lang) MonthLink {
	here, nearest := from.String(), ""
	for _, entry := range all {
		candidate, ok := monthOfDay(entry.Date)
		if !ok {
			continue
		}
		written := candidate.String()
		if beyond(written, here, direction) && (nearest == "" || beyond(nearest, written, direction)) {
			nearest = written
		}
	}
	step, ok := ParseMonth(nearest)
	if !ok {
		return MonthLink{}
	}
	format := wording.JournalLaterFmt
	if direction == earlier {
		format = wording.JournalEarlierFmt
	}
	return MonthLink{
		Text: fmt.Sprintf(format.In(lang), step.Label(lang)),
		Href: journalHref(step),
	}
}

// beyond reports whether one written month lies past another in the direction
// being stepped. ISO 8601 months compare as text as they do as months.
func beyond(month, than string, direction int) bool {
	if direction == earlier {
		return month < than
	}
	return month > than
}

// withholdJournal takes back what the page may not say of a journal declaration
// that could not be read: how much it holds, and that the month holds none.
func withholdJournal(v *JournalView, closure nav.Closure) {
	if !closure.Closed() {
		return
	}
	v.Count = ""
	v.Entries.Empty = ""
}
