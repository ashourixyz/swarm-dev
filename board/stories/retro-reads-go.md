---
kind: code
status: blocked
epic: port-reports
port: true
depends_on: [stage-gate-go, port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes]
needs: stage-gate-go: newest_tag and version_gt in internal/epicguard, the one Go copy, which this exports for retro; the epics this one waits on (port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes): this epic is planned ahead of them, so every story waits until they land
touches: [internal/retro/reads.go, internal/retro/reads_test.go, internal/retro/testdata/reads.json, internal/epicguard/newest.go, scripts/test-map.tsv:internal/retro row]
estimate_lines: 260
easy: false
---

# Go that nothing runs yet: retro's tag, day, writer and memory-folder reads, in internal/retro

Needs newest_tag from stage-gate-go. Go that nothing runs yet: retro-port runs it. Planned ahead of its dependency epics (2026-12-04): it waits until foundation-exit, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes and port-board-readers land.
New rules package internal/retro, each read and die text as retro_report has it (bin/lib/reports.sh:546-575):
- DefaultTag: `git symbolic-ref -q --short refs/remotes/origin/HEAD`, then the newest v<x.y.z> merged into it. internal/epicguard/newest.go exports NewestTag over stage-gate-go's copy, so there is one;
- CheckTag: `rev-parse -q --verify refs/tags/<tag>^{commit}`;
- WindowDay: `git log -1 --format=%cs refs/tags/<tag>`, as today (retro-local-day changes it);
- Writer: SWARM_HOME's real path (Store.RealPath). When it is its git top's real path, `commit <rev-parse --short HEAD>`; else `version <v>, not a git checkout` from internal/plugin's Version, or `unknown (no readable .claude-plugin/plugin.json)`;
- MemoryDir: the main checkout (`rev-parse --path-format=absolute --git-common-dir`, then `--show-toplevel`, as main_checkout at bin/swarm.sh:318-324), or the project when git fails. Its path has each character outside A-Za-z0-9 turned into - (one per UTF-8 character, one per byte that is not UTF-8), under the Claude projects folder, then /memory.
MainCheckout and ClaudeDirName are the one Go copy of those two rules: flow-port reuses ClaudeDirName, and port-frame's find_project can reuse both. Git goes through iface.Repo.Run with RETRO_GIT_SECONDS 30 s; none of these calls has a bound today. The Go test outlives the bash: each want is recorded from the bash functions over git fixtures into internal/retro/testdata/reads.json, and the PR shows that run. Cases: v0.9.0, v0.10.0 and v1.0.0-rc1, a tag on another branch only, origin/HEAD unset, a worktree project, a path with a space and a non-ASCII letter, a plugin copy without .git, and plugin.json missing.

**Done when:**
- (1) The Go test passes, each want as the bash gave it.
- (2) On a worktree copy without .git, it goes red when the tags compare as text, when MemoryDir names the folder from the worktree, and when a multibyte letter gives two dashes. The PR quotes the FAIL lines.
- (3) internal/layers' checks, go test ./... and scripts/select-tests.sh --run pass.
