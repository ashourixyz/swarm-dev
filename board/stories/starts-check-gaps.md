---
kind: code
status: ready
touches: [internal/layers/starts_test.go:startFindings, internal/layers/walk_test.go]
estimate_lines: 80
easy: true
---

# Close two gaps in the Go process-start check

From the v0.32.0 retro (#1165). The starts check (internal/layers/starts_test.go `startFindings`) misses a conversion from a local type, `exec.Cmd(rawCmd{...})`, and an `exec.Cmd` literal with its type elided, `[]exec.Cmd{{Path: "gh"}}`. Record both in the walk and report them as starts.

**Re-check first (lead, 2026-12-09):** this story was filed on 2026-11-23, and the Go port has moved since. Before changing anything, confirm on origin/main that the gap it names still exists. If it no longer does, say so in a PR that deletes this story, quoting the code or test that closes it.

**In Go (lead, 2026-12-09):** new logic lands in Go, as a binary entry under `cmd/swarm/` with its marker in `bin/ported/` and its rules in a package under `internal/`; the bash or Python it replaces keeps only the call. A fix to code the port has not reached yet may stay small and in place only when its PR names the port story or epic that picks it up, as AGENTS.md says.

**Done when:**
- A fixture with each form fails the check, and passes once the form is removed.
- `go test ./internal/layers/` passes on main's tree.
