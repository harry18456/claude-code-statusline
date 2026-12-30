# 0001 用 xa 的專案結構維護，移除 Spectra

- 狀態：已實作
- 日期：2026-12-30

## 決定

1. 專案不再使用 Spectra（規格驅動開發的工具）。它的設定檔、它產生的 skill 與指令、`openspec/` 資料夾都移除。
2. 專案改用 xa 的專案結構：
   - 規則與地圖在根目錄的 `AGENTS.md`。`CLAUDE.md` 只有一行 `@AGENTS.md`。
   - 知識在 `docs/`。運作方式在 `docs/architecture.md`，決策在 `docs/decisions/`。
   - 交接用根目錄的 `HANDOFF.md`（不進 git），以及 `.agents/skills/` 的 `handoff`、`resume` 兩個 skill。
3. `docs/` 與 `HANDOFF.md` 用繁體中文。`AGENTS.md`、程式、註解、commit 訊息用英文。`README.md` 是英文，`README.zh-TW.md` 是它的繁體中文版。
4. 行為的依據是程式與測試。`docs/architecture.md` 只寫摘要。

## 原因

- 使用者在 2026-12-30 決定停用 Spectra，並要求用 xa 維護這個專案。
- xa 讓 Claude Code、Codex CLI、`agy`、Copilot CLI 讀同一份 `AGENTS.md` 和同一組 skill。
- 語言：使用者用繁體中文工作，`docs/improvement-plan.md` 原本就是繁體中文。既有的指示檔和程式是英文，所以維持英文。

## 不選的做法

- 把 `openspec/specs/` 留下來當文件：不選。沒有 Spectra 之後，沒有工具維護這 2,458 行規格。它們會和程式脫節，誤導之後的 agent。
- 把 `openspec/changes/archive/` 搬進 `docs/`：不選。那是 16 個已完成變更的提案、設計和任務清單，描述的是當時的中間狀態。

## 代價與風險

- 逐條的需求與情境不在工作目錄了。要查時從 git 取出，例如 `git show v1.7.0:openspec/specs/go-statusline/spec.md`。`v1.7.0` 是最後一個含有 `openspec/` 的發布版本。
- 16 個變更的設計紀錄同樣只在 git 歷史。清單：`git ls-tree -r --name-only v1.7.0 openspec/changes/archive`。
- clone 之後要執行一次 `xa link`，Claude Code 才看得到 `.agents/skills/` 的 skill。連結不進 git。

## 驗證方式

- `xa doctor --no-global`：沒有 error，也沒有 warning。
- `go vet ./...`、`gofmt -l .`、`go test ./...` 都通過。
