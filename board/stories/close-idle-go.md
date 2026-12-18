---
kind: code
status: blocked
epic: port-close
risk: high
port: true
depends_on: [sessions-go, agent-field-go, readers-exit, port-agent-starts]
needs: sessions-go: SessionState; agent-field-go: Field; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/idleclose/idleclose.go, internal/idleclose/idleclose_test.go, scripts/test-map.tsv:internal/idleclose row]
estimate_lines: 260
easy: false
---

# Go that nothing runs yet: the idle pane's waiter

Needs sessions-go's SessionState and agent-field-go's Field. Shut and ClosePane (close-panes-go), HerdrStatus (close-tabs-go), the conductor's report path and whether it is collected (internal/boardstate's ConductorReport, and internal/next's ConductDeps.ReportCollected over internal/collected, both Go on main), and tell-arms' `_conduct-epic` come in as plain func fields, so all build at once. risk high: it closes panes, and must never close one whose session is mid-turn. New rules package internal/idleclose. Wait is close_idle_wait (lifecycle.sh:2659-2725), rule for rule: the usage die; while the pid runs, nothing read, and the left open line after CLOSE_CMD_SECONDS; then every CLOSE_IDLE_POLL the pane's recorded name (a retired review name, -done or -done2 to -done9 on the cut, or a conductor's `conductor`), else the line saying nothing was closed; the state from the Claude Code session first, and herdr's through HerdrStatus over one list only when the session says herdr or gone (:2684-2687), a failed or unparsable list read as unknown; `read <state>`; a conductor closed by Shut only once its report is collected under its name or full conduct-<epic>; a review pane closed by ClosePane; each close-when-idle line; the left open lines after CLOSE_IDLE_SECONDS, with the session's state as the reason. idleclose.go declares Closers {Shut; ClosePane}, the contract close-panes-wire builds to. The three waits come from the frame. Sleeps and SECONDS go through internal/clock, keeping SWARM_SLEEP_SCALE. The pid check is the Store's. The pid file is removed only while it holds the pid the wiring passes, the parent swarm.sh's (contradictions).

Re-read (2026-12-18, reread-port-close, main 158a6edc): close_idle_wait gained one rule: a conductor whose session says busy, while herdr says done or idle and its session log shows its turn ended with only its own swarm.sh waits live (between_turns, which runs `_bg-running --between`, internal/bgtasks' Between) is read as between turns and closed as idle (:2691-2694). Wait takes that check as a func field. Done when (1) gains: a conductor busy with only its waits, closed; one with another live task, kept. close-arms no longer adds `_conductor-report` or `_report-collected`.

**Done when:**
- (1) go test ./internal/idleclose/ passes with cases from the bash's recorded outputs, on a fake clock: the pid still running past its cap; a review pane closed; the record naming another agent; the session busy, waiting and unknown while herdr says idle, done or absent: nothing closed, and the timeout line gives the session's reason; herdr read for a session of herdr or gone; a conductor uncollected, then collected under its full name; herdr's list failing and not parsing; a pane herdr cannot close; the pid file kept when it holds another pid. (2) On a worktree copy without .git, herdr's state read before the session's, an unparsable list read as no agent, and a conductor closed before its report is collected, each go red; the PR quotes the FAIL lines. (3) gofmt, go vet and go test ./internal/layers/ pass.
