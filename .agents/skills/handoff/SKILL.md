---
name: handoff
description: Write or update HANDOFF.md at the repo root so the next agent or session, in any tool, can continue this work without the chat history. Use when the user says hand off, switch to another agent or tool, pause, or stop for now; when you stop with work unfinished; and to close the handoff once its work is done.
---

# Handoff

`HANDOFF.md` at the repo root is a briefing for a cold reader: an agent that has the repo and nothing else. No chat history, maybe a different tool or model, and nobody to ask. Write down what it cannot recover by reading the code: the goal, the decisions and their reasons, what is half done, and what to do next.

## Steps

1. **Gather the state.**
   - Run `git status --short` and `git diff --stat` to see changed files.
   - Run the test command from `AGENTS.md` and note the result.
   - From the conversation, collect: the goal; what is done; what is half done; every decision the user made or approved, with its reason, including rejected options and why; open questions.
2. **Move lasting knowledge to `docs/`.** A fact or decision that stays true after this task ends belongs in `docs/` (rule 2 in `AGENTS.md`). Write it there and name the doc in the handoff. Task-only state stays in the handoff.
3. **Write `HANDOFF.md` at the repo root** from the template below. Replace the whole file. Carry forward everything from the previous handoff that still holds, decisions above all.
4. **Check the file.** It is done when:
   - the frontmatter has `status`, `from`, and `updated`;
   - the eight `##` headings each appear once, in template order, spelled exactly as in the template (the text under them may be in any language);
   - every decision states its reason;
   - Next steps are numbered, and each one can be started without asking the user;
   - commands are the project's own, as `AGENTS.md` gives them, without personal aliases or wrappers;
   - it holds no secrets: no tokens, passwords, keys, or `.env` values;
   - it is under 150 lines, saved as UTF-8 without a byte order mark.
5. **Tell the user** the handoff is ready and that the next agent starts by reading `HANDOFF.md`.
6. **Ask about a commit, last.** When `git status --short` lists changes, end your message with a direct question: commit them before the next agent starts? A commit makes this state restorable and keeps the next agent's changes apart in `git diff`. Ask only after the file is written, because the session may end before an answer comes. Commit only when the user or the project's rules say so. If you cannot write to `.git/`, give the user the commands.

## Template

```markdown
---
status: open
from: codex
updated: 2026-12-19T14:30:00+08:00
---

# Handoff: <the goal in one line>

## Goal
What the user wants, and how they will judge it done.

## Done
- Finished and verified work, one line each.

## In progress
- Half-done work: what exists, what is missing. "None" if nothing.

## Decisions
- <decision>, because <reason>. Rejected: <option>, because <reason>.

## Files changed
- `path/to/file`: what changed.

## How to verify
- `<exact command>`: the expected result.

## Next steps
1. The next concrete action.

## Open questions
- Questions only the user can answer. "None" if none.
```

Frontmatter values:

- `status`: `open` while work remains; `done` once the goal is reached.
- `from`: the tool writing the file: `claude-code`, `codex`, `agy`, `copilot`, or another tool's name.
- `updated`: the current time in ISO 8601 with a UTC offset, read from the system clock.

## Closing

When the goal is reached:

1. **Move what is still unresolved to `docs/`**: open questions, known limits, anything not verified yet. Agents skip a file that says `done`, so what is written only there gets lost. A question that matters only for this task goes to the user in your message instead.
2. **Update the file one last time**: `status: done`, new `from` and `updated`, finished items under Done, and `None` under In progress, Next steps, and Open questions.
3. **Ask about a commit** as in step 6 above.
