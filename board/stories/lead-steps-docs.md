---
kind: docs
status: ready
fix: true
touches: [docs/lead-by-hand.md:required check, docs/lead-by-hand.md:prerelease, docs/running.md:rollback]
estimate_lines: 120
easy: false
---

# docs/lead-by-hand.md covers a new required check, switching machines to prerelease and back, and rolling back a prerelease

Three lead steps have only issues: a newly required check leaves older open PRs with no run of it (https://github.com/ashourixyz/swarm-dev/issues/1176), switching a machine to the prerelease and back at a stage's end (https://github.com/ashourixyz/swarm-dev/issues/1153), and rolling back a prerelease (https://github.com/ashourixyz/swarm-dev/issues/1116). Filed for v0.39.0 on 2026-12-06, at the user's request.

Write each as a short numbered step list in docs/lead-by-hand.md (and docs/running.md for the rollback), with the exact commands, each one alone in its own code block. Run the humanizer skill over the prose.



**Done when:**
- Each of the three has its steps and commands in the docs, and tests/doc_check_test.sh passes.
- The PR says the humanizer pass was run.
