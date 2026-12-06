---
kind: docs
status: ready
fix: true
touches: [AGENTS.md:Working on this repository]
estimate_lines: 30
easy: true
---

# AGENTS.md says new commands and new logic go in Go

The user decided on 2026-12-06 that, while the port to Go runs, new commands and new logic land in Go and not in more bash or Python, so the port does not grow and new work does not clash with port stories rewriting the same bash.

Add to AGENTS.md § Working on this repository, as its own list item, one sentence per line:
- A new command is a binary entry (its own file under cmd/swarm/ and a marker in bin/ported/), with its rules in a rules package under internal/.
- New logic in an area the port already has in Go goes in that Go package.
- A fix to bash or Python not yet ported stays small and in place, and its PR says which port story or epic picks it up.

**Done when:**
- AGENTS.md carries the three lines, and tests/doc_check_test.sh passes.
