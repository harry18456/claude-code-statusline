# ◆ claude-code-statusline

為 [Claude Code](https://docs.anthropic.com/en/docs/claude-code) 打造的即時狀態列。每次回應後顯示模型、上下文用量、花費、時間、Git 分支與速率限制。

[English](README.md) | [繁體中文](README.zh-TW.md)

---

## 畫面說明

```
◆ Sonnet 4.6 ⚙ high T │ ███████░░░ 78% 1M │ $1.23 ⚡96% │ 14m32s │ 5h:85% (1h 23m) 7d:55% ▼2% (3d 9h)
⎇ main* │ +84/-12 │ my-project/internal/renderer │ ⚙ code-reviewer │ ⇄ my-project-56
```

### 第一行

| 區段 | 範例 | 說明 |
|------|------|------|
| `◆` | `◆` | Anthropic 品牌菱形（紫色）。ASCII 模式顯示 `<>` |
| 模型 | `Sonnet 4.6` | 目前使用的 Claude 模型名稱 |
| 執行火力 | `⚙ max` | 來自 payload 的 `effort.level`（`low`/`medium`/`high`/`xhigh`/`max`），顯示在模型名稱後。顏色隨成本風險漸強：low 灰、medium 青、high 黃、xhigh 紅、max 粗紅。開啟 extended thinking／fast mode 時加上灰色 `T`/`F` 後綴（`⚙ max T`、`⚙ high TF`）；關閉或不存在的訊號不顯示。欄位不存在（舊版 Claude Code、或不支援 effort 的模型）或等級未知時整段隱藏。ASCII：`effort:max think fast` |
| 進度條 | `████████░░` | 10 格上下文視窗使用量 |
| 百分比 | `78%` | 上下文使用率。綠色 < 70%，黃色 70–89%，紅色 ≥ 90% |
| ⚠ 警告 | `⚠` | 上下文 ≥ 90% 時才出現 |
| 視窗大小 | `200k` / `1M` | 完全由 payload 的 `context_window_size` 驅動顯示。當 `exceeds_200k_tokens=true`（session 已跨過 200k token 貴價門檻，input 2×、output 1.5×）時 `1M` 會轉**紅色** |
| 花費 | `$1.23` | 本次 session 累積 token 費用（估算值）。黃色 > $0，紅色 ≥ $10，$0.00 時顯示為灰色 |
| 快取命中率 | `⚡99%` | **最近一次 request** 的 prompt cache 命中率（非 session 累計）：`cache_read / (input + cache_creation + cache_read)`。灰 ≥ 80%、黃 50–79%、紅 < 50%。當 `current_usage` 不存在或為 null（session 剛開始、`/compact` 之後）或分母為零時隱藏。ASCII：`cache:99%` |
| 時間 | `14m32s` | Session 總時長。不足 1 秒時隱藏 |
| 速率限制 | `5h:85% (1h 23m) 7d:55% ▼2% (3d 9h)` | 5 小時與 7 天配額使用率（僅 Claude Pro/Max）。≥ 80% 時轉紅。有重置時間時附加倒數：`(Xd Yh)` / `(Xh Ym)` / `(Ym)` / `(now)` |
| 7d 節奏 | `▲7%` / `▼3%` / `≈` | 對 `seven_day` 配額，依**每日線性預期**使用量比對實際用量：`expected = ceil(elapsed / 1 天) × (100/7)`，亦即第 1 天預期 14.29%、第 2 天 28.57%、…、第 7 天 100%。跳階點對齊 `resets_at` 鐘點，非日曆午夜。任何非零偏差都會顯示方向性指標：紅色 `▲<N>%`（超支）或灰色 `▼<N>%`（落後）；`<N>` 為 `round(|偏差|)` 並取下限 `1`。灰色 `≈` 僅在偏差為零時出現（極罕見，因 `100/7` 非有限小數）。僅在缺 `resets_at` 或視窗已過期時不顯示；`5h` 永不顯示此指示。ASCII 模式降級為 `^<N>%` / `v<N>%` / `~` |
| 額外配額（需自行開啟） | `fable:16%` / `spend:$112/$500` | 只有加上 `--usage-api` 才會顯示（預設關閉）。這些是 payload 沒有的配額：單一模型的每週配額（標籤由 API 提供，例如 `fable`），以及有花費上限的帳號的 `spend`：已用金額和上限，以整數美元顯示；金額不是美元時顯示百分比。payload 沒有 5 小時或 7 天的數值時，這兩項也會從同一個來源補上。≥ 80% 時轉紅。數字前的 `~`（`fable:~16%`）表示這個數值已經超過 15 分鐘。詳見[來自 usage API 的額外配額](#來自-usage-api-的額外配額) |

### 第二行

| 區段 | 範例 | 說明 |
|------|------|------|
| 分支 | `⎇ main*` | 目前 Git 分支。`*` 表示有未提交的變更 |
| 行數 | `+84/-12` | 本次 session 中 Claude 新增／刪除的行數 |
| 目錄 | `my-project/internal/renderer` | 專案 root + 相對路徑（正斜線）。Root 依三層 fallback 判定：(1) 若 `workspace.project_dir` 為目前目錄的嚴格祖先則採用；(2) 否則由目前目錄向上搜尋第一個 `.git`（檔案或資料夾）；(3) 都失敗則退回當前目錄的 base name。當 current dir 等於 root 時僅顯示 root base name |
| 指示器 | `⚙ code-reviewer` | 執行中的子 agent 名稱，或 worktree 時顯示 `⚙ worktree:name`。Worktree 優先於 agent |
| 定址名稱 | `⇄ my-project-56` | 其他 Claude Code session 傳訊息給這個 session 時用的名稱，也就是 `ListAgents` 顯示、`SendMessage` 接受的地址。用 payload 的 `session_id` 到 Claude Code 內部的 session registry（`<config>/sessions/*.json`，`<config>` 為 `$CLAUDE_CONFIG_DIR` 或 `~/.claude`）比對取得。它可能和 AI 產生的 session 標題不同，所以 statusline 一律讀 registry，不用 payload 的 `session_name`。互動 session 的起始名稱是 `<資料夾名>-<xx>`（兩碼十六進位，例如 `my-project-d1`），背景 job 的起始名稱是 job id。之後 Claude Code 可能自動改名（背景 job 改成 AI 標題，互動 session 可能改成簡短的自動名稱），這一段會在下次刷新時顯示新名稱。找不到相符項目時隱藏（舊版 Claude Code，或內部格式改變）。ASCII：`peer:my-project-56` |
| Bridge 地址 | `· bridge:session_01…` | 只有這個 session 連上 Remote Control（`/remote-control`）時，才會接在定址名稱後面。**別台機器**的 session 用定址名稱找不到你，要用這整串地址（`bridge:` 加上 registry 的 `bridgeSessionId`）當 `SendMessage` 的收件地址。每次重新連上 Remote Control 都會換新地址，請用當下顯示的那一個。只有登入你帳號的 session 能使用；分享截圖時，仍請把它當成帳號識別碼看待。可用 `--hide bridge` 隱藏。ASCII：`peer:<名稱> bridge:<id>` |

數值為零的區段會完全隱藏（`+0/-0`、`0m0s`、未提供的速率限制）。

---

## 安裝

### 第一步 — 下載執行檔

前往 [Releases](https://github.com/harry18456/claude-code-statusline/releases/latest) 下載對應平台的檔案：

| 平台 | 檔案名稱 |
|------|---------|
| macOS（Apple Silicon） | `statusline-darwin-arm64` |
| macOS（Intel） | `statusline-darwin-amd64` |
| Linux（x86_64） | `statusline-linux-amd64` |
| Windows（x86_64） | `statusline-windows-amd64.exe` |

### 第二步 — 放置執行檔

**macOS / Linux**

```bash
# 將檔名替換為你下載的版本
mv statusline-darwin-arm64 ~/.claude/statusline
chmod +x ~/.claude/statusline
```

**Windows**（PowerShell）

```powershell
Move-Item statusline-windows-amd64.exe "$env:USERPROFILE\.claude\statusline.exe"
```

### 第三步 — 設定 Claude Code

編輯 `~/.claude/settings.json`（若不存在請自行建立）。

**macOS / Linux**

```json
{
  "statusLine": {
    "type": "command",
    "command": "/Users/你的使用者名稱/.claude/statusline"
  }
}
```

**Windows**

```json
{
  "statusLine": {
    "type": "command",
    "command": "C:/Users/你的使用者名稱/.claude/statusline.exe"
  }
}
```

將 `你的使用者名稱` 替換為實際的使用者名稱。Windows 上也請使用正斜線 `/`。

若 `settings.json` 已有內容，在既有物件內新增 `"statusLine"` 即可：

```json
{
  "someOtherSetting": true,
  "statusLine": {
    "type": "command",
    "command": "/Users/你的使用者名稱/.claude/statusline"
  }
}
```

### 第四步 — 驗證

重新啟動 Claude Code。第一次回應後，狀態列應出現在終端機底部。

隨時可確認已安裝的版本：

```bash
~/.claude/statusline --version      # macOS / Linux
~/.claude/statusline.exe --version  # Windows
```

---

## 命令列 flags

直接在 Claude Code `settings.json` 的 command 內設定 statusline 行為。

```json
{
  "statusLine": {
    "type": "command",
    "command": "C:/Users/你的使用者名稱/.claude/statusline.exe --nerdfont --hide effort,duration"
  }
}
```

Breaking change：`CLAUDE_STATUSLINE_ASCII`、`CLAUDE_STATUSLINE_NERDFONT`、`CLAUDE_STATUSLINE_POWERLINE` 已不再讀取。請改用命令列 flags。

| Flag | 效果 |
|------|------|
| `--ascii` | 純 ASCII 輸出（`#---`）。若同時指定 `--nerdfont` 或 `--powerline`，ASCII 優先 |
| `--nerdfont` | 啟用 Nerd Font 圖示與 Powerline 分隔符。需要終端機已安裝 [Nerd Font](https://www.nerdfonts.com/) |
| `--powerline` | 只啟用 Powerline 箭頭分隔符，不啟用 Nerd Font 圖示 |
| `--hide <keys>` | 隱藏逗號分隔的段落。可重複指定；已知 key 會合併 |
| `--usage-api` | 自行開啟：顯示從 Claude usage API 讀到的額外配額。預設關閉。會用到你的 Claude Code 登入 token，開啟前請先讀[來自 usage API 的額外配額](#來自-usage-api-的額外配額) |
| `--version` | 印出執行檔版本並結束，不渲染 statusline |

Hide keys：`model`、`effort`、`bar`、`size`、`cost`、`cache`、`duration`、`rate`、`branch`、`lines`、`dir`、`agent`、`session`、`bridge`。隱藏 `session` 時也不會讀取 session registry；`bridge` 只隱藏 Remote Control 地址，定址名稱照常顯示。

Config 錯誤採容錯渲染：未知 hide key、衝突的渲染 flags、unknown flag、缺少 `--hide` 值、positional arg 都只會寫 stderr 警告供 `claude --debug` 檢查，仍會渲染 statusline 並 exit 0。

`COLORTERM=truecolor|24bit` 仍作為終端能力偵測，用於 RGB 漸層進度條；它不是本專案 config。

`CLAUDE_CONFIG_DIR` 只用來找 Claude Code 的 session registry 以取得定址名稱（先找 `$CLAUDE_CONFIG_DIR/sessions/`，再找 `~/.claude/sessions/`）。它由你的 Claude Code 設定決定，同樣不是本專案 config。

### 渲染層級

執行檔根據 flags 與終端能力選擇渲染方式：

| 層級 | 條件 | 進度條樣式 |
|------|------|-----------|
| True color | `COLORTERM=truecolor` 或 `24bit` | 每格獨立 RGB 漸層，綠 → 黃 → 紅 |
| ANSI | 預設 | 依整體百分比顯示單一顏色 |
| ASCII | `--ascii` | `#` 已填，`-` 未填 |

### 範例：Nerd Font + 隱藏段落

```json
{
  "statusLine": {
    "type": "command",
    "command": "/Users/你的使用者名稱/.claude/statusline --nerdfont --hide effort,duration,rate"
  }
}
```

### 來自 usage API 的額外配額

預設關閉。加上 `--usage-api` 後，會顯示 Claude Code 沒有放進 statusline payload 的配額，例如單一模型的每週配額：

```
… │ 7d:55% ▼2% (3d 9h) fable:16%
```

```json
{
  "statusLine": {
    "type": "command",
    "command": "C:/Users/你的使用者名稱/.claude/statusline.exe --usage-api"
  }
}
```

**開啟前請先讀這一段。** 這些數字來自 `https://api.anthropic.com/api/oauth/usage`，也就是 Claude Code `/usage` 畫面背後的端點。它不是公開文件記載的 API，而且請求要用到你的 Claude Code 登入 token。Anthropic 的[法律與合規頁面](https://code.claude.com/docs/en/legal-and-compliance)說明，OAuth 登入是給 Claude Code 與其他 Anthropic 原生應用程式使用的，而且 Anthropic 可以不另行通知就執行這項限制。要不要開啟由你自己決定，風險也由你自己承擔。這個端點隨時可能改變或失效。

開啟後，執行檔會做這些事：

- 從 payload 的 `transcript_path` 找出這個 session 的設定目錄。你用多個設定目錄時，每個帳號顯示的是自己的數字。
- 從 `<設定目錄>/.credentials.json` 讀 token，這是 Claude Code 自己使用的檔案。執行檔不會修改這個檔、不會更新 token，也不會印出、記錄或儲存 token。
- 只對這個固定網址送出一個 `GET` 請求，不會送到別的主機，也不跟隨轉址。設了 `HTTPS_PROXY` 時，請求會經過那個 proxy。Proxy 看得到主機名稱，看不到 token；但如果你的電腦信任 proxy 自己的憑證（有些公司網路會這樣要求），它就看得到。
- 每個設定目錄最多每 5 分鐘送一次請求，最多等 2 秒。有兩種情況會多送：剛好同時更新的 session 可能各送一次；換到另一個帳號時會馬上送一次。
- 同一個設定目錄的所有 session 共用一個小快取檔，放在你的使用者快取資料夾：Windows 是 `%LocalAppData%\claude-code-statusline`，Linux 是 `$XDG_CACHE_HOME/claude-code-statusline` 或 `~/.cache/claude-code-statusline`。快取不存 token。它存百分比、重置時間、花費金額、上次成功和下次請求的時間、憑證檔的大小和修改時間，以及一個用來分辨帳號的雜湊值。
- 請求失敗時（包含 HTTP 429），畫面保留同一個帳號上一次的數值。超過 15 分鐘的數值前面會加 `~`。重置時間一過，或超過 24 小時，該數值就不再顯示。

下列情況這個 flag 不會送請求，也不會顯示任何東西：

- macOS：Claude Code 把 token 存在 Keychain。
- 設了 `--hide rate`。
- 命令列有不認得的 flag 或多出來的文字，例如 `--usage-api false` 裡的 `false`。要關閉功能，請直接移除這個 flag。
- 設了 `ANTHROPIC_API_KEY`、`ANTHROPIC_AUTH_TOKEN`、`CLAUDE_CODE_OAUTH_TOKEN`、`CLAUDE_CODE_USE_BEDROCK`、`CLAUDE_CODE_USE_VERTEX` 或 `CLAUDE_CODE_USE_FOUNDRY` 其中任何一個：這時 session 用的帳號可能和已儲存的登入不同。
- 沒有用 Claude 訂閱帳號登入。

請求失敗時只會在 stderr 寫一行（用 `claude --debug` 可以看到），不會影響 statusline 的其他部分。

---

## 從原始碼編譯

需要 [Go](https://go.dev/) 1.21 以上版本。如果你的版本比 `go.mod` 寫的舊，第一次編譯時會自動下載那個版本。

```bash
git clone https://github.com/harry18456/claude-code-statusline.git
cd claude-code-statusline
go build -o ~/.claude/statusline ./cmd/statusline/
chmod +x ~/.claude/statusline
```

---

## 關於花費顯示

`$cost` 是根據 Claude API token 費率計算的本次 session **估算值**。若你使用 Claude Pro 或 Max 訂閱方案，實際上不是按 token 計費，此數字僅供參考，不會反映在帳單頁面。

---

## 授權

[MIT](LICENSE)
