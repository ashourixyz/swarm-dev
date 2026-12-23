---
kind: code
status: later
epic: after-ports-lead-items
risk: high
depends_on: [stage3-exit]
needs: "stage3-exit: the last stage-3 port patch cut, so this refusal merges into the minor (docs/reference-merging.md:1721)"
touches: ["internal/merge/route.go:RouteDeps", "internal/merge/route.go:RouteStart", "internal/merge/route_test.go:superseded cases", "cmd/swarm/merge_front.go:routeDeps", "cmd/swarm/merge_test.go:superseded cases", "cmd/swarm/next_lead.go:nextLeadSuperseded", "cmd/swarm/next_lead.go:nextLeadWarn", "cmd/swarm/next_lead.go:nextLeadSameProcess", "cmd/swarm/next.go:nextCmd superseded call", "cmd/swarm/next_lead_test.go:TestNextLeadBadFile", "cmd/swarm/next_lead_test.go:ps fails cases", "docs/reference-merging.md:merge refusals paragraph", "docs/reference-lead.md:next superseded paragraph ps line"]
estimate_lines: 150
easy: false
---

# A superseded lead's merge refuses before its claim, on every route

Needs stage3-exit: stage 3's last port patch is cut, so this refusal merges into v0.49.0 (docs/reference-merging.md:1721).

Carve-out (HLD:474): it changes merge, so the plan's board PR lists it and writes it `status: later`. The lead sets it ready on the user's go of 2026-12-13.

internal/merge is protected and cannot import internal/leadfile, so the check enters as Caller does (internal/merge/route.go:93):
- RouteDeps (:89-123) gains a field `Superseded func() string`, the line to refuse with, or "".
- RouteStart (:198-217) calls it after Caller passes (:201-207) and before routeClaim (:208). So a superseded lead claims nothing, on the story route and `--board`, `--lead` and `--release` alike.
- A nil Superseded checks nothing, so the other RouteDeps literals stay as they are.
- Caller's refusals keep their text and win: Superseded is not called after one.
- cmd/swarm/merge_front.go's routeDeps (:60-93) sets it to call nextLeadSuperseded with `merge` and nextLeadPs(c).

The refusal goes through Run's one refusal path, refuse (internal/merge/run.go:251-271): RouteStart is the first step on every route (run.go:202).
refuse records one events.tsv line, `merge <url> superseded: ...`, and dies `merge: ` plus the line (run.go:34,270). mergeCmd's c.die prints it after `swarm: ` (cmd/swarm/merge.go:116-127, cmd/swarm/frame.go:333-338).
So the user sees `swarm: merge: superseded: another lead took over at <time>, exit: end this session`.

The command's name on nextLeadSuperseded comes into this story too:
- Its warning, nextLeadWarn (cmd/swarm/next_lead.go:23), names next. Give nextLeadSuperseded the command's name for that line; next passes `next` (cmd/swarm/next.go:649), so its text stays.
- superseded-board-pr adds the same parameter and builds beside this story. Both name `cmd/swarm/next_lead.go:nextLeadSuperseded` in touches, so the conductor's clash rule builds one after the other. If superseded-board-pr merged first, the parameter is there: use it.

The ps rule: a ps read that fails or times out never makes the current lead superseded. Only the lead file's record does: a row marking the id superseded, under a different pid.
- Today nextLeadSameProcess (next_lead.go:48-62) reads a ps that fails as "not the lead" (:56-59), so a marked id whose CLAUDE_PID is the lead row's pid is refused on a ps hiccup or past nextLeadPsBound (5 s).
- After this story, a marked id is superseded when its CLAUDE_PID is not the lead row's pid (no ps read), or when it is and a ps that answers shows that pid at another start or not at all (a reused pid).
- A marked id with the lead row's pid and a ps that fails or outlasts its bound is the lead: "".
- The rule goes in nextLeadSameProcess, the one function next, board-pr and merge share, so the three agree. next's own tests keep passing: TestNextLeadPair's empty ps answers, so it stays superseded.

A review agent's or conductor's merge is never superseded: its id is not in the lead file, and CLAUDE_CODE_SESSION_ID is not in AGENT_ENV (internal/agentenv/lists.txt).

The new internal/merge cases are Go-only tests of their own, outside routeCases (internal/merge/route_test.go:77-178).
That table is recorded from bash by TestRouteRecord (:430) through routeDriver (:230) and compared by TestRouteAsBash (:455), and a case with no recorded row fails it. bin/lib/merge.sh has no merge_pr left to record.

merge-asked, when planned, gives each story that touches internal/merge/route.go:RouteDeps or RouteStart, or cmd/swarm/merge_front.go:routeDeps, a depends_on on this story (board/epics/merge-asked.md, Out of scope).

Docs, in this PR, each a line of its own:
- docs/reference-merging.md's merge paragraph (:262): a superseded lead's merge refuses with the superseded: line, on every route, before it claims the PR.
- docs/reference-lead.md's next superseded paragraph (:176-182): a ps read that fails or times out leaves the session the lead.

No fixture's output changes, so no allow entry.
Mutation proofs on a worktree copy without .git.

**Done when:**
- (1) go test ./internal/merge/, in new Go-only tests:
  - RouteStart with Superseded giving a line refuses with it, and never calls the Waiter or Gh, for the story route, `--board`, `--lead` and `--release`.
  - With "" or nil it goes on as before.
  - A Caller refusal still refuses with its own text, and Superseded is not called.
  - TestRouteAsBash passes unchanged.
- (2) go test ./cmd/swarm/, with the lead file marking CLAUDE_CODE_SESSION_ID superseded and CLAUDE_PID not the lead row's: `merge <url>`, `merge --board <url>`, `merge --lead <url>` and `merge --release <url>`, each through mergeCmd:
  - exits 1 with stderr `swarm: merge: superseded: another lead took over at <time>, exit: end this session`
  - appends exactly one events.tsv line, `merge <url> superseded: ...`, from refuse
  - writes no claim under .swarm/merge-waiters and runs no gh call.
- (3) Through mergeCmd, the current lead (same pid and start) and an id the file does not mark go on past the check as before: the claim is made and gh reads the PR.
  An unreadable lead file gives one warning naming merge and goes on as before.
- (4) The ps rule, in go test ./cmd/swarm/:
  - nextLeadSuperseded with a marked id, the lead row's pid and a ps func that returns an error gives "", as it does for one that returns the error Processes gives past its bound.
  - With another pid it gives the line and never calls ps.
  - With the lead row's pid and a ps whose answer has another start, or no such pid, it gives the line.
  - Through mergeCmd, a stub ps that exits 1 lets the current lead's merge past the check.
- (5) TestNextLeadBadFile and next's other superseded tests pass, the warning still naming next.
- (6) On a worktree copy without .git, each goes red, and the PR quotes the FAIL lines: the check after routeClaim; routeDeps not setting Superseded; RouteStart skipping it for `--release`; a failed ps read as superseded again.
- (7) The layer checks pass (internal/merge imports no leadfile). docs/reference-merging.md and docs/reference-lead.md have their lines. gofmt -l . prints nothing. go vet ./..., errcheck, go test ./..., tests/merge_test.sh and scripts/select-tests.sh --run pass.
