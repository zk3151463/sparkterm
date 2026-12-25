<p align="left"><a href="README.md">English</a> · <a href="README_ZH.md">简体中文</a> · <strong>繁體中文</strong> · <a href="README_KO.md">한국어</a> · <a href="README_JA.md">日本語</a></p>

<p align="center">
  <a href="https://zk3151463.github.io/sparkterm/"><img alt="官網" src="https://img.shields.io/badge/%E5%AE%98%E7%B6%B2-zk3151463.github.io%2Fsparkterm-1984FC"></a>
  <a href="https://github.com/zk3151463/sparkterm/releases/latest"><img alt="最新版本" src="https://img.shields.io/github/v/release/zk3151463/sparkterm?color=1984FC"></a>
  <a href="https://github.com/zk3151463/sparkterm"><img alt="GitHub" src="https://img.shields.io/badge/GitHub-zk3151463%2Fsparkterm-181717"></a>
  <a href="https://github.com/zk3151463/sparkterm/stargazers"><img alt="Stars" src="https://img.shields.io/github/stars/zk3151463/sparkterm?color=1984FC"></a>
</p>

<h1 align="center">拾光終端 SparkTerm</h1>

**漫客（Manke）出品的、內建 AI 助手的本機終端。**

SparkTerm 是一個以原生 UI 打造的本機終端，專為你電腦上的 Shell 而生：支援多分頁與分割視窗，並內建一個緊貼在終端旁的 AI 助手——它既能讀取終端輸出，也能把指令打回終端裡執行。無需設定任何遠端主機，開箱即用。

© 漫客（Manke）。授權條款見 [LICENSE](LICENSE)。

## 功能

- **終端**：多分頁、任意分割、搜尋、拖曳排序；全彩、寬字元與輸入法；關鍵字高亮、行號、時間戳記；十套內建配色並可匯入 `.itermcolors`；輸出編碼、字型與縮放；Shell 歷史指令提示與路徑補全；tmux / vim / htop 滑鼠操作。
- **本機 Shell**：標題列一鍵開啟預設 Shell；「新增分頁」選單、系統匣與指令面板列出所有可用 Shell（Windows 的 PowerShell、CMD、Git Bash、WSL；macOS / Linux 已安裝的 Shell）。
- **指令完成提醒**：在背景分頁中執行完畢的指令會在分頁上提示；非零結束代碼以紅色標示，並附上指令耗時。
- **本機檔案**：檔案面板可在終端旁瀏覽與編輯本機檔案，AI 助手也可讀取、寫入、列出目錄與搜尋這些檔案。
- **工作區設定**：把 Shell 連同工作目錄、啟動指令與環境變數存成一個設定，之後在側邊欄一鍵開啟。
- **AI 助手**：為每個終端開啟獨立對話，直接讀取其輸出並鍵入指令；詢問 / 自動審核 / 完全允許三種權限模式；可設定審核模型、工具呼叫上限與逾時；支援貼上圖片與檔案作為附件。
- **智慧代理接入**：內建助手、本機 ACP 代理（Claude Code、Codex、Grok、Gemini CLI 等）、MCP 與 Skill 接入；可一鍵安裝 Claude Code、Codex、OpenCode 等主流 AI 工具。API Key 等機密使用本機加密儲存（啟動自動開啟，無需解鎖）。
- **系統洞察**：系統監控與處理程序面板直接讀取本機 CPU、記憶體、磁碟、網路與處理程序，無需 SSH。
- **輔助工具**：指令歷史、快捷指令、廣播輸入、連線記錄；快捷鍵可自訂。
- **外觀**：淺色 / 深色 / 跟隨系統、背景圖、半透明、介面縮放；五種介面語言。
- **安全**：隱私模式、本機機密加密儲存，無需解鎖（備份匯出仍端到端加密）。

## 使用

```sh
# 從原始碼執行（需要 Go 1.27.3，可透過 GOTOOLCHAIN 自動下載）
go run .

# 指定資料目錄
SPARKTERM_DATA_DIR=/tmp/sparkterm-data go run .
```

首次啟動會直接開啟本機 Shell。點擊標題列的 **AI 助手** 按鈕，或按應用程式快捷鍵，即可在目前終端旁開啟助手面板。右側工具列的系統監控與處理程序占用每 2 秒重新整理一次，也可以點面板裡的「重新整理」立即讀取。

## 建置與開發

```sh
# 驗證本機化改造涉及的測試
go test ./internal/app -run '^TestLocalOnly' -count=1
go vet ./internal/app

# 修改 locales/*.json 後重新產生多語系目錄
GOFLAGS=-mod=mod go run github.com/egoist/mygo/cmd/mygo generate

# 打包安裝檔
go tool mygo build -platform windows/amd64 -o dist
```

本機終端模式由 `main.go` 中的 `app.Platform{LocalOnly: true}` 開啟；介面過濾集中在 `internal/app/localmode.go`、`localsidebar.go` 與各進入點函式的 `localOnly` 分支。

## 授權

© 漫客（Manke）。詳見 [LICENSE](LICENSE)。SparkTerm 基於開源專案 `sshyard`（AGPL v3）開發，其上游程式碼庫仍依其自身授權條款維護。
