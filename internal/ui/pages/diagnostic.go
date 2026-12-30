package pages

import (
	"github.com/koopa0/yomihon/internal/render"
	"github.com/koopa0/yomihon/internal/wording"
)

// diagnosticSummary is the sentence the findings rail gives one finding. A
// figure finding's sentence names what was found, so it is read off the
// finding rather than its kind alone.
func diagnosticSummary(d *render.Diagnostic, lang wording.Lang) string {
	if render.IsFigureFinding(d.Kind) {
		return render.FigureFindingNote(d.Kind, d.Detail, lang)
	}
	return renderDiagnosticSummary(d.Kind, lang)
}

// renderDiagnosticSummary says what one rendering fault means and what the page
// did about it, in the reader's language. A kind with no sentence here still
// says something rather than going quiet about a fault.
func renderDiagnosticSummary(kind render.DiagnosticKind, lang wording.Lang) string {
	switch kind {
	case render.DiagImageMissing:
		return wording.DiagImageMissingNote.In(lang)
	case render.DiagWikilinkBroken, render.DiagMarkdownBroken:
		return pathDiagnosticSummary(kind, lang)
	case render.DiagWikilinkTitleOnly:
		return wording.DiagTitleOnlyNote.In(lang)
	case render.DiagWikilinkAmbiguous:
		return pathDiagnosticSummary(kind, lang)
	case render.DiagUnknownCallout:
		return wording.DiagCalloutNote.In(lang)
	case render.DiagRiskyFence, render.DiagHighlightFailed:
		return fenceDiagnosticSummary(kind, lang)
	case render.DiagEmbedFragmentMissing:
		return wording.DiagEmbedNote.In(lang)
	case render.DiagEmbedFragmentRepeated:
		return wording.DiagEmbedManyNote.In(lang)
	case render.DiagEmbedNotExpanded:
		return wording.DiagEmbedDepthNote.In(lang)
	case render.DiagLinkFragmentMissing:
		return wording.DiagBlockNote.In(lang)
	case render.DiagLinkSectionMissing:
		return wording.DiagSectionNote.In(lang)
	case render.DiagCommentUnclosed, render.DiagCommentContainerUnclosed:
		return commentDiagnosticSummary(kind, lang)
	case render.DiagFrontmatterTOML:
		return wording.DiagFrontmatterTOMLNote.In(lang)
	case render.DiagRenderFailed:
		return wording.DiagRenderNote.In(lang)
	default:
		return wording.DiagUnknownNote.In(lang)
	}
}

// commentDiagnosticSummary distinguishes silence across the note body from a
// refusal confined to the enclosing Markdown container.
func commentDiagnosticSummary(kind render.DiagnosticKind, lang wording.Lang) string {
	if kind == render.DiagCommentContainerUnclosed {
		return wording.DiagCommentContainerNote.In(lang)
	}
	return wording.DiagCommentNote.In(lang)
}

// fenceDiagnosticSummary is the sentence for a code-block diagnostic. The
// two kinds share a switch arm so adding highlighting's failure does not
// push the page's kind table over the complexity gate.
func fenceDiagnosticSummary(kind render.DiagnosticKind, lang wording.Lang) string {
	if kind == render.DiagHighlightFailed {
		return wording.DiagHighlightFailedNote.In(lang)
	}
	return wording.DiagFenceNote.In(lang)
}

func pathDiagnosticSummary(kind render.DiagnosticKind, lang wording.Lang) string {
	switch kind {
	case render.DiagMarkdownBroken:
		return wording.DiagMarkdownMissingNote.In(lang)
	case render.DiagWikilinkBroken:
		return wording.DiagUnwrittenNote.In(lang)
	case render.DiagWikilinkAmbiguous:
		return wording.DiagAmbiguousNote.In(lang)
	default:
		panic("pages: unknown path diagnostic kind: " + string(kind))
	}
}
