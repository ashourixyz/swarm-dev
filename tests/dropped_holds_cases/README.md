# The dropped-lines holds that ended in the window

This folder pins the dropped-lines holds that ended in the window below, so a fix to the check can be measured against them.
`TestMovedMergeBaseDroppedHolds` in `cmd/swarm/moved_merge_base_test.go` runs each case file here through `dropped-lines --story <slug>`.

## inventory.tsv

One row per dropped-lines hold that ended between 2026-11-13T14:32Z and 2026-12-13T14:32Z, but four.
Those four were on the comparison run's own files (PRs 1042, 1047, 1049 and 1063), and their rows and cases were deleted with it.
That is the 30 days before the telemetry read's `swarm.sh optimise` run on 2026-12-13.
A hold and its end are as optimise's `holdCases` reads them from `.swarm/events.tsv` (`internal/optimise/records.go`).
A story's holds until it merges count as one.
Lines starting with `#` are comments.

- `pr`: the PR, as the story's last review line before the end names it.
- `story`: the story's slug.
- `held_at`: when the first hold of the run was logged.
- `ended_at`: when the run ended: a `swarm.sh merge` ok, or the reconcile that found the story finished by its PR.
- `head_at_hold`: the PR's newest commit, by committer date, at or before `held_at`, from gh's list of the PR's commits.
  It is `-` when every commit gh lists is dated after the hold, as after a force-push.
- `first_file` and `first_line`: the first dropped line the held line names, as events.tsv logged it.
- `disposition`: how the hold ended.
  - `hand-no-commit-after`: a hand merge, and gh lists no commit dated after the hold.
  - `hand-commit-after`: a hand merge, after a commit dated after the hold.
  - `hand-no-last-commit`: a hand merge whose last commit gh could not give. No row has it.
  - `merge-ok`: a `swarm.sh merge` passed the hold.
- `hld`: `36,15` for a hold in both of the v0.48 HLD's counts (the 36 that ended, and the 15 false), `36` for one in the 36 alone.

The notes at the end of the file correct `head_at_hold` where a force-push replaced the head that was held.

## The case files

There is one `<slug>.case` file for each row.
Each is the real PR's commit graph, cut down, built from the head that was held.
It keeps only the files the hold or main's check names.
Each file keeps its changed regions, with 3 lines of context.
In the `hand-no-commit-after` cases it keeps only the regions that main's verdict on the real PR needs, and in the others it keeps them all.
A kept region is cut the same way in every version of the file, so each commit's diff and each merge's conflicts stay as they were.
Every case but one prints exactly the lines main's check prints on the real PR.
`lead-wait-plan-missing-line` keeps 20 lines of context and gives main's exit and first line only.
Main flags short lines there (`else`, `fi`, `done`) by their copies in the whole file, and the cuts tried (3, 20 and 200 lines of context) each flag fewer of them.
Two cases keep one file whole: `gh-limit-handover` (`bin/lib/reports.sh`, for the same short lines) and `port-map-floor` (`board/epics/port-inventory.md`: cut to 3 lines of context, no merge of the case removes its held line `---`).
A case file starts with its fields, one `<key>: <value>` line each:

- `pr`: the PR's URL. The test uses its number.
- `story`: the slug passed as `--story`, which makes `board/stories/<slug>.md` the PR's own story file.
- `held`: the real hold: when, the swarm version that held it, how many lines it named, and its first `<file>: <text>`.
  For the rows that are not `hand-no-commit-after`, the version is the newest tag before the hold whose check, run on the rebuilt PR, prints the held first line, and the count is what that check prints.
- `expect`: main's verdict on the case. `hold` is exit 1, and `pass` is exit 0 with nothing printed.
- `first`: with `expect: hold`, the first `<file>: <text>` main's check prints.
- `dropped`: what the merge dropped, in one of three forms.
  - `nothing: <cause>`: it dropped no line, and the cause says why the check flagged one. Every case here but `retro-incidents-list` has this form.
  - `unverified (<why>)`: a hold whose drop a read of the PR cannot show.
  - `<file>: <text>`, one `dropped:` line for each line the merge dropped, with `expect: hold`.
    The test then builds the case again with those lines added at the end of each file in the head, and wants a pass.
    A case held for some other reason fails there.
    `retro-incidents-list` has this form.
- `events`: the base-merged and base-resolved event lines dropped_lines reads for its skips. Every case has `none`.
- `tip`: the commit main was at when the hold was logged.
- `head`: the PR's head at the hold.
- `merged`: `<second parent> <squash>`: gh's answer to merged_parent for a stacked build's merge of its parent's branch.
  The test serves it from `commits/<second parent>/pulls`.

The commits follow, oldest first:

- `commit: <label> [<parent>...]`: a commit, its first parent first. `m` labels are on main, and `p` labels are the PR's.
- `file: <blob> <path>`: a file in the commit above, with that content.
- `blob: <id> <n>`: a file's content, the `<n>` lines after it.

The test fails a case when:

- its verdict is not its `expect:`;
- a hold's first line is not its `first:`;
- no merge in it removes its `held:` line, as `git show --remerge-diff` gives it;
- it names dropped lines and still does not pass once they are put back.
