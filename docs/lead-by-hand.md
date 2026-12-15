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

## A conductor's merge refused by the permission classifier

**Symptom.** A conductor reports that `swarm.sh merge` was refused by auto mode.
**Step.** Run the same merge from the lead's pane.
**Issue.** [#699](https://github.com/ashourixyz/swarm-dev/issues/699).

## Rolling back the prerelease

**Symptom.** A port released to prerelease stalls the swarm.
**Step.** Follow [Rolling back a prerelease](running.md#rolling-back-a-prerelease).
**Issue.** [#1116](https://github.com/ashourixyz/swarm-dev/issues/1116).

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

5. At the stage's end, once stable has moved, go back. Install stable:

```bash
claude plugin install swarm-dev@swarm-dev
```

6. Uninstall the prerelease plugin:

```bash
claude plugin uninstall swarm-dev@swarm-dev-pre
```

7. Restart every session. `swarm.sh version` then prints stable's version, which also checks that stable updates.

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
