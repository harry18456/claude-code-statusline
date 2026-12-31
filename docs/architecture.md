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
- 有 `--usage-api` 時，`cmd/statusline` 另外用 `internal/usage` 取得 payload 沒有的額度，一樣以純值傳給 renderer。見下面的「Usage API」。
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
- 額度有 `resets_at` 時，顯示成 `5h:85% (1h 23m) 7d:55% ▼2% (3d 9h)`。
  - 百分比到 80% 以上時是紅色，其餘是灰色。
  - 倒數的格式是 `(Xd Yh)`、`(Xh Ym)`、`(Ym)`、`(now)`。
  - 只有 `7d` 帶進度箭頭。預期用量是「已經過的天數（無條件進位）× 100 ÷ 7」。實際用量比它高時是紅色的 `▲N%`，比它低時是灰色的 `▼N%`，相同時是 `≈`。ASCII 模式是 `^N%`、`vN%`、`~`。
- 有 `--usage-api` 時，額度段的後面接著 API 來的項目，例如 `7d:55% ▼2% (3d 9h) fable:16% spend:$112/$500`。
  - 順序是 `5h`、`7d`、依模型分的額度、`spend`。
  - payload 有 `five_hour` 或 `seven_day` 時用 payload 的；沒有時用 API 的。
  - `spend` 顯示已用金額和上限（整數美元）。金額不是美元，或格式不對時，顯示百分比，例如 `spend:23%`。顏色一律看百分比。
  - 數字前的 `~`（例如 `fable:~16%`）表示這個數字超過 15 分鐘了。payload 來的數字不加。
  - 依模型分的額度只在重置時間和畫面上的 `7d` 相差超過 60 秒時才顯示倒數。`spend` 沒有倒數。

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
| `--usage-api` | 顯示 usage API 來的額度。預設關閉。見「Usage API」 |
| `--version` | 印出版本後結束 |

不合法的 flag、不認得的 `--hide` key、互相衝突的顯示 flag，都只在 stderr 印出警告（用 `claude --debug` 看得到）。執行檔照常輸出，結束代碼是 0。

## 環境變數

這些變數不是專案的設定，是執行環境給的。

| 變數 | 預設 | 效果 |
|---|---|---|
| `COLORTERM` | 由終端機決定 | `truecolor` 或 `24bit` 時，進度條用 RGB 漸層 |
| `CLAUDE_CONFIG_DIR` | `~/.claude` | Claude Code 的設定目錄。session registry 先從 `<dir>/sessions/` 讀，再從 `~/.claude/sessions/` 讀。`--usage-api` 不用它 |
| `ANTHROPIC_API_KEY`、`ANTHROPIC_AUTH_TOKEN`、`CLAUDE_CODE_OAUTH_TOKEN`、`CLAUDE_CODE_USE_BEDROCK`、`CLAUDE_CODE_USE_VERTEX`、`CLAUDE_CODE_USE_FOUNDRY` | 沒有設 | 有任何一個不是空的時，`--usage-api` 沒有效果：session 用的可能不是 `.credentials.json` 的帳號 |

## Session 名稱查詢

`internal/peername` 把 payload 的 `session_id` 對應到一個名稱。其他 Claude Code session 用這個名稱當 `SendMessage` 的地址。

- 來源是 Claude Code 的 session registry：`<config>/sessions/<pid>.json`，欄位是 `sessionId`、`name`、`updatedAt`。這個格式沒有官方文件。`<config>` 先看 `$CLAUDE_CONFIG_DIR`，再看 `~/.claude`。
- 只讀 64 KiB 以下的一般 `*.json` 檔。同一個資料夾裡的 `*.key` 是機密，從不開啟。
- 任何失敗都當成「沒有名稱」，這一段就不顯示。
- payload 的 `session_name` 是 AI 產生的標題，可能和這個地址不同，所以查詢不用它。
- Claude Code 隨時可能替 session 改名。互動式 session 一開始叫 `<folder>-<xx>`，`xx` 是兩個十六進位字元；背景工作一開始用它的 job id。每次輸出都重讀 registry，所以名稱會跟著變。
- 在 Windows 上，檔案用 `FILE_SHARE_DELETE` 開啟，Claude Code 在讀取期間仍然可以刪除或改寫它。開檔的程式在 `internal/sharedfile`，`internal/usage` 也用它。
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

## Usage API

`--usage-api` 開啟時，`internal/usage` 向 `/usage` 畫面背後的 API 取得 payload 沒有的額度。這個 API 沒有公開文件。為什麼這樣設計、哪些做法不選、有哪些風險，都寫在 `docs/decisions/0002-usage-api-opt-in.md`。

### 什麼時候不動作

- 沒有 `--usage-api`，或有 `--hide rate`。
- 命令列有不認得的 flag 或多出來的文字，例如 `--usage-api false`。
- 作業系統是 macOS：Claude Code 把 token 存在 Keychain。
- 上面環境變數表裡那 6 個認證變數有任何一個不是空的。
- payload 沒有 `transcript_path`，或它的形狀不是 `<設定目錄>/projects/<專案>/<檔名>.jsonl`。
- 設定目錄裡沒有 `.credentials.json`。
- 快取資料夾屬於別的使用者，或別人可以寫（只檢查 Linux）。這時會印警告。

不動作時，程式不讀憑證檔、不連網、不寫快取。

`.credentials.json` 存在、但裡面沒有登入資料時（例如只用 API key），程式最多 5 分鐘讀一次這個檔，不連網，也不顯示。

### 一次查詢

1. 從 payload 的 `transcript_path` 取得這個 session 的設定目錄。不用 `CLAUDE_CONFIG_DIR`，也不退回 `~/.claude`。
2. 對 `<設定目錄>/.credentials.json` 做 `os.Stat`，得到修改時間和大小（合稱戳記）。
3. 讀快取：`os.UserCacheDir()/claude-code-statusline/usage-<hash>.json`。`<hash>` 來自設定目錄的路徑，所以同一個設定目錄的所有 session 共用一份。
4. 戳記沒變，而且還沒到下次可以嘗試的時間：直接用快取。這是最常見的情況，不開憑證檔，也不連網。
5. 其他情況才讀憑證檔。讀之前先寫一次快取：到了可以嘗試的時間時，這次寫入同時把下次時間設成 5 分鐘後。寫不進去就不讀、不送。
6. 憑證裡的帳號指紋和快取裡的不同時，丟掉舊的額度：使用者換過帳號，或登出了。
7. Token 可以用、時間也到了，才送一次 `GET https://api.anthropic.com/api/oauth/usage`。
8. 寫回快取，算出要顯示的資料。

### 限制

| 項目 | 值 |
|---|---|
| 請求頻率 | 每個設定目錄最多 5 分鐘一次。剛好同時更新的 session 可能各送一次 |
| HTTP 429 之後 | 等 15 到 60 分鐘（依 `Retry-After`） |
| 請求的期限 | 2 秒。整個查詢最多 2.5 秒，超過就不等 |
| 回應大小 | 最多讀 256 KiB |
| 憑證檔大小 | 最多讀 1 MiB |
| 標成舊值（`~`） | 資料超過 15 分鐘 |
| 不再顯示 | 該項的重置時間已過；或資料超過 24 小時 |
| 依模型分的額度 | 最多顯示 4 個 |

### 安全

- Token 只從憑證檔讀進記憶體，只送到固定的網址。程式不跟隨轉址，只走 HTTP/1.1。
- 程式不更新 token，不寫憑證檔，不印出、不記錄、不存 token。
- 標準函式庫全域 `log` 的輸出會丟掉，因為 `net/http` 可能用它印出伺服器傳來的文字。
- 快取只有：版本、下次可以嘗試的時間、上次成功的時間、憑證檔的戳記、帳號指紋（雜湊值）、整理過的額度（含花費金額）。
- API 回應裡的標籤先整理成 `a-z`、`0-9`、`.`、`_`、`-`（最多 16 個字元）才會顯示。從快取讀回來時再整理一次。renderer 還有最後一道防護：標籤含有可見 ASCII 以外的 byte 時，不顯示那一項。
- 第二道帳號檢查：payload 的 `seven_day` 和 API 的 `7d` 重置時間相差超過 60 秒時，API 的項目全部不顯示。

### 警告

失敗只影響 API 來的項目。警告印在 stderr，格式是 `statusline warning: usage API: <分類>`。分類有 `HTTP <狀態碼>`、`timeout`、`network error`、`bad response`、`cache write failed`、`cache directory is not private`、`reset time differs from the payload`、`internal error`。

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
- Linux 和 macOS 專用的測試（FIFO、快取資料夾的權限）只有 Linux job 會執行。在 Windows 上開發時，先用 `GOOS=linux CGO_ENABLED=0 go test -c ./internal/usage/` 編譯出測試執行檔，再到 WSL 執行它（工作目錄要有 `testdata/`）。
- CI 沒有 macOS job。macOS 版只確認過能編譯，沒有實際執行過測試。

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
