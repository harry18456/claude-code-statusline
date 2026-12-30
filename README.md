# ◆ claude-code-statusline

A real-time status line for [Claude Code](https://docs.anthropic.com/en/docs/claude-code). Displays model, context usage, cost, duration, git branch, and rate limits after every response.

[English](README.md) | [繁體中文](README.zh-TW.md)

---

## What You See

```
◆ Sonnet 4.6 ⚙ high T │ ███████░░░ 78% 1M │ $1.23 ⚡96% │ 14m32s │ 5h:85% (1h 23m) 7d:55% ▼2% (3d 9h)
⎇ main* │ +84/-12 │ my-project/internal/renderer │ ⚙ code-reviewer │ ⇄ my-project-56
```

### Line 1

| Segment | Example | Description |
|---------|---------|-------------|
| `◆` | `◆` | Anthropic brand diamond (purple). ASCII mode: `<>` |
| Model | `Sonnet 4.6` | Current Claude model name |
| Execution effort | `⚙ max` | Reasoning effort from the payload's `effort.level` (`low`/`medium`/`high`/`xhigh`/`max`), shown right after the model name. Color ramps with cost risk: low gray, medium cyan, high yellow, xhigh red, max bold red. A gray `T`/`F` suffix appears when extended thinking / fast mode are on (`⚙ max T`, `⚙ high TF`); off or absent signals are not shown. Hidden entirely when the field is absent (older Claude Code, or a model without effort support) or the level is unknown. ASCII: `effort:max think fast` |
| Progress bar | `████████░░` | 10-cell context window usage bar |
| Percentage | `78%` | Context used. Green < 70%, yellow 70–89%, red ≥ 90% |
| ⚠ warning | `⚠` | Appears only when context ≥ 90% |
| Context size | `200k` / `1M` | Driven purely by the payload's `context_window_size` field. `1M` turns **red** when `exceeds_200k_tokens=true`, signalling the session has crossed the 200k-token premium-pricing threshold (input 2×, output 1.5×) |
| Cost | `$1.23` | Cumulative token cost this session (estimate). Yellow > $0, red ≥ $10, gray at $0.00 |
| Cache hit rate | `⚡99%` | Prompt cache hit rate for the **latest request** (not a session total): `cache_read / (input + cache_creation + cache_read)`. Gray ≥ 80%, yellow 50–79%, red < 50%. Hidden when `current_usage` is absent or null (session start, just after `/compact`) or the denominator is zero. ASCII: `cache:99%` |
| Duration | `14m32s` | Total session time. Hidden if under 1 second |
| Rate limits | `5h:85% (1h 23m) 7d:55% ▼2% (3d 9h)` | 5-hour and 7-day quota usage (Claude Pro/Max only). Red when ≥ 80%. Countdown to reset appended when available: `(Xd Yh)` / `(Xh Ym)` / `(Ym)` / `(now)` |
| 7d pace | `▲7%` / `▼3%` / `≈` | Deviation from daily linear expected usage on the `seven_day` bucket: `expected = ceil(elapsed / 1 day) × (100/7)`, so day 1 expects 14.29%, day 2 expects 28.57%, … day 7 expects 100%. Step boundaries align with the `resets_at` clock time, not calendar midnight. Any non-zero deviation produces a directional indicator: red `▲<N>%` when over-pace, gray `▼<N>%` when under-pace; `<N>` is `round(abs(deviation))` floored at `1`. Gray `≈` only appears when deviation is exactly zero (rare, since `100/7` is not a finite decimal). Suppressed only when `resets_at` is missing or the window has already elapsed. Never shown for the 5-hour bucket. ASCII fallbacks: `^<N>%` / `v<N>%` / `~` |
| Extra quotas (opt-in) | `fable:16%` / `spend:$112/$500` | Shown only with `--usage-api` (off by default). Quotas that the payload does not carry: the weekly quota for one model (the label comes from the API, for example `fable`) and, on accounts with a spend limit, `spend`: the amount used and the limit in whole US dollars, or a percentage when the amounts are not in US dollars. When the payload has no 5-hour or 7-day value, those two are filled in from the same source. Red when ≥ 80%. A `~` before the number (`fable:~16%`) means the value is more than 15 minutes old. See [Extra quotas from the usage API](#extra-quotas-from-the-usage-api) |

### Line 2

| Segment | Example | Description |
|---------|---------|-------------|
| Branch | `⎇ main*` | Current git branch. `*` means uncommitted changes |
| Lines | `+84/-12` | Lines added/removed by Claude this session |
| Directory | `my-project/internal/renderer` | Project root + relative path (forward slashes). Root resolves via three-step fallback: (1) `workspace.project_dir` if it is a strict ancestor of the current dir, (2) walk upward for a `.git` entry (file or directory), (3) fall back to the current directory's base name. Shows only the base name when the current dir equals the root |
| Indicator | `⚙ code-reviewer` | Active subagent name, or `⚙ worktree:name` if in a git worktree. Worktree takes priority |
| Peer name | `⇄ my-project-56` | The name other Claude Code sessions use to message this session: the address that `ListAgents` shows and `SendMessage` accepts. Read from Claude Code's internal session registry (`<config>/sessions/*.json`, where `<config>` is `$CLAUDE_CONFIG_DIR` or `~/.claude`) by matching the payload's `session_id`. It can differ from the AI-generated session title, so the statusline always reads the registry instead of the payload's `session_name`. Interactive sessions start as `<folder>-<xx>` (two hex characters, e.g. `my-project-d1`) and background jobs start with their job id. Claude Code can rename a session later (a background job takes its AI title; an interactive session can get a short auto-generated name), and the section shows the new name on the next refresh. Hidden when no registry entry matches (older Claude Code, or a changed internal format). ASCII: `peer:my-project-56` |
| Bridge address | `· bridge:session_01…` | Follows the peer name only while the session is connected to Remote Control (`/remote-control`). Sessions on **other machines** cannot reach the peer name; they use this full address (`bridge:` + the registry's `bridgeSessionId`) as the `SendMessage` target. It changes every time Remote Control reconnects, so use the one shown now. Only sessions signed in to your account can use it; still, treat it like an account identifier when you share screenshots. Hide it with `--hide bridge`. ASCII: `peer:<name> bridge:<id>` |

Zero-value segments are hidden entirely (`+0/-0`, `0m0s`, missing rate limits).

---

## Installation

### Step 1 — Download the binary

Go to [Releases](https://github.com/harry18456/claude-code-statusline/releases/latest) and download the file for your platform:

| Platform | File |
|----------|------|
| macOS (Apple Silicon) | `statusline-darwin-arm64` |
| macOS (Intel) | `statusline-darwin-amd64` |
| Linux (x86_64) | `statusline-linux-amd64` |
| Windows (x86_64) | `statusline-windows-amd64.exe` |

### Step 2 — Place the binary

**macOS / Linux**

```bash
# Replace the filename with the one you downloaded
mv statusline-darwin-arm64 ~/.claude/statusline
chmod +x ~/.claude/statusline
```

**Windows** (PowerShell)

```powershell
Move-Item statusline-windows-amd64.exe "$env:USERPROFILE\.claude\statusline.exe"
```

### Step 3 — Configure Claude Code

Edit `~/.claude/settings.json` (create it if it does not exist).

**macOS / Linux**

```json
{
  "statusLine": {
    "type": "command",
    "command": "/Users/YOUR_USERNAME/.claude/statusline"
  }
}
```

**Windows**

```json
{
  "statusLine": {
    "type": "command",
    "command": "C:/Users/YOUR_USERNAME/.claude/statusline.exe"
  }
}
```

Replace `YOUR_USERNAME` with your actual username. Use forward slashes even on Windows.

If `settings.json` already has content, add the `"statusLine"` key inside the existing object:

```json
{
  "someOtherSetting": true,
  "statusLine": {
    "type": "command",
    "command": "/Users/YOUR_USERNAME/.claude/statusline"
  }
}
```

### Step 4 — Verify

Start or restart Claude Code. The status line should appear at the bottom of the terminal after the first response.

To check the installed version at any time:

```bash
~/.claude/statusline --version   # macOS / Linux
~/.claude/statusline.exe --version  # Windows
```

---

## Command-line flags

Configure statusline behavior directly in the Claude Code `settings.json` command.

```json
{
  "statusLine": {
    "type": "command",
    "command": "C:/Users/YOUR_USERNAME/.claude/statusline.exe --nerdfont --hide effort,duration"
  }
}
```

Breaking change: `CLAUDE_STATUSLINE_ASCII`, `CLAUDE_STATUSLINE_NERDFONT`, and `CLAUDE_STATUSLINE_POWERLINE` are no longer read. Use command-line flags instead.

| Flag | Effect |
|------|--------|
| `--ascii` | Pure ASCII output (`#---`). ASCII takes priority if combined with `--nerdfont` or `--powerline` |
| `--nerdfont` | Enable Nerd Font icons and Powerline separators. Requires a [Nerd Font](https://www.nerdfonts.com/) in your terminal |
| `--powerline` | Enable Powerline arrow separators without enabling Nerd Font icons |
| `--hide <keys>` | Hide comma-separated sections. May be repeated; known keys are merged |
| `--usage-api` | Opt in to extra quota items read from Claude's usage API. Off by default. It uses your Claude Code login token: read [Extra quotas from the usage API](#extra-quotas-from-the-usage-api) first |
| `--version` | Print the binary version and exit without rendering a status line |

Hide keys: `model`, `effort`, `bar`, `size`, `cost`, `cache`, `duration`, `rate`, `branch`, `lines`, `dir`, `agent`, `session`, `bridge`. Hiding `session` also skips reading the session registry; `bridge` hides only the Remote Control address and keeps the peer name.

Invalid configuration is tolerant: unknown hide keys, conflicting rendering flags, unknown flags, missing `--hide` values, and positional arguments write warnings to stderr for `claude --debug`, then render a status line and exit 0.

`COLORTERM=truecolor|24bit` is still honored as terminal capability detection for the RGB gradient progress bar. It is not project configuration.

`CLAUDE_CONFIG_DIR` is read only to locate Claude Code's session registry for the peer name (`$CLAUDE_CONFIG_DIR/sessions/` first, then `~/.claude/sessions/`). Claude Code sets it when you use a custom config directory; it is not project configuration either.

### Rendering tiers

The binary selects rendering from flags and terminal capabilities:

| Tier | Condition | Progress bar style |
|------|-----------|--------------------|
| True color | `COLORTERM=truecolor` or `24bit` | Per-cell RGB gradient, green → yellow → red |
| ANSI | default | Solid color based on overall percentage |
| ASCII | `--ascii` | `#` filled, `-` empty |

### Example: Nerd Font + hidden sections

```json
{
  "statusLine": {
    "type": "command",
    "command": "/Users/YOUR_USERNAME/.claude/statusline --nerdfont --hide effort,duration,rate"
  }
}
```

### Extra quotas from the usage API

Off by default. Add `--usage-api` to show quotas that Claude Code does not put in the status line payload, such as the weekly quota for one model:

```
… │ 7d:55% ▼2% (3d 9h) fable:16%
```

```json
{
  "statusLine": {
    "type": "command",
    "command": "C:/Users/YOUR_USERNAME/.claude/statusline.exe --usage-api"
  }
}
```

**Read this before you turn it on.** The numbers come from `https://api.anthropic.com/api/oauth/usage`, the endpoint behind Claude Code's `/usage` screen. It is not a documented API, and the request needs your Claude Code login token. Anthropic's [legal and compliance page](https://code.claude.com/docs/en/legal-and-compliance) says that OAuth sign-in is meant for Claude Code and other native Anthropic applications, and that Anthropic can enforce this without notice. Whether to use this flag is your decision and your risk. The endpoint can also change or stop working at any time.

What the binary does when the flag is on:

- It finds the config directory of this session from the payload's `transcript_path`. If you use several config directories, each account shows its own numbers.
- It reads the token from `<config dir>/.credentials.json`, the file that Claude Code itself uses. It never changes that file, never refreshes the token, and never prints, logs or stores the token.
- It sends one `GET` request to that fixed address and to no other host. It does not follow redirects. If you set `HTTPS_PROXY`, the request goes through that proxy. The proxy sees the host name but not the token, unless your computer trusts the proxy's own certificate, as some company networks require.
- It sends at most one request every 5 minutes per config directory and waits at most 2 seconds for the answer. Two cases add a request: sessions that update at the very same moment can each send one, and a switch to another account sends one right away.
- All sessions of one config directory share a small cache file in your user cache directory: `%LocalAppData%\claude-code-statusline` on Windows, `$XDG_CACHE_HOME/claude-code-statusline` or `~/.cache/claude-code-statusline` on Linux. The cache never holds the token. It holds percentages, reset times, spend amounts, the times of the last successful request and of the next one, the size and modification time of the credentials file, and a hash that tells accounts apart.
- When a request fails, HTTP 429 included, the last values of the same account stay on screen. A `~` marks values that are more than 15 minutes old. A value disappears when its reset time passes, or after 24 hours.

In these cases the flag sends no request and shows nothing:

- On macOS, where Claude Code keeps the token in the Keychain.
- When `--hide rate` is set.
- When the command line holds an unknown flag or extra text, such as the `false` in `--usage-api false`. To turn the feature off, remove the flag.
- When one of `ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN`, `CLAUDE_CODE_OAUTH_TOKEN`, `CLAUDE_CODE_USE_BEDROCK`, `CLAUDE_CODE_USE_VERTEX` or `CLAUDE_CODE_USE_FOUNDRY` is set: the session can then run on a different account than the stored login.
- When you are not logged in with a Claude subscription.

A failed request writes one line to stderr (visible with `claude --debug`) and never changes the rest of the status line.

---

## Building from Source

Requires [Go](https://go.dev/) 1.21 or later. If yours is older than the version in `go.mod`, the first build downloads that version automatically.

```bash
git clone https://github.com/harry18456/claude-code-statusline.git
cd claude-code-statusline
go build -o ~/.claude/statusline ./cmd/statusline/
chmod +x ~/.claude/statusline
```

---

## Notes on cost display

The `$cost` value is an **estimate** of token usage for the current session, calculated from the Claude API token rates. If you use a Claude Pro or Max subscription, you are not billed per token — the number is informational only and will not match your billing page.

---

## License

[MIT](LICENSE)
