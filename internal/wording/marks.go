package wording

// What the reader's own marks say on a note page: the toolbar over a selection,
// the field a thought is written in, the line a change answers with, the actions
// on one mark and the names a screen reader reads. A mark is one thing in one of
// three states, so the same words serve a highlight turned into a thought and a
// question turned back.
//
// Nothing here says where a mark is kept. The reader only reads; what happened to
// a file is not the reader's business, and a reason a mark was not kept is one of
// the three the reader can act on.

// The toolbar over a selection and the field beside a mark.
var (
	// MarksToolbar names the toolbar for a screen reader.
	MarksToolbar = both("對選取的字", "For the selected text")
	// MarksHighlight and MarksAskAbout are the full names; the floating
	// selection toolbar uses the compact three-word verbs beside keycaps so it
	// stays on one row down to 320px without altering the list/margin wording.
	MarksHighlight        = both("劃線／寫想法", "Highlight or write")
	MarksAskAbout         = both("標為疑問", "Mark as question")
	MarksToolbarHighlight = both("劃線", "Highlight")
	MarksToolbarAsk       = both("疑問", "Question")
	MarksToolbarCopy      = both("複製", "Copy")
	// MarksCopy is the full copy-with-source wording used on lists, margin notes,
	// and as the accessible title of the toolbar's copy control.
	MarksCopy = both("複製（含出處）", "Copy with source")

	// MarksWords names the field the reader writes in.
	MarksWords = both("補充疑問", "Add to question")
	// MarksOptional explains what closing an empty field keeps.
	MarksOptional = both("寫想法（留白只劃線）", "Write a thought (leave blank to highlight)")
	// MarksDone and MarksCancel close the field.
	MarksDone   = both("完成", "Done")
	MarksCancel = both("取消", "Cancel")
	// MarksComposing is said when the reader presses the finish key while a
	// word is still being chosen.
	MarksComposing = both("還在選字：先按 Enter 選定，再按完成", "Still choosing characters: press Enter to confirm, then Done")
	// MarksEditing labels the field above the words while it is open.
	MarksEditing = both("編輯中", "Editing")
	// MarksSectionNeedsWords is said when a thought on a whole section, a drill
	// or the note is emptied: there is no passage to fall back to.
	MarksSectionNeedsWords = both("想法要有字，留著原來的", "A thought needs words; the earlier words are kept")
)

// The lines a change answers with, said where the reader's eyes are.
var (
	MarksAskedUndo    = both("已標為疑問", "Marked as a question")
	MarksAlreadyAsked = both("這一段已經是疑問", "This passage is already a question")
	// MarksAskedWithWords answers the button that marks a place as a question,
	// pressed where the question there has words of the reader's in it.
	MarksAskedWithWords = both("這則疑問裡有寫下的字，沒有移除", "This question has words written in it, so it was not removed")
	MarksSelectFirst    = both("先選一段原文", "Select a passage first")
	MarksNowThought     = both("已改成想法", "Made a thought")
	MarksNowHighlight   = both("已改成劃線", "Made a highlight")
	MarksNowResolved    = both("已標為已解決", "Marked as resolved")
	MarksCancelled      = both("已取消", "Cancelled")
	// MarksHighlightKept distinguishes cancelling a thought from removing the highlight.
	MarksHighlightKept = both("已取消想法，保留劃線", "Thought cancelled. Highlight kept.")
	// MarksNotCancelledFmt covers a lost response as well as a failed write.
	MarksNotCancelledFmt = both("無法確認是否已取消，已儲存的字可能還在。%s", "Could not confirm cancellation. Saved text may remain. %s")
	MarksConfirmCancel   = both("這則想法已儲存，還要取消嗎？", "This thought was saved. Cancel it?")
	MarksDeleted         = both("已刪除", "Deleted")
	MarksNowLit          = both("已劃線", "Highlighted")
	MarksUndo            = both("復原", "Undo")
	// MarksRedo is offered beside what an undo took back, so that no undo loses
	// what the reader wrote.
	MarksRedo = both("重做", "Redo")
	// MarksUndoneFmt says what an undo took back; the argument is one of the
	// nouns below.
	MarksUndoneFmt = both("已復原：%s", "Undone: %s")
	// MarksNothingToUndo and MarksCannotUndo answer an undo with nothing to do.
	MarksNothingToUndo = both("沒有可以復原的", "Nothing to undo")
	MarksCannotUndo    = both("這一步已經不能復原了", "This step can no longer be undone")
	MarksCannotRedo    = both("這一步已經不能重做了", "This step can no longer be redone")
	// MarksNotKeptFmt is a field's own line when the words were not kept; the
	// argument is a reason below.
	MarksNotKeptFmt = both("無法確認是否已儲存。%s", "Could not confirm the save. %s")
	MarksRetry      = both("再試一次", "Try again")
	// MarksTheirWords stands before the words another page has written in the mark
	// while the reader was writing in it, and the two after it are the choice.
	MarksTheirWords = both("這一則剛在別處寫了：", "Just written elsewhere:")
	MarksUseMine    = both("換成我的字", "Replace with mine")
	MarksKeepTheirs = both("留下那些字", "Keep those words")
	// MarksMarkNotKeptFmt answers a passage or a place that could not be marked,
	// where no words were written.
	MarksMarkNotKeptFmt = both("沒有留下：%s", "Not kept: %s")
	// MarksKept is said when a field with new words in it closes.
	MarksKept = both("已儲存", "Saved")
	// MarksNotDeletedFmt and MarksNotUndoneFmt answer a delete and an undo that
	// did not happen; the argument is a reason.
	MarksNotDeletedFmt = both("沒有刪除：%s", "Not deleted: %s")
	MarksNotUndoneFmt  = both("沒有復原：%s", "Not undone: %s")
	// MarksNotChangedFmt answers a mark that could not be resolved, reopened or
	// turned into another kind.
	MarksNotChangedFmt = both("沒有更改：%s", "Not changed: %s")
	MarksPressEscFirst = both("先按 Esc 取消選取，再刪除", "Press Esc to clear the selection, then delete")
	// MarksAmbiguous answers a selection that cannot be placed.
	MarksAmbiguous = both(
		"分不出這一句在筆記裡是哪一處，沒有留下。",
		"Where this sentence stands in the note cannot be told, so nothing was kept.",
	)
	MarksHiddenShow = both("文中的標記目前隱藏", "Marks in the text are hidden")
	MarksShow       = both("顯示", "Show")
)

// What an undo took back, the noun that follows "Undone:".
var (
	MarksWhatHighlight   = both("劃線", "highlight")
	MarksWhatQuestion    = both("標為疑問", "mark as a question")
	MarksWhatWords       = both("想法的字", "thought")
	MarksWhatThought     = both("改成想法", "make it a thought")
	MarksWhatToHighlight = both("改成劃線", "make it a highlight")
	MarksWhatResolve     = both("標為已解決", "mark as resolved")
	MarksWhatDelete      = both("刪除", "delete")
)

// The reasons something was not kept or changed, which are all the reader is
// told. Each stands after the colon of a line above.
var (
	MarksReasonTooLong  = both("這一則太長", "it is too long")
	MarksReasonLimit    = both("標記已達上限（5,000 則）", "marks have reached the limit (5,000)")
	MarksReasonNotWrite = both("寫入磁碟失敗", "writing it to disk failed")
	MarksReasonNoAnswer = both("yomihon 沒有回應", "yomihon did not answer")
	MarksReasonGone     = both("它剛在別處刪除了", "it has just been deleted elsewhere")
	MarksReasonChanged  = both("它的字剛在別處改過", "its words have just changed elsewhere")
)

// The actions on one mark.
var (
	MarksWriteThought = both("寫想法", "Write a thought")
	// MarksWriteThoughtFmt names that control for one place, a section or the
	// note, and begins with the words it shows.
	MarksWriteThoughtFmt = both("寫想法：%s", "Write a thought: %s")
	MarksEdit            = both("編輯", "Edit")
	MarksResolve         = both("標為已解決", "Mark as resolved")
	MarksReopen          = both("再標為疑問", "Mark as a question again")
	MarksToThought       = both("改成想法", "Make it a thought")
	MarksToHighlight     = both("改成劃線", "Make it a highlight")
	MarksDelete          = both("刪除", "Delete")
	MarksMore            = both("更多", "More")
	MarksActions         = both("這一則的動作", "Actions for this mark")
)

// How a mark is named in the margin and to a screen reader.
var (
	MarksResolvedLead = both("已解決 ·", "Resolved ·")
	MarksWholeSection = both("整節", "Whole section")
	MarksChanged      = both("原文已變動", "The passage has changed")
	// MarksOfThePassageFmt wraps the first words of a passage that a question
	// with no words of its own stands for.
	MarksOfThePassageFmt = both("「%s」", "\"%s\"")
	// The accessible names, which begin with the state. The argument is the
	// first words of the thought, the question or the passage.
	MarksNameHighlightFmt = both("劃線：%s", "Highlight: %s")
	MarksNameThoughtFmt   = both("想法：%s", "Thought: %s")
	MarksNameQuestionFmt  = both("疑問：%s", "Question: %s")
	MarksNameResolvedFmt  = both("已解決的疑問：%s", "Resolved question: %s")
)

// The keys the help panel adds on a note page that can keep marks. The key is
// drawn beside each; these say what it does.
var (
	KeysHighlight = both("劃線，旁邊打開欄位，寫了字就是想法。焦點在一則上：寫它的字", "Highlight, with a field beside it; what you type is a thought. On a mark: write its words")
	KeysQuestion  = both("標為疑問，不打開欄位。焦點在一則上：把它轉成疑問", "Mark as a question, without a field. On a mark: make it a question")
	KeysCopy      = both("複製選取的字或這一則，附上出處", "Copy the selection, or the mark, with its source")
	KeysEnter     = both("焦點在一則上：寫想法或編輯", "On a mark: write or edit")
	KeysDone      = both("欄位裡：完成", "In a field: done")
	KeysEscape    = both("欄位裡：收起，字留著。其他：關掉最上層", "In a field: close it, the words stay. Otherwise: close the top layer")
	KeysDelete    = both("焦點在一則上：刪除（可以復原）", "On a mark: delete (can be undone)")
	KeysUndo      = both("復原上一步（欄位裡是文字的復原）", "Undo the last step (in a field, undo typing)")
	KeysResolve   = both("焦點在疑問上：標為已解決，或再標為疑問。有讀音的頁：切換讀音", "On a question: mark as resolved, or as a question again. On a page with readings: show or hide them")
	KeysNeighbour = both("上一則／下一則標記", "Previous / next mark")
	KeysShowMarks = both("顯示或隱藏文中的標記", "Show or hide marks in the text")
)
