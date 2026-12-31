package wording

// The router and the browser's origin refusal need their own explanation:
// neither means a page is missing or that a note failed to save.
var (
	RequestRefusedKicker      = both("請求遭拒", "Request refused")
	RequestMethodRefusedTitle = both("這個網址不接受這種請求", "This address does not accept this request")
	RequestMethodRefusedLede  = both("請用下方連結重新開啟頁面。", "Open the page again using a link below.")
	RequestOriginRefusedTitle = both("這個請求不是從 yomihon 的頁面送出的", "This request did not come from a yomihon page")
	RequestOriginRefusedLede  = both("請從閱讀頁面重新操作。", "Try again from the reading page.")
)
