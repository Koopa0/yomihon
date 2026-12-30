package pages

import (
	"path"
	"regexp"
	"strings"

	"github.com/a-h/templ"

	"github.com/koopa0/yomihon/internal/drill"
	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/ui/layouts"
	"github.com/koopa0/yomihon/internal/wording"
)

// diagKindLabel names a rendering diagnostic in the reader's language. A kind
// without a name here arrives as its raw slug rather than a dead page.
func diagKindLabel(kind render.DiagnosticKind, lang wording.Lang) string {
	if render.IsFigureFinding(kind) {
		return figureDiagLabel(kind, lang)
	}
	return renderDiagLabel(kind, lang)
}

// renderDiagLabel names every rendering finding that is not about a figure.
func renderDiagLabel(kind render.DiagnosticKind, lang wording.Lang) string {
	switch kind {
	case render.DiagImageMissing:
		return wording.DiagImageMissing.In(lang)
	case render.DiagWikilinkBroken, render.DiagMarkdownBroken:
		return wording.DiagLinkNoTarget.In(lang)
	case render.DiagWikilinkTitleOnly:
		return wording.DiagLinkTitleOnly.In(lang)
	case render.DiagWikilinkAmbiguous:
		return wording.DiagLinkManyTargets.In(lang)
	case render.DiagUnknownCallout:
		return wording.DiagUnknownCallout.In(lang)
	case render.DiagRiskyFence, render.DiagHighlightFailed:
		return fenceDiagLabel(kind, lang)
	case render.DiagEmbedFragmentMissing:
		return wording.DiagEmbedFragmentGone.In(lang)
	case render.DiagEmbedFragmentRepeated:
		return wording.DiagEmbedFragmentRepeated.In(lang)
	case render.DiagEmbedNotExpanded:
		return wording.DiagEmbedNotExpanded.In(lang)
	case render.DiagFrontmatterTOML:
		return "frontmatter"
	case render.DiagRenderFailed:
		return wording.DiagRenderFailed.In(lang)
	case render.DiagLinkFragmentMissing:
		return wording.DiagLinkBlockGone.In(lang)
	case render.DiagLinkSectionMissing:
		return wording.DiagLinkSectionGone.In(lang)
	case render.DiagCommentUnclosed, render.DiagCommentContainerUnclosed:
		return commentDiagLabel(kind, lang)
	default:
		return string(kind)
	}
}

// figureDiagLabel names the five reasons a figure is not shown.
func figureDiagLabel(kind render.DiagnosticKind, lang wording.Lang) string {
	switch kind {
	case render.DiagFigureTooLarge:
		return wording.DiagFigureTooLarge.In(lang)
	case render.DiagFigureEncoding:
		return wording.DiagFigureEncoding.In(lang)
	case render.DiagFigureNestedFrame:
		return wording.DiagFigureNestedFrame.In(lang)
	case render.DiagFigureLoadsElsewhere:
		return wording.DiagFigureLoadsElsewhere.In(lang)
	default:
		return wording.DiagFigureScriptOutside.In(lang)
	}
}

// commentDiagLabel keeps body-wide silence distinct from an unterminated
// comment confined to one Markdown container.
func commentDiagLabel(kind render.DiagnosticKind, lang wording.Lang) string {
	if kind == render.DiagCommentContainerUnclosed {
		return wording.DiagCommentContainerUnclosed.In(lang)
	}
	return wording.DiagCommentUnclosed.In(lang)
}

// fenceDiagLabel names a code-block diagnostic. The two kinds share a switch
// arm so adding highlighting's failure does not push the page's kind table
// over the complexity gate.
func fenceDiagLabel(kind render.DiagnosticKind, lang wording.Lang) string {
	if kind == render.DiagHighlightFailed {
		return wording.DiagHighlightFailed.In(lang)
	}
	return wording.DiagRiskyFence.In(lang)
}

// factRows reports whether the colophon's foot has a fact to print: the file,
// its type, its language or the author's checked day.
func (v *NoteView) factRows() bool {
	return v.Type != "" || v.Language != "" || v.RelPath != "" || v.VerifiedOn != ""
}

// colophonShown reports whether the note has a colophon to end on: a way on to
// another note, or a foot with a fact or a door in it. Every note read from the
// vault has a path, so only a page made with nothing to say draws none.
func (v *NoteView) colophonShown() bool {
	return v.hasSteps() || v.factRows() || v.ObsidianHref != "" || v.ThoughtDoor || v.keepsMarks()
}

// keepsMarks reports whether the reader marks and writes on this page itself.
func (v *NoteView) keepsMarks() bool { return v.MarksOn && v.MarkRoutes != "" }

// stepRel is a step's relation to this note, written only where the link is a
// step in the order: the ways off a side branch lead somewhere that is neither
// the note before this one nor the note after it.
func stepRel(rel string) templ.Attributes {
	if rel == "" {
		return nil
	}
	return templ.Attributes{"rel": rel}
}

// authoredLanguageAttrs states the language the note's author wrote in, only
// where the note declared one and the contract gave that declaration authority.
// It goes on every element whose text is the author's rather than the
// interface's, which is not only the article: the contents list repeats the
// note's own headings from outside it, and the preview card shows the note's
// body somewhere else again. A note that declared nothing contributes no
// attribute and inherits the page's language, because the undetermined tag would
// halt that inheritance for everything beneath it.
func authoredLanguageAttrs(tag string) templ.Attributes {
	if tag == "" {
		return nil
	}
	return templ.Attributes{"lang": tag}
}

// freshnessAttrs marks the reading column as one the client may watch: the path
// to ask about and the identity of the bytes printed inside it. They are withheld from a page
// already saying its words may be behind the file, and from one with no identity
// to compare against; absent, the client finds nothing to watch.
func freshnessAttrs(v *NoteView, lang wording.Lang) templ.Attributes {
	if v.Stale || v.RelPath == "" || v.ContentIdentity == "" {
		return nil
	}
	// The sentences travel with the watch rather than living in the script: a
	// copy there would be a second place to translate them.
	attrs := templ.Attributes{
		"data-freshness-path":        v.RelPath,
		"data-freshness-identity":    v.ContentIdentity,
		"data-freshness-newversion":  wording.FreshnessNewVersion.In(lang),
		"data-freshness-reload":      wording.FreshnessReload.In(lang),
		"data-freshness-preparing":   wording.FreshnessPreparing.In(lang),
		"data-freshness-gone":        wording.FreshnessGone.In(lang),
		"data-freshness-searchtitle": wording.FreshnessSearchTitle.In(lang),
	}
	// Absent rather than empty for a page that reads no embed, which keeps that
	// page's polling ask as narrow as it was before the stamp existed.
	if v.TranscludedIdentity != "" {
		attrs["data-freshness-embeds"] = v.TranscludedIdentity
	}
	return attrs
}

// readAloudAttrs carries the read-aloud bar's words to the page that will grow
// one. The browser builds the bar, and a sentence built there would be in
// whichever language the script was written in. They are withheld from a page
// with nothing to read aloud, on the conditions the script itself uses: every
// speaker the reader can press (a paragraph, a practice card, a table cell)
// reaches the same speech owner, so a lesson that offers only one kind needs
// these words as much as one that offers another.
// It takes the rendered body rather than the note, because the bar belongs to
// any page that carries marked paragraphs and one of them is not a note.
func readAloudAttrs(bodyHTML string, lang wording.Lang) templ.Attributes {
	if !strings.Contains(bodyHTML, speakButtonMarker) &&
		!strings.Contains(bodyHTML, practiceSpeakMarker) {
		return nil
	}
	return templ.Attributes{
		"data-readaloud-cell":        wording.ReadAloudCellFmt.In(lang),
		"data-readaloud-controls":    wording.ReadAloudControls.In(lang),
		"data-readaloud-speed":       wording.ReadAloudSpeed.In(lang),
		"data-readaloud-rate":        wording.ReadAloudRateFmt.In(lang),
		"data-readaloud-stop":        wording.ReadAloudStop.In(lang),
		"data-readaloud-stopthis":    wording.ReadAloudStopThis.In(lang),
		"data-readaloud-stopped":     wording.ReadAloudStopped.In(lang),
		"data-readaloud-playing":     wording.ReadAloudPlaying.In(lang),
		"data-readaloud-finished":    wording.ReadAloudFinished.In(lang),
		"data-readaloud-unavailable": wording.ReadAloudUnavailable.In(lang),
		"data-readaloud-playall":     wording.ReadAloudPlayAll.In(lang),
		"data-readaloud-previous":    wording.ReadAloudPrevious.In(lang),
		"data-readaloud-next":        wording.ReadAloudNext.In(lang),
		"data-readaloud-progress":    wording.ReadAloudProgressFmt.In(lang),
	}
}

// speakButtonMarker is the attribute the renderer writes and the script reads,
// so asking for it asks the same question the script asks.
const speakButtonMarker = `data-tts="`

// practiceSpeakMarker is the sentence-practice card's own speaker. The card is
// spliced into the body before these attributes are decided, so asking the body
// for it asks the same question the script asks. Without it the card's button
// takes the speaking state but keeps its idle label, which reads as a control
// that half works.
const practiceSpeakMarker = `data-slot-action="speak"`

// hasUnclosedComment keeps a hidden draft distinct from a note with no words:
// its diagnostic already explains why the reader cannot see its content.
func (v *NoteView) hasUnclosedComment() bool {
	for _, diagnostic := range v.RenderDiagnostics {
		if diagnostic.Kind == render.DiagCommentUnclosed {
			return true
		}
	}
	return false
}

// diagCount is the diagnostics rail's badge number: the frontmatter diagnostic
// (0 or 1) plus every render diagnostic.
func (v *NoteView) diagCount() int {
	n := len(v.RenderDiagnostics)
	if v.Diagnostic != "" {
		n++
	}
	return n
}

// endShown reports whether the article has a block of what stands beside it
// before its colophon: a note to read beside it, notes to know first, the
// sources it declared, the notes declared on it, the notes whose text links
// here, or what the check found in it. A note with none of them goes from its
// text to its colophon, and the sidebar draws no row that leads to an end block
// it does not have.
func (v *NoteView) endShown() bool {
	return v.Pair.RelPath != "" || len(v.Prerequisites) > 0 || len(v.BasedOn) > 0 || len(v.DeclaredBy) > 0 || v.citedByShown() || v.diagCount() > 0
}

// endAttrs are the end block's id and its place in the tab order, which only a
// block the sidebar leads to carries: a block no row points at needs no address.
func (v *NoteView) endAttrs() templ.Attributes {
	if !v.endShown() {
		return nil
	}
	return templ.Attributes{"id": v.endID(), "tabindex": "-1"}
}

// endName is the end block's id, which the sidebar's last contents row leads
// to. Authored section ids never contain an underscore, so it cannot collide
// with a heading the note itself carries, and the article's id space keeps two
// notes on one page apart.
const endName = "_y-end"

func (v *NoteView) endID() string { return v.IDPrefix + endName }

// endLabel is the words the sidebar's last contents row carries: the first
// heading the end block itself draws, in the order it draws them, so the row
// and the block it leads to say the same thing. Every one of them is a string
// the block already prints; an end with none to name has no row, so the empty
// answer is never read.
func (v *NoteView) endLabel(lang wording.Lang) string {
	switch {
	case v.Pair.RelPath != "":
		return wording.CompareOffer.In(lang)
	case len(v.Prerequisites) > 0:
		return wording.Prerequisites.In(lang)
	case len(v.BasedOn) > 0:
		return wording.BasedOn.In(lang)
	case len(v.DeclaredBy) > 0:
		return wording.DeclaredBy.In(lang)
	case v.citedByShown():
		return wording.CitedBy.In(lang)
	case v.diagCount() > 0:
		return wording.NoteHealth.In(lang)
	default:
		return ""
	}
}

// sidebarWithContents is the sidebar this page draws: the one the handler
// resolved, with the note's own contents to hang under the row that is the
// note. The sidebar is built before the page's words are, so what it needs of
// the note arrives here rather than being resolved a second time.
func (v *NoteView) sidebarWithContents() Sidebar {
	sb := v.Sidebar
	sb.note = v
	return sb
}

// offersMark reports whether this page can offer to keep the reader's place.
// It needs the note's own address and the identity of the bytes being shown,
// because the mark is both of those and a page missing either would store a
// place that points at nothing in particular.
//
// The control it gates is in the header, which stays put while the note
// scrolls: a copy the reader had to travel to would record where travelling to
// it left them, not where they were reading.
func (v *NoteView) offersMark() bool {
	return v.RelPath != "" && v.ContentIdentity != "" && v.MarkAddress != ""
}

// markOffer is what the header needs to draw the control: the note's address,
// the identity of the bytes on the page, and where the control posts. It
// answers from the predicate above rather than repeating its three tests, so a
// page offers the control or does not and nil is the whole of "does not".
func (v *NoteView) markOffer() *layouts.MarkOffer {
	if !v.offersMark() {
		return nil
	}
	return &layouts.MarkOffer{
		Path:     v.RelPath,
		Identity: v.ContentIdentity,
		Endpoint: v.MarkAddress,
		Kept:     v.PlaceKept,
		Moves:    v.BookmarkSet,
	}
}

// offersFinish reports whether the page ends on the control that says the note
// is finished: an ordinary note on a page of its own. An index, a course and a
// report are ways to other notes, and a template is not read.
func (v *NoteView) offersFinish() bool {
	return v.RelPath != "" && v.FinishedAddress != "" && !v.NestedTitle && v.Kind == KindNote
}

// finishedAttrs names where the page writes and reads the finished notes, which
// the script needs both to press the control and to draw every sign again.
func finishedAttrs(address string) templ.Attributes {
	if address == "" {
		return nil
	}
	return templ.Attributes{"data-finished-endpoint": address}
}

// carriesRibbon reports whether the note's head hangs the bookmark's ribbon.
// It is the picture of the header's control, so it is drawn where that control
// is, and only on a note's own page: a page holding two notes has one header
// and no single note for a ribbon to belong to.
func (v *NoteView) carriesRibbon() bool {
	return !v.NestedTitle && v.offersMark()
}

// runningHead is what the header names the note's sections from: its level-two
// headings, on a note's own page only. A page holding two notes has one header
// and no single note for it to speak for, and a note with no section has no
// running head.
func (v *NoteView) runningHead() *layouts.RunningHead {
	if v.NestedTitle {
		return nil
	}
	var sections []layouts.RunningSection
	for _, entry := range v.TOC {
		if entry.Level == 2 {
			sections = append(sections, layouts.RunningSection{ID: entry.ID, Text: entry.Text})
		}
	}
	if len(sections) == 0 {
		return nil
	}
	return &layouts.RunningHead{Language: v.Language, Sections: sections}
}

// numbersSections reports whether the note's sections are given their ordinal
// beside their headings. Only a note's own page numbers them, and only a note
// whose sections the author did not number already: one ## heading that opens
// on a number of its own means the author counts the sections, and a second
// count beside the first would contradict it wherever the two disagree. It is
// all or nothing, so a note is never half numbered by the author and half by
// the page.
func (v *NoteView) numbersSections() bool {
	if v.NestedTitle {
		return false
	}
	sections := 0
	for _, entry := range v.TOC {
		if entry.Level != 2 {
			continue
		}
		if opensOnOwnNumber(entry.Text) {
			return false
		}
		sections++
	}
	return sections > 0
}

// ownNumber is how a heading reads when its author numbered it: a digit in any
// script ("3 Replication", "1.2", "３"), a section sign, a Chinese ordinal
// ("第三章", "第2節"), a run of Chinese numerals closed by an enumeration
// comma or a stop ("一、", "貳．"), or an upper-case Roman numeral closed by a
// stop or a parenthesis ("IV. ", "II) ").
var ownNumber = regexp.MustCompile(`^(?:\p{Nd}|§|第[\p{Nd}〇零一二三四五六七八九十百千兩]|[〇零一二三四五六七八九十百千壹貳參叁肆伍陸柒捌玖拾]+[、.．]|[IVXLC]+[.)]\s)`)

// opensOnOwnNumber reports whether a heading's text begins with a number its
// author wrote.
func opensOnOwnNumber(text string) bool {
	return ownNumber.MatchString(strings.TrimSpace(text))
}

// readingNote is the note as the browser keeps the reader's place in it, or nil
// where the page cannot name both halves: a place kept against a note with no
// vault, or a vault with no note, would be handed to whatever came next.
func (v *NoteView) readingNote() *layouts.ReadingNote {
	if v.VaultID == "" || v.RelPath == "" {
		return nil
	}
	return &layouts.ReadingNote{Vault: v.VaultID, Path: v.RelPath}
}

// citedByShown reports whether any note's text links here. None draws no
// block, since an empty list at the end of a note is a line read for nothing.
func (v *NoteView) citedByShown() bool {
	return len(v.CitedBy) > 0
}

// diagnosticAddress spells an address the way its author wrote it. The
// diagnostic keeps the note name and the part after "#" apart, so rejoining
// them is a decision about display, made here so every panel shows the same.
func diagnosticAddress(d *render.Diagnostic) string {
	switch {
	case d.Block != "":
		return d.Target + "#^" + d.Block
	case d.Section != "":
		return d.Target + "#" + d.Section
	default:
		return d.Target
	}
}

// conceptSheetTitle is the words the sheet is named by. The sheet takes its
// accessible name from its visible title, so a concept that arrives without one
// still needs something to be called.
func conceptSheetTitle(title string, lang wording.Lang) string {
	if strings.TrimSpace(title) == "" {
		return wording.ConceptNote.In(lang)
	}
	return title
}

// hasSteps reports whether the foot has anything to draw: a step either way,
// a way off a side branch, or a branch to point at. A foot with none draws no
// landmark at all, so a lesson that stands alone in its course is not handed an
// empty navigation block.
func (v *NoteView) hasSteps() bool {
	return v.Prev.RelPath != "" || v.Next.RelPath != "" ||
		v.StepsBack.RelPath != "" || v.StepsOnward.RelPath != "" || v.StepsToContents ||
		len(v.StepsAsides) > 0
}

// carriesReadings reports whether this note's page holds furigana for the
// header's switch to show and hide: in the rendered body, or in a concept
// sheet the body can open over itself.
func (v *NoteView) carriesReadings() bool {
	return render.CarriesReadings(v.BodyHTML) || conceptsCarryReadings(v.Concepts)
}

// conceptsCarryReadings reports whether any of the concept sheets a page can
// open holds furigana.
func conceptsCarryReadings(concepts []drill.ConceptDoc) bool {
	for _, c := range concepts {
		if render.CarriesReadings(c.HTML) {
			return true
		}
	}
	return false
}

// folder is one level of the path a note lies under: its name, and the path
// that is its address in the vault.
type folder struct {
	Name string
	Path string
}

// folders are the directories above the note, outermost first. A note in the
// vault's root lies in none.
func (v *NoteView) folders() []folder {
	dirs := strings.Split(path.Dir(v.RelPath), "/")
	if v.RelPath == "" || path.Dir(v.RelPath) == "." {
		return nil
	}
	out := make([]folder, len(dirs))
	for i, name := range dirs {
		out[i] = folder{Name: name, Path: strings.Join(dirs[:i+1], "/")}
	}
	return out
}

// whereShown reports whether the head has a place to name: the vault, the
// course a unit belongs to, or the folders a note lies in.
func (v *NoteView) whereShown() bool {
	if v.vault != "" || (v.StepsCourse && v.StepsPath.RelPath != "") {
		return true
	}
	return len(v.folders()) > 0
}

// readsAloud reports whether the note marks paragraphs to be read aloud, which
// is the question the script asks before it builds the controls the head's
// entry starts.
func (v *NoteView) readsAloud() bool {
	return strings.Contains(v.BodyHTML, speakButtonMarker)
}

// NoteKind is what a note is to the vault besides a note: the index or the
// course its rules make of its type, a report the vault keeps, or a template
// it holds apart from its notes. The head says it, in the word the rest of the
// interface already calls it by.
type NoteKind uint8

const (
	// KindNote is an ordinary note, and says nothing about itself.
	KindNote NoteKind = iota
	// KindIndex is a note whose type the rules declare a map.
	KindIndex
	// KindCourse is a note whose type the rules declare a study path.
	KindCourse
	// KindReport is a file in the vault's reports.
	KindReport
	// KindTemplate is a file the rules hold apart as a template. Its fields
	// are the ones a note made from it starts with, not facts about it, so a
	// template that writes draft: true is not a draft.
	KindTemplate
)

// standing is a word and pictogram the note's head ends on: what kind of note
// it is, or that it is a draft. An ordinary finished note has none.
type standing struct {
	Icon string
	Word string
	// Draft marks the word as the note's own declaration that it is unfinished.
	Draft bool
}

// standings are what the note says it is beyond its title. A kind outranks a
// draft only for a template, whose draft field belongs to the notes made from
// it; an index or a course that is still a draft says both, the kind first.
func (v *NoteView) standings(lang wording.Lang) []standing {
	var out []standing
	switch v.Kind {
	case KindNote:
	case KindIndex:
		out = append(out, standing{Icon: "index", Word: wording.SearchKindIndex.In(lang)})
	case KindCourse:
		out = append(out, standing{Icon: "course", Word: wording.SearchKindCourse.In(lang)})
	case KindReport:
		out = append(out, standing{Icon: "report", Word: wording.Report.In(lang)})
	case KindTemplate:
		return []standing{{Icon: "template", Word: wording.Template.In(lang)}}
	}
	if v.Draft {
		out = append(out, standing{Icon: schema.DraftField, Word: wording.Draft.In(lang), Draft: true})
	}
	return out
}

// SchemaNotice is one thing the schema said about a note's frontmatter: the
// sentence, in the reader's language and split into its words and the note's
// own text, and, for a field the rules give a list of values, that list, which
// the head folds under the sentence so the note's own title stays what the eye
// meets first.
type SchemaNotice struct {
	Says []wording.SchemaPart
	// Field is the field Known lists the values of. Known is nil where the
	// rules give the field no list, and empty where the list they give is
	// empty, which the fold says in so many words.
	Field string
	Known []string
}

// headNoted reports whether the head carries anything said about the file
// rather than read from it: a reading kept from before, a fence that never
// closes, or a finding of the schema.
func (v *NoteView) headNoted() bool {
	return v.ParsePanic || v.Stale || v.FrontmatterUnclosed || len(v.SchemaNotices) > 0
}
