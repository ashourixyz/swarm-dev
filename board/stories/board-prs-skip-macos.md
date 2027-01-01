---
kind: chore
status: ready
depends_on: []
touches: [.github/workflows/macos.yml, internal/layers/macos_gate_test.go, "internal/layers/gate_steps_test.go:the macos.yml case", "docs/reference-merging.md:the macos-tests check", "AGENTS.md:macos-tests"]
estimate_lines: 130
easy: false
---

# A merge group that changes only the board skips the macOS tests

Every merge group runs four macOS jobs, and the account runs only a few at once. On 2027-01-01 three of six queued PRs changed nothing but `board/`, each passed its Linux checks in about 4 minutes, and the queue then waited 15 to 20 minutes for macOS. The user agreed this change on 2027-01-01.

- On `merge_group` a small Linux job in macos.yml decides first. It lists the files between the group's base (`github.event.merge_group.base_sha`) and its head with `git diff --name-only --no-renames`, and says the group is board-only when there is at least one file and every one is under `board/`. A version bump is not board-only here: it still runs macOS.
- The base of a group queued behind others is the head of the group before it, whose own run tests that code. Confirm this with a real run of this repo and say so in the PR body.
- It fails closed. An empty diff, a base that is missing or cannot be read, a failed git, or a job that did not succeed runs the macOS tests. The workflow file comes from the merge group, so a PR that changes macos.yml is not board-only and runs everything.
- A board-only group's shards run on Linux and pass at once, as they do on a pull request, each with a step that says why. Do not skip the job: GitHub counts a skipped job as passed, and `macos-tests` must still need every shard's success.
- `pull_request` and `push` runs stay as they are, so main still runs macOS after each merge that it does now. The Linux workflows still run everything on every group.
- The first job must not make a code group wait for long: it does no setup but the checkout.
- No change to GitHub's settings or to the name of a required check.

**Done when:**

- A test reads macos.yml and holds that the shards run on macos-15 for a merge group unless the first job says board-only, for a push always, and that `macos-tests` still fails on a shard that was skipped, failed or cancelled. Default the verdict to board-only and it goes red.
- A test runs the job's own script over real temp repos: only board files (true), a board file and a Go file, a file moved from code into `board/`, `board.md` at the top, a version bump, an empty diff and an unknown base (all false). Drop `--no-renames`, or match the prefix without its slash, and it goes red.
- actionlint and zizmor pass, as the repo runs them.
- docs/reference-merging.md and AGENTS.md say when a merge group skips macOS.
