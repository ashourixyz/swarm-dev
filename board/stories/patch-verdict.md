---
kind: code
status: ready
epic: stages-and-releases
touches: [internal/next/patch_verdict.go, internal/next/patch_verdict_test.go]
estimate_lines: 160
easy: false
---

# One rule decides when next names a patch: a loop fix, a finished port group, or a full batch

Needs no story. A pure rule in internal/next/patch_verdict.go, called by nothing yet (patch-hold wires it in). Its input: the changes since the tag, each a loop fix, a port story of group <n>, or another fix (the type patch-kinds fills); the open groups, each group with the slugs of the epics on the board that carry it; the batch size, 1 or more; the tag. In order: any loop fix names the patch; else a group with a merged change and no epic left names it; else at least <batch> other fixes name it; else no patch. A held patch gives one line per reason: `release-held: port group <n> has open epics: <slugs>, so its patch waits` for each unfinished group with a merged change, and `release-held: <k> of <N> fixes since <tag>, none loop: true: the patch waits (patch_batch)` when there are from 1 to N-1 other fixes. No line starts `release `, so lead-stop lets the turn end (internal/leadstop/verdict.go:38-47). With batch 1 and no port of a group, the answer is main's: every fix names the patch at once. A patch that a loop fix or a full batch names carries every port merged so far.

**Done when:**
- Go table tests, batch 3: one loop fix names the patch; two other fixes name none and the line says `2 of 3`; three name it. Batch 1: two fixes name it, as main does.
- Only group-1 ports with a group-1 epic open: no patch, and the line names group 1 and the epic. The group's last epic gone: named. Group-1 ports beside one other fix at batch 1: named.
- The combinations: batch 3 with no group and one loop fix: named; the last group closing beside one other fix at batch 3: named; an unfinished group beside a loop fix: named.
- No held line starts `release `, checked in every case. Each case is shown red by breaking its rule; FAIL lines in the PR body.
