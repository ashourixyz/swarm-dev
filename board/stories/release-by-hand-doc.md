---
kind: docs
status: blocked
epic: port-release
fix: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [docs/lead-by-hand.md:Cutting a release by hand section]
estimate_lines: 80
easy: true
---

# docs/lead-by-hand.md says how to cut and ship a release by hand, gates first, when merge --release fails

Needs no story. Docs only, fix: true: the epic says docs/lead-by-hand.md tells the lead how to cut a release by hand if the Go fails, and it has no such entry (it covers rolling back and switching to the prerelease), so that claim is false today. Every story here that puts Go on merge --release's route waits on this one. Add one section in the file's form (Symptom, Step, Issue): merge --release refuses or fails in a way the lead cannot fix soon. Steps, each as merge --release does it today (bin/lib/merge.sh:3409-3932): first the three gates merge --release enforces, by hand: `swarm.sh next` prints `release` for a patch, or for a minor `<board>/retros/v<new>.md` is on main with status done; the docs gate: README.md, AGENTS.md or docs/ changed since the last tag (`git diff --name-only v<was> origin/main -- README.md AGENTS.md docs`), or the PR body has a `Docs: none — <reason>` line; under merge = human, each story merged since the tag is under an agreed HLD that grants release (`swarm.sh grants <PR URL>`); then the user merges the version-bump PR on GitHub (a merge from a session is refused by the guard); wait for release.yml; check the tag v<version> is on the merge commit (`gh api repos/ashourixyz/swarm-dev/git/ref/tags/v<version>`), the GitHub release is published with every file `scripts/build.sh --list` names in state uploaded (`gh release view v<version> --json isDraft,assets`) and prerelease is at the tag's commit (`gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease`); then `swarm.sh update`, or the two `claude plugin` commands; then `<new copy>/bin/swarm.sh upgrade` in each project with agents; restart the lead session; then the L2 check that stable and prerelease point at their tags. One command per code block. humanizer over the section.

From the plan PR's codex pass: the manual check matches retro_done exactly: the retro file has `done: YYYY-MM-DD` and `covers: v<from>..v<new>`, the range ending at the new version and starting no later than the previous tag. There is no `status` field.

**Done when:**
- tests/doc_check_test.sh passes.
- Each read command in the section, run against the newest published release, ends 0, and the PR quotes its output; the PR lists each command beside the bin/lib/merge.sh line that runs the same read or update today, and says humanizer ran.
