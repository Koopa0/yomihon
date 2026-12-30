package render

import (
	"fmt"
	"html"
	"regexp"
	"strings"

	"github.com/koopa0/yomihon/internal/graph"
	"github.com/koopa0/yomihon/internal/wording"
)

// SourceLocation is an authored place in a declared source. A missing block
// keeps its label but has no fragment, so following it opens the source
// itself; a missing section keeps the address as written, like a body link.
type SourceLocation struct {
	Label      string
	Fragment   string
	Reason     string
	Diagnostic *Diagnostic
}

// locatedHeading reads only heading tags stamped by assignHeadingIDs, including
// headings brought by an embed. The destination's rendered bytes own which
// addresses exist; a second Markdown scan could promise an anchor inside code.
var locatedHeading = regexp.MustCompile(`(?s)<h[1-6] id="([^"]*)" data-level="[1-6]">(.*?)</h[1-6]>`)

// DeclaredLocation resolves an address in relPath against result, the exact
// rendering that source's page uses, and reads it as a link in the text does.
// display is only an explicit alias; without one a heading supplies its own
// words, a heading path the names it was written with, and a block the author's
// address.
func (r *Pipeline) DeclaredLocation(relPath string, result *Result, title string, link graph.Wikilink, display string, lang wording.Lang) SourceLocation {
	id := graph.SectionID(link.Heading)
	label := link.Heading
	found := false
	switch {
	case link.Block != "":
		label = "^" + link.Block
		id = blockAnchorID(label)
		for _, anchor := range anchorAttribute.FindAllStringSubmatch(result.HTML, -1) {
			if html.UnescapeString(anchor[1]) == id {
				found = true
				break
			}
		}
	case IsHeadingPath(link.Heading):
		label = headingPathLabel(link.Heading)
		if leaf, ok := r.HeadingPath(relPath, link.Heading); ok {
			id, found = leaf, true
		}
	default:
		words, ok := headingWords(result, title, id)
		if !ok {
			// A fragment copied from a page or from GitHub names a heading by
			// an anchor rather than by its words.
			var anchored string
			if anchored, ok = r.AnchoredHeading(relPath, link.Heading); ok {
				id = anchored
				words, ok = headingWords(result, title, id)
			}
		}
		if ok {
			label, found = words, true
		}
	}
	if display != "" {
		label = display
	}
	location := SourceLocation{Label: label}
	if found {
		location.Fragment = id
		return location
	}
	diag := &Diagnostic{Target: link.Target}
	if link.Block != "" {
		diag.Kind, diag.Block = DiagLinkFragmentMissing, link.Block
		location.Reason = wording.BlockNotFound.In(lang)
		diag.Message = fmt.Sprintf("no rendered block matched %q; the link leads to the note itself", "^"+link.Block)
	} else {
		diag.Kind, diag.Section = DiagLinkSectionMissing, link.Heading
		location.Fragment = id
		location.Reason = fmt.Sprintf(wording.SectionNotFoundFmt.In(lang), link.Heading)
		diag.Message = fmt.Sprintf("no rendered heading matched %q; the link keeps its address", link.Heading)
	}
	location.Diagnostic = diag
	return location
}

// UncheckedLocation is a declared place in a source whose bytes were never
// read, so nothing is claimed about it: a section keeps its address and a block
// leads to the source itself, as a link in the text does.
func UncheckedLocation(link graph.Wikilink, display string) SourceLocation {
	location := SourceLocation{Label: "^" + link.Block}
	if link.Block == "" {
		location.Label = link.Heading
		location.Fragment = graph.SectionID(link.Heading)
		if IsHeadingPath(link.Heading) {
			location.Label = headingPathLabel(link.Heading)
		}
	}
	if display != "" {
		location.Label = display
	}
	return location
}

// headingWords is the text of the heading the page stamps id on, the title it
// draws above the body included.
func headingWords(result *Result, title, id string) (words string, found bool) {
	if result.TitleAnchor == id {
		return title, true
	}
	for _, heading := range locatedHeading.FindAllStringSubmatch(result.HTML, -1) {
		if html.UnescapeString(heading[1]) == id {
			return headingInnerText(heading[2]), true
		}
	}
	return "", false
}

// headingPathLabel is a heading path as a reader is shown one, with the sign
// that parts a source's name from its section.
func headingPathLabel(heading string) string {
	parts := strings.Split(heading, "#")
	for i, part := range parts {
		parts[i] = strings.TrimSpace(part)
	}
	return strings.Join(parts, " › ")
}
