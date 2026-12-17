---
kind: code
status: blocked
epic: port-merge-base
risk: high
port: true
depends_on: [pr-fetch-switch, net-read-go, origin-repo-switch, readers-exit, port-wait-pr]
needs: pr-fetch-switch: PRFetch and RemergeGit, for the fetch and the git version check. net-read-go: NetRead, which retries the commit list and the PR lookups on a network failure. origin-repo-switch: OriginRepo, for the --own check.; the epics this one waits on (readers-exit, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [internal/merge/dropped_cmd.go, internal/merge/dropped_cmd_test.go]
estimate_lines: 280
easy: false
---

# Go that nothing runs: the dropped-lines command's reads around the check

Needs PRFetch and RemergeGit (pr-fetch-switch), NetRead (net-read-go) and OriginRepo (origin-repo-switch). Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit, port-wait-pr and the epics before them. risk high: merge's dropped-lines hold runs it. internal/merge/dropped_cmd.go, rule for rule from dropped_lines and merged_parent (bin/lib/merge.sh:1251-1337): the usage and argument checks (--story <slug>, owner/repo, n, a 40-character head, base) with the usage text; the PR's commits, every page, through NetRead inside the commit wait, gh's stdout read alone (gh_answer, merge.sh:241), which must list <head>; PRFetch as `dropped-lines`; the first-parent merges since the fetched base, less those base_merged names for any slug unless base_resolved names them (both funcs); with none left, exit 0 and no scan; git at DROPPED_GIT_MIN. `--own <board rel>stories/<slug>.md` goes in when a story is named, the board is in the repo, and OriginRepo names <owner/repo>. merged_parent's `--merged <second parent>:<squash>`, one per merged PR that holds the second parent, comes from commits/<sha>/pulls through NetRead. Then merge.Dropped runs in-process with `--pr <url>` (merge.sh:1288) and its exit maps as now: 0; 1 only with a `<sha7> <file>: ` line; 2; anything else a stop. Every stop exits 2, as swarm.sh's EXIT trap makes it, and the refs go on every return. BOARD_IN_REPO, the board's rel, the waits and the git minimum come in as parameters, so the package names no SWARM_ name.

**Done when:**
- Go tests through a stub host and local origins, wants recorded from the bash with the commands in the PR: the usage; a head not listed; a fetched head that differs; no merges; a base-merged merge skipped and a base-resolved one kept; old git; the own path given, and not given for another repo or when OriginRepo fails; a stacked merge with two merged PRs; a list read retried after a network failure; a list cut by its wait; exit 1 with no line read as a stop; no refs left after each.
- Each goes red on a worktree copy without .git with one rule broken (the own path given for another repo, a base-resolved merge skipped, a merged parent already on the base not skipped); the PR quotes the FAIL lines.
- gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
