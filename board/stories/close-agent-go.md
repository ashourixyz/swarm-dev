---
kind: code
status: blocked
epic: port-close
risk: high
port: true
depends_on: [state-writer-switch, readers-exit, port-agent-starts]
needs: state-writer-switch: frontmatter.Set live; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/closeagent/close.go, internal/closeagent/close_test.go, internal/closeagent/joins.go, internal/closeagent/doc.go, scripts/test-map.tsv:internal/closeagent row]
estimate_lines: 300
easy: false
---

# Go that nothing runs yet: close_agent's flow and close's cause words

Needs state-writer-switch's frontmatter.Set live. Every in-epic rule comes in as a plain func field, so all build at once: Keep, BackToReady and Busy (close-keep-go), FailedBuild and ImpossibleRefused (close-decide-go), Clear (close-clear-go), Unpushed (close-unpushed-go), Shut (close-panes-go), close-arms' `_impossible-story`, `_held-story`, `_escalate-story` and `_fm-gone`, tell-arms' `_record-incident` and watch-arms' `_ladder-step`. risk high: it decides when the unpushed check runs and when a clear deletes branches and worktrees. internal/closeagent/close.go, joins.go and doc.go. joins.go declares the two contracts the wiring stories build to, one copy: Panes {Shut func(name string) ShutResult; Session func(name string) string; Herdr func(name string) (status string, listed bool)}, made for one close with all bound in and one Lists read behind it; and Builds {Resolve func(slug string) (src, wt string, err error); Failed; Impossible; Unpushed func(src, wt, slug string) (lost string, kept bool); Clear}, each with the signature of its rule. ShutResult is closeagent's own (closed, kept, refused), so closeagent imports no closepanes. CauseWords and IsCause: CLOSE_CAUSE_WORDS (lifecycle.sh:500-502) moves here, the one copy, with CLOSE_CAUSES' prose built from it. Close is close_agent (lifecycle.sh:703-803), every die and line in its order: the cause checked through IsCause; a busy conductor refused; goal on with a ready story; impossible refused; the failed build and its open PRs; keep for an open PR; idle-no-pr's incident with the slug passed and the ladder step, with STEP_UP_PARTWAY and STEP_UP_BUSY from the frame; the shut and NOT_CLOSED; the unpushed check's stderr line with the repo Resolve gives; impossible, paused and cleared-on-error; not dropped:; the attempts check, count and escalate. drop and all are parameters, never globals.

**Done when:**
- (1) go test ./internal/closeagent/ passes with cases from the bash's recorded outputs: an unknown cause; each word IsCause takes and one it refuses; goal on with no cause; each cause on a failed build with and without an open PR, with drop; impossible refused, merging, and not listed; idle-no-pr with the ladder off, stepped up, PARTWAY and BUSY, its incident carrying the slug for a 33-character name; the pane kept; unpushed work kept; a bad attempts value; the escalate call. (2) On a worktree copy without .git, the unpushed check skipped for impossible, attempts raised for paused, and the slug dropped from the incident call, each go red; the PR quotes the FAIL lines. (3) gofmt, go vet and go test ./internal/layers/ pass.
