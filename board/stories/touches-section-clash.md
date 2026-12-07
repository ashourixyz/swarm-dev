---
kind: code
status: ready
fix: true
touches: [internal/touchesrows/clash.go:parts, internal/touchesrows/clash_test.go:sections, docs/reference-building.md:clashes]
estimate_lines: 120
easy: false
---

# Two stories that change different sections of one ordinary file no longer clash on a shared first word

Two stories clash when their touches name the same file and the same first word of a part, so `docs/reference-merging.md:merge queue` and `docs/reference-merging.md:merge base` clash though they change different sections. A user of another swarm keeps a note to work round it. Filed for v0.39.0 on 2026-12-06, at the user's request.

Compare the whole part name after the leading word rules (§, #, the, a, an), not only its first word, so two different named sections build together. A bare file still clashes with every part of it.

It lands in Go where the code it changes is ported or being ported (AGENTS.md's Go-first rule); a fix to bash not yet ported stays small and says which port story picks it up.

**Done when:**
- Stories touching `f.md:merge queue` and `f.md:merge base` do not clash; `f.md:merge` and `f.md:merge` do; a bare `f.md` clashes with both. This is in internal/touchesrows/clash_test.go.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
