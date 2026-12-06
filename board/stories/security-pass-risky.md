---
kind: code
status: ready
touches: [commands/plan-epic.md:skeptic, bin/lib/build.sh:codex review, docs/reference-building.md:security pass, tests/codex_test.sh:security brief]
estimate_lines: 200
easy: false
---

# Stories that touch identity or secrets get a security pass

The swarm's codex review is general, with no security checklist. A user of another swarm ran a separate security review by hand on every identity and secrets PR. A user of another swarm reported this on 2026-12-06. The user asked to ship it in the next release.

For a story that is `risk: high`, or whose `touches` or scope names credentials, tokens, secrets, auth, identity or permissions, add a security checklist to its codex review brief: secret handling and logging, auth and permission checks, injection and input validation, least privilege, and what fails open. Findings use kinds named for the checklist, so `flow reviewers` counts them apart. The plan's skeptic brief for such a story asks the same questions of the plan.

**Done when:**
- A story whose touches name a credentials file gets the checklist in its codex brief, and a plain story does not, in a stand-in test of the brief. This is in tests/codex_test.sh.
- docs/reference-building.md describes when the pass runs and its kinds.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
