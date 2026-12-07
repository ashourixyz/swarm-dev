---
kind: code
status: blocked
epic: port-next
port: true
depends_on: [foundation-exit, port-release-gates]
needs: the epics this one waits on (foundation-exit, port-release-gates): this epic is planned ahead of them, so every story waits until they land
touches: [internal/next/step.go, internal/next/step_test.go, internal/next/testdata/step/]
estimate_lines: 300
easy: false
---

# Go that nothing runs yet: next_step, arm for arm

Needs nothing from a story: every read comes in as a func in StepDeps. Adds internal/next/step.go: Step, next_step (bin/lib/board.sh:532-690) arm for arm in its order, each step line and why byte for byte: fix-main from main_red's line, the first no-agent line next-seen has not named, the conductor arms under HERDR_ENV=1 only, resume, conduct, story, stage, a built epic's report, plan-epic, plan-hld, the escalated variants, the release arm (next-release-go's func), plan-epic for an unblocked epic, hld, gate (WaitingOnUser) and done. The no-agent lines it read and whether the list read worked go back to the caller for next_seen. Unexported names start with step. Its fixture boards are its own Go testdata, with wants recorded from bash runs over them, so it waits on no fixture story.

**Done when:**
- (1) The Go test passes, each want as the bash printed it, on: fix-main; no-agent with and without a seen line; collect; wait as auth, stuck, model and plain with an `also: lead` line; plan-epic while a conductor works (both arms); conduct; resume; story; stage; a built epic with a stale and with no report; plan-epic; plan-hld; each escalated variant; release; plan-epic for an unblocked epic; hld; gate; done.
- (2) On a worktree copy without .git, it goes red when the conductor arms run with HERDR_ENV unset, when a one-off's resume comes after the conduct arm, and when a seen no-agent line is named again. The PR quotes the FAIL lines.
- (3) go test ./..., the layer checks (internal/layers) and scripts/select-tests.sh --run pass.
