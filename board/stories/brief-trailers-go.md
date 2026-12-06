---
kind: code
status: blocked
epic: port-board-pr
risk: high
port: true
depends_on: [brief-go, story-frame-fields, nopy-expect, readers-exit]
needs: brief-go: config_trailers' Go in internal/brief/shared.go (its `_rule` row), and its edit of bin/lib/lifecycle.sh:config_trailers, which this deletes. story-frame-fields: SWARMDEV_PROJECT_BRIEF. nopy-expect: FX_EXPECT.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/brief/trailers.go, internal/brief/trailers_test.go, internal/brief/testdata/trailers/, cmd/swarm/brief_trailers.go, bin/ported/_brief-trailers, bin/lib/lifecycle.sh:brief_trailers, bin/lib/lifecycle.sh:config_trailers, tests/diff_fixtures_brief_trailers.sh, tests/nopy_list.txt:brief_trailers_body line, docs/port/exit-codes.tsv:_brief-trailers rows, scripts/test-map.tsv:cmd/swarm/brief_trailers row]
estimate_lines: 200
easy: false
---

# brief_trailers runs in Go, so board-pr open's Go and merge's union commit share one copy

Needs brief-go's Go for config_trailers (the row it adds to `_rule`'s table, in internal/brief/shared.go) and its edit of bin/lib/lifecycle.sh:config_trailers, which this deletes; story-frame-fields' SWARMDEV_PROJECT_BRIEF; nopy-expect's FX_EXPECT. risk high: it swaps the trailers on every board-pr commit and on merge's union commits. brief_trailers (bin/lib/lifecycle.sh:14-21) has no Go owner on the board: brief-go moves only config_trailers, and union-switch and base-update-switch pipe bash's brief_trailers into the Go. board-pr open's Go needs the trailers, and the epic's Done when says it starts no awk. New internal/brief/trailers.go: BriefTrailers(config trailers, brief text), rule for rule: the config's trailers first (through brief-go's config_trailers Go, called in-process), then each <Word>-by: <name> <email> match anywhere in the brief, as the grep -oE pattern reads it (a literal Go regexp; a placeholder with no name and a name with a colon or quote are no match), each line once, in first-seen order. Entry _brief-trailers in cmd/swarm/brief_trailers.go, marker bin/ported/_brief-trailers, reading the brief path from SWARMDEV_PROJECT_BRIEF and commit_trailers from the frame's config. bash brief_trailers becomes one binary_run line, so base_union's and merge_base_update's pipes keep working. bash config_trailers then has no caller (story_brief's call goes with brief-go) and goes. Body fixture fx_brief_trailers_body in tests/diff_fixtures_brief_trailers.sh: a tree with the marker runs the binary; an older tree runs bash's brief_trailers with the same config and brief, sourcing the libs it needs.

**Done when:**
- (1) bin/lib has no config_trailers, and brief_trailers is one binary_run line. (2) go test ./internal/brief/ passes with each want recorded from the bash: no config and no brief file; commit_trailers only, with blanks around each; a brief trailer quoted and one backticked in a sentence; a placeholder 'Co-Authored-By: <who> <email>' (no match); a name holding a colon (no match); one trailer in both (once, config first); a CRLF brief. (3) tests/diff_run.sh --base <base> HEAD is clean on fx_brief_trailers_body, which sets FX_EXPECT on one trailer line; tests/nopy_list.txt has `brief_trailers_body python3 awk sed perl curl grep tr`, and tests/nopy_test.sh passes. (4) On a worktree copy without .git, a Go test goes red with the dedupe dropped and with a colon allowed in the name; the PR quotes the FAIL lines. (5) tests/board_pr_test.sh passes; go test ./..., the layer checks and scripts/select-tests.sh --run pass.
