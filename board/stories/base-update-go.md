---
kind: code
status: blocked
epic: port-merge-base
risk: high
port: true
depends_on: [base-update-checks-go, readers-exit, port-wait-pr]
needs: base-update-checks-go: NewHeadCheck, the checks on the head GitHub made.; the epics this one waits on (readers-exit, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [internal/merge/baseupdate.go, internal/merge/baseupdate_test.go]
estimate_lines: 280
easy: false
---

# Go that nothing runs: merge asks GitHub to merge the base in, or hands a conflict to its resolver

Needs NewHeadCheck (base-update-checks-go). Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit, port-wait-pr and the epics before them. risk high: it decides which head merge merges. internal/merge/baseupdate.go, rule for rule from merge_base_update (bin/lib/merge.sh:744-822) and base_union_try's lines (:823-848). BaseUpdate takes repo, n, head, base, the count, <merged> (bash's $6), the URL, the waits, MERGE_CI_SECONDS's value for the `base merged:` line, a resolver func(...) (new string, files []string, why string, ok bool) and a record func(outcome string). PUT pulls/<n>/update-branch with expected_head_sha. With <merged> set the conflict refusal says to pull the branch first (it holds GitHub's merge <head7>). A 422 whose head re-read fails refuses so; a 422 while the head reads the same goes to the resolver: on ok it records base-resolved then base-merged, prints the `resolved:` line and then the `base merged:` line, and returns the new head with resolved true, skipping every new-head check, since merge's own signed commit fails them; on !ok it prints `not resolved: <url>'s conflict with <base>: <why>` (tabs made spaces, other control characters dropped, `the try said nothing` when empty) and refuses the conflict. A 422 once the head moved, and an accepted request, poll the head MERGE_UPDATE_READS times MERGE_READ_WAIT apart; any other failure, no answer within the wait, and a head that never moves (or gh never reads) refuse with the `again` text. A moved head goes through NewHeadCheck; then it records `base-merged <new> from <head>`, prints the `base merged:` line, its one copy, and returns the new head. Every refusal is its text, word for word, for bash's merge_fail. The package names no SWARM_ name. Sleeps through Deps.Sleep, as bash's plain sleep is unscaled.

**Done when:**
- Go tests through a stub host, a recording record func and a stub resolver, each want recorded from the bash with the commands in the PR: accepted on the first read and on a later one; a 422 resolved (no commit read, base-resolved before base-merged, resolved true, both lines); a 422 the resolver refuses (the not-resolved line, then the refusal); the conflict refusal with <merged> set; a 422 whose re-read fails; a 422 after a push, checked as a new head; a failed request; no answer in time; a head that never moves, and one gh never reads.
- Each goes red on a worktree copy without .git with one rule broken (a resolved head sent through NewHeadCheck, base-resolved recorded after base-merged, <merged> ignored, one read too few); the PR quotes the FAIL lines.
- gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
