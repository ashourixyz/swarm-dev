---
kind: code
status: blocked
epic: port-wait-agent
port: true
depends_on: [start-fixtures, sign-tests-outside, readers-exit]
needs: start-fixtures: FX_HERDR, the claude stub and diff_run.sh's masks. sign-tests-outside: stall_scene, for the --stall fixtures.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_wait.sh, scripts/test-map.tsv:tests/diff_fixtures_wait.sh row]
estimate_lines: 190
easy: false
---

# Differential fixtures for wait <agent>'s agent forms, on the bash

Uses start-fixtures' FX_HERDR, claude stub and masks, and sign-tests-outside's stall_scene. Tests only. No fixture runs `wait <agent>` today but herdr's path (tests/diff_fixtures_herdr_events.sh, herdr-events-binary), which this reuses for the codex builder rather than adding a second. New tests/diff_fixtures_wait.sh, each fixture the same command on both trees with SWARM_STALL_POLL_MS small: a builder that settles idle with its PR open (fx_wait_idle); an idle builder with no PR, nudged IDLE_NUDGES times and logged; a nudge herdr could not deliver; an API-error stop resumed three times, then stuck on the fourth; a model-error stop (exit 4); an expired login (auth and its login incident); the usage-limit dialog answered once; a busy agent at the timeout (exit 1, no incident) and a blocked one (wait-timeout with activity=); `--stall` on a stalled builder (exit 3, the incident with bg= test= sign=), and with escalate_ladder set; a pane quiet for stall_minutes (stuck: no output, exit 4); `--idle` on a waiting agent (exit 5). Each compares stdout, stderr, exit, events.tsv's lines, .swarm/panes/ and the stub calls.

**Done when:**
- (1) tests/diff_run.sh --base origin/main HEAD and a head-against-head run are clean on every fixture in tests/diff_fixtures_wait.sh. (2) On a worktree copy without .git, the trees differ on the matching fixture with IDLE_NUDGES set to 2, with API_RESUMES set to 2, with model_stuck's cut at 100 characters and with WAIT_NOT_IDLE set to 6; the PR quotes the diffs. (3) scripts/select-tests.sh --run passes.
