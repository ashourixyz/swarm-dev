---
status: active
hld: 2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges
stage: v0.48.0
depends_on: []
---

# Stage runs judged on what a user sees, batched patches, swarm.sh stable

## Goal

HLD goals 13 to 17. A PR that adds a fixture runs it against the stage's `from` tag. A stage exit holds on what a user or the budget would see, and not on a call that only moved to another process. Patches go out at once only for a loop fix, and the ports go out in four. `swarm.sh stable <tag>` checks a tag and prints the three commands. README.md and AGENTS.md are brought in line before the v0.48.0 bump.

## Done when

**Done when:**
- One source names the stage's `from` tag, the tag stable is on. The PR run and the hand dispatch both read it. stage3-exit step 4 and loop-exit's Done when name the same tag for diff-run and for speed.
- A PR that adds or edits an `fx_` fixture gets it run against that tag in CI. The run applies every allow entry merged since the tag plus the head's own, and the exit's moved-call rule. Two tests: a merged story's entry covers a new fixture and the run is green; with no entry it is red. A fixture whose command the tag lacks is named on a `skipped:` line, and a test pins it.
- The PR that lands the tag run also runs every fixture added since the tag against it, once, and quotes the result. It merges before any port group's first build.
- The stage run passes a moved call as the story defines it on what the run records: a background step's calls on one side that appear, in order and unbroken, on the foreground path on the other. Each pass is named on a `moved:` line. It fails on a split run, any other reorder, a new or dropped call, and a change in stdout, stderr, exit code or files written.
- `--base` still fails on a moved call with no allow entry.
- board/stories/stage3-exit.md states the same hold rule.
- `swarm.sh stable <tag>` exits non-zero and names what is missing for a tag with no assets, no attestation, or prerelease elsewhere. On a good tag it prints the three commands. Run after, it exits non-zero unless stable and prerelease are both on the tag and the `locked` ruleset reads active. Its gh and git calls hold no ruleset change and no push. stage3-exit steps 9 and 10, release-by-hand-doc and docs/lead-by-hand.md name the command.
- With a merged fix that is marked a loop fix, `next` names the patch at once. With only other fixes merged, it names none until the count the plan sets, and the lead's turn can end. One test each.
- With only port stories of an unfinished group merged since the tag, `next` names no patch and the lead's turn can end. When the group's last epic leaves the board, `next` names the patch.
- While a v0.48.0 epic is on the board, `next` prints `release-held: v0.48.0` with its slugs. The plan's board PR quotes the line.
- The docs-pass PR lists what it checked against README.md and AGENTS.md: every command, flag, setting, changed default and changed rule since v0.47.3, from a diff of bin/settings and the usage text. A `wait --lead` line is cited from its reference page, not copied. The PR also lists what it trimmed.

## Out of scope

- `swarm.sh stable` changing a ruleset or pushing a ref.
- A patch after every port or port epic.
- Changing what `merge --release` refuses (internal/release). The batching changes what `next` offers.
- A lasting docs check beside tests/doc_check_test.sh.
- A quarantine for flaky fixtures.

## Constraints

- Stage 3's exit and the dispatch default still say v0.31.2 (board/stories/stage3-exit.md:39, .github/workflows/diff-run.yml:24). Stage 2 ran from the tag stable was on. Only a hand dispatch reads a tag today (.github/workflows/diff-run.yml:142-149).
- `--base` applies only the head's own entry and its stacked parents' (tests/diff_run.sh:27-29, :256-263). `--stage` applies every entry (:22-24, :267). The run places a call by where it starts, never by when (:82-86), so it keeps no position of a step's call among the foreground calls.
- tests/diff_run.sh and tests/diff_allow.py serve the port gate too. A port PR must show no difference beyond its own entry (board/epics/port-merge.md:63).
- Stories that also touch .github/workflows/diff-run.yml: base-fixtures, union-fixtures (port-merge-base), merge-fixtures (port-merge). Stories that also touch tests/diff_run.sh: start-fixtures, tell-fixtures, tell-switch, merge-calls-swap, diff-run-tree-build, hook-fixture-timeout. Each needs a depends_on.
- `next` names a patch as soon as every change since the tag is a fix (internal/next/release.go:136-139). `port: true` passes that test in this repo (internal/release/nonfix_rules.go:188-205). lead-stop blocks the turn on next's step (internal/leadstop/verdict.go:38-41). `stage:` holds only a minor (board/epics/README.md:23). So the plan names how `next` knows a port group, and the order PR sets it.
- No story field marks a loop fix. AGENTS.md:106 names the loop: the conductor, review agent, guard and wait commands. The plan names the marker and how many other fixes make a batch (HLD:358 says several).
- `stage:` holds a minor until its epics leave the board, and a merged story of a staged epic blocks every patch (docs/reference-merging.md:1443-1458). To cut v0.48.0 early (HLD:482) the lead moves the open epics' `stage:` in a board PR.
- If the plan finds `merge --release`'s gate must change too, that story is listed under the carve-out.
- `stable` is a new command: a file under cmd/swarm/, a marker in bin/ported/, a rules package, the usage text and a doc row in one PR (AGENTS.md:352-354, tests/doc_check_test.sh). Its gh calls need a deadline. stage3-exit lists stage 3's markers, so the new one is added there.
- The docs gate passes once any doc has changed since the tag, so it proves nothing about the pass. The trim leaves alone the lines port stories append to AGENTS.md's Go layers list.
- The docs-pass story waits, by story-level depends_on, on stage3-order's AGENTS.md story and on hold-reasons, lead-loop, newest-lead, gh-budget and reliability. The rest of this epic is not held.
- Workflows stay pinned to a commit SHA with read-only permissions, and CI gains no LLM cost (rules.md:29).
- v0.48.0 needs board/retros/v0.48.0.md; the last retro file is v0.47.0.md. The humanizer pass runs over the changed prose. No story PR bumps the version.
- It carries `stage: v0.48.0`.
- About 12 stories, so /plan-epic may split it into child epics (docs/reference-planning.md:181-183). The natural cut is the stage run (goals 13 and 14), which takes effect on merge, and the release work (goals 15 to 17).
- Its plan put its from-tag story, fixture-tag-run, in place of `stages-and-releases` in the six group-1 gates' depends_on (reread-port-wait-pr, reread-port-agent-starts, reread-port-release, reread-port-wait-agent, reread-port-board-writers and reread-port-board-pr). No story of this epic waits on a port story, and a board PR that adds a depends_on here quotes a cycle walk (board/stories/order-board.md, Proofs).

**Areas:** tests/diff_run.sh, tests/diff_allow.py, .github/workflows, scripts, cmd/swarm, bin/ported, internal/next, commands/swarm.md, templates/docs, board/stories, board/epics, AGENTS.md, README.md, docs

**Your part:**

- Lead: run the v0.48.0 retro alone, on the user's go of 2026-12-15 (HLD § User decisions).
- You: the plan's board PR names how many fixes make a batch. Change the number there if you want another.
- You: run the three commands `swarm.sh stable` prints when stable moves, at stage 3's exit. You turn the `locked` ruleset off and on.
- Lead: edit stage3-exit and loop-exit in a board PR: the hold rule, the one `from` tag and the `stable` command.
- Lead: cut v0.48.0 through the release arm. If the swarm's own loop breaks while v0.48.0 builds, cut it early with what has merged (HLD:482).
- Lead: cut patch N once group N, as the order PR re-agrees it, has merged. Before each bump, run the differential and speed runs once from the tag prerelease is on, read them, then watch the first merges before the next patch (HLD:506-508).
