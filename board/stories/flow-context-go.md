---
kind: code
status: blocked
epic: port-reports
port: true
depends_on: [flowr-runner-go, port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes]
needs: nothing in this epic: the story text and repo folder come in as functions; flowr-runner-go: the 12 context arguments and environment the runner takes, which this builds; the epics this one waits on (port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes): this epic is planned ahead of them, so every story waits until they land
touches: [internal/flow/context.go, internal/flow/context_test.go, internal/flow/testdata/context.json, scripts/test-map.tsv:internal/flow row]
estimate_lines: 220
easy: false
---

# Go that nothing runs yet: flow_sections' context for the sections, in internal/flow

Needs the runner's context form from flowr-runner-go. Go that nothing runs yet: flow-port runs it. Planned ahead of its dependency epics (2026-12-04): it waits until foundation-exit, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes and port-board-readers land.
New rules package internal/flow, Context(rows, since, until, ...), what flow_sections builds (bin/lib/reports.sh:516-532). Per slug of the rows after the header dated within [since, until], sorted and unique, slug-shaped:
- SWARM_DEPS: the text's first `depends_on: [..]` line, as sed's `^depends_on: *\[\(.*\)\]$` takes it (greedy to a ] that ends the line, so a space after it gives nothing), commas to spaces, quotes dropped;
- SWARM_STORIES: estimate_lines' first line, and touches' first `[..]` with tabs to spaces;
- SWARM_REPO_DIRS: the repo folder, or `!<why>` when RepoDir fails, tabs and newlines to spaces;
- the 12 context arguments and the environment the runner reads, from the values given: SWARM_BOARD, SWARM_BACKLOG_CONDUCTOR, SWARM_REPOS_DIR, SWARM_AGENT_KINDS, SWARM_NO_AGENT_STARTS, SWARM_AGENT_NAME_MAX, SWARM_FINDING_REVIEWERS, SWARM_LADDER, SWARM_ROWS, SWARM_GH_CACHE, SWARM_GH_FRESH, and the features file (SWARM_FEATURES, else docs/features.tsv).
The text and the folder come in as func(slug) values, which flow-port wires to storytext.Text and base.RepoDir. The Go test outlives the bash: each want is recorded from bash flow_sections over fixture boards, with a stub runner that prints its argv and environment, into internal/flow/testdata/context.json; the PR shows that run. Cases: quoted and spaced depends_on, a ] then a space, touches holding a tab, a repo that does not resolve, a slug out of the window, and a row with no slug.

**Done when:**
- (1) The Go test passes, each want as the bash gave it.
- (2) On a worktree copy without .git, it goes red when quotes stay in depends_on, when the window drops its last day, and when a failed repo loses its `!`. The PR quotes the FAIL lines.
- (3) internal/layers' checks, go test ./... and scripts/select-tests.sh --run pass.
