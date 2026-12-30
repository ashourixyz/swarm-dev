---
status: active
parent: no-more-bash
depends_on: []
---

# The speed run is gone

tests/speed_run.sh times 151 commands on a PR against its base, over about 17,900 lines of bash fixtures. It is the last check to finish on 19 of 30 PRs, and it is not a required check. The user chose on 2026-12-30 to delete it, not to write it again in Go.

**Done when:**
1. The speed workflow, its runner, its list of commands and its two tests are deleted.
2. No `tests/diff_fixtures_*.sh` is left but those a bash test still sources. Each of those goes in the PR that removes the last test sourcing it.
3. The two Go tests that build their boards from those fixtures (cmd/swarm/step_up_test.go and internal/unblockscan/golden_test.go) build them in Go.
4. A program entry that only the speed run called is deleted, or the PR says who else calls it.
5. AGENTS.md, docs/reference-merging.md, docs/reference-building.md, the briefs and the conflict-list code name no speed run.
6. The PR gives the median time of PR checks before and after.

**Out of scope:** any new speed check.
**Constraints:** The parent's Constraints hold here. The survey's rows are in `.swarm/no-more-bash/` on the lead's machine: the plan copies what a builder needs into each story. Stories that touch the fixtures or tests/swarm_commands.sh depend on delete-unused-fixtures and delete-dead-go-entries.
**Areas:** .github/workflows/speed.yml, tests/speed_run.sh, tests/speed_list.txt, scripts/speed-paths.sh, tests/swarm_commands.sh, tests/diff_fixtures_*.sh, cmd/swarm/step_up_test.go:stepUpNew, internal/unblockscan/golden_test.go:TestGolden, internal/listfile/listfile.go:Names, internal/brief/conduct_rules.go:speed list, AGENTS.md:speed job, docs/reference-merging.md:The speed check, docs/reference-building.md:speed run, the files below, scripts/test-map.tsv:their rows
**Your part:** none.

**Files** (each is `tests/<name>_test.sh`): speed_paths, speed_run.
