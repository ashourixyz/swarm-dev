---
kind: code
status: ready
epic: lead-loop
touches: [internal/noagent/lines_test.go:working review agent cases]
estimate_lines: 120
easy: false
---

# Try to make no-review: fire while a review agent is working, and fix it if it does

The epic's Done when asks for a fixture of a PR whose review agent is working that prints `no-review:` on main, and none after the fix, or a close with what was tried.
The one reported case, https://github.com/ashourixyz/swarm-dev/pull/2042, was a true line: .swarm/events.tsv shows the review start for status-agents-speed failed at 14:11:06, the lead was woken with `no-review:` at 14:25:19, and the conductor's first review agent started at 14:31:01.
So this story looks for another way the line could be false, in `internal/noagent/lines.go`, which works out `no-review:`.
Try at least these, each as a Go case in internal/noagent/lines_test.go: a `review-<slug>` pane that herdr lists as working while its record names an older head; a review agent restarted on the same head within one poll; a pane whose record names the story but whose agent name was cut at 32 characters; a review agent owned by another project's lead.
If one prints `no-review:` while the agent works, fix the rule in the same PR, and keep the case as its proof.
If none does, close the story `impossible` with the cases tried and what each printed, and the lead tells the user the line was true on PR 2042 and no false case was found.

**Done when:**
- internal/noagent/lines_test.go has the cases above, each with the line it expects.
- Either one case printed `no-review:` on main and passes after the fix in this PR, with its `--- FAIL:` line from main quoted and `swarm.sh fail-lines` passing on the body; or every case passes on main unchanged, and the builder closes the story `impossible`, listing them.
- `go test ./internal/noagent/`, `gofmt -l .` (prints nothing), `go vet ./...` and `errcheck ./...` pass.
