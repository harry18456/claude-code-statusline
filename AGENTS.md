# claude-code-statusline

A Go binary that Claude Code runs as its `statusLine` command. Claude Code sends a JSON payload on stdin; the binary prints two ANSI-colored lines: model, effort, context use, cost, cache hit rate, rate limits, git branch, changed lines, folder, agent or worktree, and the session's peer name. It is for Claude Code users on Windows, macOS and Linux. Go 1.27, standard library only.

## Where things are

| Looking for | Go to |
|---|---|
| How the system works: data flow, output format, flags, caches, release, CI | `docs/architecture.md` |
| Decisions and their reasons | `docs/decisions/` |
| Ideas that nobody has started | `docs/improvement-plan.md` |
| What users read: install steps, flags, examples | `README.md` and its Traditional Chinese version `README.zh-TW.md` |
| Entry point: flags, stdin, wiring of everything external | `cmd/statusline/` |
| Payload structs and tolerant JSON decoding | `internal/model/` |
| Output assembly, no IO | `internal/renderer/` |
| Git branch and dirty state, cached | `internal/gitcache/` |
| Session registry lookup: peer name and bridge id | `internal/peername/` |
| Extra quotas behind `--usage-api`: credentials, request, cache | `internal/usage/` |
| File open helper that `peername` and `usage` share | `internal/sharedfile/` |
| Proxy that records payloads for debugging | `cmd/debug-tee/`, used through `dev.sh` |
| CI and release workflows | `.github/workflows/` |
| Unfinished work from the last agent or session | `HANDOFF.md` at the repo root (exists only while work is in flight) |
| Agent skills for this project | `.agents/skills/` |

## Build and test

- Setup: none. Go 1.21 or later is the only requirement. When it is older than the version in `go.mod`, the first build downloads that version; nothing else is downloaded.
- Build: `go build ./cmd/statusline/`
- Test: `go test ./...`
- One test: `go test ./internal/renderer/ -v -run TestRenderWarningSymbolAt90`
- Race tests, as CI runs them: `go test -race -count=1 ./...` (needs a C compiler)
- Lint and format: `go vet ./...`, then `gofmt -l .`, which must print nothing
- Install the local build: `./dev.sh build`. It replaces the live `~/.claude/statusline.exe`, so run it only when the user asks.

## Rules

1. **Existing code wins.** When this file or anything in `docs/` disagrees with the code, follow the code and tell the user what disagrees and where.
2. **Knowledge lives in `docs/`.** Write lasting project knowledge, such as how things work and decisions with their reasons, in `docs/`. Write a decision down as soon as you or the user makes it, before the code that depends on it: a session can end without warning. When you change behavior, update the docs that describe it in the same change.
3. **Check for a handoff first.** Before starting work, open `HANDOFF.md` at the repo root by its path (it is gitignored, so file search may skip it). If its frontmatter says `status: open`, continue from its Next steps with the `resume` skill (`.agents/skills/resume/SKILL.md`).
4. **Hand off when you stop.** When you stop with work unfinished, or the user wants to switch to another agent, write `HANDOFF.md` at the repo root with the `handoff` skill (`.agents/skills/handoff/SKILL.md`). When the work it describes is finished, use the same skill to set `status: done`.
5. **Language.** Write `docs/` and the handoff file in Traditional Chinese (zh-TW). `README.md` is English and `README.zh-TW.md` is its Traditional Chinese version: change both in the same commit. This file, code, comments and commit messages are English.
6. **Tests come first.** For every behavior change, write a failing test before the code. Before you say work is done, run the Test command and the Lint and format commands above, and report what they printed.
7. **The status line never breaks a session.** A failure hides its own section and nothing else: no panic, exit code 0, warnings on stderr only.
8. **The renderer does no IO.** `cmd/statusline` reads files, runs git and resolves everything external, then passes plain values to `internal/renderer`.
9. **Standard library only.** Ask the user before you add a dependency.
10. **Keep secrets and personal data out.** Never open `*.key` files in a Claude Code config directory. Never print, log or store a token. Never commit a captured payload (`debug*.json`): it holds session ids and local paths. In the repo, write home paths as `~`, with no user names or emails.
11. **Options are flags.** A new option is a flag on `statusLine.command`, not an environment variable. Document it in `docs/architecture.md` and in both READMEs.
12. **Commits.** Write commit messages in English as `<type>: <description>`; the types are feat, fix, refactor, docs, test, chore, perf and ci. Commit and push only when the user asks.
