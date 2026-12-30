package wording

// QuestionControl names the reader's reversible location mark.
var QuestionControl = both("標為疑問", "Mark as question")

// QuestionControlFmt names that control for one section, and begins with the
// words it shows.
var QuestionControlFmt = both("標為疑問：%s", "Mark as question: %s")

// QuestionCleared confirms that the location mark was removed.
var QuestionCleared = both("已移除這則疑問。", "The question was removed.")

// QuestionNotStored reports a failed change without suggesting reading failed.
var QuestionNotStored = both(
	"標記沒有更新。閱讀不受影響。",
	"Your marks were not updated. Reading is unaffected.",
)

// QuestionUnavailable keeps a storage failure distinct from having no marks.
var QuestionUnavailable = both(
	"目前無法讀取標記，原有檔案未更動。",
	"Marks cannot be read right now. The existing file was left unchanged.",
)

// NoteNotFound says a note is not there to open: a stored mark whose note is no
// longer readable, or a request that names one the vault does not let a reader
// open.
var NoteNotFound = both("找不到這篇筆記", "Note not found")
