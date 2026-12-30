package wording

// The diagnostic panel: what the renderer found and what it did about it. Each
// says both, because a reader who sees only the fault cannot tell whether the
// page in front of them is missing something.

// The labels on the diagnostic kinds the renderer can report. Each names the
// fault in the fewest words that still distinguish it from its neighbours.
var (
	MarkdownOutsideFmt        = both("「%s」超出書庫範圍，已留下連結文字", "\"%s\" leaves the vault; the link text remains")
	DiagMarkdownMissingNote   = both("這個 Markdown 連結在書庫裡找不到目標；文字留著，並標出原因。", "This Markdown link finds nothing in the vault; its text stays, with the reason beside it.")
	DiagImageMissing          = both("圖片的檔案不在書庫裡", "Picture file not in the vault")
	DiagLinkNoTarget          = both("連結沒有目標", "Link with no target")
	DiagLinkManyTargets       = both("連結有多個目標", "Link with several targets")
	DiagUnknownCallout        = both("沒見過的提示框類型", "Unrecognised callout type")
	DiagRiskyFence            = both("程式碼區塊裡的筆記語法", "Note syntax inside a code block")
	DiagEmbedFragmentGone     = both("找不到嵌入指定的小節或區塊", "The embedded section or block was not found")
	DiagEmbedFragmentRepeated = both("嵌入指定的小節在那篇筆記裡不只一個", "The embedded section name belongs to more than one section")
	DiagEmbedNotExpanded      = both("摘錄裡的嵌入改以連結呈現", "An embed inside an excerpt is shown as a link")
	DiagRenderFailed          = both("內文無法轉譯，已改顯示原始文字", "The body could not be rendered; its source text is shown instead")
	DiagHighlightFailed       = both("程式碼著色沒有完成", "Code highlighting did not finish")
	DiagLinkBlockGone         = both("找不到連結指定的區塊", "The linked block was not found")
	DiagLinkSectionGone       = both("找不到連結指定的小節", "The linked section was not found")
	DiagCommentUnclosed       = both("沒有配對的註解記號", "Unpaired comment marker")
)

// DiagCommentContainerUnclosed names silence confined to one Markdown container.
var DiagCommentContainerUnclosed = both("所在 Markdown 區塊沒有配對的註解記號", "Unpaired comment marker in a Markdown container")

// What each of those faults means, and what the page did about it. A reader
// who sees only the fault cannot tell whether the page in front of them is
// missing something.
var (
	DiagImageMissingNote = both(
		"這篇要顯示的圖片，書庫裡沒有那個檔案。圖片留在原處，旁邊標出來。",
		"This note shows a picture and the vault holds no file at that path. The picture is left where the author put it, marked in place.")
	DiagUnwrittenNote  = both("這個 wikilink 或嵌入的目標尚未建立。", "This wikilink or embed points at something that has not been written.")
	DiagAmbiguousNote  = both("這個 wikilink 或嵌入的目標不只一個。", "This wikilink or embed has more than one target.")
	DiagCalloutNote    = both("沒見過的提示框類型，用一般的樣式顯示。", "Unrecognised callout type; shown in the plain style.")
	DiagFenceNote      = both("程式碼區塊裡有看起來像筆記語法的文字；照原樣顯示。", "A code block holds text that looks like note syntax; it is left as written.")
	DiagEmbedNote      = both("找不到嵌入指定的小節或區塊，所以沒有顯示那篇筆記的內容，原處標出找不到的是哪一個。", "The embedded section or block was not found; nothing of that note is shown, and its place says which one is missing.")
	DiagEmbedManyNote  = both("嵌入指定的名字在那篇筆記裡不只一個小節；這裡顯示第一個。", "The embedded name matches more than one section in that note; the first is shown.")
	DiagEmbedDepthNote = both("嵌入只展開一層，所以摘錄裡的嵌入改以連結呈現。", "Embeds expand one level, so an embed inside an excerpt is shown as a link.")
	DiagBlockNote      = both("目標筆記沒有這個區塊；連結已改為指向整篇筆記。", "The target note has no such block; the link now points at the whole note.")
	DiagSectionNote    = both(
		"目標筆記沒有這個小節；連結位址照原樣保留，點下去會落在筆記最上方。",
		"The target note has no such section; the address is kept as written, and following it lands at the top of the note.",
	)
	DiagCommentNote         = both("這個註解記號沒有找到配對，它後面的內容全被藏了起來。", "This comment marker has no partner, and everything after it is hidden.")
	DiagFrontmatterTOMLNote = both("這篇的欄位寫在 +++ 之間，是 TOML，沒有讀進來。要讓欄位生效，請改用 --- 之間的 YAML。", "This note's fields are TOML, between +++ lines, and none of them were read. Write them as YAML between --- lines to have them count.")
	DiagRenderNote          = both("Markdown 轉譯失敗；已顯示原始內容。", "Markdown rendering failed; the source is shown as written.")
	DiagHighlightFailedNote = both(
		"這個程式碼區塊的著色沒有完成，改用沒有著色的原文顯示。",
		"Highlighting this code block did not finish; it is shown without colours.",
	)
	DiagUnknownNote = both("這一頁還沒有這項發現的說法。", "This page has no words for this finding yet.")
)

// DiagCommentContainerNote explains that later containers remain readable.
var DiagCommentContainerNote = both("這個註解記號沒有找到配對，所在 Markdown 區塊剩下的內容被藏了起來。", "This comment marker has no partner, and the rest of its Markdown container is hidden.")

// The five reasons a figure is not shown: a label for the findings rail, and
// the note said both there and where the figure would have stood. Each note
// says what was found, why the whole figure is withheld, and what the author
// can write instead.
var (
	DiagFigureTooLarge     = both("圖解檔超過大小上限", "Figure over the size limit")
	DiagFigureTooLargeNote = both(
		"這個圖解檔的大小是 %s，超過 %s 的上限，所以沒有顯示。把檔案縮小，或拆成幾個圖解。",
		"This figure's file is %s, over the %s limit, so it is not shown. Make the file smaller, or split it into several figures.",
	)
	DiagFigureEncoding     = both("圖解檔不是 UTF-8", "Figure not saved as UTF-8")
	DiagFigureEncodingNote = both(
		"這個圖解檔不是有效的 UTF-8，或以 UTF-16 的位元組順序記號（BOM）開頭；遇到這個記號，瀏覽器會不管檔案宣告的編碼，所以沒有顯示。請用編輯器以 UTF-8（不含 BOM）重新存檔。",
		"This figure's file is not valid UTF-8, or it starts with a UTF-16 byte-order mark, which makes a browser ignore the encoding the file declares; it is not shown. Save it again as UTF-8 without a byte-order mark.",
	)
	DiagFigureNestedFrame     = both("圖解裡有嵌入的框架", "Figure holds a nested frame")
	DiagFigureNestedFrameNote = both(
		"這個圖解含有 %s。這類元素在圖解打開時就可能連到這台機器以外，所以整個圖解沒有顯示。請把內容直接寫成圖解檔裡的 HTML 與 SVG。",
		"This figure contains %s. An element like that can reach outside this machine as soon as the figure opens, so the figure is not shown. Write the content as HTML and SVG inside the figure's own file.",
	)
	DiagFigureLoadsElsewhere     = both("圖解會向外連線或自行跳轉", "Figure connects out or moves on its own")
	DiagFigureLoadsElsewhereNote = both(
		"這個圖解含有 %s。這類元素會讓瀏覽器預先連線、改變網址的解析基準，或自動跳到別的頁面，所以整個圖解沒有顯示。樣式請寫在檔案內的 <style>；要指向別處，用一般連結即可。",
		"This figure contains %s. An element like that makes the browser connect ahead, changes what addresses resolve against, or moves to another page on its own, so the figure is not shown. Put styles in a <style> element inside the file; to point somewhere else, an ordinary link is fine.",
	)
	DiagFigureScriptOutside     = both("圖解的腳本不在檔案內的 <script> 裡", "Figure script outside an inline <script>")
	DiagFigureScriptOutsideNote = both(
		"這個圖解有 %s。只有直接寫在檔案內 <script> 元素裡的腳本，才能依確切內容核可；外部腳本檔、事件屬性和 javascript 網址都無法釘住，所以整個圖解沒有顯示。請把腳本移進檔案內的 <script>，用 addEventListener 綁定事件。",
		"This figure has %s. Only script written inside a <script> element in the file can be approved by its exact contents; a script file, an event attribute or a javascript: address cannot be pinned, so the figure is not shown. Move the script into a <script> element in the file and attach events with addEventListener.",
	)
)
