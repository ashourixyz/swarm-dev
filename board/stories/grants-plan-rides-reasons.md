---
kind: code
status: ready
epic: hold-reasons
risk: high
touches: [internal/merge/held.go, internal/merge/planpr.go:PlanRides, internal/merge/planpr.go:planHead, internal/merge/planpr.go:planDraftEpics, internal/merge/planpr_test.go:TestPlanRides, internal/merge/prhld.go:Find PlanRides call, scripts/test-map.tsv:internal/merge/prhld row]
estimate_lines: 130
easy: false
---

# PlanRides says why a plan PR rides no HLD

Carve-out story, the first half of grants-find-reasons, split off at the lead's round-2 ruling (past ~300 lines). It changes internal/merge, a protected package (AGENTS.md:370). The user's go of 2026-12-13 covers it: 'You: your go of 2026-12-13 covers the story that changes internal/merge/prhld.go' (board/epics/hold-reasons.md:53). The plan's board PR lists it under the carve-out (HLD:474), quotes that go, and writes it status: ready, not later. New file internal/merge/held.go: Held, internal/merge's own type for why a PR is under no HLD. It is a struct with an unexported text and a String method, not a string, so a Held never goes where the HLD path goes without a call the compiler sees; the zero Held is no reason. PlanRides (internal/merge/planpr.go:148) gives a Held beside its bool, set exactly when it gives false with a nil error, naming the cause: the PR's head lacks a board file the PR changes, naming it (:149-155); the head's copy of the HLD has not exactly one `planned: YYYY-MM-DD` line (planHead, :179); the HLD is not due a plan, as it is planned already or an epic names it (HLDDue, :182); the head changes the HLD above its last ## Epics (:189-191); the head adds more than links to its epics under ## Epics (EpicLinks, :193); an epic the PR adds is not a draft at the head and the HLD does not grant epics, naming the epic (planDraftEpics, :169). Each reason is a clause worded so `held: <reason>` reads as a sentence, with the PR as its subject or the file named. Find (internal/merge/prhld.go:167) drops the Held for now; grants-find-reasons passes it up. Only Find calls PlanRides outside tests. Add the test-map row `internal/merge/prhld*.go internal/merge/planpr*.go internal/merge/held*.go`, mapping to tests/grants_test.sh, tests/grant_pinned_head_test.sh and tests/merge_rules_test.sh plus the shared tail the protected row carries (scripts/test-map.tsv:126), placed before the internal/merge/** catch-all (:175), which selects only the ci_gate tests. No output changes, so no allow entry and no docs.

**Done when:**
- (1) internal/merge/planpr_test.go: TestPlanRides' false cases each give a Held naming their cause: a deleted board file (named), no single planned: date line, an HLD not due a plan, a change above ## Epics, more than epic links under it, and a non-draft epic with no epics grant (named). Each goes red with that cause's reason dropped, proved on a worktree copy without .git; the PR quotes the FAIL lines.
- (2) A head that rides gives a zero Held, and each error case (Grants', HLDDue's) gives a zero Held beside its error.
- (3) Held is a struct, so `var _ string = merge.Held{}` does not build; the PR says so.
- (4) The new test-map row sits before the catch-all, and `scripts/select-tests.sh --run` on the branch runs tests/grants_test.sh.
- (5) `tests/diff_run.sh --base` shows no difference with no allow entry, and `go test ./internal/layers/` passes: internal/merge imports nothing new.
