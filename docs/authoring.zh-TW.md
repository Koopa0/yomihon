# 做一門課

[English](authoring.md) | 繁體中文

準備文字編輯器與 [yomihon 執行檔](https://github.com/koopa0/yomihon/releases)。任何 Markdown 資料夾都能閱讀、搜尋與排成課程。規則檔讓 `yomihon check` 依你選的類型與欄位檢查筆記，這份指南就從它開始。

## 取得入門規則檔

開啟你安裝的執行檔所屬版本的發佈頁，下載 **Source code** 壓縮檔。取出 `examples/vault/System/schemas/vault-schema.toml`，複製到筆記資料夾裡的 `System/schemas/vault-schema.toml`。不必安裝 Go，也不必 clone Git repo。入門規則檔要和執行檔取自同一個版本：不同版本的規則檔與執行檔不一定讀得懂彼此。某個版本的原始檔網址是 `https://raw.githubusercontent.com/koopa0/yomihon/<tag>/examples/vault/System/schemas/vault-schema.toml`，把 `<tag>` 換成該版本的 tag。從原始碼編譯時，使用[同一份 checkout 的入門規則檔](../examples/vault/System/schemas/vault-schema.toml)。

入門規則檔是讓你調整的起點。請逐一核對資料夾、筆記類型、欄位清單與隱私目錄是否符合你的筆記。尤其 `privacy.never_egress_dirs` 會讓那些目錄不出現在指令輸出裡，但不會把它們從本機閱讀介面隱藏。「整體狀況」頁會指出不存在的隱私目錄，名稱寫錯時就會發現。yomihon 只讀取規則檔，不寫入它。

下面的小範例先保留入門規則檔原樣。在筆記資料夾建立 `Concepts/`、`Inbox/`、`Lessons/`、`Maps/` 與 `Notes/`，對應入門規則檔 `folders.checked` 列出的目錄。第一、第二與第四個目錄可以先留空，再把下面四個檔案存入 `Notes` 與 `Lessons`。範例沿用英文檔名，wikilink 也寫這些檔名，標題也來自它們：筆記的標題取內文第一個 `#` 標題，沒有就用檔名；frontmatter 不寫標題，也不寫領域。

## 排好課程

### `Notes/First course.md`

```markdown
---
type: study-path
lang: en
---

## Main line {sequence=primary}
- [[Start]]
    - More detail {sequence=local}
        - [[Extra]]
- [[Continue]]

## Reference {sequence=none}
- [[Start]] — revisit when needed
```

最短的主線只有三行：一個以 `{sequence=primary}` 結尾的標題，加上兩行單元。選讀支線要在 `Start` **底下**多開一行；`{sequence=local}` 標在這行，不能直接標在 `Start` 上。

| 標記 | 讀者會看到什麼 |
| --- | --- |
| `primary` | 按寫下的順序走主線，這些單元算入課程總數。 |
| `local` | 選讀支線，有自己的數量與前後順序，不接入主線。 |
| `none` | 查閱資料，不算課程數量，也不參與前後順序。 |

標記放在 H2–H6 標題的末尾，或開啟子清單的那行末尾。每條分支都要宣告自己的角色。單元那行以一個 wikilink 起頭，後面可以加說明。

## 寫單元

### `Lessons/Start.md`

```markdown
---
type: lesson
slug: first-course-start
level: fundamental
lang: en
---

Read this first. What do you already know about the subject?
```

### `Lessons/Continue.md`

```markdown
---
type: lesson
slug: first-course-continue
level: fundamental
lang: en
---

Try one small example using what you read in Start.
```

### `Lessons/Extra.md`

```markdown
---
type: lesson
slug: first-course-extra
level: fundamental
lang: en
---

An optional explanation for readers who want more detail.
```

這些值由入門規則檔宣告。換成自己的課程時，請選你調整後的規則檔允許的值。每個單元的 slug 要獨一且保持穩定，`lang` 則寫內文的語言。

## 認識欄位

筆記能寫的欄位是 yomihon 定義的封閉清單：`type`、`aliases`、`draft`、`based_on`、`lang`、`created`、`slug`、`level`、`prerequisites`、`verified_on` 與 `verified_with`；Obsidian 自己的 `tags` 與 `cssclasses` 也放行。規則檔決定每一種筆記能寫其中哪些，清單以外的鍵，`yomihon check` 一律以 `schema.unknown_key` 回報。[frontmatter 參考](../skills/yomihon/references/frontmatter.md)說明每個欄位的作用。

標題是內文第一個 `#` 標題，其次是 frontmatter 裡寫的 `title`，都沒有就用檔名；`title` 不在清單上，`yomihon check` 仍會回報。筆記不寫領域；領域是筆記所在的資料夾，取規則檔在 `folders.domain_from` 指名的根目錄底下那一層。

還沒寫完的筆記寫 `draft: true`，寫完就刪掉這一行；沒有 `draft` 就是完成。yomihon 只會安靜地標出草稿，絕不改你的筆記，所以這個變更要你在編輯器裡自己做。

## 取代一篇筆記

一篇筆記取代另一篇時，刪掉舊的，並把舊檔名加進新筆記的 `aliases`，這樣指向舊名稱的連結仍然到得了。只有在下列情況才這樣做：新筆記談的是同一件事、你的筆記放在 Git 倉庫裡、你寫的想法沒有在 `based_on` 引用舊筆記，而且每一篇連到舊筆記的筆記你都看過。`yomihon check` 會回報斷掉的連結，但不會回報仍然連得到、讀起來意思卻已經不同的連結。完整規則見[寫作規則](../skills/yomihon/references/writing-for-the-reader.md)。

## 閱讀與檢查

執行 `yomihon ~/notes`，把路徑換成你的資料夾。開啟它印出的網址，點「課程」，再點 **First course**。主線有兩個單元，另有一個選讀；Start 的下一個是 Continue，Extra 留在支線裡。

執行 `yomihon check --root ~/notes`，檢查失效連結、frontmatter 問題與未宣告的課程分支。檢查不改檔案，請在編輯器裡修正。閱讀時，閱讀桌最下方的「整體狀況」也列出連結與 frontmatter 的問題。資料夾沒有規則檔時，這個指令仍會回答，先說明沒有扣住任何東西，並略過需要筆記類型的檢查。

YAML 清單裡的引用要加引號：寫 `based_on: ["[[Note]]"]` 或 `based_on: ["Note"]`。沒加引號的 `based_on: [[Note]]` 會讀成巢狀清單，`yomihon check` 會為該欄位回報一次 `schema.reference_nested_sequence`，筆記頁也會用你的語言說明。它和其他 frontmatter 規則一樣，只檢查 `folders.checked` 裡的筆記。請在編輯器裡改；yomihon 不動它。

更多寫法可參考[課程語法參考](../skills/yomihon/references/courses.md)。
