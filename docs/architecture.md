# 系統怎麼運作

claude-code-statusline 是一個 Go 執行檔，進入點是 `cmd/statusline/main.go`。Claude Code 把它當作 `statusLine` 指令：每次更新狀態列時，Claude Code 把一份 JSON payload 經由 stdin 傳給它，它輸出 2 行帶 ANSI 顏色的文字。

行為的依據是程式與測試。這份文件是摘要；和程式不一致時，以程式為準。

## 資料流

```
Claude Code → stdin 的 JSON → encoding/json → Go struct → 組出兩行輸出
```

- `internal/model/` 定義 payload 的 struct。部分欄位用寬鬆解碼：值是 null 或型別不對時，當成零值。細節在 `internal/model/payload.go`。
- `internal/renderer/` 用這些 struct 組出輸出。renderer 不做 IO。
- `cmd/statusline` 先取得外部狀態，再傳給 renderer：git 狀態來自 `internal/gitcache`，session 的 peer 名稱來自 `internal/peername`。
- stdin 是空的，或不是合法的 JSON 時，輸出一行灰色的 `─ │ parse error`，結束代碼是 0。

## 輸出格式

### 第 1 行

```
◆ model ⚙ effort │ progress_bar pct% size │ $cost ⚡cache% │ duration │ rate_limits
```

- effort 圖示（`⚙ low` 到 `max`）接在模型名稱後面。thinking 或 fast mode 開啟時，後面多一個灰色的 `T` 或 `F`。
- `size` 是 context 視窗的標籤：`200k` 或 `1M`。超過 200k 門檻後，`1M` 變成紅色。
- 百分比到 90% 以上時，後面多一個 `⚠`。
- `⚡cache%` 是最近一次請求的 prompt cache 命中率。
- 額度有 `resets_at` 時，顯示成 `5h:85% (1h 23m) 7d:55% ▲7% (3d 9h)`。
  - 百分比到 80% 以上時是紅色，其餘是灰色。
  - 倒數的格式是 `(Xd Yh)`、`(Xh Ym)`、`(Ym)`、`(now)`。
  - 只有 `7d` 帶進度箭頭。預期用量是「已經過的天數（無條件進位）× 100 ÷ 7」。實際用量比它高時是紅色的 `▲N%`，比它低時是灰色的 `▼N%`，相同時是 `≈`。ASCII 模式是 `^N%`、`vN%`、`~`。

### 第 2 行

```
⎇ branch* │ +added/-removed │ dirname │ ⚙ agent_or_worktree │ ⇄ peer_name
```

- 第 1 行的 `⚙` 是 effort。第 2 行的 `⚙` 是使用中的 agent 或 worktree；兩個都有時顯示 worktree。
- 分支名稱先用 git 查到的；查不到時用 payload 的 `worktree.branch`。有還沒 commit 的修改時，後面多一個 `*`。
- `⇄ peer_name` 是這個 session 的 `SendMessage` 地址，來自 session registry。ASCII 模式是 `peer:<name>`。找不到對應的紀錄時不顯示。
- Remote Control 連線期間，後面接 ` · bridge:<bridgeSessionId>`，ASCII 模式是 ` bridge:<id>`。其他機器上的 session 要用這個地址。

### 省略規則

- 值是零的段整段省略。
- 例外：`$0.00` 的費用會顯示，但顏色較暗。
- payload 沒有 `current_usage` 時，不顯示 cache 命中率。
- 時間不到 1 秒時不顯示。
- 任何一段都可以用 `--hide <keys>` 隱藏。

## 顯示模式

執行檔依終端機的能力選擇顯示方式：

| 模式 | 觸發條件 | 進度條 |
|---|---|---|
| True color | `COLORTERM=truecolor` 或 `24bit` | 每一格各自的 RGB 漸層（綠、黃、紅） |
| ANSI | 預設 | 依整體百分比決定的單一顏色 |
| ASCII | `--ascii` | `#` 是已用，`-` 是未用 |

## 命令列 flag

設定寫在 `settings.json` 的 `statusLine.command` 後面。舊的環境變數 `CLAUDE_STATUSLINE_ASCII`、`NERDFONT`、`POWERLINE` 已經移除。

| Flag | 效果 |
|---|---|
| `--ascii` | 只用 ASCII，不用 Unicode。優先於 `--nerdfont` 與 `--powerline` |
| `--nerdfont` | Nerd Font 圖示，加上 Powerline 分隔符號 |
| `--powerline` | `\ue0b0` 箭頭分隔符號，不用 Nerd Font 圖示 |
| `--hide <keys>` | 隱藏用逗號分開的段：`model,effort,bar,size,cost,cache,duration,rate,branch,lines,dir,agent,session,bridge`。可以重複。隱藏 `session` 時也不讀 registry；`bridge` 只隱藏 Remote Control 地址 |
| `--version` | 印出版本後結束 |

不合法的 flag、不認得的 `--hide` key、互相衝突的顯示 flag，都只在 stderr 印出警告（用 `claude --debug` 看得到）。執行檔照常輸出，結束代碼是 0。

## 環境變數

這兩個變數不是專案的設定，是執行環境給的。

| 變數 | 預設 | 效果 |
|---|---|---|
| `COLORTERM` | 由終端機決定 | `truecolor` 或 `24bit` 時，進度條用 RGB 漸層 |
| `CLAUDE_CONFIG_DIR` | `~/.claude` | Claude Code 的設定目錄。session registry 先從 `<dir>/sessions/` 讀，再從 `~/.claude/sessions/` 讀 |

## Session 名稱查詢

`internal/peername` 把 payload 的 `session_id` 對應到一個名稱。其他 Claude Code session 用這個名稱當 `SendMessage` 的地址。

- 來源是 Claude Code 的 session registry：`<config>/sessions/<pid>.json`，欄位是 `sessionId`、`name`、`updatedAt`。這個格式沒有官方文件。`<config>` 先看 `$CLAUDE_CONFIG_DIR`，再看 `~/.claude`。
- 只讀 64 KiB 以下的一般 `*.json` 檔。同一個資料夾裡的 `*.key` 是機密，從不開啟。
- 任何失敗都當成「沒有名稱」，這一段就不顯示。
- payload 的 `session_name` 是 AI 產生的標題，可能和這個地址不同，所以查詢不用它。
- Claude Code 隨時可能替 session 改名。互動式 session 一開始叫 `<folder>-<xx>`，`xx` 是兩個十六進位字元；背景工作一開始用它的 job id。每次輸出都重讀 registry，所以名稱會跟著變。
- 在 Windows 上，檔案用 `FILE_SHARE_DELETE` 開啟，Claude Code 在讀取期間仍然可以刪除它。
- `bridgeSessionId` 只在 session 連上 Remote Control 時是字串。斷線後是 null，每次重新連線是新的值。`Lookup` 把它放在 `Info.BridgeSessionID`：它和名稱來自同一筆紀錄，而且先通過 ASCII `[A-Za-z0-9_-]{1,128}` 的檢查。
- 其他機器上的 session 只能用 `bridge:<bridgeSessionId>` 找到這個 session，不能用本機名稱。

## Git 狀態快取

`internal/gitcache` 查分支和有沒有還沒 commit 的修改，並把結果快取 5 秒。

- 每個資料夾有自己的快取檔：`os.TempDir()/claude-statusline-git-cache-<hash>`。`<hash>` 是資料夾絕對路徑的 SHA-256 前 16 bytes（十六進位）。
- 內容是 `branch|dirty`，`dirty` 是 `1` 或 `0`。
- 是否過期，用檔案的修改時間（`os.Stat().ModTime()`）判斷。
- 寫入時先寫暫存檔，再 rename，所以同時執行的多個 statusline 不會讀到寫到一半的檔。
- 資料夾不是 git repo 時，也寫一份空的快取，避免每次都執行 git。
- HEAD 是 detached 時，分支名稱用短的 commit SHA。

## 版本

- `main.go` 的 `version` 變數預設是 `"dev"`。
- 發布時，`.github/workflows/release.yml` 用 `-ldflags="-X main.version=<tag>"` 注入 git tag。
- 本機用 `./dev.sh build` 時，注入的是 `git describe --tags --dirty`。
- `--version` 印出這個值。

## CI 與發布

- `.github/workflows/test.yml` 在 `ubuntu-latest` 和 `windows-latest` 執行 `go vet ./...` 與 `go test -race -count=1 -v ./...`。每次 push 到 `main`、每個 pull request 都會跑。兩個 job 互不影響（`fail-fast: false`），token 是唯讀的。
- `release.yml` 的第一個 job 就是呼叫 `test.yml`。所以 `v*` tag 要等兩個測試 job 都通過，才會編譯並發布執行檔。
- 發布的平台：darwin（amd64、arm64）、linux（amd64、arm64）、windows（amd64）。
- 本機、CI、發布用的 Go 版本都由 `go.mod` 的 `go` 那一行決定。發布前先看 https://go.dev/dl/ ：有新的修正版時，先更新那一行，再打 tag。原因在 `docs/decisions/0003-supported-go-version.md`。
- Windows 專用的測試（named pipe、`FILE_SHARE_DELETE`、需要管理員權限的 symlink 測試）只有在 Windows job 和開發者的 Windows 機器上會執行。

## 開發與除錯

- `./dev.sh build`：編譯並覆蓋正在使用的 `~/.claude/statusline.exe`。只在使用者要求時執行。
- `~/.claude/statusline.exe --version`：看安裝的版本。
- 抓 Claude Code 實際傳來的 payload：
  1. 在 repo 根目錄編譯兩個執行檔：`go build ./cmd/statusline/` 與 `go build ./cmd/debug-tee/`。
  2. 把 `settings.json` 的 `statusLine.command` 暫時指向 repo 根目錄的 `debug-tee.exe`。
  3. 等狀態列更新一次。`debug-tee` 把 payload 加到記錄檔的最後，再轉交給旁邊的 `statusline.exe`，所以畫面不變。
  4. 執行 `./dev.sh last-json`，最新的一份 payload 會寫到 `./debug.json`。
  5. 馬上把 `statusLine.command` 改回原來的值。
- 記錄檔預設是 `os.TempDir()/cc-statusline-debug.jsonl`，可以用環境變數 `STATUSLINE_LOG` 改。`STATUSLINE_REAL` 可以指定要轉交的執行檔。
- `statusLine` 是使用者層的設定，所以所有開著的 session 都會寫進同一個記錄檔。
- payload 含有 session id 和本機路徑。`.gitignore` 用 `/debug*.json*` 擋住它們，不要 commit。
