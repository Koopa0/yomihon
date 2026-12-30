package wording

// ThoughtDoor names the link, and the page it opens, that hands the reader the
// template of a note of their own based on this one.
var ThoughtDoor = both("用範本寫一篇筆記", "Start a note from a template")

// ThoughtMarkdown labels the copyable text.
var ThoughtMarkdown = both("Markdown", "Markdown")

// ThoughtCopy labels the clipboard enhancement.
var ThoughtCopy = both("複製 Markdown", "Copy Markdown")

// ThoughtCopied confirms a clipboard write.
var ThoughtCopied = both("已複製。", "Copied.")

// ThoughtCopyFailed preserves the manual copying path.
var ThoughtCopyFailed = both("請選取上方文字，手動複製。", "Select the text above and copy it manually.")

// ThoughtObsidian names the optional external editor action.
var ThoughtObsidian = both("在 Obsidian 建立筆記", "Create in Obsidian")

// ThoughtSectionFmt is ThoughtDoor for one place; the argument is the note's
// title or the section's heading.
var ThoughtSectionFmt = both("用範本寫一篇筆記：%s", "Start a note from a template: %s")

// ThoughtNoteNameFmt is the file name a reader's thought starts with; the
// arguments are the source note's title and the minute the thought was begun.
var ThoughtNoteNameFmt = both("%s的想法 %s", "Thought on %s %s")

// DeclaredBy labels reverse source declarations, distinct from body backlinks.
var DeclaredBy = both("出自這篇的筆記", "Notes that cite this one as their source")

// WholeSource labels a declaration that names no narrower location.
var WholeSource = both("整篇", "Whole note")

// ThoughtLabel names a thought of the reader's own wherever one is listed beside
// the text it answers: its first sentence stands after it.
var ThoughtLabel = both("想法", "Thought")

// PredictHint is said directly above a closed question fold, whether or not the
// reader answers: it names the one moment a guess is honest, which is before the
// answer is open. Nothing here asks for a reply; the control after it writes a
// thought about the section the question is in.
var PredictHint = both("看答案前，可以先試著回答", "You can try answering before you open the answer")

// ThoughtBeforeAnswer is the line a thought draft opens with when its section
// holds a closed question fold, so the guess is written under it before the
// answer is read.
var ThoughtBeforeAnswer = both("看答案前，我的想法：", "My thoughts before opening the answer:")
