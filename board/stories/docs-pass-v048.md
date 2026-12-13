---
kind: docs
status: blocked
epic: stages-and-releases
depends_on: [hold-reasons, lead-loop, newest-lead, gh-budget, reliability, fixture-tag-run, missing-command-skip, patch-hold, stable-command]
needs: hold-reasons, lead-loop, newest-lead, gh-budget, reliability: what each epic adds, once it has left the board. fixture-tag-run, missing-command-skip, patch-hold, stable-command: what this epic adds.
touches: [AGENTS.md:§ Before you start, AGENTS.md:§ Rules you must not break, AGENTS.md:§ Levers, AGENTS.md:§ Commands, AGENTS.md:§ When something goes wrong, AGENTS.md:§ Working on this repository - the diff-run paragraph, README.md:§ Getting started, README.md:the stops section, README.md:§ Cost and safety, README.md:§ Levers, README.md:§ Updating, commands/swarm.md:the release arm - the port patch runs]
estimate_lines: 150
easy: false
---

# README.md and AGENTS.md are checked against everything v0.48 adds, and trimmed

Needs hold-reasons, lead-loop, newest-lead, gh-budget and reliability: each epic's commands, settings and rules, once it has left the board (epic Constraints:49). Needs fixture-tag-run, missing-command-skip, patch-hold and stable-command: this epic's CI rule, skipped line, setting and fields, and command. One pass before the v0.48.0 bump (HLD § 7). Build the checklist from `git diff v0.47.3 -- bin/settings` and from the diff of bin/swarm.sh's usage block. Each setting is one file, so every added key and changed default shows. Add each rule AGENTS.md changed since v0.47.3. Check each item against README.md and AGENTS.md, and fix what is missing or false. Cite each wait --lead line by its docs/reference-lead.md entry, never a copy. Trim what is out of date. Leave AGENTS.md's Go layers list alone, which port stories append to (epic Constraints:48). merge --release's docs gate proves nothing here: it passes once any doc has changed (bin/lib/merge.sh:4296-4304). Also write the rule for each port patch, from HLD:507-509, into commands/swarm.md's release arm and AGENTS.md § The lead: before each port patch's bump the lead dispatches diff-run.yml with from = the tag prerelease is on and speed.yml with base = that tag, once each, and reads both; after the patch it watches the first merges on the prerelease before it cuts the next. Run the humanizer pass over the changed prose. Once this epic has left the board, next names `retro v0.48.0`, and the retro arm opens retro-v0-48-0 (commands/swarm.md:774-784). **You:** go through that retro with the lead.

**Done when:**
- The PR body lists every command, flag, setting, changed default and changed rule since v0.47.3. Each has the README.md or AGENTS.md line that states it, or the edit that adds it, and the body quotes the two diffs the list came from.
- It lists each trimmed line and why, and quotes a diff of AGENTS.md's Go layers list that removes no line.
- commands/swarm.md's release arm and AGENTS.md § The lead state the port patch runs; the PR quotes both.
- doc_check_test.sh passes, and no line passes 150 words. The PR says the humanizer pass ran.
