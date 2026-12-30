package render_test

import (
	"strings"
	"testing"

	"github.com/koopa0/yomihon/internal/render"
)

func TestTextContentIsTheWordsASelectionHolds(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name, html, want string
	}{
		{"inline markup is not a break", `<p>a <em>b</em>c <code>d()</code></p>`, " a bc d() "},
		{"two paragraphs are two words", `<p>one</p><p>two</p>`, " one  two "},
		{"a line break is a space", `<p>one<br>two</p>`, " one two "},
		{"an entity is the character", `<p>a &amp; b &lt;c&gt;</p>`, " a & b <c> "},
		{"a script is not words", `<p>a</p><script>var x = "<p>b</p>"</script><p>c</p>`, " a  c "},
		{"a style is not words", `<style>p { color: red }</style><p>a</p>`, " a "},
		{"a template is not words", `<template><p>a</p></template><p>b</p>`, " b "},
		{"a ruby reading and its bracket are not words", `<ruby>漢字<rp>(</rp><rt>かんじ</rt><rp>)</rp></ruby>`, "漢字"},
		{"a ruby with no reading is its base", `<p><ruby>漢字</ruby>を読む</p>`, " 漢字を読む "},
		{"each reading of a ruby is left out", `<ruby>漢<rt>かん</rt>字<rt>じ</rt></ruby>`, "漢字"},
		{"a reading container is left out", `<ruby>漢字<rtc>かんじ</rtc></ruby>`, "漢字"},
		{"a ruby inside a sentence reads as the sentence", `<p>国境の長いトンネルを抜けると<ruby>雪国<rp>(</rp><rt>ゆきぐに</rt><rp>)</rp></ruby>であった。</p>`, " 国境の長いトンネルを抜けると雪国であった。 "},
		{"a ruby base that holds its own element", `<ruby><span>雪国</span><rt>ゆきぐに</rt></ruby>`, "雪国"},
		{"a table cell is a word of its own", `<table><tr><td>a</td><td>b</td></tr></table>`, "   a  b   "},
		{"a comment is not words", `<p>a<!-- b -->c</p>`, " ac "},
		{"nothing is nothing", ``, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := render.TextContent(tt.html); got != tt.want {
				t.Errorf("TextContent(%q) = %q, want %q", tt.html, got, tt.want)
			}
		})
	}
}

// TestTextContentKeepsNothingAScriptCouldSay holds the one thing a quote
// placed in this text must not be able to do: the text of a nested element of
// the name being skipped does not end the skip early.
func TestTextContentKeepsNothingAScriptCouldSay(t *testing.T) {
	t.Parallel()

	got := render.TextContent(`<template>x<template>y</template>z</template><p>w</p>`)
	if want := " w "; got != want {
		t.Errorf("a nested template left %q, want %q", got, want)
	}
}

// The words of a mark in a block of code are taken back as the block writes them,
// and only when they are all inside one.
func TestCodeAtIsTheBlockAsItIsWritten(t *testing.T) {
	t.Parallel()
	const fragment = `<p>before</p>` +
		`<div class="y-code"><div class="y-code__head"><span class="y-code__lang" data-text="go"></span></div><pre><code>for {
	<span>work</span>()
}</code></pre></div>` +
		`<p>between</p>` +
		`<div class="y-code"><div class="y-code__head"></div><pre><code>plain</code></pre></div>`
	text := render.TextContent(fragment)
	for _, tt := range []struct {
		name, from, to, code, language string
		ok                             bool
	}{
		{name: "part of a block", from: "\twork", to: "()", code: "\twork()", language: "go", ok: true},
		{name: "a block of no language", from: "plain", to: "plain", code: "plain", ok: true},
		{name: "words outside a block", from: "between", to: "between"},
		{name: "out of a block into the text", from: "work", to: "between"},
		{name: "across two blocks", from: "work", to: "plain"},
	} {
		start := strings.Index(text, tt.from)
		end := strings.Index(text, tt.to) + len(tt.to)
		code, language, ok := render.CodeAt(fragment, start, end)
		if code != tt.code || language != tt.language || ok != tt.ok {
			t.Errorf("%s = %q, %q, %t; want %q, %q, %t", tt.name, code, language, ok, tt.code, tt.language, tt.ok)
		}
	}
}
