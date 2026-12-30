package wording

// The page of the reader's marks, and the desk's corner of it.
var (
	// MarksTitle names the page and every way to it.
	MarksTitle = both("我的標記", "My marks")

	// MarksLede says what the page lists, and nothing of its order, which the
	// reader chooses. MarksAndDraftsLede says it where the rules declare the type
	// a reader's thoughts are filed under.
	MarksLede          = both("你在筆記裡的劃線、想法和疑問。", "Your highlights, thoughts and questions.")
	MarksAndDraftsLede = both("你在筆記裡的劃線、想法和疑問，以及還是草稿的想法筆記。", "Your highlights, thoughts and questions, and your thought notes that are still drafts.")

	// MarksNone is the page with nothing on it. It says how a first mark is made.
	MarksNone = both("還沒有標記。打開一篇筆記，選一段文字，就能劃線、寫想法或標為疑問。", "No marks yet. Open a note and select some text to highlight it, write a thought or mark it as a question.")
	// MarksNoneOfKind is a kind the reader has no mark of, when they have others.
	MarksNoneOfKind = both("沒有這一類的標記。", "No marks of this kind.")

	// MarkPlaceNotFound names a section a mark is on that its note no longer has.
	MarkPlaceNotFound = both("找不到原來的小節", "Section not found")

	// MarkKindLabel and MarkKindAll are the choice of kind; its other members
	// are the kinds below.
	MarkKindLabel = both("種類", "Kind")
	MarkKindAll   = both("全部", "All")
	// MarkKindResolved is the resolved questions, in the choice of kind.
	MarkKindResolved = both("已解決", "Resolved")

	QuestionKind  = both("疑問", "Question")
	ThoughtKind   = both("想法", "Thought")
	HighlightKind = both("劃線", "Highlight")
	ResolvedKind  = both("已解決的疑問", "Resolved question")

	// The choice of order.
	MarkOrderLabel  = both("排序", "Order")
	MarkOrderNewest = both("最新在前", "Newest first")
	MarkOrderNote   = both("依筆記", "By note")
	MarkOrderOldest = both("最早在前", "Oldest first")

	// MarksCopyAll copies the marks on the page, of the kind chosen.
	MarksCopyAll = both("複製這些標記（含出處）", "Copy these marks with source")

	// What a copy answers with. MarksCopiedSome is the copy of a list that
	// leaves out the marks of notes the rules keep back.
	MarksCopied     = both("已複製", "Copied")
	MarksCopiedSome = both("已複製，不含隱私資料夾裡的筆記", "Copied, except marks in private folders")
	MarksNotCopied  = both("沒有複製", "Not copied")

	// CopyWithheld refuses a request for the text of a note the rules keep back.
	// No page offers it.
	CopyWithheld = both("這篇筆記在隱私資料夾裡。", "This note is in a private folder.")
)
