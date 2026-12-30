# 0003 用還在支援的 Go 版本編譯

- 狀態：已實作
- 日期：2026-12-30

## 背景

- `go.mod` 原本寫 `go 1.24.1`。CI 和發布都用 `go-version-file: go.mod`，所以發布的執行檔是用 Go 1.24.1 編譯的。
- Go 只支援最新的兩個大版本（https://go.dev/doc/devel/release#policy ）。2026-12-30 是 1.26 和 1.27。1.24 不再有安全性修正。
- v1.7.0 以前的 statusline 不連網，影響很小。`--usage-api`（決策 0002）會用到標準函式庫的 TLS 和 HTTP。`govulncheck` 掃描 Linux 版的結果：程式走得到的已知漏洞，從 2 個變成 43 個。
- 其中一個實際重現過。在 Linux 上，攔截連線的人送出含 DSA 公鑰的憑證鏈，行程會 panic，結束代碼是 2（CVE-2025-58188，Go 1.24.8 修正）。panic 發生在標準函式庫自己的 goroutine，`cmd/statusline` 的 `recover` 攔不到，所以違反 `AGENTS.md` 的規則 7。token 沒有外洩。

## 決定

1. `go.mod` 寫 `go 1.27.5`。本機編譯、CI、發布都照這一行選版本。
2. 發布前先看 https://go.dev/dl/ 。同一個大版本有新的修正版時，先更新 `go.mod`，再打 tag。
3. 大版本停止支援之前要換掉。1.27 大約支援到 2027 年 8 月。

## 原因

- 選 1.27，不選 1.26：Go 每年 2 月和 8 月出新的大版本，所以 1.26 大約在 2027 年 2 月就停止支援。
- 沒有使用者因此不能用：Go 1.27 需要 macOS 13 以上，Claude Code 自己也需要 macOS 13 以上（https://code.claude.com/docs/en/setup ）。Windows 和 Linux 的最低需求也沒有超過 Claude Code 的。
- 寫到修正版（`1.27.5`，不是 `1.27`）：`setup-go` 和本機的 `go` 都會照這一行選，漏洞的修正都在修正版裡。

## 不選的做法

- 保留 `go 1.24.1`，另外加一行 `toolchain go1.27.5`：不選。CI 用的 `setup-go` v5 只讀 `go` 那一行。環境設了 `GOTOOLCHAIN=local` 時，會用舊版編譯，而且沒有提示。
- 在 workflow 寫 `go-version: stable`：不選。CI 和本機會用不同的版本。
- 在 CI 加 `govulncheck`：這次不加。它能提醒版本過期，但會多一個外部工具，要先問使用者。

## 代價與風險

- 本機的 Go 比 `go.mod` 寫的版本舊時，第一次編譯會自動下載那個版本，需要網路（Go 1.21 以上才有這個功能）。
- 沒有自動提醒。忘記更新 `go.mod` 時，發布的執行檔會再次帶著已知漏洞。
- 從 Go 1.27 起，`encoding/json` 改用新的內部實作。官方說行為不變，只有錯誤訊息的文字可能不同。本專案不看錯誤訊息的文字。
- 從 Go 1.27 起，Windows 和 macOS 也會看環境變數 `SSL_CERT_FILE` 和 `SSL_CERT_DIR`。設了它們、但內容沒有需要的根憑證時，`--usage-api` 的請求會失敗（`network error`），其他段不受影響。反過來，能控制環境變數的人同時設 `SSL_CERT_FILE`（自己的 CA）和 `HTTPS_PROXY`（自己的 proxy），就能讀到 token（在 Windows 上用假的 token 實測過；Linux 一直是這樣）。不另外處理：這個人也能用 `NODE_EXTRA_CA_CERTS` 加 `HTTPS_PROXY` 讀到 Claude Code 自己的請求（https://code.claude.com/docs/en/network-config ，沒有實測）。

## 驗證方式

- `go vet ./...`、`gofmt -l .`、`go test ./...` 通過。
- 用 `govulncheck` 掃描 Linux、Windows、macOS 版：都是 0 個。
- 用假的 API 伺服器在 Linux 上跑 22 種情況，包含上面的 DSA 憑證鏈：結束代碼都是 0。除了 DSA 的兩種情況，結果和 Go 1.24.1 編譯的執行檔相同。
