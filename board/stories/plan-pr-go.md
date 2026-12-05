---
kind: code
status: blocked
epic: port-board-readers
risk: high
port: true
depends_on: [board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines]
needs: board-store and the helper epics (helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines): this epic is planned ahead of them, so every story waits until they land
touches: [internal/merge/planpr.go, internal/merge/planpr_test.go]
estimate_lines: 260
easy: false
---

# The plan-PR rules that decide whether a board PR rides its HLD are Go in internal/merge

Listed for the user: a rule of merge in the protected package. A package with no caller yet. Add internal/merge/planpr.go: plan_hld, plan_head, draft_epics and planned_lines (bin/lib/board.sh:2454-2540), rule for rule. internal/merge may import only iface, clock and the other protected packages, so the HLD readers it needs come in through an interface it defines (HLDLookups: Grants, HLDDue, HLDTop, HLDLines, EpicLinks, EpicsLast, front-matter values), which grants-port wires to internal/hld. Files come through iface.Store. Tests use a fake of that interface, and cover each rule: plan_hld's one HLD and its board files; plan_head's HLD text above ## Epics unchanged, one exact planned: line, hld_due is plan; draft_epics with and without the epics grant; the plan PR that deletes its HLD or an epic. pr-hld-go and grants-port reuse it. Unexported package-level names start with plan: other stories add files to internal/merge at the same time.

**Done when:**
- `go test ./internal/merge/` passes with a case per rule above. The PR body has a FAIL from a worktree copy for each of: plan_head skipping the ## Epics text check, accepting two planned: lines, skipping the hld_due check, and draft_epics passing without the epics grant.
