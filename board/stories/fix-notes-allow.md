---
kind: code
status: ready
fix: true
depends_on: []
touches: [scripts/allow/stage-3/fix-notes-switch.md]
estimate_lines: 40
easy: true
---

# fix-notes-switch's allow entry applies in the stage run from v0.48.3

The v0.48.4 release check, `diff-run.yml` dispatched on main 6e5a89b2 with from=v0.48.3 (https://github.com/ashourixyz/swarm-dev/actions/runs/50615240174), is red on one entry:

`ALLOW-FAIL merge_flaky calls:fg: scripts/allow/stage-3/fix-notes-switch.md:24 (fix-notes-switch) does not apply: its - and ' ' lines are not in the stream as the entries before it leave it`

fix-notes-switch (#2533) wrote that hunk against the stream before fix-reads-switch (#2563) merged. #2563 changed the same `merge_flaky` foreground stream first, so in merge order the hunk's `-` and context lines are no longer there. The same line failed the merge-queue run of 676ac487. The code is right; the entry is stale.

Rewrite that hunk so it applies after the entries before it. Get the expected stream from `tests/diff_run.sh --stage` with `--draft` from v0.48.3, as the error says. Change no other entry and no code. If another entry fails once this one applies, fix it the same way here and name it in the PR.

**Done when:**
- `diff-run.yml` dispatched on the PR's head with from=v0.48.3 passes, with no ALLOW-FAIL line. The PR links the run and quotes its summary line.
- The PR quotes the old and the new hunk, and says which entry before it changed the stream.
