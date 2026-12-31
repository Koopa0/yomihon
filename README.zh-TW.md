# yomihon

[English](README.md) · [快速開始](#快速開始) · [常用指令](#常用指令) · [文件導覽](#文件導覽)

在本機瀏覽器中像讀書一樣閱讀 Markdown 資料夾，不更動原始筆記。選取句子即可留下劃線、想法或疑問，下次從「我的標記」或「閱讀桌」回到原處。線上試讀（共用[範例書庫](examples/README.zh-TW.md)，每小時還原）見 [yomihon.koopa0.dev][demo]。

![yomihon 桌面閱讀畫面：日文課與目錄書庫雙頁籤側欄](.github/media/reading-zh-TW.png)

## 快速開始

從 [Releases][releases] 下載 macOS、Linux x86-64 或 Windows x86-64 執行檔，或以 Go 1.27 以上安裝：

```sh
go install github.com/koopa0/yomihon/cmd/yomihon@latest
```

開啟任意包含 `.md` 或 `.markdown` 的資料夾，再於瀏覽器造訪終端機印出的 `127.0.0.1` 網址：

```sh
yomihon ~/notes
```

-   若 macOS 阻擋未簽章執行檔，執行 `xattr -d com.apple.quarantine "$(command -v yomihon)"`。
-   想試讀內建的 Go 與日文範例課程，clone 本儲存庫後執行 `yomihon examples/vault`。

## 常用指令

-   `yomihon [<dir>]`：於本機提供資料夾閱讀服務，每個資料夾保留固定網址。
-   `yomihon vaults` 與 `yomihon vaults remove <名稱>`：列出或移除已登錄的資料夾。
-   `yomihon check [--root <dir>]`：檢查失效連結與 frontmatter。
-   `yomihon marks [--export]`：列出未解疑問與草稿，或將所有標記匯出為 Markdown。
-   `yomihon approve-figure <path>` 與 `yomihon revoke-figure <path>`：管理嵌入 HTML 圖解的腳本執行權限。

## 文件導覽

-   [做一門課](docs/authoring.zh-TW.md)：課程、單元、選讀支線與選用規則檔 `System/schemas/vault-schema.toml`。
-   [系統架構](ARCHITECTURE.zh-TW.md)：元件設計、資料流與儲存結構。
-   [資料清冊](docs/privacy/data-inventory.md)與[威脅模型](docs/security/threat-model.md)：本機邊界、`reader-notes/.yomihon/marks/` 標記存放與圖解隔離。
-   [檢查規則](docs/judge-rules.md)：`yomihon check` 執行的驗證規則。
-   [寫作技能指引](skills/README.md)：提供 agent 撰寫 yomihon 筆記的規範。
-   [參與貢獻](CONTRIBUTING.md)：本機開發流程與 `make verify`。
-   [安全性政策](.github/SECURITY.md)：漏洞回報方式與發行執行檔來源驗證。

## 狀態與授權

`v0.1.0`（1.0 前開發階段），介面在 `v1.0.0` 前仍可能調整。錯誤回報見 [Issues][issues]。依據 [MIT License][license] 授權釋出。

[demo]: https://yomihon.koopa0.dev
[issues]: https://github.com/koopa0/yomihon/issues
[license]: LICENSE
[releases]: https://github.com/koopa0/yomihon/releases
