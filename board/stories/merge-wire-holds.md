---
kind: code
status: blocked
epic: port-merge
risk: high
port: true
depends_on: [agent-field-go, note-sender-header, pr-stories-go, costs-go, costs-diff-go, plugin-own-switch, patch-rules-go, readers-exit, port-merge-base, port-reconcile, port-release, port-wait-pr]
needs: agent-field-go: OwnPanes. note-sender-header: ReviewPane. pr-stories-go: the PR's stories. costs-go: the money walk. costs-diff-go: costsdiff.Path. plugin-own-switch: plugin_own's Go. patch-rules-go: the fix:/port: judge and Reads.FMText.; the epics this one waits on (readers-exit, port-merge-base, port-reconcile, port-release, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/merge_reads.go, cmd/swarm/merge_reads_test.go, internal/graph/costs.go:raw money walk export, internal/release/nonfix_rules.go:fix and port verdict export]
estimate_lines: 260
easy: false
---

# Go that nothing runs: the reads merge's pane check and holds take from other packages

Needs agent-field-go (OwnPanes), note-sender-header (ReviewPane), pr-stories-go (the PR's stories), costs-go (the money walk in internal/graph/costs.go), costs-diff-go (costsdiff.Path), plugin-own-switch (plugin_own's Go) and patch-rules-go (internal/release's fix:/port: judge and Reads.FMText). Planned ahead of its dependency epics (the user, 2026-12-04 and 2026-12-06): it waits on them and the epics before them. risk high: these feed the safety holds. New cmd/swarm/merge_reads.go and its test: the funcs merge-caller-go and merge-holds-go take, each built over the other package's Go, one copy each. For the pane check: the herdr agent list (the herdr adapter's Agents under the frame's bound), own panes, the review pane's slug and the PR's stories. For the money hold: pr_held raw's answer from money_why's raw walk, not money_walk (bin/lib/board.sh:2010,2710); when costs-go exports only the lifted walk, this adds the raw one beside it in internal/graph/costs.go. Also costs_lifted and costs_value. For the --board and --lead costs check: the `gh pr diff <n> --repo <r> --color never` read, under a deadline the PR names (bash's read has none; a timeout gives the same refusal as a failed read), and costsdiff.Path's answer. For minor_note: plugin_own's answer, the story text through release.Reads.FMText, and the fix:/port: verdict through internal/release's judge rule (a # comment and trailing blanks cut). When patch-rules-go exports no single call for that verdict, this adds one in internal/release/nonfix_rules.go and changes nothing it decides, so merge holds no second copy. The file is unregistered: no entry and no marker, so nothing runs it until merge-switch. Each func's signature holds only strings, []string, []byte, ints, bools and error, the shape this epic's internal/merge stories take, so it needs none of them; merge-switch assigns each one or wraps it in one closure.

**Done when:**
- Go tests through stub adapters and temp boards, each want recorded from the bash with the commands in the PR: the agent list's bytes and its failure; own panes; a review pane and none; a PR on two stories; the raw money walk under costs_lifted (the why kept); costs_value; a diff read that fails and one cut at its deadline; Path on a costs: line and on none; plugin_own's three answers; fix:/port: verdicts on true, true # x and false.
- Each goes red on a worktree copy without .git with one rule broken (money_walk in place of the raw walk, the diff deadline dropped, the comment not cut); the PR quotes the FAIL lines.
- gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
