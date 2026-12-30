package render

import (
	"strings"

	"golang.org/x/net/html"
)

// TextContent is the words of an HTML fragment as a reader selects them: the
// text nodes in document order, with a space where a block ends so two
// paragraphs never run into one word. It is made from the sanitised HTML the
// page is served as, never from the Markdown, because a selection is made from
// the page. PlainText is a note's own words alone, read before any other note
// or an interface word joins them.
//
// A script, a style and a template are not words. Neither is a ruby reading or
// the bracket around it: the page does not let a reading be selected, so what a
// reader selects across a ruby is its base text, with the reading shown or not.
// Nor is what the page adds to the author's words, which differs with the
// language of the page and with the notes around this one.
func TextContent(fragment string) string {
	var words wordReader
	tokens := html.NewTokenizer(strings.NewReader(fragment))
	for {
		kind := tokens.Next()
		if kind == html.ErrorToken {
			return words.text.String()
		}
		words.take(kind, tokens.Token())
	}
}

// wordReader collects the words of the tokens it is given.
type wordReader struct {
	text strings.Builder
	// skipping is the name of the element whose contents are not words, until
	// its end tag; depth counts a nested element of the same name inside it.
	skipping string
	depth    int
}

func (r *wordReader) take(kind html.TokenType, token html.Token) {
	switch kind {
	case html.StartTagToken, html.SelfClosingTagToken:
		r.opens(&token, kind == html.StartTagToken)
	case html.EndTagToken:
		r.closes(&token)
	case html.TextToken:
		if r.skipping == "" {
			r.text.WriteString(token.Data)
		}
	case html.CommentToken, html.DoctypeToken, html.ErrorToken:
	}
}

// opens reads a start tag: it begins a stretch that is not words, ends a line,
// or is nothing to a reader. A self-closing tag holds nothing to skip.
func (r *wordReader) opens(token *html.Token, hasContents bool) {
	switch {
	case r.skipping != "":
		if token.Data == r.skipping && hasContents {
			r.depth++
		}
	case hasContents && (hidesItsWords[token.Data] || ofTheInterface[attribute(token, "class")]):
		r.skipping, r.depth = token.Data, 1
	case endsALine[token.Data]:
		r.text.WriteByte(' ')
	}
}

// closes reads an end tag: it ends the stretch that is not words, or a line.
func (r *wordReader) closes(token *html.Token) {
	switch {
	case r.skipping == "":
		if endsALine[token.Data] {
			r.text.WriteByte(' ')
		}
	case token.Data == r.skipping:
		r.depth--
		if r.depth == 0 {
			r.skipping = ""
		}
	}
}

// hidesItsWords are the elements whose contents are not words a reader selects:
// code a page runs, rules it is styled by, markup it only stamps out, a ruby
// reading and the parentheses that stand around it for a browser that draws no
// ruby.
var hidesItsWords = map[string]bool{
	"script": true, "style": true, "template": true,
	"rp": true, "rt": true, "rtc": true,
}

// endsALine are the elements a browser puts on a line of their own, or between
// which it breaks one.
var endsALine = map[string]bool{
	"address": true, "article": true, "aside": true, "blockquote": true, "br": true,
	"dd": true, "details": true, "div": true, "dl": true, "dt": true,
	"figcaption": true, "figure": true, "footer": true, "h1": true, "h2": true,
	"h3": true, "h4": true, "h5": true, "h6": true, "header": true, "hr": true,
	"li": true, "main": true, "nav": true, "ol": true, "p": true, "pre": true,
	"section": true, "summary": true, "table": true, "tbody": true, "td": true,
	"tfoot": true, "th": true, "thead": true, "tr": true, "ul": true,
}

// CodeAt is the block of code that holds the words from start to end, which are
// offsets into TextContent of the same fragment: those words as the block writes
// them, line ends and indentation and all, and the language the block is marked
// with. ok is false for words that are not all inside one block.
func CodeAt(fragment string, start, end int) (code, language string, ok bool) {
	var words wordReader
	opened := -1
	tokens := html.NewTokenizer(strings.NewReader(fragment))
	for {
		kind := tokens.Next()
		if kind == html.ErrorToken {
			return "", "", false
		}
		token := tokens.Token()
		words.take(kind, token)
		switch {
		case kind == html.StartTagToken && token.Data == "pre":
			opened = words.text.Len()
		case kind == html.StartTagToken:
			language = blockLanguage(&token, language)
		case kind == html.EndTagToken && token.Data == "pre" && start < words.text.Len():
			if start < opened || end > words.text.Len() {
				return "", "", false
			}
			return words.text.String()[start:end], language, true
		}
	}
}

// blockLanguage is the language of the block of code being entered once a tag is
// read: none as its box opens, and the one the box's head names.
func blockLanguage(token *html.Token, was string) string {
	switch attribute(token, "class") {
	case codeFigureClass:
		return ""
	case codeLanguageClass:
		return attribute(token, "data-text")
	default:
		return was
	}
}

func attribute(token *html.Token, name string) string {
	for _, a := range token.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}
