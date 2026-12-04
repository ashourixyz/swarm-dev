---
kind: code
status: blocked
epic: helpers-panes
costs: none
port: true
depends_on: [helpers-shared-base, helpers-shared-report]
needs: Nothing from helpers-shared: tests only.; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [tests/agent_liveness_test.sh:sign checks, tests/agent_liveness_test.sh:SIGN_SECONDS bound, tests/diff_fixtures_stall_scene.sh]
estimate_lines: 270
easy: false
---

# agent_liveness_test.sh's signing checks drive swarm.sh wait --stall from outside

Tests only, against the bash; no file under bin/ changes. agent_liveness_test.sh's sign checks call sign_blocked by sourcing agents.sh alone in bash -c (sb() at :581-584). Once sign_blocked runs binary_run (bin/lib/binary.sh:371), which needs die, CONFIG_KEYS and swarm.sh's settings, every one of them would exit 127. Rewrite each sb() and ssb() check (:586-664) to drive `swarm.sh wait <agent> --stall` over the stalled-builder scene (:667-690). Blocked shows as no stall and a sign-blocked incident. Clear and unknown both stall, since sign_held returns 1 on both (agents.sh:1667-1673), so each such case first runs a blocked poll and then the case: clear logs sign-clear, unknown logs nothing. Keep every stub-call check (calls, none, the ssh-signers log). The hang check (:626-631) becomes a wait --stall on a hanging gpg-connect-agent that stalls within its bound. Write that bound as a constant, with a comment naming sign_blocked's 5 s per call, in place of the python3 read of panes.py's SIGN_SECONDS (:628). Move the scene into one helper, stall_scene in tests/diff_fixtures_stall_scene.sh, with no fx_ in it: a herdr stub's agent list, a pane record, a session log under CLAUDE_PROJECTS_DIR, a story, a worktree and a stall age. This test sources it, and so do the fixtures of sign-blocked-binary, bg-running-binary and stall-binary. The signer stays isolated by isolate_signer (tests/test_helpers.sh:51-59): HOME, git's global config, GNUPGHOME and SSH_AUTH_SOCK under the temp root, stub signers first on PATH, never the user's keyring or agent. agent_liveness_test.sh is helpers-shared's row (docs/port/tests.tsv:21): change only the sign lines.

**Done when:**
- (1) agent_liveness_test.sh reaches sign_blocked only through swarm.sh wait --stall, and reads nothing from panes.py. (2) Every case keeps its verdict, read as: blocked is no stall and one sign-blocked incident; clear is a stall with sign-clear logged after a blocked poll; unknown is a stall with no incident after a blocked poll. Every stub-call check is kept. (3) It passes on the bash. (4) On a worktree copy without.git, a check goes red for each of panes.py's rules broken in turn: the cached check, the group kill (the hang passes the bound), PATH's gpg-connect-agent taken in place of the one beside gpg.program, an absolute gpg.program joined to the worktree, the private file beside a.pub ignored, gpgsign off read as on, and unknown printed as clear for an ssh-add that reaches no agent (sign-clear is logged). (5) tests/diff_fixtures_stall_scene.sh defines stall_scene and no fixture, and tests/diff_run.sh still loads.
