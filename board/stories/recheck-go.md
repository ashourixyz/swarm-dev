---
kind: code
status: blocked
epic: port-review-agent
port: true
depends_on: [readers-exit, port-story]
needs: the epics this one waits on (readers-exit, port-story): this epic is planned ahead of them, so every story waits until they land
touches: [internal/review/recheck.go, internal/review/recheck_test.go, internal/review/testdata/recheck.json]
estimate_lines: 280
easy: false
---

# Go that nothing runs yet: --recheck's named-point and hunk rules

Needs nothing. Go that nothing runs: review-agent-go runs it. internal/review/recheck.go, beside the package's review-bot and declines rules on main: Named (recheck_named, bin/lib/build.sh:637-664): the ## Findings section names each point, each finding cites one, and every cite is a given point, with the worktree's path stripped; a line listed or ranged after a cite (3-8, 3,8, 3/8, an en or em dash) and a bare :<line> refuse; each refusal's text as the awk prints it. Hunks (recheck_hunks, :670-706) over the `git diff -U0` text the caller passes: the file header rules, a hunk that adds more lines than it removes, an old line no point names, an added, deleted, renamed, mode-changed or binary file, an empty diff, and a named point left unchanged. Handled (the ## Handled by the review agent reader, :619-622). Hand-written matchers, with no regexp built from a variable (the variable-pattern check). The Go table test outlives the awk: each want is recorded from the bash over the same findings files and diffs into internal/review/testdata/recheck.json, the commands in the PR.

**Done when:**
- (1) The table test passes, each want as the awk gave it, with a case for each cite form and each Hunks refusal, a no-newline-at-end marker line, a path with a space and a finding that cites a time. (2) On a worktree copy without .git it goes red with an en-dash range accepted, the adds-more-lines rule dropped and the worktree prefix kept; the PR quotes the FAIL lines. (3) go test ./..., the layer checks and scripts/select-tests.sh --run pass.
