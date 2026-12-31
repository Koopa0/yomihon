package figure_test

import (
	"encoding/hex"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/figure"
)

func TestIsNamesOnlyHTMLInAnyCase(t *testing.T) {
	t.Parallel()
	for path, want := range map[string]bool{
		"Notes/x.html": true, "X.HTML": true, "x.htm": false, "x.html.md": false, "html": false,
	} {
		if got := figure.Is(path); got != want {
			t.Errorf("Is(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestInspectRefusesWhatReachesOutsideTheFrame(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		html    string
		refusal figure.Refusal
		detail  string
	}{
		{"<iFrAmE\tsrc\n=\n'http://x.test/'/>", figure.NestedFrame, "<iframe>"},
		{`<p>text<iframe src=//x.test/ >`, figure.NestedFrame, "<iframe>"},
		{`<frameset><frame src=//x.test/></frameset>`, figure.NestedFrame, "<frameset>"},
		{`<embed src=//x.test/>`, figure.NestedFrame, "<embed>"},
		{`<object data=//x.test/></object>`, figure.NestedFrame, "<object>"},
		{`<fencedframe></fencedframe>`, figure.NestedFrame, "<fencedframe>"},
		{`<portal src=//x.test/></portal>`, figure.NestedFrame, "<portal>"},
		{`<body><p><link rel=prefetch href=//x.test/>`, figure.LoadsElsewhere, "<link>"},
		{`<base href=//x.test/>`, figure.LoadsElsewhere, "<base>"},
		{`<meta http-equiv=" REFRESH " content="0;url=//x.test/">`, figure.LoadsElsewhere, `<meta http-equiv="refresh">`},
		{`<meta http-equiv=x-dns-prefetch-control content=on>`, figure.LoadsElsewhere, `<meta http-equiv="x-dns-prefetch-control">`},
		{`<a href=/ ping=//x.test/>x</a>`, figure.LoadsElsewhere, "ping"},
		{`<img src=x attributionsrc>`, figure.LoadsElsewhere, "attributionsrc"},
		{`<script src=//x.test/a.js></script>`, figure.ScriptOutsideText, "<script src>"},
		{`<svg><script href="//x.test/a.js"></script></svg>`, figure.ScriptOutsideText, "<script href>"},
		{`<svg><script xlink:href="//x.test/a.js"></script></svg>`, figure.ScriptOutsideText, "<script xlink:href>"},
		{`<script type=speculationrules>{}</script>`, figure.ScriptOutsideText, `<script type="speculationrules">`},
		{`<script type="importmap">{}</script>`, figure.ScriptOutsideText, `<script type="importmap">`},
		{`<script type="application/json">{}</script>`, figure.ScriptOutsideText, `<script type="application/json">`},
		{`<body ONLOAD="x()">`, figure.ScriptOutsideText, "onload"},
		{`<svg><circle onclick="x()"/></svg>`, figure.ScriptOutsideText, "onclick"},
		{"<a href=\"jav&#x09;ascript&colon;x\">x</a>", figure.ScriptOutsideText, "javascript:"},
		{"<a href=\"JAVA\r\nscript:x\">x</a>", figure.ScriptOutsideText, "javascript:"},
		{`<svg><a><animate attributeName=href values="#;javascript:x()"/></a></svg>`, figure.ScriptOutsideText, "javascript:"},
		// With scripting off, a browser parses noscript's inside as markup.
		{`<noscript><iframe src=//x.test/></iframe></noscript>`, figure.NestedFrame, "<iframe>"},
		{`<svg><foreignObject><iframe src=//x.test/></iframe></foreignObject></svg>`, figure.NestedFrame, "<iframe>"},
		{`<template><iframe src=//x.test/></iframe></template>`, figure.NestedFrame, "<iframe>"},
	} {
		in := figure.Inspect([]byte(tc.html))
		if in.Refusal != tc.refusal || in.Detail != tc.detail || in.Scripts != nil {
			t.Errorf("Inspect(%q) = %v %q with scripts %q, want %v %q and none", tc.html, in.Refusal, in.Detail, in.Scripts, tc.refusal, tc.detail)
		}
	}
}

func TestInspectRefusesBytesThatAreNotUTF8Text(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		data string
		want figure.Refusal
	}{
		{"over the ceiling", strings.Repeat("a", figure.MaxBytes+1), figure.TooLarge},
		{"at the ceiling", strings.Repeat("a", figure.MaxBytes), figure.Served},
		{"UTF-16 big endian mark", "\xFE\xFF\x00<", figure.UTF16},
		{"UTF-16 little endian mark", "\xFF\xFE<\x00", figure.UTF16},
		{"invalid UTF-8", "<p>\xC3\x28</p>", figure.NotText},
		{"NUL byte", "<ifr\x00ame src=//x.test/>", figure.NotText},
		{"UTF-8 byte order mark", "\xEF\xBB\xBF<p>x</p>", figure.Served},
	} {
		if got := figure.Inspect([]byte(tc.data)).Refusal; got != tc.want {
			t.Errorf("Inspect(%s).Refusal = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// What the frame's own content policy closes is served, not refused.
func TestInspectServesWhatStaysInsideTheFrame(t *testing.T) {
	t.Parallel()
	for _, markup := range []string{
		`<a href=https://example.test/ target=_top>a link out</a>`,
		`<img src="https://example.test/x.png" alt="">`,
		`<style>@import url(https://example.test/a.css);</style>`,
		`<form action=https://example.test/><button>go</button></form>`,
		`<svg><use href="#a"/><symbol id=a></symbol></svg>`,
		`<meta charset=utf-8><meta http-equiv="Content-Type" content="text/html; charset=utf-8">`,
		`<meta http-equiv=content-security-policy content="img-src 'none'">`,
		`<p>the word javascript without a colon</p>`,
	} {
		in := figure.Inspect([]byte(markup))
		if in.Refusal != figure.Served || in.Scripted() {
			t.Errorf("Inspect(%q) = %v %q, scripted %v; want served without script", markup, in.Refusal, in.Detail, in.Scripted())
		}
	}
}

// The hashes are literals from openssl (dgst -sha256 -binary | base64). The
// browser hashes a script's text after its own newline normalization.
func TestInspectHashesTheScriptTheBrowserRuns(t *testing.T) {
	t.Parallel()
	const (
		empty = "'sha256-47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU='"
		aNLb  = "'sha256-fhj3NzEbLcOy8mndeDlrA1HxT7Zu+oefdoyyMYGIPHg='"
	)
	for _, tc := range []struct {
		html    string
		scripts []string
		hashes  []string
	}{
		{"<script></script><script>a\r\nb</script><script type=module>a\nb</script>", []string{"", "a\nb", "a\nb"}, []string{empty, aNLb}},
		{"<noscript><script>a\nb</script></noscript><script></script>", []string{""}, []string{empty}},
		{"<svg><script>a&#10;b</script></svg>", []string{"a\nb"}, []string{aNLb}},
	} {
		in := figure.Inspect([]byte(tc.html))
		if !in.Scripted() {
			t.Errorf("Inspect(%q) = %v %q, want a served figure with script", tc.html, in.Refusal, in.Detail)
		}
		if diff := cmp.Diff(tc.scripts, in.Scripts); diff != "" {
			t.Errorf("Inspect(%q).Scripts mismatch (-want +got):\n%s", tc.html, diff)
		}
		if diff := cmp.Diff(tc.hashes, in.ScriptHashes()); diff != "" {
			t.Errorf("Inspect(%q).ScriptHashes() mismatch (-want +got):\n%s", tc.html, diff)
		}
	}
}

// An approval pins the digest of the exact bytes; the literal is from openssl.
func TestInspectDigestsTheExactBytes(t *testing.T) {
	t.Parallel()
	got := figure.Inspect([]byte("<p>")).Sum
	const want = "33f2799467177287a29260780a107ac98ea63dd6165f67fcc0d74767d0a82090"
	if hex.EncodeToString(got[:]) != want {
		t.Errorf("Inspect(\"<p>\").Sum = %x, want %s", got, want)
	}
}
