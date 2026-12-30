---
status: active
parent: no-more-bash
depends_on: []
---

# The CI gate and the release scripts are Go

scripts/board-only.sh gates 22 CI jobs, and scripts/publish-release.sh cuts every release. Their tests are 4 files, 1,021 lines. None of it needs the other bash tests gone first.

**Done when:**
1. board-only.sh and publish-release.sh are Go, or the plan shows why each stays.
2. build.sh, go-shard.sh and pre-commit are Go, or the plan shows why each stays.
3. The gate still judges a PR by the base's copy of the gate, and each required check keeps its name and still goes red when what stands behind it fails or never runs.
4. The release port is proved on a dry run, never on this repo's own tags.
5. For each case it moves, the PR shows a break in the product that both the bash test and the Go test catch.
6. Each file on the list below is gone.

**Out of scope:** the test runner and the starter.
**Constraints:** The parent's Constraints hold here. The survey's rows are in `.swarm/no-more-bash/` on the lead's machine: the plan copies what a builder needs into each story. The gate decides what CI skips: its story is `risk: high`, and so is the release's.
**Areas:** scripts/board-only.sh, scripts/publish-release.sh, scripts/build.sh, scripts/go-shard.sh, scripts/pre-commit, .github/workflows/ci.yml:Gate a board-only step, .github/workflows/go.yml:Gate a board-only step, .github/workflows/macos.yml:Gate a board-only step, .github/workflows/release.yml:plan step, the files below, scripts/test-map.tsv:their rows
**Your part:** a yes before the port is used for a real release.

**Files** (each is `tests/<name>_test.sh`): board_only, build, go_shard, publish_release.
