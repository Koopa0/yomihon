<h1><picture><source media="(prefers-color-scheme: dark)" srcset="assets/brand/yomihon-mark-on-paper.svg"><img src="assets/brand/yomihon-mark.svg" width="36" height="36" alt="" aria-hidden="true"></picture> yomihon</h1>

[English](README.md) | 繁體中文

[![CI](https://github.com/koopa0/yomihon/actions/workflows/ci.yml/badge.svg)](https://github.com/koopa0/yomihon/actions/workflows/ci.yml)
[![Go 版本](https://img.shields.io/github/go-mod/go-version/koopa0/yomihon?style=flat)](go.mod)
[![授權條款：MIT](https://img.shields.io/badge/license-MIT-blue?style=flat)](LICENSE)

**把一整個資料夾的 Markdown 當成書來讀。** 讀到不懂的句子，先在旁邊留個疑問，之後從「我的標記」回到原句。想接著往下讀，閱讀桌會記住這個瀏覽器上次停下的位置。

<picture>
  <source media="(max-width: 640px)" srcset=".github/media/reading-zh-TW-phone.png">
  <img src=".github/media/reading-zh-TW.png" alt="日文課「找到書的位置」，朗讀工具下方是讀者與館員的對話，漢字上方標有假名。">
</picture>

[桌面截圖](.github/media/reading-zh-TW.png) · [手機截圖](.github/media/reading-zh-TW-phone.png)

操作示範　[桌面加書籤與搜尋（17 秒）](.github/media/reading-desktop.gif) · [手機留疑問與回到原句（19 秒）](.github/media/reading-phone.gif)

兩段都是無聲 GIF。手機示範以程式模擬朗讀事件與選字。

yomihon 在本機執行，保留筆記原文。書庫裡只會寫入你的劃線、想法與疑問，放在 `reader-notes/.yomihon/marks/`，每台電腦各有一個檔案。如果用 Git 追蹤這個目錄，能讀取儲存庫的人也能讀到這些標記。

yomihon 本身不發出網路請求。筆記嵌入的 HTML 圖解必須由你核可該檔案的確切內容，才會執行腳本。瀏覽器不會自動抓取圖解引用的資源。點擊連結時，瀏覽器可能在頁面攔截之前就建立連線。已核可的圖解能透過腳本將資料送往任何地方。

## 線上試讀

[yomihon.koopa0.dev](https://yomihon.koopa0.dev) 上執行的是本 repo 的[範例書庫](examples/README.zh-TW.md)。所有訪客共用同一份筆記。每小時還原一次。

## 安裝

> [!IMPORTANT]
> **從 v0.3.0 升級前**，先用舊版執行 `yomihon left-open --root <書庫路徑> --format md`，保存輸出並記下閱讀位置。v0.4.0 不會自動匯入舊的閱讀位置與疑問。若有規則檔，請參照[新版範例](examples/vault/System/schemas/vault-schema.toml)調整，匯出前先核對 `privacy.never_egress_dirs`。原本呼叫 `left-open` 的腳本請改用 `yomihon marks`。

從最新版本[下載執行檔](https://github.com/koopa0/yomihon/releases/latest)，或用 Go 1.27 以上的版本安裝：

```sh
go install github.com/koopa0/yomihon/cmd/yomihon@latest
```

`@latest` 安裝最新的發行版，`@main` 安裝開發中的最新版本，也就是本頁說明的版本。

每個版本都有 macOS（Apple silicon 與 Intel）、Linux x86-64 與 Windows x86-64 的執行檔；其他機器請用 Go 安裝。在 macOS 與 Linux 上，把下載的檔案設為可執行，並以 `yomihon` 為名放進 `PATH`：

```sh
chmod +x yomihon_*
sudo mv yomihon_* /usr/local/bin/yomihon
```

執行檔沒有 Apple 簽章；macOS 拒絕開啟時，執行 `xattr -d com.apple.quarantine /usr/local/bin/yomihon`。在 Windows 上，把檔案改名為 `yomihon.exe`。

範例書庫附在原始碼裡，不在執行檔中。請取你所安裝版本的原始碼：下載該版本的原始碼壓縮檔，或 clone 本 repo 後切到它的標籤。

## 使用

```sh
yomihon ~/notes
```

接著開啟它印出的網址，第一個資料夾是 <http://127.0.0.1:9610>。你開過的每個資料夾都有自己固定的網址，下次會一起提供；`yomihon vaults` 列出它們，`yomihon vaults remove <名稱>` 移除一個。

任何 Markdown 資料夾（`.md` 與 `.markdown` 檔）都能直接讀，課程、單元與索引依筆記寫的類型讀出來。規則檔 `System/schemas/vault-schema.toml` 讓 `yomihon check` 多做驗證，並決定 `check`、`coverage`、`exists` 與 `marks` 要扣住什麼。`yomihon examples/vault` 開啟的書庫附有一份，可以照著改。如果由 agent 替你寫筆記，請先讓它讀 [`skills/`](skills/)。

想把筆記排成一門課，請看[做一門課](docs/authoring.zh-TW.md)，從取得規則檔、寫每一課，到排主線與選讀支線。

## 它做什麼

- **讀。** wikilink、callout、註腳、表格、Mermaid 圖、程式碼與 ruby，照作者寫的呈現。設定頁可選淺色、夜燈或跟隨系統，三種紙色，三段字級，明體、黑體或楷體。捲動筆記後，可從閱讀桌回到這個瀏覽器上次記下的閱讀位置。若想另外記住一處，按「加書籤」。這台裝置在每個書庫各有一枚書籤，按「移動書籤」才會換位置。
- **標記。** 選取原句後按「標為疑問」，可在同一筆標記上「補充疑問」。選「劃線／寫想法」會先劃線，取消想法時仍保留劃線。節名旁的按鈕則作用於整節。從「我的標記」可回到原文。
- **學。** 一門課會列出各部，在你說讀完的單元前面打勾，也連到前後各一個單元。支線是選讀。振假名可以隱藏。單元裡作者標了朗讀的日文段落，可以唸出來。範例書庫有一門[《Go 並行入門》](examples/vault/Notes/Books/Go%20並行入門.md)，另有[兩課日文短對話](examples/vault/Notes/Books/在圖書館讀日文.md)。
- **找。** 搜尋支援中文、日文與英文。筆記的小節放在側欄，引用它的筆記接在文末。索引列出同一主題底下的筆記。
- **報告。** 直接放在 `System/reports/` 的 Markdown 報告，依 `created` 欄位的日期（沒有就用檔名開頭的日期）由新到舊列出，每份以標題顯示，彼此靠各自寫下的連結串起來。
- **檢查。** 整體狀況頁列出筆記之間失效的連結，以及沒有其他筆記連過來的筆記。`yomihon check` 在終端機列出失效連結與 frontmatter 問題。
- **把標記交出去。** 一段文字或整份清單，都能複製成註明筆記與小節的 Markdown。`yomihon marks` 列出你標為疑問的位置，以及仍寫著 `draft: true` 的想法，新的在前，讓 agent 也讀得到。規則檔扣住的資料夾裡的東西一概不列。`yomihon marks --export` 把你的劃線、想法與疑問連同你寫的字印成 Markdown，交給別的程式；不加這個旗標，你寫的字不會被印出來。

介面有英文與繁體中文。筆記保留寫下時的語言。

## 目前狀態

開發中；第一個穩定版之前，介面還會變。缺陷請開 [Issues](https://github.com/koopa0/yomihon/issues)，安全性問題請走 [GitHub 私密漏洞回報](https://github.com/koopa0/yomihon/security/advisories/new)。

## 授權

yomihon 以 [MIT](LICENSE) 授權釋出。
