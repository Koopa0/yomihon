---
type: lesson
slug: point-at-your-own-folder
level: fundamental
created: 2026-09-22
lang: zh-Hant
---

指定 Markdown 資料夾，啟動閱讀器：

```sh
yomihon ~/notes
```

開啟它印出的網址（第一個資料夾是 `http://127.0.0.1:9610`），即可閱讀、瀏覽資料夾與搜尋。啟動不會改動筆記；閱讀期間讓指令持續執行，結束時在終端機按 `Ctrl+C`。

介面語言在設定頁切換，正文不會翻譯。筆記可用 `lang` 欄位宣告語言，例如 `zh-Hant` 或 `ja`。

沒有規則檔也能讀，課程與索引依筆記寫的類型排出來。[[書庫的規則檔]]宣告 `check` 接受的類型與欄位，以及命令列要扣住的資料夾。設定步驟見 [[L02 Add a rules file]]。
