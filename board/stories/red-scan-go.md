---
kind: code
status: blocked
epic: port-wait-pr
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/redscan/redscan.go, internal/redscan/redscan_test.go, internal/redscan/review.go, internal/redscan/review_test.go, scripts/test-map.tsv:internal/redscan row]
estimate_lines: 300
easy: false
---

# Go that nothing runs: the ladder's red scan

Needs nothing from this epic: the rules it does not own are functions in its Deps. Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit and the epics before it. New rules package internal/redscan, rule for rule from ci_red_scan and review_red_scan (bin/lib/merge.sh). RED_HEADS (.swarm/red-heads.tsv): `<slug> <sha> <time> seen|red|green|cancelled|refused` lines, each appended whole, since watches and review panes append at once (P4). The seen note: once per head, at its commit time (`gh api repos/<o>/<r>/commits/<sha>` under the caller's bound), or the scan's time on a failed read or a malformed date. Judging: each head seen this build and not judged, through a CIGate function (head mode). Exit 0 is green; exit 1 is red only for a check that failed or timed out, else cancelled; pending or a failed read is judged next scan. Then distinct red heads against STEP_UP_RED_HEADS, the green and refused checks, the builder's pane and idle state (idle, herdr:idle, herdr:done), the trigger `ci-red-<N>`, STEP_UP_PARTWAY and STEP_UP_BUSY, and the refused note. review_red_scan's gates, in bash's order: escalate_ladder, a story/<slug> branch, the slug's form, the story file, HERDR_PANE_ID; not a base-merged head; this pane is review-<slug>'s; the PR's head read again; story_env; the story's repo against the URL's, case-folded; its stderr line word for word. Deps functions: BuildStarted and BaseMerged, BuilderPane, ReadState, ReviewPane, StoryEnv, LadderStep and RepoSlug; red-scan-switch fills them. Time through clock.Real, in bash's UTC form.

**Done when:**
- Go tests through fakes, each case's red-heads.tsv lines, stderr and result recorded from the bash: a head seen once at its commit time, and at the scan's time on a failed read; an old head not this build's; green, red, cancelled and pending judgings; two watches judging one head counted once; the threshold not reached, reached with the builder idle, busy, or closed; a green head and a refused head left alone; LadderStep's 0, PARTWAY, BUSY and refusal; each review_red_scan gate failing in turn.
- Each goes red on a worktree copy without .git with one rule broken (cancelled counted red, a pre-build head counted, the gate order, the case fold); the PR quotes the FAIL lines.
- gofmt -l . prints nothing; go vet ./..., go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.
