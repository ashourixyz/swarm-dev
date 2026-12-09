---
kind: docs
status: ready
touches: [docs/port/exit-codes.tsv]
estimate_lines: 20
easy: true
---

# exit-codes.tsv: the gh shim pass-through row and symbol names

From the v0.32.0 retro (#1033). docs/port/exit-codes.tsv has no row for the gh shim passing a nonzero gh code through (bin/gh-shim/gh, pinned by tests/gh_calls_test.sh). Its named-code rows (wait 3, 4, 5 and _step-up 4) omit the symbol names the code uses. Add the row and the names.

**Re-check first (lead, 2026-12-09):** this story was filed on 2026-11-23, and the Go port has moved since. Before changing anything, confirm on origin/main that the gap it names still exists. If it no longer does, say so in a PR that deletes this story, quoting the code or test that closes it.

**In Go (lead, 2026-12-09):** new logic lands in Go, as a binary entry under `cmd/swarm/` with its marker in `bin/ported/` and its rules in a package under `internal/`; the bash or Python it replaces keeps only the call. A fix to code the port has not reached yet may stay small and in place only when its PR names the port story or epic that picks it up, as AGENTS.md says.

**Done when:**
- exit-codes.tsv has a row for the shim's pass-through and a symbol name on each named-code row, and each name exists in bin/.
- tests/doc_check_test.sh passes.
