---
kind: code
status: blocked
epic: port-status
port: true
depends_on: [foundation-exit, port-lead-queue-agents]
needs: the epics this one waits on (foundation-exit, port-lead-queue-agents): this epic is planned ahead of them, so every story waits until they land
touches: [internal/stacked/lines.go, internal/stacked/lines_test.go, internal/stacked/testdata/lines/, scripts/test-map.tsv:internal/stacked lines row]
estimate_lines: 280
easy: false
---

# Go that nothing runs yet: status's Stacked lines

Needs no story: Parents, FetchBranch and RefIn come in as funcs, so this builds beside stacked-parents-go and refs-go. internal/stacked/lines.go, rule for rule from bin/lib/merge.sh:4494-4590. Parent is stacked_parent: the PR state from gh's list (OPEN over MERGED over CLOSED); MERGED for a parent with no PR and no story file; `merge origin/story/<p>` when its branch head is not in the child's; `lost story/<p>` for a closed PR or a branch origin lacks; an error for a failed read. Child is stacked_child: the child's repo and worktree; its on and left parents; ` (no builder)` only under HERDR_ENV=1 with the builder none; origin's branch, or the local one when origin has none (FetchBranch's 2); the slug check; a left-out parent's merge line dropped while its PR is open; merged parents joined into one base line; the `could not check` lines. Lines is stacked_lines: ready and blocked stories in board order, the base read once for a run of stories in one repo. Every read is a func in Deps: the stories and their fields, repo dir, worktree, gh's PR states, FetchBranch, RefIn, the base and the builder state. The no-prompt env and each read's bound are the wiring's (stacked-wiring). Go testdata records the bash's outputs. Its scripts/test-map.tsv row for internal/stacked/lines*.go (critic).

**Done when:**
- (1) The Go test passes, each want as the bash printed it: each line kind; a left-out parent open and merged; a parent with no PR and no file; a bad slug; a child origin lacks; no builder inside and outside herdr; two children in one repo reading the base once; a failed gh read, fetch and ref check. (2) On a worktree copy without .git it goes red when a left-out parent's merge line is kept and when (no builder) shows outside herdr. The PR quotes the FAIL lines. (3) go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.
