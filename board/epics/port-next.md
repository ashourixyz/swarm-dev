---
status: active
hld: 2026-11-18-swarm-dev-v0-32-go-rewrite
depends_on: [foundation-exit, port-release-gates]
---

# `next` is Go, with the start of a conductor for ready work that it makes

Then next-origin-tags and next-starts-gaps land on the Go.

Stage 2 of the [v0.32 Go rewrite HLD](../hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md).

**Done when:** next has its marker, and next_step, next_report, the idle lines and conduct_ready are gone from bash (bin/lib/board.sh:502-1416; bin/lib/merge.sh:1479-1638). `next` prints the same step and lines on every case of tests/next_test.sh and on the differential fixtures. dash, merge and hooks/lead-stop.sh, still bash, get next's step from the binary (`_step`), and merge gets conduct_ready from it. A wait that finds ready work with no conductor still starts one, by running `swarm.sh conduct` as a command. CI's speed fixture shows next no slower than its bash. Then next-origin-tags and next-starts-gaps each hold by their own Done when, as fix: true stories with tests that fail on the old behaviour.

**Out of scope:**
- The release gates' rules (port-release-gates)
- status (port-status). dash is deleted in stage 1 (delete-dash)
- Any new step or line in next

**Constraints:**
- Port rules P1 to P8.
- next_step is called from dash.sh, merge.sh and hooks/lead-stop.sh (through `swarm.sh _step`): contradiction 7.
- next starts conductors itself (conduct_ready, bin/lib/board.sh:1107; bin/lib/merge.sh:1516), and merge calls the same function (bin/lib/merge.sh:1871). start_conductor is bash until port-conduct, so the Go runs `swarm.sh conduct <epic>` as a command, never a copy.
- tests/next_test.sh is 2,068 lines; its inside-reaching parts are rewritten first.
- next runs on every dash frame: it makes no more gh calls than today.
- next-origin-tags changes newest_tag (bin/lib/board.sh:1843), which sits with the release gates: the user merges that PR.
- Port rules P13 and P14.

**Checks before every stage:**
- On a merge conflict in a list file (docs/port/*.tsv, tests/speed_list.txt, tests/nopy_list.txt), keep both sides.
- A comparison test that runs bash or Python the plan deletes records its outputs as Go testdata, or skips once it is gone.

**Planned ahead (2026-12-06):** the user asked to plan this epic before the epics it waits on land. Every story is blocked on them as well as its own dependencies.

**Decided by the lead (2026-12-06), as the plan proposed; the user may overrule any of these:**
- next reads helpers that bash calls across bin/lib, often per story in a loop: is_escalated, reset_at, last_event, story_prs, costs_tag, epic_stories, epic_has_stories, epic_built, worktree_for, repo_dir, conductor_report, hld_pr_open, and the report window (report_start and the rest, which status keeps until port-status). A binary start per call is what the HLD's exception 1 exists to avoid. The plan keeps one Go copy (internal/boardstate, internal/reportwindow) with a test that compares it with the bash copy until the last bash caller is ported, as stage-gate-go already does for stage_of and version_gt. Agree this as a widening of exception 1, or the plan adds a story that turns every bash caller into a batched binary form.
- next-origin-tags: should epicguard's NewestTag move to origin's tags for its other callers too (the epic guard's allowed_stage, retro's default tag)? The plan changes only next's two reads.
- next-origin-tags adds a git ls-remote, a network read, to next, status and the lead-stop hook's `_step`. The plan bounds it by the report's deadline, else 10 s, and keeps the answer for at most 300 s per origin URL and base SHA, never a failed read. On a failed read the story is written to fail closed: no release or stage step, and next names the read on the existing release-held: line, as merge's gate refuses. The other answer is to fall back to local tags (today's step); if the user picks it, done_when (4) changes to that.
- next-starts-gaps needs conduct_ready to run after steps other than wait, since an epic whose stories are all in review gets a gate or done step today. The plan keeps the existing `started:` line and adds no step or line kind, but it changes when an existing line prints. The epic's Out of scope bars 'any new step or line'; say whether this counts.

**Your part:**
- Carve-out (HLD:480-485): two stories are listed: next-origin-tags, since newest_tag sits with the release gates, and the one that swaps merge's own calls to next's step and conduct_ready. You clear them on the board PR.
- Lead: shared step L2 (below): cut patches to the prerelease ref as ports merge, and roll back by the ref if the swarm stalls.
- You merge next-origin-tags' PR (protected release package).

**Areas:**
- internal/ (next)
- internal/release (newest tag)
- bin/lib/board.sh (next_step to dep_holds)
- bin/lib/merge.sh (board_ready to conduct_stop)
- bin/ (marker file)
- board/stories/next-origin-tags.md, next-starts-gaps.md
- tests/
- docs/

**Shared rules cited above:**
- L2: Lead: cut a v0.32.x patch to the prerelease ref as ports merge (HLD:307). If the swarm stalls, revert or fix the port on main, move the ref back and restart the sessions (HLD:433-436). After each patch, and before and after each stable move, the lead checks that stable and prerelease point at their expected tags: the lead and every agent share one gh login, so the ruleset cannot tell an agent's push from the lead's.
- P1: No stage: line. Every story is port: true, fix: true or tests-only. Anything else merged after v0.32.0 makes `next` ask for a minor (bin/lib/board.sh:477), and the freeze forbids it (HLD:345-348).
- P2: The six port steps (HLD:250-262). A tests-only PR first rewrites the inside-reaching tests to drive swarm.sh from outside, passes on the bash, and shows each rewritten check can fail. The port PR then adds the Go, deletes the bash and Python it replaces, adds the command's marker file, repeats the mutation proofs on the Go, corrects every doc line that names a deleted file, and shows a clean differential run against the tree just before.
- P3: One copy of each rule (goal 3). When bash left behind still calls a ported rule, that bash runs the binary for it in the same PR, through a `_` entry.
- P4: The Go takes the same lock files the same way and writes the same file formats (HLD:337-338,447-449). While any bash caller of a lock is left, a test has the bash hold it while the Go waits, and the reverse.
- P5: Rules packages reach herdr, gh, git and files only through the four interfaces, and time through the clock (go-layers). Every gh, herdr and git call keeps its time bound. SWARM_FORBID_PROJECT is refused (bin/swarm.sh:201-211).
- P6: The reviewer reads the deleted bash against the Go, rule by rule, with the inventory as the checklist (HLD:261-262; rules.md:13).
- P7: A folded or deferred item is its own fix: true story after its command's port, with a test that fails on the old behaviour. The stage's differential run names it, with the exact lines it changes, among the fix: true differences (HLD:60-67). Its story file is rewritten: Go touches, epic:, fix: true, and no 'Python rewrite' text (HLD:314-316).
- P8: The file lists shrink with the files: the shellcheck list (Makefile:37; .github/workflows/ci.yml:41; AGENTS.md), py_compile (ci.yml:44), LINT_FILES (Makefile:47) and scripts/test-map.tsv's rows.
- P13: A port's check that it starts no python3, awk, sed, perl or curl covers the ported body. The frame's own starts, such as the awk that checks SWARM_SLEEP_SCALE (bin/swarm.sh:120), are port-frame's, and the full check with a failing python3 on PATH is bash-retired's.
- P14: Any story, in any stage, that changes output on purpose adds its entry to its stage's allow list in its own PR, citing the story and the exact lines. port-checks writes the entries for the stories that merged before the list existed, ship-gates' two at least.
