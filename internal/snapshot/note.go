package snapshot

import (
	"crypto/sha256"
	"time"

	"github.com/koopa0/yomihon/internal/graph"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/vault"
)

// Reading is the immutable projection of one markdown file captured in a Generation,
// as a reading page shows it. It holds no map, slice, handle or live contract
// reference, so returning it by value cannot mutate a published generation.
type Reading struct {
	RelPath string
	// Title is what the note is read by: the title its author wrote, or else
	// its file name. Titled is whether the author wrote it.
	Title  string
	Titled bool
	Body   string
	// BodyLine is the line of the file Body begins on, counted from 1, so a
	// line of Body can be named as the line of the file an editor shows.
	BodyLine int
	Type     string
	Domain   string
	// Draft is whether the author declared the note unfinished.
	Draft                 bool
	Slug                  string
	FrontmatterDiagnostic string
	Language              string
	LanguageDiagnostic    string
	// HasFrontmatter is whether the source bytes opened a frontmatter block,
	// including an empty fence pair whose YAML decoded to no fields.
	HasFrontmatter bool
	// FrontmatterUnclosed is true where the source bytes opened a fence and a
	// field-shaped line and nothing ever closed it. Such a note has no block as
	// far as HasFrontmatter and every other reader here are concerned, so this
	// is the one fact that tells it from a note that never wrote one, and it is
	// what keeps a page from calling it frontmatter-free.
	FrontmatterUnclosed bool
	// TOMLFrontmatter is true where the source bytes opened with a block of
	// TOML fields, which is left out of Body and read by nothing.
	TOMLFrontmatter bool
	// Created is the note's own declared creation date, zero when the
	// frontmatter carries none.
	Created time.Time
	// VerifiedOn is the day the author declared they last checked the note, zero
	// when the frontmatter carries none. It is their word, not a finding.
	VerifiedOn time.Time
	// ContentIdentity is vault.ContentIdentity over the source bytes this
	// projection was captured from, so a page can tell whether the disk still
	// carries what it shows.
	ContentIdentity [sha256.Size]byte
	// Stale is true for a copy this generation could not re-read and took from
	// the generation before it, so a page can say the file was not readable.
	Stale bool
}

func newReading(parsed *vault.Note, data []byte, languages schema.ArticleLanguage) Reading {
	if parsed == nil {
		return Reading{}
	}
	language, err := languages.Resolve(parsed.Frontmatter)
	diagnostic := ""
	if err != nil {
		diagnostic = err.Error()
	}
	title, titled := graph.WrittenTitle(parsed)
	if !titled {
		title = graph.FileStem(parsed.RelPath)
	}
	return Reading{
		RelPath:               parsed.RelPath,
		Title:                 title,
		Titled:                titled,
		Body:                  parsed.Body,
		BodyLine:              parsed.BodyLine,
		Type:                  parsed.Type(),
		Domain:                parsed.Domain,
		Draft:                 schema.Draft(parsed.Frontmatter),
		Slug:                  parsed.Slug(),
		FrontmatterDiagnostic: parsed.FrontmatterDiagnostic,
		Language:              language,
		LanguageDiagnostic:    diagnostic,
		HasFrontmatter:        parsed.HasFrontmatter,
		TOMLFrontmatter:       parsed.TOMLFrontmatter,
		Created:               parsed.Created(),
		VerifiedOn:            parsed.VerifiedOn(),
		ContentIdentity:       vault.ContentIdentity(data),
		// Asked only of a note with no block, where the answer can be yes, so a
		// note that did parse is not scanned a second time for it.
		FrontmatterUnclosed: !parsed.HasFrontmatter && vault.OpensUnclosedFrontmatter(data),
	}
}
