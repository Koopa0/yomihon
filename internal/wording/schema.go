package wording

import "strings"

// SchemaPart is one piece of what a page says about a schema finding: either
// words in the reader's own language, or a value the note or contract declared,
// kept as text.
//
// The sentence arrives in pieces because the note's words are the reader's
// evidence and have to survive as text rather than be folded into a sentence
// built elsewhere. Code says which kind of piece this is; the text is the same
// field either way, so there is no piece carrying two texts and none carrying
// none — a shape a page could only render as silence.
type SchemaPart struct {
	Text string
	Code bool
}

// SchemaSentence is what a page says about one schema finding, given the rule
// that fired and whatever that rule named: the frontmatter field at fault and
// the value it carried. For schema.frontmatter, target is the captured parser
// diagnostic; empty means the required frontmatter block is absent.
//
// The finding carries a sentence of its own, and this is deliberately not it.
// That one is written once, in one language, for a format other programs read;
// repeating it on a page would put an English sentence in front of a reader
// who chose otherwise, and would tie what the page says to bytes that are
// frozen for somebody else's benefit. What the page shares with the command is
// the verdict, not its wording.
//
// A rule this does not know still says something, and says which rule it was,
// because a page that goes quiet about a fault is the fault this whole surface
// exists to end.
func SchemaSentence(lang Lang, ruleID, field, target string) []SchemaPart {
	code := func(s string) SchemaPart { return SchemaPart{Text: s, Code: true} }
	text := func(p Phrase) SchemaPart { return SchemaPart{Text: p.In(lang)} }

	switch ruleID {
	case "schema.frontmatter":
		if target == "" {
			return []SchemaPart{text(schemaFrontmatterMissing)}
		}
		if unsupportedFrontmatter(target) {
			return []SchemaPart{text(FrontmatterUnsupportedYAML)}
		}
		return []SchemaPart{text(schemaFrontmatterInvalid), code(target)}
	case "schema.enum", "schema.draft":
		return []SchemaPart{code(field), text(schemaWrittenAs), code(target), text(schemaNotInList)}
	case "schema.language":
		return []SchemaPart{code(field), text(schemaWrittenAs), code(target), text(schemaNotALanguageTag)}
	case "schema.slug":
		return []SchemaPart{code(field), text(schemaWrittenAs), code(target), text(schemaNotASlug)}
	case "schema.required":
		return []SchemaPart{text(schemaRequiredStart), code(field), text(schemaRequiredEnd)}
	case "schema.reference_nested_sequence":
		return referenceNestedSentence(lang, field)
	case "schema.unknown_key":
		return []SchemaPart{code(target), text(schemaUnknownKey)}
	case "schema.type_dependent":
		return []SchemaPart{code(field), text(schemaWrittenAs), code(target), text(schemaTypeDependent)}
	case "schema.provenance":
		return []SchemaPart{
			text(schemaProvenanceStart), code("based_on"),
			text(schemaProvenanceMiddle), code("source_locator"), text(schemaProvenanceEnd),
		}
	}
	return []SchemaPart{text(schemaUnknownRuleStart), code(ruleID), text(schemaUnknownRuleEnd)}
}

func referenceNestedSentence(lang Lang, field string) []SchemaPart {
	prefix, suffix, _ := strings.Cut(schemaReferenceNestedSequence.In(lang), "{field}")
	parts := make([]SchemaPart, 0, 7)
	if prefix != "" {
		parts = append(parts, SchemaPart{Text: prefix})
	}
	return append(parts,
		SchemaPart{Text: field, Code: true}, SchemaPart{Text: suffix},
		SchemaPart{Text: field + ": [\"[[Note]]\"]", Code: true},
		SchemaPart{Text: schemaReferenceOr.In(lang)},
		SchemaPart{Text: field + ": [\"Note\"]", Code: true},
		SchemaPart{Text: schemaReferenceEnd.In(lang)},
	)
}

// FrontmatterExplanation keeps ordinary parser evidence intact, while a YAML
// runtime or invalid-map-key failure is explained through the authored forms
// the reader can fix.
// The captured diagnostic includes the vault reader's prefix; an identical
// phrase inside an ordinary YAML error is still evidence and stays unchanged.
func FrontmatterExplanation(lang Lang, diagnostic string) (summary, detail string) {
	if unsupportedFrontmatter(diagnostic) {
		return FrontmatterUnsupportedYAML.In(lang), ""
	}
	return FrontmatterNotYAML.In(lang), diagnostic
}

func unsupportedFrontmatter(diagnostic string) bool {
	return strings.HasPrefix(diagnostic, "frontmatter is not valid YAML: yaml: runtime error:") ||
		strings.HasPrefix(diagnostic, "frontmatter is not valid YAML: yaml: invalid map key:")
}

// The pieces the sentences above are made of. They are fragments rather than
// whole sentences because the note's own words sit between them, and a
// fragment still has to read as part of one sentence in both languages.
var (
	schemaFrontmatterMissing = both(
		"這篇筆記需要 frontmatter，但沒有 frontmatter 區塊。",
		"This note requires frontmatter, but no frontmatter block is present.")
	schemaFrontmatterInvalid = both(
		"frontmatter 不是有效的 YAML。解析器指出：",
		"The frontmatter is not valid YAML. The parser reported: ")

	schemaWrittenAs = both(" 寫的 ", " is written as ")

	schemaNotInList = both(" 不在規則檔的允許清單裡。", ", which is not in the rules file's list.")

	schemaNotALanguageTag = both(
		" 不是合法的語言標籤（BCP 47）。",
		", which is not a valid BCP 47 language tag.")

	schemaNotASlug = both(
		" 不符合規則檔給 slug 的格式。",
		", which is not the shape the rules file gives a slug.")

	schemaRequiredStart = both("規則檔要求這種筆記寫 ", "The rules file requires ")
	schemaRequiredEnd   = both("，這篇沒有。", " on a note of this kind, and this one has none.")

	schemaUnknownKey = both(" 不是規則檔認得的欄位。", " is not a field the rules file knows.")

	schemaReferenceNestedSequence = both(
		"{field} 裡有一項被 YAML 讀成巢狀清單，沒有讀成引用。請替連結加上引號，例如 ",
		"An item in {field} was read as a nested YAML list, not a reference. Quote the link, for example ")
	schemaReferenceOr  = both(" 或 ", " or ")
	schemaReferenceEnd = both("。", ".")

	schemaTypeDependent = both(
		" 不是有效的類型；只屬於某些類型的欄位，要等 type 有效後才能判斷。",
		", which is not valid; type-only fields cannot be judged until type is valid.")

	schemaProvenanceStart  = both("這篇 concept 既沒寫 ", "This concept has neither ")
	schemaProvenanceMiddle = both(" 也沒寫 ", " nor ")
	schemaProvenanceEnd    = both("。", ".")

	schemaUnknownRuleStart = both("檢查對這篇報了一項 ", "The check reported ")
	schemaUnknownRuleEnd   = both("，而這個頁面還沒有它的說法。", " about this note, and this page has no words for it yet.")
)

// The two things the health page says about frontmatter. They are separate
// sections because a reader does something different about each: a note whose
// frontmatter cannot be read needs that repaired before anything else can be
// judged, while a note the schema disagrees with has a specific field to
// change. A block can fail to be read in two ways, YAML that is not valid and a
// fence that never closes, and only the first is one the grouping by status
// places in its own cell.
var (
	HealthFrontmatterTitle = both(
		"frontmatter 讀不出來的筆記",
		"Notes whose frontmatter could not be read")

	HealthFrontmatterLede = both(
		"這些筆記的 frontmatter 讀不出來：不是合法的 YAML，或是第一行的 --- 之後一直沒有結尾的 ---。內文照常閱讀、連結照常解析，但它們宣告的每一項都無法判斷。",
		"These notes' frontmatter could not be read: it is not valid YAML, or it opens with --- on line 1 and the closing --- never comes. The body still reads and the links still resolve, but nothing they declare could be judged.")

	HealthSchemaTitle = both(
		"不符合規則檔的筆記",
		"Notes that don't follow the rules file")

	HealthSchemaLede = both(
		"這些筆記的 frontmatter 讀得出來，但有規則檔不接受的地方。",
		"These notes' frontmatter reads, and something in it is not what the rules file accepts.")

	// HealthFrontmatterUnclosed is one row's account of a note whose block
	// never ends. The note's own page says what went unread because of it.
	HealthFrontmatterUnclosed = both(
		"第一行是 ---，後面沒有結尾的 ---。",
		"It opens with --- on line 1, and the closing --- never comes.")
)

// AllowedEnumValues names a field's whole declared vocabulary as text pieces.
// An absent vocabulary supplies no advice; a declared empty one names none.
func AllowedEnumValues(lang Lang, field string, values []string) []SchemaPart {
	if values == nil {
		return nil
	}
	parts := []SchemaPart{{Text: schemaAllowedStart.In(lang)}, {Text: field, Code: true}, {Text: schemaAllowedMiddle.In(lang)}}
	if len(values) == 0 {
		return append(parts, SchemaPart{Text: schemaAllowedNone.In(lang)})
	}
	for i, value := range values {
		if i > 0 {
			parts = append(parts, SchemaPart{Text: schemaAllowedSeparator.In(lang)})
		}
		parts = append(parts, SchemaPart{Text: value, Code: true})
	}
	return append(parts, SchemaPart{Text: schemaAllowedEnd.In(lang)})
}

// AllowedEnumHeading names a field's declared vocabulary without listing it:
// the words that open AllowedEnumValues, without the space before them or the
// colon after them, so they can stand as the heading of a list folded under a
// sentence. The words are the sentence's own, so the folded list and the
// sentence the health page prints cannot come to call the vocabulary two
// different things.
func AllowedEnumHeading(lang Lang, field string) []SchemaPart {
	return []SchemaPart{
		{Text: strings.TrimLeft(schemaAllowedStart.In(lang), " ")},
		{Text: field, Code: true},
		{Text: strings.TrimRight(schemaAllowedMiddle.In(lang), "：: ")},
	}
}

// AllowedEnumList is the vocabulary AllowedEnumHeading names, each value as the
// contract spells it, separated as the reader's language separates a list. A
// declared empty vocabulary says it has none; an absent one says nothing.
func AllowedEnumList(lang Lang, values []string) []SchemaPart {
	if values == nil {
		return nil
	}
	if len(values) == 0 {
		return []SchemaPart{{Text: schemaAllowedNone.In(lang)}}
	}
	parts := make([]SchemaPart, 0, 2*len(values)-1)
	for i, value := range values {
		if i > 0 {
			parts = append(parts, SchemaPart{Text: schemaAllowedSeparator.In(lang)})
		}
		parts = append(parts, SchemaPart{Text: value, Code: true})
	}
	return parts
}

var (
	schemaAllowedSeparator = both("、", ", ")
	schemaAllowedStart     = both(" 允許的 ", " Allowed ")
	schemaAllowedMiddle    = both(" 值：", " values: ")
	schemaAllowedEnd       = both("。", ".")
	schemaAllowedNone      = both("無。", "none.")
)
