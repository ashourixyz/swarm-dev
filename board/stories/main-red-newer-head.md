---
kind: code
status: ready
fix: true
loop: true
depends_on: []
touches: [internal/prqueue/mainred.go:pending head, cmd/swarm/lead_bases.go:pending head, docs/reference-lead.md:main-red]
estimate_lines: 150
---

# Do not send the lead to fix main by hand while the fix's own run is still going

On 2026-12-30, at 05:57 and 06:52, each time minutes after a fix-main PR merged, `swarm.sh wait --lead` said `main-red: <old sha> ... exit: fix main by hand, as no fix-main story covers it yet`. The base's head was already the fix, with its checks still running, and there was nothing to do by hand.

**Scope:** when the base's head is newer than the red commit and its required checks are still running, the lead queue gives no line whose exit is to fix the base by hand. If those checks fail, the new head gets its own `main-red:` line as now. If they pass, the red clears as now. Merges stay refused meanwhile, as now.

**Done when:** a test covers the red commit with a newer head pending (no by-hand line), failed (a line for the new head) and green (cleared), and goes red without the change. A red head with no newer commit still gets its line.
