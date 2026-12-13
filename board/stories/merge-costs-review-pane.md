---
kind: code
status: ready
epic: hold-reasons
touches: [tests/merge_costs_setting_test.sh:review pane hand-off, docs/reference-merging.md:§ Merging merge_costs paragraph]
estimate_lines: 220
easy: false
---

# Show merge_costs from a passed review to the merge, and say how to turn it on

A new section in tests/merge_costs_setting_test.sh that walks a passed review's hand-off under merge = agent, as the brief gives it (bin/lib/build.sh:1727-1760). Story s has costs: money and is not yet in review; its PR is a green draft at head H. From review-s's pane (HERDR_ENV, HERDR_PANE_ID, a tab record and a herdr agent list naming review-s, role review in the agents log, as tests/merge_rules_who_test.sh sets panes up): write a pass of H to the findings file the brief names; run `swarm.sh _pr-ready s <PR URL>`, which marks the draft ready since the file passes H and no review-bot thread is open; then `swarm.sh review s --head H <PR URL>`; then `swarm.sh merge --head H <PR URL>`. The gh stub answers each call in the sandbox. tests/review_agent_test.sh and tests/review_handoff_gaps_test.sh run _pr-ready and show the stub it needs. Under merge = agent with merge_costs = on the PR merges once, at H. With it off, merge holds it. Today's case starts at merge, outside herdr (:39, :58-65). Keep helpers local: port-reconcile rewrites this file (docs/port/tests.tsv:113). Docs: one new block at the end of docs/reference-merging.md's merge_costs paragraph (:128-133), saying how to turn it on (`merge_costs = on` in .claude/swarm/config, under merge = agent) and what it gives up (your look at each costs: money PR before it merges and spends). lead-queue-merge-costs shares that touches part, so the two build one after the other. Anchor the block to the paragraph's quoted last sentence, not a line number. README.md:169 and AGENTS.md's merge_costs lever keep their links.

**Done when:**
- (1) tests/merge_costs_setting_test.sh, from review-s's pane, under merge = agent with merge_costs = on: _pr-ready exits 0 and marks the PR ready at H; review puts s in review on H; merge exits 0, runs gh pr merge once with H as its --match-head-commit, and prints `costs: s has costs: money, merged under merge_costs = on`. With merge_costs off, the same steps up to merge pass, and merge is refused with `held: s costs money; the user merges it`, hold=money, and no gh pr merge.
- (2) On a worktree copy without .git, each of these turns (1) red: breaking merge_caller's review-pane branch (bin/lib/merge.sh:318-324); making costs_lifted (bin/lib/board.sh:880-884) always false; and making _pr-ready read the pass as no pass. The PR quotes the FAIL lines.
- (3) tests/doc_check_test.sh passes.
