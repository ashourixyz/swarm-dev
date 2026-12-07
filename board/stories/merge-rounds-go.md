---
kind: code
status: blocked
epic: port-merge
risk: high
port: true
depends_on: [base-moved-switch, base-update-switch, base-ci-switch, dropped-switch, readers-exit, port-merge-base, port-reconcile, port-release, port-wait-pr]
needs: base-moved-switch: BaseMoved and PullFirst. base-update-switch: BaseUpdate and its Union resolver. base-ci-switch: BaseCI and BasePRNow. dropped-switch: the dropped-lines hold's Go.; the epics this one waits on (readers-exit, port-merge-base, port-reconcile, port-release, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [internal/merge/rounds.go, internal/merge/rounds_test.go]
estimate_lines: 280
easy: false
---

# Go that nothing runs: merge's rounds of merging a moved base in, freeing and retaking the lock around each wait

Needs base-moved-switch (BaseMoved, PullFirst), base-update-switch (BaseUpdate with its Union resolver), base-ci-switch (BaseCI, BasePRNow) and dropped-switch (the dropped-lines hold's Go). Planned ahead of its dependency epics (the user, 2026-12-04 and 2026-12-06): it waits on them and the epics before them. risk high: it decides which head merges. port-merge-base left base_rounds and base_wait as bash glue for this epic, since merge_lock is this epic's (board/epics/port-merge-base.md:34). internal/merge/rounds.go, rule for rule. For a head an earlier run made (base_merged and base_merged_from, passed in) it waits first. Each round: after a wait BasePRNow (open at head goes on, merged sets landed, else its refusal); `merged` (round past 0, or a base_merged head) makes each refusal say to pull first; BaseMoved with nothing behind returns the head. Past MERGE_BASE_ROUNDS (3) it refuses `base merged, still moving: ...`, with the no-workflow-run state text. Otherwise it frees the lock, runs BaseUpdate, takes the new head, runs the pull-forward step (passed in) and waits, then the dropped-lines hold on a head merge resolved itself. The wait frees the lock and runs BaseCI. On a failure BasePRNow runs; it refuses with BaseCI's why unless the cause is `no workflow run` and the base has moved since, which marks the head ungreen. It retakes the lock with the `GitHub's merge of <base> made <h7>, <state>: ...` then-text. The lock comes through two funcs, take and free, which merge-lock-go's TakeMergeLock and FreeMergeLock fill in the switch. Package rules shared by this epic's parallel internal/merge stories: every package-level name this story adds starts with `round` (or its exported form), so no two of them declare one name; a refusal goes back as a plain string and a hold kind as a string, for merge-run-go's one refusal path; a line for events.tsv goes through a recorder func passed in (record_event's fields in order), never formatted here; every input from another package is a func whose signature holds only strings, []string, []byte, ints, bools and error, the shape the merge-wire-* stories give, called in bash's order and only where bash calls it.

**Done when:**
- Go tests through stub steps, each want recorded from the bash with the commands in the PR: nothing behind; one round to green; a base_merged head waited first; merged elsewhere during a wait; a push during a wait; a failed wait; no workflow run with the base moved and not moved; the round cap; a resolved head through the dropped-lines hold; the lock freed before each wait and retaken after.
- Each goes red on a worktree copy without .git with one rule broken (the lock kept through a wait, the cap off by one, the pull-first wording on round 0); the PR quotes the FAIL lines.
- gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
