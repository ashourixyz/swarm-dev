---
kind: code
status: ready
depends_on: []
touches: [bin/lib/build.sh:builder brief, scripts/select_tests.py:merge-only, tests/select_tests_test.sh]
estimate_lines: 150
easy: false
---

# A builder pushes its merge of the base at once and lets CI judge it

Three builders on 2026-12-08 and 2026-12-09 merged main into their branch, then held the push behind a local test run of 25 to 249 files that took hours under load; main moved meanwhile and the merge went stale (readonly-folder, watch-prs-binary, doctor-codex-web), and wide local runs held machine test slots for up to 4.5 hours (the retro report's 506 reaped TIMEOUT lines). The builder's brief (and the restack and conflict nudges) should say: after a merge of the base with no change of your own, push it at once and wait on CI with wait-pr; run local tests only for files you changed. The brief text lives in the plugin, so this reaches every project on upgrade.

**In Go (lead, 2026-12-09):** new logic lands in Go, as a binary entry under `cmd/swarm/` with its marker in `bin/ported/` and its rules in a package under `internal/`; the bash or Python it replaces keeps only the call. A fix to code the port has not reached yet may stay small and in place only when its PR names the port story or epic that picks it up, as AGENTS.md says.

**Done when:**
- The builder brief and the restack and conflict nudge texts carry the rule, and a test pins the text in each.
- scripts/select-tests.sh --run on a branch whose only new commit is a merge of the base runs no test file and says why.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
