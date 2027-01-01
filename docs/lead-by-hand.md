# What the lead still does by hand

These are the steps a lead still takes by hand as of v0.32.0. Each one is a gap in swarm-dev with an
open issue. Read this list once a session. When one of these symptoms shows, do the step, then log it:

```bash
swarm.sh intervene lead-hand <cause> "<slug or PR>: <what you saw and did>"
```

The cause is one word from the list in `/swarm-dev:swarm` (`flaky-test`, `review-rounds`, `upgrade`
and so on). An unknown one fails and lists them all.

That line feeds the next release's retro. Each release removes the entries it fixes, so the list
should get shorter.

## A merge refused by the permission classifier

**Symptom.** A conductor or a review agent reports that `swarm.sh merge` was refused by auto mode.
**Step.** Run nothing in its place: tell the user the PR and the reason, as the answer is theirs.
**Issue.** [#699](https://github.com/ashourixyz/swarm-dev/issues/699).

## Rolling back the prerelease

**Symptom.** A port released to prerelease stalls the swarm.
**Step.** Follow [Rolling back a prerelease](running.md#rolling-back-a-prerelease).
**Issue.** [#1116](https://github.com/ashourixyz/swarm-dev/issues/1116).

## Moving an agent an upgrade stranded

**Symptom.** `swarm.sh upgrade` names an agent as not started again, with the hint `if pane <pane> shows a shell, claude --resume <session>, run in <folder>, brings the session back`.
**Step.**
1. In that agent's pane, press ctrl+c twice, so no claude runs there.
2. In the folder the hint names, resume the session:

```bash
claude --resume <session>
```

3. If the new version stalls the swarm, roll prerelease back by its ref, as [Rolling back a prerelease](running.md#rolling-back-a-prerelease) says, and restart the sessions.
4. Log it:

```bash
swarm.sh intervene lead-hand upgrade "<agent>: stranded by swarm.sh upgrade; resumed by hand with claude --resume <session>"
```

**Issue.** None filed yet.

## Switching to the prerelease

**Symptom.** A stage's trial starts, and a machine should run what prerelease holds, not stable.
**Step.**
1. Add the prerelease marketplace:

```bash
claude plugin marketplace add https://github.com/ashourixyz/swarm-dev.git#pre-marketplace
```

2. Install the prerelease plugin:

```bash
claude plugin install swarm-dev@swarm-dev-pre
```

3. Uninstall the stable plugin. Both installs enabled at once load the hooks twice:

```bash
claude plugin uninstall swarm-dev@swarm-dev
```

4. Restart every session, then check that each prints prerelease's version:

```bash
swarm.sh version
```

   If the outside check is installed on this machine, install it again now, as its job names the plugin it came from ([The outside check](running.md#the-outside-check)).

5. At the stage's end, once stable has moved, go back. Install stable:

```bash
claude plugin install swarm-dev@swarm-dev
```

6. Uninstall the prerelease plugin:

```bash
claude plugin uninstall swarm-dev@swarm-dev-pre
```

7. Restart every session. `swarm.sh version` then prints stable's version, which also checks that stable updates.
   If the outside check is installed on this machine, install it again now, as its job names the plugin it came from ([The outside check](running.md#the-outside-check)).

**Issue.** [#1153](https://github.com/ashourixyz/swarm-dev/issues/1153).

## Moving stable

**Symptom.** A stage has ended, the user has cleared its exit epic, and `stable` should move to the release `prerelease` is on.
**Step.**
1. Check the tag, which changes nothing:

```bash
swarm.sh stable v<version>
```

2. If it prints misses and exits 1, fix what each names first. Never move `stable` past a miss.
3. If it exits 0, it printed three commands. Run them yourself, in order, one at a time: the first turns the `locked` ruleset off, the second pushes the tag's commit to `stable`, and the third turns the ruleset on again.
   If the push fails, still run the third command, so `stable` is never left unlocked.
4. Once the third command has run, check the move:

```bash
swarm.sh stable --after v<version>
```

   It exits 0 only when `stable` and `prerelease` are on the tag and the `locked` ruleset is active. On exit 1, fix what it names, then run it again.

## Rebasing open PRs when a check becomes required

**Symptom.** A PR branched before a check became required on `main` never gets a run of that check, so it cannot pass. The v0.32.0 retro found #557, an old Dependabot PR, stuck this way behind the three checks added after it was branched.
**Step.**
1. List the open PRs:

```bash
gh pr list --state open
```

2. Compare each branch's base commit with the commit that made the check required. Any branch cut before that commit has no run of the check.
3. For a branch you own, merge `origin/main` into it and push:

```bash
git merge origin/main
```

4. For a Dependabot PR, comment `@dependabot recreate` on it. That rebuilds the branch on current `main`. Never close it: Dependabot then skips that version. (#557 got `@dependabot rebase`, then Dependabot closed it as updatable another way and opened the grouped update #1161.)
5. Each push restarts CI, so the run on the branch now includes the new check.

**Issue.** [#1176](https://github.com/ashourixyz/swarm-dev/issues/1176).

## Combining story PRs into one

**Symptom.** You fold several story PRs into one PR, and close the others.
**Step.**
1. Close each folded PR from the login that will comment, with this comment, exact and case-sensitive:

```text
combined into #<n>
```

2. `<n>` is the number of the PR that holds the work.
3. Comment from the same login that closes the PR. Reconcile ignores any other login's comment.
4. Without the comment, reconcile reopens the story and it is built again.
5. What reconcile does next is in [reconcile](reference-lead.md#commands).

**Issue.** [#1615](https://github.com/ashourixyz/swarm-dev/issues/1615).

## Letting a patch past an unlisted test file

**Symptom.** In swarm-dev's own repo, every change since the tag should ship as a patch, but `swarm.sh next` prints `retro v<x.y.z>` in place of `release`, or `swarm.sh merge --release <PR URL>` refuses the patch.
Either one names `<commit> #<n> story/<slug>: port: true, but it changes <path>, not in <board>/stories/<slug>.md's touches before the merge`.
PR `#<n>` has merged, so its story file is gone and its touches cannot be mended.
**Step.** Read what the PR changed in `<path>`. If that may ship in a patch, record it in a board PR. Otherwise cut a minor.
1. Start the board PR, and go to the worktree it prints:

```bash
swarm.sh board-pr start accept-<slug>
```

2. Add a line with the PR, the path and your reason to `<board>/patch-touches.md`. `board-pr open` refuses a PR that changes no file, and the gate never reads this one:

```bash
echo "- #<n> <path>: <why it may ship in a patch>" >> <board>/patch-touches.md
```

3. Commit it yourself, as `board-pr open` writes no such line. Put one `Patch-touches` line in the message for each path, above the brief's trailers, and add `-S` if the repo signs its commits. The gate names only the first path, so check the PR's other `tests/` files against its touches too:

```bash
git add <board>/patch-touches.md
git commit -m "Board: accept <path> from #<n> in a patch" -m "Patch-touches: #<n> <path>"
```

4. Open the PR, then merge it with `swarm.sh merge --board <PR URL>` once its checks are green. GitHub's squash keeps the line in the commit on the base:

```bash
swarm.sh board-pr open accept-<slug> "Board: accept <path> from #<n> in a patch" <body-file>
```

5. Run `swarm.sh next` again: it prints `release` once no other change holds the patch and a `fix: true` story or a bump of a dependency that ships is among the changes. Cut the release, or run `swarm.sh merge --release <PR URL>` again on the PR it refused. Merge prints `accepted: #<n> <path> (Patch-touches in <commit>)` for each line it used.

The rule is in [reference-merging.md § The retro gate](reference-merging.md#the-retro-gate).

## Cutting a release by hand

**Symptom.** `swarm.sh merge --release <PR URL>` refuses or fails in a way you cannot fix soon, and the version-bump PR should still ship.
**Step.** Check the three gates `merge --release` enforces, then ship the PR yourself.
1. Refresh what the gates read. Fetch `origin` and its tags, then take `v<was>`, the last release, from `origin`'s tag list, never a local-only tag:

```bash
git fetch --force origin main 'refs/tags/*:refs/tags/*'
```

2. Check the retro gate. For a patch, `swarm.sh next` must print `release`, or a `release-held:` line saying no change is from a `fix: true` story, which the gate does not read. If the gate refuses over a `tests/` file a story's touches left out, follow [the steps above](#letting-a-patch-past-an-unlisted-test-file) in place of a merge by hand:

```bash
swarm.sh next
```

3. For a minor, `<board>/retros/v<new>.md` must be on `origin/main` with a `done: YYYY-MM-DD` line and a `covers: v<from>..v<new>` line. The range ends at the new version and starts no later than the previous tag. The file has no `status` field:

```bash
git show origin/main:<board>/retros/v<new>.md
```

4. Check the docs gate. At least one of README.md, AGENTS.md or `docs/` must have changed since the last tag:

```bash
git diff --name-only v<was> origin/main -- README.md AGENTS.md docs ':!<board>/stories' ':!<board>/epics' ':!<board>/hld' ':!<board>/Board.base' ':!<board>/.obsidian' ':!<board>/retros/*.md'
```

   Leave out the board's own files, as the command does: a deleted story file is no documentation. With no output, the PR body needs a `Docs: none — <reason>` line.
5. Under `merge = human`, check that each story merged since the tag is under an agreed HLD that grants `release`. A merged story's file is already deleted, so read each one at the commit before its deletion. List the deletions on `origin/main` since the tag:

```bash
git log --first-parent --diff-filter=D --name-only --format=%H v<was>..origin/main -- <board>/stories/
```

6. For each story listed, read it at its deleting commit's parent and note its `epic:`:

```bash
git show <commit>^:<board>/stories/<slug>.md
```

7. A story file that stays on `origin/main` with `status: done` (or `done` in `.swarm/board-state/stories/<slug>`) counts too when its PR merged since the tag. List them, find each PR, and check by ancestry that its merge commit is on `origin/main` and not in the tag: `git merge-base --is-ancestor <merge commit> origin/main` exits 0 and `git merge-base --is-ancestor <merge commit> v<was>` exits 1. Treat each as a story to check below, and one you cannot place as not covered:

```bash
git grep -l 'status: done' origin/main -- <board>/stories/ || true
```

   Then list the ones marked done only in the state overlay (a value there overrides the file's own):

```bash
grep -l 'status: done' .swarm/board-state/stories/* || true
```

8. Read each story's epic from `origin/main` first (`git show origin/main:<board>/epics/<epic>.md`), as a retained story's epic must be, and as `merge --release`'s grant check overlays it on the historical one. Only when `origin/main` no longer has the epic, because a finished epic's file is deleted too, read the epic, and each `parent:` above it, the same way until one has `hld:`:

```bash
git show <commit>^:<board>/epics/<epic>.md
```

9. Read that HLD on `origin/main`, not your local board, which a fetch does not update. It must have `status: agreed` and `release` under `grants:`:

```bash
git show origin/main:<board>/hld/<hld>.md
```

   `swarm.sh grants <hld>` prints the same list from your local board. Use it only when your checkout is at `origin/main`:

```bash
swarm.sh grants <hld>
```

10. Check that the version-bump PR's head is green, and merge only then:

```bash
swarm.sh wait-pr --head <sha> <PR URL>
```

11. Ask the user to merge the version-bump PR on GitHub. A merge from a session is refused by the guard. Tell them the head SHA you waited on, and have them check on the PR page that it is still the head before they merge; if it moved, run `wait-pr` again on the new head. Note `git rev-parse origin/main` right after the fetch in step 1. Before the user merges, fetch again and compare. If another PR landed, repeat the gates above on the new `origin/main`. After the merge, check that the bump's parent is that commit, and update nothing while the release holds a change no gate read:

```bash
git fetch origin main && git rev-parse origin/main
```
12. Wait for `release.yml` to finish, then check that CI on the merge commit on `main` is green. Never update the plugin or agents onto a release whose `main` is red:

```bash
gh run list --workflow release.yml --limit 1
```

```bash
gh run list --branch main --commit <merge commit> --json name,conclusion
```

13. Check that the tag `v<version>` is on the merge commit:

```bash
gh api repos/ashourixyz/swarm-dev/git/ref/tags/v<version>
```

14. Check that the GitHub release is published and that every file the `asset`, `checksums` and `licences` lines of `scripts/build.sh --list` name is in state `uploaded` (the `signer` line is a workflow, not an asset):

```bash
gh release view v<version> --json isDraft,assets
```

15. Check that `prerelease` is at the tag's commit:

```bash
gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease
```

16. Update the plugin:

```bash
swarm.sh update
```

    Or run the two commands it runs, with the marketplace you have installed (`swarm-dev` on stable, `swarm-dev-pre` on the prerelease; `claude plugin list` shows which):

```bash
claude plugin marketplace update <marketplace> && claude plugin update swarm-dev@<marketplace>
```

17. Check that the installed copy is the new version. A stable-marketplace install gets a release only once `stable` moves, so on stable during a prerelease stage stop here: the new copy does not exist for you yet. Otherwise:

```bash
<new copy>/bin/swarm.sh version
```

    Then, in each project with agents, run the new copy's upgrade:

```bash
<new copy>/bin/swarm.sh upgrade
```

18. Restart the lead session.
19. Check that `stable` and `prerelease` each still point at their own tag. `stable` moves only when a stage ends ([Moving stable](#moving-stable)):

```bash
gh api repos/ashourixyz/swarm-dev/git/ref/heads/stable
```

**Issue.** None filed yet.
