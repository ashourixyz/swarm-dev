---
kind: code
status: ready
epic: reliability
fix: true
touches: [bin/lib/lifecycle.sh:upgrade_merging, bin/lib/lifecycle.sh:upgrade_round, bin/lib/lifecycle.sh:upgrade_end, tests/upgrade_merge_hold_test.sh, tests/upgrade_backlog_test.sh:merge hold cases, scripts/test-map.tsv:upgrade_merge_hold row, docs/reference-merging.md:§ Merging Moving a running epic merge hold lines]
estimate_lines: 200
easy: false
---

# upgrade waits while a merge started from an agent's own pane runs, conductors included

Most of goal 25 shipped in https://github.com/ashourixyz/swarm-dev/pull/2020 (v0.47.0): upgrade_round holds an idle review agent while a live merge claim names a PR in its story's prs: (bin/lib/lifecycle.sh:5186-5189, :5625-5645). Two gaps are left. (1) Conductors are never checked: upgrade_ask marks an idle conductor ready and upgrade_conductor restarts it (:5656, :5731), which ends a background `swarm.sh merge --board` of its Finish PR (conductor_busy, :612). (2) A story can be in review with no prs: line yet (bin/lib/board.sh:2288-2290), so the prs: lookup misses its merge. Fix both with one rule: an idle agent of any role waits while a live claim under .swarm/merge-waiters/ was made from its own pane. A claim holds `<pid> <start> <command>`, written by the binary's _merge-waiter (bin/lib/merge.sh:1517-1536). Match the claim's pid to the pane exactly: the pid, or a parent of it up the ps chain, is a process that herdr pane process-info lists for that pane (the read _test-running uses, bin/lib/agents.sh:1509-1515). Never match by an agent name or a prefix (rules.md: exact records). Add no gh read per round (HLD:180). upgrade_end leaves such an agent on its merge's line, as it leaves review agents today (:5405). Prove it on the real merge path, not only with a hand-written claim: tests/merge_fixture.sh runs a real `swarm.sh merge` with gh and herdr stubbed, and a merge held on merge's lock (as tests/merge_waiter_test.sh's hold does) makes its claim through _merge-waiter and lets it go at its end. Put those cases in a new tests/upgrade_merge_hold_test.sh on merge_fixture.sh, and keep tests/upgrade_backlog_test.sh's stand-in cases green. This is the loop-breaking exception (AGENTS.md:355-359, HLD:230-231, HLD:248): a small fix in place in bash, though _upgrade-round is Go. The PR names upg-hold-go (port-upgrade), which ports it. A merge can wait up to 2 hours (internal/merge/waiter_ends.go:27), and so can the upgrade (UPGRADE_WAIT_MS, :4635).

**Done when:**
- tests/upgrade_merge_hold_test.sh: a real `swarm.sh merge --board <url>` that waits on merge's lock, started under a stand-in conductor's pane (herdr's stub lists the merge's shell among that pane's processes), holds a live claim; an upgrade round does not restart the idle conductor and sends no key to its pane while the merge runs.
- Once the lock frees, that merge exits with the same code, stdout and events.tsv merge line as the same merge run with no upgrade, its claim file is gone, and a later round moves the conductor.
- With SWARM_UPGRADE_WAIT_MS shorter than the merge's wait, the conductor is left on `<name>: left on <old>: its swarm.sh merge of <PR URL> still ran at the end of the wait`, and no key reaches its pane.
- An idle review agent whose story file and state hold no prs: line, with a real merge's claim made from its pane, is held the same way.
- A real merge's claim made from another pane holds neither agent, and a claim whose pid has died holds nothing (tests/upgrade_backlog_test.sh's dead-claim case stays green).
- docs/reference-merging.md's upgrade lines say that a conductor, and any agent, waits while a merge started from its pane runs.
- Each new check goes red when the pane match is removed, proved on a copy of the worktree without .git.
- The PR body names upg-hold-go as the port story that picks the fix up.
