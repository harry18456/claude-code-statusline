# 0002 用 usage API 顯示 payload 沒有的額度（預設關閉）

- 狀態：已實作
- 日期：2026-12-30
- 修訂：2026-12-30。實作前請另一個 agent 審查設計，採納的項目已寫進下面各節（憑證檔的讀法、錯帳號的防護、快取的讀寫規則、只用 HTTP/1.1）。同一天稍後，使用者同意把 `spend` 顯示成金額（第 8 節）。程式寫好後，另外兩個 agent 審查了 Go 的寫法和安全性，採納的項目也寫進下面各節。

## 背景

- Claude Code 傳來的 payload 只有 `rate_limits.five_hour`、`seven_day`、`spend_limit`。依模型分的週額度（例如 Fable）不在 payload 裡。
- `/usage` 畫面背後的 `GET https://api.anthropic.com/api/oauth/usage` 有這些數字。這個 API 沒有公開文件。
- 使用者在 2026-12-30 決定支援，條件是：
  1. 要不要開，由使用者自己決定。
  2. 不限帳號或組織，有拿到就顯示。
  3. 遇到 429，但之前拿到過，就顯示舊值。
- 同一台機器可以有多個設定目錄，各自登入不同帳號。顯示的額度必須屬於這個 session 的帳號。

### 實測的回應（只記結構）

| 帳號 | 日期 | `limits[]` 的 `kind` | 其他 |
|---|---|---|---|
| Max | 2026-12-16 | `weekly_all`、`weekly_scoped`（Fable） | `five_hour` 是 null |
| Team | 2026-12-30 | `session`、`weekly_all`、`weekly_scoped`（Fable） | `five_hour`、`seven_day` 都有值 |
| Enterprise | 2026-12-30 | 空陣列 | `spend.enabled` 是 true，有 `spend.used`、`spend.limit` 和 `spend.percent` |

- 三次都是 HTTP 200。Team 和 Enterprise 各花 0.6 到 0.7 秒，用的是 HTTP/1.1。
- 用的 `User-Agent` 是 `claude-code-statusline/dev`。伺服器接受不是 Claude Code 的名稱。
- `limits[]` 每一項有 `kind`、`percent`（整數）、`percent_precise`、`resets_at`（RFC 3339 字串，有時帶微秒）、`scope`、`scope_key`。`percent` 是伺服器自己進位後的數字，和 `/usage` 畫面一致。
- `spend.used` 和 `spend.limit` 是 `{amount_minor, currency, exponent}`。金額是 `amount_minor` 除以 10 的 `exponent` 次方，例如 11200 和 2 是 112.00。
- `.credentials.json` 的 `claudeAiOauth` 有 `accessToken`、`expiresAt`（毫秒）、`scopes`、`subscriptionType`、`rateLimitTier`、`organizationUuid`、`accountUuid`。同一個檔還有 `mcpOAuth`（各 MCP server 的 token），所以檔案可以到 26 KB 以上。
- 用 `claude -p` 在 Team 和 Enterprise 各開一個 session：對話紀錄都在 `<設定目錄>/projects/<專案>/<session>.jsonl`，不在 `~/.claude`。`-p` 模式不會執行 `statusLine`。
- Max 帳號上，payload 的 `seven_day.resets_at` 和 API 的 `weekly_all.resets_at` 相差不到 1 秒。
- Team 帳號上，用 `claude -p --output-format stream-json --verbose` 看 Claude Code 自己收到的額度事件（`rate_limit_event`）：`seven_day` 和 `five_hour` 的重置時間，和 API 的 `weekly_all`、`session` 完全相同（2026-12-30）。payload 的 `rate_limits` 就是從這份資料來的。

## 決定

### 1. 開關

- 新 flag：`--usage-api`。預設關閉。
- 沒有這個 flag 時：不讀憑證檔、不連網、不寫快取。行為和 v1.7.0 相同。
- `--hide rate` 時也不讀、不連：這些數字都屬於 `rate` 這一段。
- 下列情況 flag 沒有效果，也不讀、不連：
  - 作業系統是 macOS（見第 9 節）。
  - 這些環境變數有任何一個不是空的：`ANTHROPIC_API_KEY`、`ANTHROPIC_AUTH_TOKEN`、`CLAUDE_CODE_OAUTH_TOKEN`、`CLAUDE_CODE_USE_BEDROCK`、`CLAUDE_CODE_USE_VERTEX`、`CLAUDE_CODE_USE_FOUNDRY`。那時 session 用的可能不是 `.credentials.json` 的帳號。
  - 命令列有看不懂的參數：不認得的 flag，或多出來的文字。例如 `--usage-api false`：Go 的布林 flag 只認 `--usage-api=false`，所以 `false` 是多出來的文字，照 Go 的規則 flag 反而是開啟的。後面的參數（例如 `--hide rate`）也不會被讀到。這時印一行警告。

### 2. 用哪個帳號

- 設定目錄只從 payload 的 `transcript_path` 取得。先做 `filepath.Clean`，再檢查：是絕對路徑；副檔名是 `.jsonl`；往上第二層資料夾的名稱剛好是 `projects`。設定目錄是 `projects` 的上一層。
- 不解析 symlink。`.jsonl` 檔不必存在。
- 形狀不對，或 payload 沒有 `transcript_path`：不顯示。
- 不用 `CLAUDE_CONFIG_DIR`，也不退回 `~/.claude`。原因見「不選的做法」。
- 第二道檢查：payload 有 `seven_day`、API 也有 `7d`，兩個重置時間都還沒到，而且相差超過 60 秒時，視為不同帳號，API 的項目全部不顯示，並印一行警告。

### 3. 憑證檔

- 來源：`<設定目錄>/.credentials.json` 的 `claudeAiOauth`。這是 Claude Code 自己用的檔。
- 只讀。不更新 token，不寫回這個檔，不印出、不記錄、不存 token。
- 只解出這幾個欄位：`accessToken`、`expiresAt`、`scopes`、`subscriptionType`、`rateLimitTier`、`organizationUuid`、`accountUuid`。檔案裡的其他內容不使用。
- 讀法：先 `os.Stat`，必須是一般檔案（可以是 symlink 指到的一般檔案）。再開檔、確認開到的是一般檔案、一次讀完（上限 1 MiB）、馬上關檔。關檔之後才解析。開著檔案的期間不做其他 IO，不跨過網路請求。Windows 上先用 `FILE_SHARE_DELETE` 開檔；失敗時改用 `os.Open` 再試一次（給超過 260 個字元的路徑用），之後不再重試。Linux 上用 `O_NONBLOCK` 開檔，所以路徑剛好被換成 FIFO 時不會卡住。
- 每次執行都對這個檔做一次 `os.Stat`，記下修改時間（奈秒）和大小，合稱「戳記」。`os.Stat` 不開檔案內容。
- 只在兩種時候讀檔案內容：戳記和快取裡的不同；或者到了可以送請求的時間。
- 帳號指紋：把 `organizationUuid`、`accountUuid`、`subscriptionType`、`rateLimitTier` 串起來做 SHA-256，取前 16 bytes（十六進位）。快取只存指紋。
- 檔案是 JSON 物件，但沒有 token：視為沒有登入。只用 API key、檔案裡只有 `mcpOAuth` 的使用者就是這種情況。它有自己的固定指紋，和任何帳號都不同。
- Token 可以用的條件：不是空的；長度不超過 4096；每個 byte 都在 0x21 到 0x7E；`expiresAt` 還沒到（缺少或是 0 視為未知，照送；小於 1e11 當成秒）；`scopes` 有內容時要含 `user:profile`（缺少或空的照送）。`expiresAt` 和 `scopes` 的型別不對時，當成缺少。

### 4. 請求

- 固定網址：`https://api.anthropic.com/api/oauth/usage`。只用 HTTPS。沒有 flag 或環境變數可以改網址。
- 標頭：`Authorization: Bearer <token>`、`anthropic-beta: oauth-2025-04-20`、`Accept: application/json`、`User-Agent: claude-code-statusline/<版本>`。
- 用專用的 `http.Transport`：`TLSNextProto` 設成非 nil 的空 map（只走 HTTP/1.1）、`DisableKeepAlives`、`Proxy: http.ProxyFromEnvironment`、TLS 驗證照預設。只走 HTTP/1.1 的原因：環境有 `GODEBUG=http2debug` 時，Go 的 HTTP/2 會把請求標頭印到 stderr，裡面有 token。
- `cmd/statusline` 把標準函式庫全域 `log` 的輸出丟掉。`net/http` 會用它印出一些網路事件，內容可能有伺服器傳來的文字。程式自己不用這個 `log`。
- 不跟隨轉址（`CheckRedirect` 回傳 `http.ErrUseLastResponse`）。token 不會被送到別的主機。
- 整個請求最多 2 秒。回應最多讀 256 KiB，超過算失敗。
- 請求在 statusline 自己的行程裡同步送出。不另開背景行程。
- `cmd/statusline` 另外給整個查詢 2.5 秒的總期限。超過就不等，其他段照常輸出，並印 `timeout` 警告。超過期限之後，還在跑的查詢不能再印任何警告。

### 5. 頻率

- 每個設定目錄最多 5 分鐘送一次請求。同一個設定目錄的所有 session 共用一份快取。
- 送請求之前，先把「下次可以嘗試的時間」寫成現在加 5 分鐘。寫不進去就不送。行程中途被終止時，這 5 分鐘也算用掉。
- 成功：5 分鐘後再試。
- HTTP 429：`Retry-After` 可以是秒數或 HTTP 日期，夾在 15 到 60 分鐘之間；沒有或不合法時用 15 分鐘。存好之後等 0.1 秒，再讀一次快取：同時送請求的另一個行程可能剛好用自己的結果蓋掉它。下次時間變早時，合併後再寫一次。
- 其他失敗（逾時、網路錯誤、其他狀態碼、回應格式不對）：5 分鐘後再試。
- 憑證讀得到但 token 不能用（例如過期）：不送請求，這 5 分鐘也算用掉。
- 「下次可以嘗試的時間」存成整秒，不滿一秒就進位，所以間隔不會少於 5 分鐘。
- 「下次可以嘗試的時間」比現在晚超過 65 分鐘時，當成時鐘被調過，視為可以嘗試。
- 兩個以上的行程在同一瞬間讀到過期的快取時，每個行程最多各送一次。

### 6. 快取

- 位置：`os.UserCacheDir()/claude-code-statusline/usage-<hash>.json`。`<hash>` 是設定目錄絕對路徑的 SHA-256 前 16 bytes（十六進位）；Windows 上先轉小寫。
- 資料夾權限 0700，檔案 0600。寫入方式是先寫暫存檔再 rename；rename 失敗時重試，最多 3 次，每次隔 20 毫秒。
- 資料夾已經存在時先檢查：擁有者要是執行的使用者，而且群組和其他人都不能寫。不符合時整個功能不動作，並印警告。在別人能寫的資料夾裡，快取檔會被換掉或刪掉：畫面會顯示假的數字，5 分鐘的限制也會失效。只有 `XDG_CACHE_HOME` 指到多人共用的位置時才會遇到。Windows 不檢查，因為 `%LocalAppData%` 的權限由系統管理，檔案模式看不出來。
- 內容：版本、下次可以嘗試的時間、上次成功的時間、憑證檔的戳記、帳號指紋、整理過的額度（標籤、百分比、重置時間、花費金額）。
- 不存 token、原始回應、帳號或組織的 id。
- 讀取：檔案不存在，或讀得到但內容壞掉、超過 64 KiB，都當成空的快取。其他讀取錯誤（例如 Windows 上另一個行程正在換檔）：這次不送請求，也不顯示。
- 版本不認得時：仍然遵守「下次可以嘗試的時間」，其他內容丟掉。
- 從快取讀出的標籤和數字，要再套一次第 8 節的整理規則。
- 寫結果之前先重讀快取再合併：指紋相同時，「下次可以嘗試的時間」取比較晚的那個（超過現在加 65 分鐘的不採用）；磁碟上的成功時間比較新時，用磁碟上的額度。之後才套用自己這次的結果。第 7 節第 8 到 10 步的寫入也先這樣合併。
- 寫「下次可以嘗試的時間」時，順便刪掉同一個 hash、超過 1 小時的暫存檔。
- 取不到快取資料夾時，整個功能不動作（沒有快取就無法限制頻率）。

### 7. 流程

每次執行（flag 有開、沒有被第 1 節擋掉）照這個順序：

1. 從 `transcript_path` 取設定目錄。取不到：不顯示。
2. `os.Stat` 憑證檔，得到戳記。檔案不存在或不是一般檔案：不顯示。
3. 檢查快取資料夾（第 6 節）。不合格：印警告，不顯示，也不讀憑證檔。合格才讀快取。讀取錯誤：不顯示。
4. 戳記和快取裡的相同，而且還沒到可以嘗試的時間：直接用快取的資料（跳到第 11 步）。
5. 接下來要讀憑證檔。先寫一次快取，證明寫得進去；到了可以嘗試的時間時，這次寫入同時把下次時間設成現在加 5 分鐘。寫入失敗：印警告，戳記相同時用快取的資料，不同時不顯示。
6. 讀憑證檔並解析。讀不到，或內容不是 JSON 物件：戳記相同時用快取的資料，不同時不顯示。不記下新的戳記，下次執行再讀一次：檔案可能正在被改寫。
7. 指紋和快取裡的不同：丟掉快取裡的額度和下次時間，並視為可以嘗試（帳號換過了）。然後記下新的指紋和戳記。
   - 快取裡沒有指紋時（第一次執行、版本不認得、上一個行程中途被終止），不算換帳號，仍然遵守下次時間。
   - 登出也走這一步：沒有登入的指紋和原本的帳號不同，所以舊的額度會被丟掉。接著在第 9 步停下來，5 分鐘內不再讀檔。重新登入後戳記會變，下一次執行就送請求。
8. 還沒到可以嘗試的時間：把新的戳記寫回快取，用快取的資料。
9. Token 不能用：把狀態寫回快取，用快取的資料。
10. 把下次時間設成現在加 5 分鐘並寫入。寫入失敗：印警告，不送請求。寫入成功：送請求，依結果更新狀態（第 5、6 節），再寫回快取。寫回失敗時，這次的輸出仍然用新的結果。
11. 從狀態算出要顯示的資料：
    - 上次成功的時間比現在晚超過 5 分鐘，或比現在早超過 24 小時：全部不顯示。
    - 某一項的重置時間已過：不顯示這一項。
    - 上次成功的時間比現在早超過 15 分鐘：標成舊值。

### 8. 解析與顯示

回應算成功的條件：HTTP 200；頂層是 JSON 物件；至少有 `limits`、`five_hour`、`seven_day`、`spend` 其中一個 key。成功但沒有可顯示的項目，也算成功，會清掉舊值。其他情況算失敗，保留舊值。

顯示在第 1 行的額度段，順序是 `5h`、`7d`、依模型分的額度、`spend`。

| 回應裡的資料 | 標籤 | 規則 |
|---|---|---|
| `limits[]` 的 `kind: session`；沒有或沒有可用的百分比時，用 `five_hour` | `5h` | payload 有 `five_hour` 時用 payload 的（就算已經過期），否則用 API 的 |
| `limits[]` 的 `kind: weekly_all`；沒有或沒有可用的百分比時，用 `seven_day` | `7d` | 同上；進度箭頭照舊 |
| `limits[]` 的 `kind: weekly_scoped` | `scope_key`；沒有時用 `scope.model.display_name` | 例如 `fable:16%` |
| `spend`，而且 `enabled` 是 true、`limit` 不是 null、`percent` 是數字 | `spend` | 例如 `spend:$112/$500`（已用／上限）；金額不能用時是 `spend:23%`。沒有倒數 |

- 其他 `kind` 忽略。`is_active`、`severity` 不使用。單一項目格式不對時，只略過那一項。
- 百分比用 `percent`；不是數字時用 `percent_precise`。舊欄位用 `utilization`。數字夾在 0 到 100。
- `resets_at` 接受 RFC 3339 字串（有沒有小數都可以）和數字（秒）。null 或看不懂時當成未知：不顯示倒數。
- 標籤先整理再顯示：轉小寫，空白換成 `-`，只留 `a-z`、`0-9`、`.`、`_`、`-`，去掉頭尾的 `.`、`_`、`-`，最多 16 個字元（截短後再去一次尾端的符號）。整理後是空的，或等於 `5h`、`7d`、`spend`，就略過這一項。`scope_key` 有內容、但整理後是空的時候，也略過，不改用 `display_name`。
- 依模型分的額度照回應的順序。標籤重複時留百分比最高的那一項（位置是第一次出現的位置）。最多顯示 4 個。
- 同一種 `kind` 的 `session`、`weekly_all` 出現多次時，用第一個可用的。
- `spend` 的金額四捨五入到整數美元。下面的條件全部成立才顯示金額，否則顯示百分比：
  - `used` 和 `limit` 的 `currency` 都是 `USD`，`amount_minor` 是數字，`exponent` 是 0 到 6 的整數。
  - `used` 不是負數，`limit` 至少 1 美元，兩個都小於 1000 萬美元。
- 顏色和 payload 的額度相同：80% 以上是紅色，其餘是灰色。`spend` 顯示金額時，顏色仍然看 `percent`。
- 依模型分的額度只在重置時間和畫面上的 `7d` 相差超過 60 秒時才顯示倒數。畫面上沒有 `7d` 時也顯示。
- 舊值：在數字前加 `~`，例如 `fable:~16%`、`spend:~$112/$500`。payload 來的數字不加。
- 判斷舊值和過期的是 `internal/usage`。renderer 只收純值和「是不是舊值」。
- 標籤的規則由 `internal/usage` 負責。renderer 另有最後一道防護：標籤是空的，或含有可見 ASCII（0x21 到 0x7E）以外的 byte，就不顯示那一項。終端機的控制字元因此到不了畫面。

### 9. 失敗與平台

- 任何失敗都只讓 API 來的項目消失或維持舊值。其他段照常顯示，結束代碼是 0。
- 警告只印在 stderr，格式是 `statusline warning: usage API: <分類>`。分類只有：`HTTP <狀態碼>`、`timeout`、`network error`、`bad response`、`cache write failed`、`cache directory is not private`、`reset time differs from the payload`、`internal error`。警告不含回應內容、路徑和 token。
- 印警告的時機：送了請求而且失敗；快取寫不進去；快取資料夾不合格；第 2 節的第二道檢查不通過；整個查詢超過 2.5 秒（`timeout`）；查詢的程式發生 panic（`internal error`，panic 的內容不印）。憑證暫時不能用時不印。
- Windows 和 Linux：支援。
- macOS：Claude Code 把 token 存在 Keychain。flag 在 macOS 上沒有效果，程式直接返回，不讀可能留下的舊 `.credentials.json`。之後要支援時另外決定。

## 原因

- 預設關閉：這個 API 沒有公開文件，而且要用到登入 token。官方條款（https://code.claude.com/docs/en/legal-and-compliance ）說 OAuth 登入是給 Claude Code 和其他 Anthropic 原生 app 用的，也說開發者不得收集、儲存或轉手 Claude.ai 的憑證。開啟的人要自己知道這個風險，所以 README 會寫明。
- `transcript_path`：payload 沒有帳號欄位。`transcript_path` 是這個 session 自己的資料，三個設定目錄都實測過。
- 戳記與指紋：使用者在同一個設定目錄用 `/login` 換帳號時，憑證檔會被改寫。下一次執行就看得到戳記變了，讀一次檔就知道帳號換了沒有。
- 5 分鐘：額度變化慢。上游 issue（anthropics/claude-code #30930、#31319）記錄了多個 session 頻繁呼叫時這個 API 會回 429。
- 用 `percent`：和 `/usage` 畫面的數字一致。

## 不選的做法

- 退回 `CLAUDE_CONFIG_DIR` 或 `~/.claude`：不選。`CLAUDE_CODE_SUBPROCESS_ENV_SCRUB=1` 會把 `CLAUDE_CONFIG_DIR` 從子行程拿掉；那時退回 `~/.claude` 會顯示另一個帳號的額度。
- 用 `.claude.json` 的 `oauthAccount` 分辨帳號：不選。預設目錄真正的設定檔是 `~/.claude.json`，`~/.claude/.claude.json` 可能是舊的、屬於另一個帳號。
- 背景行程抓資料：不選。要處理各平台的脫離方式，也會留下使用者看不到的行程。同步請求比較單純，容易檢查：5 分鐘最多一次，最多 2 秒。
- 用鎖檔防止同時送請求：不選。行程被終止時會留下鎖檔，還要處理接手。「先寫下次時間」加上「寫結果前合併」已經足夠。
- 自己更新過期的 token：不選。那等於自己做登入流程，也要寫憑證檔。Claude Code 在 session 使用期間會自己更新。
- 假冒 Claude Code 的 `User-Agent`：不選。
- 拒絕 UNC 路徑（`\\server\...`）：不選。有些公司把使用者資料夾放在網路磁碟。改用 2.5 秒的總期限。
- git 查詢和 usage 查詢並行：這一版不做。省下的時間不到 0.2 秒。
- 顯示回應裡的其他資料：2026-12-30 看過三個帳號的回應，只加了 `spend` 的金額。不顯示的有：
  - `severity`（伺服器判的等級）：payload 來的 `7d` 沒有這個欄位，會變成兩套顏色規則。
  - `seven_day_breakdown`（週用量依產品分）：看一次就夠，不需要一直佔著 statusline。
  - `weekly_scoped_shares`：和依模型分的額度是同一件事，只是換了分母。
  - `is_active`：意思還沒確認。

## 代價與風險

- 條款風險由開啟的人承擔。Anthropic 可以不另通知就限制這種用法。
- API 沒有公開文件，格式可能改變。解析寫成寬鬆的。
- 沒開 flag 的人也有代價，因為是同一個執行檔：發布的檔案從 2.6 MB 變成 7.2 MB，每次執行多大約 4 毫秒（Windows 實測）。原因是 Go 的網路套件一啟動就會初始化。
- 每 5 分鐘有一次畫面更新會多花大約 0.7 秒。網路不通時最多 2 秒。
- Claude Code 在 statusline 還在執行時又觸發更新，會終止舊的行程。那次請求的結果會丟掉，5 分鐘後才再試。
- 開著憑證檔的那一小段時間（讀一個幾十 KB 的檔），Windows 不讓別的行程用 rename 蓋掉它。如果 Claude Code 剛好在那一刻用這種方式更新 token，它的寫入會失敗一次。程式只在戳記變了或到了請求時間才開檔，把這個機會壓到最低，但不是零。
- 偵測不到的情況：`apiKeyHelper`；`CLAUDE_CODE_SUBPROCESS_ENV_SCRUB` 把認證用的環境變數拿掉。那時畫面可能顯示 `.credentials.json` 那個帳號的額度。第 2 節的第二道檢查能擋住其中一部分。
- Session 閒置到 token 過期後，第一次更新不會送請求；要等 Claude Code 更新 token，再過最多 5 分鐘，才有新的數字。這段時間顯示舊值。
- Team 和 Enterprise 帳號的 statusLine payload 沒有抓過（`-p` 模式不執行 `statusLine`）。第 2 節的第二道檢查假設 payload 和 API 的重置時間一致：Max 用 payload 確認過，Team 用 Claude Code 的額度事件確認過。Enterprise 帳號沒有週額度，這道檢查不會用到。
- 快取裡有額度百分比、重置時間和花費金額，放在使用者自己的快取資料夾。
- 有些檔案系統把所有檔案都顯示成別人可以寫，例如 WSL 的 `/mnt/c`、有些網路磁碟。快取資料夾在那種地方時，這個功能不會動作，只印 `cache directory is not private`。
- 請求會照 `HTTPS_PROXY` 走 proxy。一般的 proxy 只看得到主機名稱。公司的 proxy 會解開 TLS、而且電腦信任它的憑證時，它看得到 token。這和 Claude Code 自己的請求一樣。
- 有花費上限的帳號會在畫面上顯示金額，分享截圖時會一起出現。`--hide rate` 可以隱藏整段。
- 憑證檔沒有 `organizationUuid` 和 `accountUuid` 時，兩個方案相同的帳號會有一樣的指紋。這時用 `/login` 換帳號，舊帳號的數字會留到下次請求成功（通常 5 分鐘內，最久 24 小時）。payload 有 `seven_day` 時，第 2 節的第二道檢查通常會先擋下來。
- 請求送出的途中剛好換帳號時，舊的行程可能用舊帳號的狀態蓋掉新的快取。下一次執行會看到戳記不同，重新讀檔並重送一次請求，不會顯示錯的帳號。

## 驗證方式

- `go vet ./...`、`gofmt -l .`、`go test ./...` 通過。請求用 `httptest.NewTLSServer` 測，不打真的 API，不讀真的憑證檔。
- `internal/usage/testdata/` 只保留真實回應的結構。百分比、金額、時間都是編的，因為 repo 是公開的，真的值會透露帳號的使用情況。之後用新的回應更新它時，這三種值都要換掉。
- 用真的執行檔和三個帳號各跑一次：輸出有對應的項目；馬上再跑一次，快取裡的成功時間不變（沒有再送請求）。
