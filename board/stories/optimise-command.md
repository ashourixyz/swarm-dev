---
kind: code
status: ready
touches: [cmd/swarm/optimise.go, cmd/swarm/optimise_test.go, internal/optimise/, bin/ported/optimise, bin/swarm.sh:dispatch, docs/reference-lead.md:optimise, docs/method.md:optimise, tests/optimise_test.sh]
estimate_lines: 400
easy: false
---

# swarm.sh optimise finds what in a repo slows the swarm down, and files a story for each fix

The user asked on 2026-12-06 for one command that makes a repo work better under the swarm. The lead has been finding these by hand, one at a time:
- The 3 slowest test files set a 5-minute floor on every CI run (split-slowest-tests).
- Stories waited about 220 hours in 30 days on touches clashes, many on files where each story only adds a row (list-file-no-clash).
- Flaky tests dropped PRs from the merge queue 3 times in a day (wait-pr-deadline-flake).
- Local test runs on one Mac ran many times slower than CI (test-in-container).
- A bad config value passed CI (ci-config-loads).

Add `swarm.sh optimise`. It reads what the swarm already records and prints one line per finding, each with its evidence and the fix it suggests, worst first:
- **CI:** the slowest test files and jobs from recent CI runs, the flaky checks (a red run that passed on a rerun of the same head), workflows a required check needs that do not run on `merge_group`, and required checks that never fail.
- **Clashes:** the files and parts behind the most clash-hold minutes (`flow holds`), split into list files merge already unions and the rest. For a shared file that many stories add to, it suggests one file per entry in a folder, as the Go port registers each command from its own file.
- **Holds:** merge holds that the PR's own answer later showed were false, by kind, such as dropped-lines.
- **Local tests:** the gap between local and CI times for the same files, when the test runs log both.
- **Settings:** a setting whose value does not fit the repo's own numbers, with the value it suggests and why. Examples: `codex = off` only where a review bot reviews most of the repo's PRs (swarm-dev has none, so it prints nothing there); a higher `plan_parallel` when plans wait for a free slot; `queue_minutes` against the repo's median CI time; `stall_minutes` against its builders' real test-run lengths, so a builder mid-run is not called stalled. It never changes a setting itself.

It is read-only and runs `flow`'s reads once, keeping to AGENTS.md's rule on reports against the real repo. With `--file`, it writes each finding the lead picks as a `later` story through `swarm.sh board-pr`, one board PR for the lot, and never sets one `ready`.

The user set it ready on 2026-12-06, for the next release.

**Lands in Go** (the user's rule, 2026-12-06: new commands and new logic go in Go). `swarm.sh optimise` is a binary entry: cmd/swarm/optimise.go registers it from an init, as other entries do, and a marker in bin/ported/ hands it over. Its rules (ranking findings, the setting suggestions) live in a rules package, internal/optimise, which starts no process and reads no file: cmd/swarm passes it what the adapters read. Read the swarm's records through internal/adapter/store and gh through internal/adapter/gh.

**Done when:**
- The logic is in Go and passes `go test ./...` and the layer checks (`go test ./internal/layers/`); bash adds no logic, only the dispatch, through its bin/ported marker.
- On a stand-in project with recorded CI runs, holds and test runs, optimise prints each kind of finding above with its numbers, and nothing for a kind with no evidence. A setting suggestion names the setting, its current value, the suggested value and the numbers behind it, and none prints for `codex` on a repo with no review bot. This is in tests/optimise_test.sh.
- It writes nothing without `--file`. With `--file`, it opens one board PR whose stories are all `later`.
- docs/reference-lead.md and docs/method.md give the command.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
