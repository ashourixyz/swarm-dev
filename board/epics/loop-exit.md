---
status: active
hld: 2026-11-18-swarm-dev-v0-32-go-rewrite
depends_on: [readers-exit, port-wait-agent, port-wait-pr, port-agent-starts, port-board-pr, port-board-writers, port-release, port-tell, port-story, port-close, port-merge-base, port-reconcile, port-review-agent, port-conduct, port-step-up, port-merge, port-lead-wait, port-upgrade, lead-wait-fixes, port-guard, port-hooks]
---

# Stage 3 ends

The swarm runs on its own Go loop, the user has run it, the stable ref moves to it, and stage 4 can be planned.

Stage 3 of the [v0.32 Go rewrite HLD](../hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md).

**Done when:** All 50 commands have markers, and the five hooks and the gh shim are wrappers. No `_` name is left that only hands a Go command's work to bash. The 15 folded and deferred items in this plan have merged, each after its command's port. The exit story records the differential run against the tag scripts/stage-from.txt holds with each difference named (the fix: true stories', and the allow lists of stages 1 to 3), CI's wall time and process starts per command, and the three counts. On the lead's machine the swarm has built, reviewed and merged one whole story with every loop command in Go. The user has run it on both Macs, agreed stage 3's allow list and said go. The stable ref is on the stage's last v0.32.x, and the second Mac, back on swarm-dev@swarm-dev, updated to it and ran a story. Until the exit story and this epic had left the board, `swarm.sh next` offered no stage 4 epic for planning; after, it does.

**Out of scope:**
- Fixing what the exit finds: each is a new fix: true story
- Moving the frame and removing the last bash (port-frame, bash-retired)

**Constraints:**
- No stage: line.
- Exit rules X1 to X4 (shared_constraints.exit).
- The loop's ports ship with no retro, so this exit is the user's look before other machines get them (HLD:437-438).
- Rollback is the ref moved back and the sessions restarted, which rolls the hooks back too (HLD:198-199).

**Checks before every stage:**
- On a merge conflict in a list file (docs/port/*.tsv, tests/speed_list.txt, tests/nopy_list.txt), keep both sides.
- A comparison test that runs bash or Python the plan deletes records its outputs as Go testdata, or skips once it is gone.

**Planned ahead (2026-12-06):** the user asked to plan this epic before the epics it waits on land. Every story is blocked on them as well as its own dependencies.

**Decided by the lead (2026-12-07), as the plan proposed; the user may overrule any of these:**
- the epic's 'No `_` name is left that only hands a Go command's work to bash' fails as the board stands, on seven bridge arms that no board story marks or removes. They are `_api-stopped` and `_record-incident` (tell-arms, port-tell), `_conductor-report` and `_report-collected` (close-arms, port-close), `_lead-reads` (prq-arms, port-lead-queue-prs, with lqa-arms' kinds), `_next-reads` (next-arms, port-next, with status-read-kinds' kinds) and `_lead-starts`' sleep-exit kind (lqa-starts, port-lead-queue-agents). Go entries start each of them: check-wire, close-keep-go, close-agent-wire, tell-deliver-go, close-idle-go, close-idle-wire, step-up-note-wire, cmd/swarm/lead_reads.go, cmd/swarm/lead_starts.go, and next's and status's entries. report-deadline-outside and status-switch keep the bash `_next-reads` and `_lead-reads` run, and lw-switch deletes only `_lead-starts`' review-restart kind. Decide once. Recommended: file their ports now, each on the open epic that ports the bash the arm runs, so this exit waits for them. Otherwise step 5 files them at the exit, which holds the stable move until they merge. Done when (4) holds the exit on each either way, unless your go waives it by name.
- which story is the trial ('the swarm has built, reviewed and merged one whole story with every loop command in Go')? Once every stage-3 epic has left the board, no stage-3 story is left to build. Stage-4 stories are blocked on this epic, and the freeze lets main take only port, test-rewrite, fix: true and fix-main work (board/hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md:347-354). Recommended: a story step 5 files counts; if step 5 files none, you name one fix: true story at step 3. Its merge makes a release due, so step 4 reads the figures on the tag after it.
- 'the stage's last v0.32.x' is stale. .claude-plugin/plugin.json is at 0.38.0, and stable and prerelease are both on e71b6e28, which is v0.38.0. The story names the tag the lead cuts at the exit and checks the gate that release passed. Agree this reading.
- the epic's last Done when line ('until the exit story and this epic had left the board, next offered no stage 4 epic for planning; after, it does') may not be checkable as written. dep_holds holds a stage-4 epic's planning while loop-exit is open (bin/lib/board.sh:1427-1440), so the 'until' half holds. But port-frame and retire-exit are being planned ahead now (.swarm/port-frame/survey.json, .swarm/retire-exit/lead.json.partial). If every stage-4 epic has stories before loop-exit leaves, next offers no plan step after it either. The story checks next before its finish PR. The 'after' half happens once this story has left the board, so it is step 12's check on loop-exit's finish PR, not this story's Done when: unblock's ready: lines and next naming stage-4 work. Agree this reading.
- the HLD allows only the differences the fix: true stories made and the stage's allow entries (board/hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md:63-68), and no command slower than its bash (board/hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md:80). At stage 1 your go accepted 2 fixtures marked not explained and 2 stale allow entries. This story holds the exit on each such item unless the go waives it by name (step 5). It never takes a waiver for a run that did not run in full (an error, a timeout, a broken fixture, a BUILD-FAIL or red row, no process starts counted, another commit): the lead runs it again, since such a run has no figures to agree.
- at stage 1 you waived the second-Mac trial in your go. This epic's Done when needs it, so this story writes it in full. Stage 3 moves the guard and the hooks to the binary, so each trial also restarts the sessions and records the plugin's version and a guard refusal whose version= is the tag (board/hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md:453). Skipping it would change the epic's Done when.

**Your part:**
- Lead: record the differential run, the speed figures and the three counts in the exit story.
- You switch the second Mac to swarm-dev@swarm-dev-pre for the trial, uninstalling swarm-dev@swarm-dev (HLD:70-73).
- You run the version on both Macs, read the figures, agree stage 3's allow list, and say go: the story's You: step.
- Lead: move the stable ref after your go.
- You switch the second Mac back to swarm-dev@swarm-dev, uninstalling swarm-dev@swarm-dev-pre, and check that it updates.
- Lead: finish the exit story and then this epic (`swarm.sh finish`, a board PR each). Stage 4 is planned only after both have merged.
- Lead and you: after each update, run `swarm.sh version` once before other work, so the guard has its binary.
- Carve-out (HLD:480-485): none. The one story is kind: lead.

**Areas:**
- board/ (exit story)
- the stable ref
- the second Mac

**Shared rules cited above:**
- X1: One kind: lead story, with no PR and no after: line (HLD:352,359-360). The lead's steps around the user's go are steps of that story, or `next`'s own (the retro, the release), never stories of their own. The lead quotes the user's go, with its date, in the PR that finishes the story.
- X4: The order at an exit. (1) Every other epic of the stage has left the board, so no PR of the stage is still open. (2) The lead cuts the stage's last v0.32.x and reads the figures on that tag, then records them in the story. (3) The second Mac switches to swarm-dev@swarm-dev-pre: add `<repo>#pre-marketplace` if it is not there, install swarm-dev@swarm-dev-pre, uninstall swarm-dev@swarm-dev, restart its sessions. (4) The user runs the version on both Macs, agrees the stage's allow list and says go. (5) The second Mac switches back right after the go, before stable moves: install swarm-dev@swarm-dev, uninstall swarm-dev@swarm-dev-pre, restart its sessions. That installs the old stable. (6) The lead moves stable to the tag of step 2 and checks that stable and prerelease point where they should. (7) The second Mac updates with no other step, which checks that stable updates work. (8) The lead finishes the story and the epic. If the update on stable fails, the exit stays open and the fix is a fix: true story.
