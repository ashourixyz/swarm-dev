---
kind: code
status: blocked
depends_on: [tidy-worktrees]
needs: tidy-worktrees (the tidy dispatch and its listing, which this adds a --board list to)
touches: [bin/lib/lifecycle.sh:tidy_board, bin/swarm.sh:tidy usage board, commands/swarm.md:retro, docs/reference-lead.md:tidy board, tests/tidy_board_test.sh]
estimate_lines: 220
easy: false
---

# `swarm.sh tidy --board` lists stale stories and epics for the lead to go through with the user, and the retro asks for it

The user asked on 2026-12-05 for the board to be kept clean: old stories and epics deleted or archived. Today nothing reviews parked work. On 2026-12-05 the backlog held 17 `later` stories with no epic, some of them from 2026-10-26, and only a by-hand review found that one was obsolete (release-v0-30-0) while 11 were really claimed by later epics. The swarm cannot safely decide on its own that a story is no longer wanted, so this lists candidates and leaves the call to the user.

`swarm.sh tidy --board` prints, one line each with its reason and the date it last changed (git log on the board):
- a story whose status is `later` or `blocked` and whose file has not changed in 30 days (TIDY_BOARD_DAYS);
- a story whose `epic:` names an epic no longer on the board;
- an epic whose stories have all left the board but that is still there (a missed finish);
- a story whose `depends_on` names something that is on neither the board nor in git history.
It changes nothing and makes no gh call. commands/swarm.md's retro step tells the lead to run it and go through each line with the user: a drop goes through `swarm.sh drop <slug> <reason>` as today, and a keep needs nothing. Write no new Python file (the Go port's rules add none); this is bash beside tidy.

**Done when:**
- A fixture board with one `later` story untouched for 31 days, one touched 5 days ago, one story whose epic is gone, and one finished epic still on the board lists exactly the first, third and fourth, each with its reason.
- `tidy --board` changes no file and makes no gh call (a gh stub logs none).
- commands/swarm.md's retro step names `swarm.sh tidy --board`.
- Each case is in tests/tidy_board_test.sh and fails when its part of the fix is removed (proved on a worktree copy, as AGENTS.md says).
