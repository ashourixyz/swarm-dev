---
kind: code
status: blocked
epic: port-wait-agent
port: true
depends_on: [start-fixtures, readers-exit]
needs: start-fixtures: FX_HERDR, the claude stub and diff_run.sh's masks.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_wait_forms.sh, scripts/test-map.tsv:tests/diff_fixtures_wait_forms.sh row]
estimate_lines: 170
easy: false
---

# Differential fixtures for wait's other forms and refusals, on the bash

Uses start-fixtures' FX_HERDR, claude stub and masks. Tests only. New tests/diff_fixtures_wait_forms.sh, each fixture the same command on both trees: `--past` pushed, and each of past_target's refusals (a short sha, a conductor, a review agent, no story file, no worktree); a conductor with its report, and one idle without it to the timeout; `--until-report` on a conductor whose slice runs out busy, and on a builder (refused); a review agent with its findings file, and one idle without it (exit 1 and its stderr line); a builder whose slug starts review-; `--past` with `--until-report` (refused); HERDR_ENV unset (require_herdr's line); the --lead route's odd forms, `wait --past <sha> s --lead` and `wait --stall --lead`, with SWARM_LEAD_TIMEOUT small; and `wait` with no name. The no-name fixture prints bash's `${1:?name}` text with a file and line: it is here so wait-agent-switch's allow entry can name that one line.

**Done when:**
- (1) tests/diff_run.sh --base origin/main HEAD and a head-against-head run are clean on every fixture in tests/diff_fixtures_wait_forms.sh. (2) On a worktree copy without .git, the trees differ on the matching fixture with past_target's sha check dropped, with the review role check dropped, with the --until-report refusal's text changed and with require_herdr's call dropped; the PR quotes the diffs. (3) scripts/select-tests.sh --run passes.
