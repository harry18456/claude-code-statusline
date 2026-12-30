---
name: resume
description: Continue work that another agent or an earlier session recorded in HANDOFF.md at the repo root. Use at the start of work when that file exists, or when the user says continue, resume, pick up, take over, or "continue where the last agent stopped".
---

# Resume

`HANDOFF.md` at the repo root is a briefing from an agent you cannot ask. Trust its decisions; verify its facts against the repo.

## Steps

1. **Open `HANDOFF.md` at the repo root by its path.** It is gitignored, so file search and directory listings may skip it. If the file is missing or says `status: done`, run `git status --short`: a session that ended without warning leaves changes but no handoff.
   - It lists changes: treat them as unfinished work. Read them, untracked files too, and `docs/`. Tell the user what you found and which decisions you could not find, then go on from there. Do not discard or redo that work.
   - It lists nothing: there is nothing to resume. Say so and work from the user's request.
2. **Verify the state.** Compare Done, In progress, and Files changed with `git status --short`, `git log --oneline -5`, and the files themselves. Run the commands under How to verify. Where the handoff and the repo disagree, the repo wins: work from what the code shows and tell the user what differs.
3. **Adopt the decisions.** Follow every entry under Decisions, including conventions that leave no trace in the code yet. They are the reason the handoff exists. To change one, ask the user first.
4. **Report** in a few lines: the goal, the state you verified, the next step you are taking, and any open question that blocks it.
5. **Continue from Next steps**, in order. Leave work under Done as it is unless verification showed it broken. Commit or push only when the project's rules or the user ask for it.
6. **Keep the handoff current.** When you stop before the goal, or the user switches agents, update the file with the `handoff` skill (`.agents/skills/handoff/SKILL.md`) and carry forward the decisions that still hold. When every Next step is done and How to verify passes, close the file with the same skill (`status: done`) right away, before any step the handoff does not list. A refused command can end your turn, and an open handoff would send the next agent after finished work.
