---
kind: code
status: blocked
epic: helpers-flow-queues
port: true
depends_on: [go-touches-files, flowq-boardlog, flowq-py-time-text, helpers-shared-base, helpers-shared-sections]
needs: go-touches-files (helpers-shared-events, open PR https://github.com/ashourixyz/swarm-dev/pull/1219): touchesrows.Front with a state dir. flowq-boardlog: BoardRef and the Warner. flowq-py-time-text: Text for git's output (encoding utf-8, errors replace). report.CutRecords and AgentName are on main.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/idleslots/board.go, internal/idleslots/board_test.go, internal/idleslots/testdata/board.json]
estimate_lines: 290
easy: false
---

# Go that nothing runs yet: idle_slots' board reads, its git warning and the recorded names

Needs Front from go-touches-files, BoardRef and the Warner from flowq-boardlog and Text from flowq-py-time-text. New rules package internal/idleslots, as flow_idle_slots.py:44-136, rule for rule:
- Git: git through iface.Repo.Run with a bound, its stdout read as utf-8 with errors replace in text mode (pytext.Text); every failure that is not quiet goes to internal/recurring's Warner, which idle-switch also hands BoardLogAt's failures, so the warning prints once across all of idle_slots' git calls (:46-54);
- Ref: `git rev-parse --git-dir` through Git, so a board that is no git repo warns, then internal/recurring's BoardRef (:57-60; P3: one copy for holds, idle_slots and recurring);
- Buildable (:68-79): status ready, a kind in the kinds passed in or none, no epic or one whose epic file reads active through Front with the epics state dir;
- Story (:81-87): Front with the stories state dir, else the deleting commit's text, values trimmed;
- Recorded, Under and Full (:107-137): the names whole by how they were written (board stories, briefs, history read only for a 32-character or s-prefixed name, conduct targets, rows' slugs, event targets), cut through report.CutRecords. The event targets come in as lists, so this file reads no events.tsv.
internal/idleslots' three files are built at once: each declares only unexported names prefixed by its own file (board, spans, sweep), and board.go alone has the package comment. The body is top-level Python, so a Go test pins each case to what it gave over the same board and git fixtures (names and dates pinned), recorded once into internal/idleslots/testdata/board.json; it starts no python3, and the PR shows how it ran the Python. Cases: no git repo (one warning), no origin/HEAD, a draft epic, a kind off the list, a story a merge deleted, a 32-character cut, an s-prefixed slug, two slugs sharing their first 32 characters, README.

**Done when:**
- (1) The Go test passes. (2) On a worktree copy without .git it goes red when Buildable lets a draft epic's story through, when Recorded reads history for a short name with no s prefix, and when the warning prints twice. The PR quotes the FAIL lines. (3) go test ./internal/layers/, go test ./... and scripts/select-tests.sh --run pass.
