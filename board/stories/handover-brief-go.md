---
kind: code
status: blocked
epic: port-step-up
port: true
depends_on: [brief-go, story-text-go, stack-go, frame-report-fields, red-scan-go, readers-exit, port-story, port-close]
needs: brief-go: StoryBrief; story-text-go: the story text; stack-go: the open PR read; frame-report-fields: AGENTS_LOG; red-scan-go: STEP_UP_RED_HEADS in Go; port-status's Go stacked_parents, from a story not yet planned; the epics this one waits on (readers-exit, port-story, port-close): this epic is planned ahead of them, so every story waits until they land
touches: [internal/rung/brief.go, internal/rung/brief_test.go, internal/rung/testdata/briefs]
estimate_lines: 250
easy: false
---

# Go that nothing runs yet: the handover brief's text

Needs brief-go's StoryBrief, story-text-go's story text, stack-go's open PR read, frame-report-fields' AGENTS_LOG, red-scan-go's STEP_UP_RED_HEADS in Go, and port-status's Go stacked_parents. No port-status story is planned yet, so none is named; readers-exit waits on port-status, so it is on main before this builds. If it is not, stop and tell the lead: write no copy. The diff comes in as a func (brief-diff-go's Diff), so this builds at once. internal/rung/brief.go: Brief (handover_brief, bin/lib/lifecycle.sh:1469-1561), MergedPR (merged_pr, :1564), From (handover_from, :1575) and Why (step_trigger, :824, and restart's two texts), rule for rule: the stack note for open parents, and for merged ones merge-tree's tree or the conflict text; the models line, agents.tsv's models in order without repeats, then <to>; the diff in its fence; the review file pasted only when its head: is HEAD; the findings file; the PR's failing checks, with gh's exits 0 and 8, `no checks reported` and an error told apart. git runs through iface.Repo with its Bound. gh runs through iface.CodeHost under context.WithTimeout of named constants: bash gives these reads no bound, so a cut reads as gh failing, with its line, as close-decide-go does. The findings count in Why comes from the frame's step_up_findings. The text is a prompt, so its Go tests compare it byte for byte with testdata recorded from the bash.

**Done when:**
- (1) go test ./internal/rung/ passes against testdata recorded from the bash, the commands in the PR: a step-up with findings, restart, restart-manual with and without a PR, open parents, a merged parent whose merge is clean and one that conflicts, the review file of HEAD, of another head and none, and gh's failing, none failing, no checks and error answers. (2) On a worktree copy without .git each goes red: another head's review pasted, gh's exit 8 read as an error, a model repeated in the models line. The PR quotes the FAIL lines. (3) The PR adds no Go copy of stacked_parents: it calls port-status's, and git grep finds one Go definition. (4) gofmt -l . prints nothing; go vet ./..., go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.
