---
kind: code
status: blocked
epic: port-merge
risk: high
port: true
depends_on: [merge-onboard-export, readers-exit, port-merge-base, port-reconcile, port-release, port-wait-pr]
needs: merge-onboard-export: merge.OnBoard, the board-path glob.; the epics this one waits on (readers-exit, port-merge-base, port-reconcile, port-release, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [internal/merge/holds.go, internal/merge/holds_test.go]
estimate_lines: 270
easy: false
---

# Go that nothing runs: merge's money holds and its minor-release note

Needs merge-onboard-export: merge.OnBoard, the board-path glob. Planned ahead of its dependency epics (the user, 2026-12-04 and 2026-12-06): it waits on them and the epics before them. risk high: the money hold is a safety stop. internal/merge/holds.go, rule for rule. merge_hold: pr_held raw's answer comes in as a func: money_why's raw walk (bin/lib/board.sh:2010), not money_walk, which goes empty under costs_lifted (:2710). merge-wire-holds fills it from costs-go. Nothing passes. A why naming a story under costs_lifted's answer (a func) sets the lifted line `costs: <slug> has costs: <value>, merged under merge_costs = on` (costs_value, a func); any other why refuses `held: <why>; the user merges it` with hold=money, under the slug, or the URL for a story it cannot read. costs_note: the lifted line printed and recorded once as `merge <target> <line>`, with no hold field. The --board costs check (merge_pr's costs_diff step, bin/lib/merge.sh:1702-1707): the diff read and costs-diff-go's Path answer come in as funcs. A failed or timed-out diff read refuses `--board: gh cannot read the diff of <url>, ...` (`--lead: ` on that route, as lead-pr-merge-route has it); a costs path under costs_lifted is printed and recorded with no hold field; otherwise it refuses `held: <url> changes a costs: line in <p>; the user merges it` with hold=money. minor_note (:619-640), its reads as funcs called in bash's order: the story path (only under <board>/stories/); the story text (a failed read prints no note, `cat ... || return 0`, :622); the fix:/port: verdict (internal/release's judge rule, as merge-wire-holds gives it: one copy); plugin_own's answer; and last the pinned files (merge-guard-go's PinnedFiles, passed in). A failed files read still prints the note. The note goes only when fix: and port: are both other than true, in the plugin's own repo, and not when every pinned file is under tests/ or on the board with one under tests/. The board test is merge.OnBoard over the board's paths when the board is the project root, else the rel prefix. Each line word for word. Package rules shared by this epic's parallel internal/merge stories: every package-level name this story adds starts with `hold` (or its exported form), so no two of them declare one name; a refusal goes back as a plain string and a hold kind as a string, for merge-run-go's one refusal path; a line for events.tsv goes through a recorder func passed in (record_event's fields in order), never formatted here; every input from another package is a func whose signature holds only strings, []string, []byte, ints, bools and error, the shape the merge-wire-* stories give, called in bash's order and only where bash calls it.

**Done when:**
- Go table tests, each want recorded from the bash with the commands in the PR: no hold; a money hold; a lifted hold and its one note; an unreadable story under agent and under costs_lifted; the --board costs cases (none, held, lifted, an unreadable diff); minor_note's cases (not a story, an unreadable story file (no note), fix: true, port: true # x, a control byte in fix:, other repo, tests only, tests and board, board only, each board case with the board at the root and in a folder, a failed files read).
- A fix: true story and a story in another repo each run with a counting files func, which records zero calls.
- Each goes red on a worktree copy without .git with one rule broken (the lifted line recorded twice, board-only files skipping the note, the files read before the fix:/port: check); the PR quotes the FAIL lines.
- gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
