---
kind: docs
status: ready
fix: true
touches: [AGENTS.md:Levers, README.md:Levers]
estimate_lines: 120
easy: true
---

# AGENTS.md and README.md list the levers a user can pull to tune the swarm

The user asked on 2026-12-06 for one place that lists what they can change to make the swarm faster, cheaper or safer on their repo. Today the levers are spread over docs/method.md's settings table (31 settings), docs/reference-models.md and the lead's own know-how from running this repo. Examples are `codex = off` where a review bot already reviews, `merge = agent`, `merge_protected`, `merge_costs`, `plan_parallel`, `sonnet_share`, `escalate_ladder`, `stall_minutes`, `queue_minutes`, the `~/.swarm/test-cap` file and the merge queue.

Add a short **Levers** section to AGENTS.md, for agents, and to README.md, for people. Group each lever by what it trades:
- **Speed:** `plan_parallel`, `queue_minutes`, the merge queue, the test cap, `stall_minutes`.
- **Cost:** `codex`, `sonnet_share`, the model policy per role (`swarm.sh policy <role>`), `escalate_ladder`.
- **Control:** `merge`, HLD `grants:`, `merge_protected`, `merge_costs`, `lead_stop`, `lead_epics`.

Give each lever one line: what it changes, what it costs, and where its full entry is (a link to its docs/method.md row or reference section). Copy no rule text: link to it, so the section cannot drift from the code. Name only settings that `swarm.sh config` knows today. tests/doc_check_test.sh fails a name swarm.sh does not have. Follow AGENTS.md's docs rules: one sentence per line, each lever its own list item, no table rows that later PRs would lengthen.

Run the humanizer skill over the README.md part.

**Done when:**
- AGENTS.md and README.md each have the section, grouped as above, and every lever links to its full entry.
- tests/doc_check_test.sh passes, so every setting named exists.
- The PR says the humanizer pass was run on README.md.
