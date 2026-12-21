---
status: active
group: 4
hld: 2026-11-18-swarm-dev-v0-32-go-rewrite
depends_on: [readers-exit, port-story, reread-port-review-agent]
---

# Reviewing a PR is Go: review-agent with its rounds, --next and --recheck, its brief and the handover

Then fail-line-check and the review-start fix land on the Go.

Stage 3 of the [v0.32 Go rewrite HLD](../hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md).

**Done when:** review-agent has its marker, and review_agent to review_brief are gone (bin/lib/build.sh:751-1850). The review brief is byte-identical on fixtures (`_review-brief`) for round 1, a later round and a stacked PR. On every case of tests/review_agent_test.sh and fallback_reviewer_test.sh rounds are counted, a decline-only round passes and the handover is written the same, with the same event lines. name-clash's fixtures stay green. Then two fix: true stories with tests that fail on the old behaviour: fail-line-check by its own Done when; and the first review-agent start right after a PR opens is not refused because the worktree is one commit ahead.

**Out of scope:**
- story and conduct (port-story, port-conduct)
- codex-review (port-conduct)
- Changing the brief's text, the round cap or the ladder

**Constraints:**
- Port rules P1 to P8.
- The brief is a prompt: it is compared as text. That the review agent never edits the PR's code and merges only through swarm.sh merge is text in it.
- It uses the brief rules port-story ported, which is why it depends on it.
- The deferred review-start item has no story file yet: the plan writes it (3 PRs on 2026-11-18, HLD:326).
- About 1,100 lines: four port stories after one tests-only story.
- Port rules P13 and P14.

**Checks before every stage:**
- On a merge conflict in a list file (docs/port/*.tsv, tests/speed_list.txt, tests/nopy_list.txt), keep both sides.
- A comparison test that runs bash or Python the plan deletes records its outputs as Go testdata, or skips once it is gone.

**Planned ahead (2026-12-06):** the user asked to plan this epic before the epics it waits on land. Every story is blocked on them as well as its own dependencies.

**Re-read (2026-12-21):** the stories were re-read against main at a77cdb52 (reread-port-review-agent). 0 kept, 0 dropped, 20 re-scoped. The plan was written at fe5990cc (#1393 merged as accf24b2). Every bin/lib/build.sh line it cited has moved, about 540 lines up, and each story still ports or tests bash that main runs, so none is dropped. Four changed in lines alone: fail-line-check, merge-frame-fields, recheck-go and review-start-go. What changed since the plan, each now in its story:
- the review bot's gate is Go: bot_review_gate and BOT_POLL_SECONDS left bash for internal/review's BotGate, and every brief now ends with its ThreadsGate (#1980): review-gates-go, review-brief-switch, review-brief-fixtures.
- builder_codex = off is a second way codex is off (#1434), whose Go is internal/brief's rulesCodexOff: review-gates-go, review-brief-head-go, review-brief-green-go, review-brief-tail-go, review-brief-switch.
- codex_loop_gate's risk: high skip stop (review-skip-hold, #2574), a loop fix in place whose comment names review-gates-go as its port, and CLEAN_ROUND (#1415): review-gates-go, review-brief-fixtures, review-brief-switch.
- the brief's input check (#2106) and its run-again paragraph (#1838): review-brief-head-go.
- review_handoff grew from 58 to 96 lines: red runs, `_pr-ready`, the held: refusal, `base merge unchecked:` and the base-merge push line: review-handoff-go.
- review_at_head runs `_unreviewed record` (#1704) and fast-forwards a clean worktree behind a head of merges (issues 2037, 2205): review-next-go, review-agent-go, review-start-ahead, review-command-fixtures.
- review_pass already has two Go copies, internal/watch's (#2367) and internal/stalls' (#1433), and the base readers are Go (port-merge-base): review-pass-go moves watch's copy into internal/review, has both call it, and writes no bridge arms.
- a read-only command is a file of its own, and `_review-pass`, `_review-on-head` and `_review-round` have theirs; close's Go bridges to `_review-pass` and tell's to `_review-round`: review-pass-go, review-rounds-go, review-rounds-outside.
- port-close, port-status and port-next finished, so close_pane and pane_closed (internal/closepanes), stacked_parents (internal/stacked) and note_group and group_conductor (internal/next) are Go, and the three contradictions the plan named are gone: review-agent-go, review-start-go, review-brief-switch, review-shared-rules-go.
- rule-fixtures (#2454) covers the review brief under codex, builder_codex, review_verify, the ladder, demote_kinds and merge = agent: review-brief-fixtures keeps stacked, fix-main, repo: and the space, keeps codex_minutes, and adds risk: high.
- red-scan-switch (#2299) gave restart_test.sh's lifecycle() binary_run's frame, and its :133 check already fails on an empty build_started: review-rounds-outside.
- new bash callers reached from Go: `_lead-reads review-pass` and `_lead-reads conductor` (the lead's StopLines), and wait --lead's review_restart: review-pass-go, review-shared-rules-go, review-agent-go.
- the comment sweeps grew with the Go that now names these functions: review-agent-go's to 33 files, review-brief-switch's to 13 lines; each file is in touches, the tests/ files among them.

The gate's fixes: review-next-go keeps issue 2037's and 2205's line and lists scripts/allow/stage-3/review-next-go.md; review-gates-go picks up review-skip-hold's rule with a Done when line and lists its own entry. review-shared-rules-go gains a Done when line for hold-reasons' held: sentence (bin/lib/build.sh:1011) and one for reliability's `cd <dir>;` line in the fallback reviewer's brief (bin/swarm.sh:1282). No depends_on, status, fix, port, kind or risk line changed.

Carve-out: no changed story touches internal/guard, internal/merge, internal/release, internal/agentenv or hooks/merge-guard.sh, or names env:. review-next-go calls internal/merge's CIGate and never edits it. So none is written `later`, and Your part's "none" stands.

Re-checks in this gate's scope: review-agent-go on port-close. port-close finished (#2550) before this gate readied, and the story now names its Go (internal/closepanes). No other story here waits on an upstream outside this epic: every such depends_on entry has left the board.

**Decided by the lead (2026-12-06), as the plan proposed; the user may overrule any of these:**
- one 4-deep chain, kept on purpose. review-rounds-outside -> review-rounds-go -> review-agent-go -> fail-line-check and review-start-ahead, and the brief pieces -> review-brief-switch -> review-agent-go -> the same two. A 3-deep plan needs review-agent and `_review-brief` cut over in one story, about 370 lines. Cutting them over as two stories at one depth leaves two live copies of the brief, or of its round line, between their merges (P3). And restart_test.sh's tests-only rewrite must land before review-rounds-go (codex), which review-agent-go needs. Agree?
- docs/port/tests.tsv:149 gives tests/review_handoff_gaps_test.sh to port-tell, and port-tell's plan left it. Five of the seven functions its lib harness calls are this epic's. review-gaps-outside rewrites those cases from outside and moves the row here. The story_conductor checks stay on the lib harness: story_conductor stays a bash name, so they test the Go through the frame, and review-shared-rules-go then need not wait for the rewrite (codex's wave-order finding, met by revising the split). mark_review, conduct_brief and review_rule stay there for port-reconcile, port-conduct and port-story. Agree?
- port-close owns close_pane and pane_closed (bin/lib/lifecycle.sh:1939,1975; its Done when deletes :1741-2224) and has no stories. review_start_failed closes a failed pane through them. StartFailed now takes the closer as a function, so only review-agent-go needs port-close's Go. Recommended: add port-close to this epic's depends_on; it waits only on readers-exit and port-agent-starts, which this epic already waits on. The lead then names its story in review-agent-go's needs and depends_on. The other way is a `_close-pane` bash arm through the bridge, which needs your waiver of the Go-first rule.
- stories here wait on stories of port-tell and port-wait-pr, which are not this epic's blockers. review-rounds-outside: tell-arms, red-scan-switch. review-rounds-go: tell-arms, tell-switch, wait-pr-frame-exit. review-pass-go: watch-arms, bridge-deadline, red-scan-switch, rate-backoff-entry, tell-arms, tell-switch. review-next-go: red-scan-reads-go. review-brief-switch: wait-pr-tests-outside. Each story's own depends_on holds them. Add port-tell and port-wait-pr to the epic's depends_on (the review-pass-go skeptic asks for port-wait-pr)?
- review-start-ahead covers only the plain start, which is what the deferred item says. --next and --recheck keep one read: when they refuse, the brief already has the agent wait for the builder and run them again. Widen the fix to all three?

**Your part:**
- Carve-out (HLD:480-485): none. No story here touches the guard, merge or the release gates, or names env:.
- Lead: shared step L2 (below): cut patches to the prerelease ref as ports merge, and roll back by the ref if the swarm stalls.

**Areas:**
- internal/ (review agent, review brief)
- bin/lib/build.sh (review_agent to review_brief)
- bin/ (marker file)
- board/stories/fail-line-check.md, one new story file
- tests/
- docs/reference-building.md

**Shared rules cited above:**
- L2: Lead: cut a v0.32.x patch to the prerelease ref as ports merge (HLD:307). If the swarm stalls, revert or fix the port on main, move the ref back and restart the sessions (HLD:433-436). After each patch, and before and after each stable move, the lead checks that stable and prerelease point at their expected tags: the lead and every agent share one gh login, so the ruleset cannot tell an agent's push from the lead's.
- P1: No stage: line. Every story is port: true, fix: true or tests-only. Anything else merged after v0.32.0 makes `next` ask for a minor (bin/lib/board.sh:477). A fix to code still in bash goes into the PR that ports it, by the rule of board/hld/2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges.md § 2.
- P2: The six port steps (HLD:250-262). A tests-only PR first rewrites the inside-reaching tests to drive swarm.sh from outside, passes on the bash, and shows each rewritten check can fail. The port PR then adds the Go, deletes the bash and Python it replaces, adds the command's marker file, repeats the mutation proofs on the Go, corrects every doc line that names a deleted file, and shows a clean differential run against the tree just before.
- P3: One copy of each rule (goal 3). When bash left behind still calls a ported rule, that bash runs the binary for it in the same PR, through a `_` entry.
- P4: The Go takes the same lock files the same way and writes the same file formats (HLD:337-338,447-449). While any bash caller of a lock is left, a test has the bash hold it while the Go waits, and the reverse.
- P5: Rules packages reach herdr, gh, git and files only through the four interfaces, and time through the clock (go-layers). Every gh, herdr and git call keeps its time bound. SWARM_FORBID_PROJECT is refused (bin/swarm.sh:201-211).
- P6: The reviewer reads the deleted bash against the Go, rule by rule, with the inventory as the checklist (HLD:261-262; rules.md:13).
- P7: A fix to code still in bash goes into the PR that ports that code, with its own test and an allow entry naming each line it changes. The story is fix: true, or port: true with each tests/ file in its touches. In a two-step port, the fix's logic and test go in the `Go that nothing runs` story, and its allow entry in the switch that makes it live. One exception: a bug that breaks the swarm's own loop gets a small fix in place, and its PR names the port story that picks it up. A second exception: a one-sentence change to an agent's brief may land in place. The rule is in board/hld/2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges.md § 2.
- P8: The file lists shrink with the files: the shellcheck list (Makefile:37; .github/workflows/ci.yml:41; AGENTS.md), py_compile (ci.yml:44), LINT_FILES (Makefile:47) and scripts/test-map.tsv's rows.
- P13: A port's check that it starts no python3, awk, sed, perl or curl covers the ported body. The frame's own starts, such as the awk that checks SWARM_SLEEP_SCALE (bin/swarm.sh:120), are port-frame's, and the full check with a failing python3 on PATH is bash-retired's.
- P14: Any story, in any stage, that changes output on purpose adds its entry to its stage's allow list in its own PR, citing the story and the exact lines. port-checks writes the entries for the stories that merged before the list existed, ship-gates' two at least.
