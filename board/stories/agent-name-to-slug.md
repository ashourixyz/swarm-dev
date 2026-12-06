---
kind: code
status: ready
fix: true
touches: [internal/review/names.go, internal/review/names_test.go, cmd/swarm/names.go, bin/ported/_name-slug, bin/lib/agents.sh:name_to_slug, tests/agent_names_test.sh]
estimate_lines: 120
easy: false
---

# A conductor's name cut at 32 characters still matches its epic

Agent names are cut at 32 characters (bin/lib/agents.sh:665), so the conductor of epic `claude-security-everywhere` runs as `conduct-claude-security-everywhe`. Anything that compares conductor names with epic slugs then thinks that epic has no conductor. A user of another swarm reported this on 2026-12-06. The user asked to ship it in the next release.

Add one helper that maps an agent name back to its epic or story slug, matching a cut name to the one slug it is a prefix of. Make every place that compares a conductor's or agent's name with a slug use it (`next`, `status`, `wait --lead`, `conduct`'s already-running check). Two slugs sharing the first 32 characters already fail at start (name_clash), so the match is unique.

**Lands in Go** (the user's rule, 2026-12-06: new commands and new logic go in Go). The match from a cut name to its slug is a Go function (internal/review or a new rules package, the builder's choice, said in the PR) with its test, run by bash through a `_name-slug` binary entry. bin/lib/agents.sh's name_to_slug only calls it, so the bash callers that compare names change one line each.

**Done when:**
- The logic is in Go and passes `go test ./...` and the layer checks (`go test ./internal/layers/`); bash adds no logic, only the dispatch, through its bin/ported marker.
- With an epic slug over 32 characters and its conductor running under the cut name, `next` and `status` see the conductor and start no second one. This is in tests/agent_names_test.sh.
- A short name still matches as today.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
