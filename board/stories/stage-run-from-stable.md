---
kind: code
status: ready
fix: true
touches: [.github/workflows/diff-run.yml:the dispatch's stage job and its inputs, tests/diff_run.sh:--stage and --from, tests/diff_allow.py:the entries a --stage run applies, tests/diff_allow_test.sh, scripts/allow/README.md:the stage run, AGENTS.md:the diff-run paragraph's stage sentence]
estimate_lines: 120
---

# The stage run compares the new tag with the tag stable is on, not with v0.31.2

The user chose this on 2026-12-13, from stage2-exit's step 3.
The stage-2 differential run on v0.46.0 (https://github.com/ashourixyz/swarm-dev/actions/runs/49084999189) compared v0.31.2 with v0.46.0.
Of its 797 fixtures, 752 were written after v0.32.0, so most of them test commands v0.31.2 does not have.
That gave 325 unexplained differences and 39 of 92 stale allow entries.
The figures say little about what a user on stable will see when stable moves.
Stable is on v0.45.0 today (`git ls-remote origin stable`), and the question the exit asks is what changes for a user moving from there to the new tag.

The fix:

- `.github/workflows/diff-run.yml`'s dispatch takes a new input, `from`: the tag tree a's stage run starts from.
  Its default is `v0.31.2`, so a dispatch without it runs as today.
  The job checks it is a tag name (`^v[0-9]+\.[0-9]+\.[0-9]+$`) before it uses it, and fails naming the value otherwise.
  It replaces the fixed `SWARM_TAG: v0.31.2` that the stage step reads.
- A `--stage` run applies only the allow entries that tree a does not hold: an entry whose path `scripts/allow/stage-<n>/<slug>.md` is already in tree a's checkout is a change tree a has too, so the run skips it and counts it neither applied nor stale.
  `tests/diff_allow.py` decides this, given tree a's path; `tests/diff_run.sh` passes it.
  The run's summary lists the skipped entries on one line, `skipped (in tree a): <slug> <slug> ...`, so the reader sees them.
- `speed.yml` already takes a `base` input, so it needs no change.
- `scripts/allow/README.md` and AGENTS.md's diff-run paragraph say that a stage run starts from `from` and skips the entries tree a holds.

**Done when:**
- (1) `tests/diff_allow_test.sh` has a case where tree a holds one of two stage entries: the run applies the other, skips that one, and prints its `skipped (in tree a):` line; and a case where tree a holds neither, which applies both as today.
- (2) On a worktree copy without `.git`, with the skip removed, case (1)'s first test goes red; the PR quotes the FAIL line.
- (3) The workflow's `from` input defaults to `v0.31.2`, and a value that is not a tag fails the job with a line naming it.
- (4) zizmor and shellcheck pass on the changed files, and `scripts/select-tests.sh --run` passes.
- (5) The PR body names the dispatch to run for stage2-exit: diff-run.yml with stage=2 and from=v0.45.0, and speed.yml with base=v0.45.0.
