# Allow lists

`tests/diff_run.sh` runs the same fixtures against two trees and compares what each run did.
An allow list names the differences that are meant to be there.
Every other difference is red.

Each stage of a release has its own list, in `scripts/allow/stage-<n>/`.
A list holds one file per story, `<slug>.md`, so two PRs never edit the same file.
`tests/diff_run.sh --stage <n>` reads `stage-1/` through `stage-<n>/`.
The user agrees each stage's list when the stage exits.

## An entry

An entry file starts with front matter, followed by one hunk per difference.

````markdown
---
story: example-story
pr: 1234
kind: stage
---

# next names the stage

Free text says what changed and why.

## next stdout

```diff
 ready: example-story
+stage: v0.32.0
```

## next calls:fg

```diff
 gh pr list --state open
-gh api repos/o/r/tags
+gh api repos/o/r/git/matching-refs/tags
```
````

- `story` is the story's slug, which is also the file's name.
- `pr` is the story's PR number.
- `pr` is optional: with none, the entry's PR is the one on the branch `story/<slug>`, which `--base` matches by the file's name.
  So an entry can be written before its PR exists.
  A `pr` that is given must be a number, and two entries cannot give the same one.
- `kind` is `fix` for a `fix: true` story, or `stage` for a change the stage makes on purpose.

Each `## <fixture> <stream>` heading has one or more fenced hunks under it.
A fixture is a `fx_<name>` function in a `tests/diff_fixtures_*.sh` file, named without its `fx_`.
Every `##` heading in an entry is a hunk heading.

The streams are:

- `stdout`, `stderr` and `exit`: the command's.
- `files`: the list of files the run wrote and deleted, one `written <path>` or `deleted <path>` line each.
- `file:<path>`: one written file's content, with its path as `files` lists it.
- `calls:<step>`: the gh and herdr calls of one step, such as `calls:fg` for the foreground.
- A background step's `<step>` is its label, `[<argv>] <first call>`, as a `DIFF` line and `--draft` print it.

Paths and other run-specific values appear after the run's replacements and masks.
So a path reads `<root>/proj/...`, and a time stamp reads `<time>`.
The header of `tests/diff_run.sh` lists them all.

## A hunk

A hunk's lines work like a unified diff's, with no `@@` line:

- A line starting with `-` is removed.
- A line starting with `+` is added.
- A line starting with a space is context: it is in the stream before and after.
- `^` as the first line puts the hunk at the stream's start.
  Such a hunk with only `+` lines may name a background step that neither tree has, when one story moved a call into that step and a later one moved it out.
  It is taken only when a later entry's hunk in the run empties the step again, and nothing fills it after.
  Otherwise it does not apply: `the run has no such stream`.
- `\ No newline at end of file` after a line means that line has no newline.
- An empty line counts as an empty context line, since editors strip a lone trailing space.

The `-` and context lines together must appear in the stream exactly once.
That block is replaced by the context and `+` lines.
An insertion has no `-` lines, so it names the line it follows as context, or starts with `^`.
Add a context line before the change when its lines appear more than once.

These are refused, and stop the run before any fixture runs:

- a hunk with no lines, or with no `-` or `+` line;
- a heading with no hunk under it, or one that names a fixture and no stream;
- an entry with no hunks;
- a file under `scripts/allow/` other than this README and `stage-<n>/<slug>.md` entries;
- two entries for one story or one PR.

So an entry cannot allow a whole command or file wholesale. It has to give the lines.

## How entries apply

The entries apply to the old tree's output, the first tree named, in the order their PRs merged.
That order comes from git: the commit on HEAD's first-parent history that added each entry file.
On `main` that is the order the PRs merged.
Entries that tie, because one commit added them all, go by stage and then by PR number.
An entry with no `pr` comes after those of its stage that give one, by its story's slug.
An entry no commit has added yet, such as a branch's own, comes after the rest.
In a tree with no git, every entry goes by stage and then by PR number.
Each hunk applies to what the hunks before it left.
The result is then compared with the new tree's output.

- A difference no hunk covers is red (`DIFF <fixture> <stream>`).
- A hunk that does not apply on a fixture the run ran is red (`ALLOW-FAIL <fixture> <stream>`).
- A hunk for a fixture outside the run is skipped.

The run ends with one line per entry saying how many of its hunks applied.

With `--times <n>`, the entries apply to the two trees' first runs.
The run compares each repeat with its own tree's first run, with no entry applied, so a tree that differs from itself is always red.

The `files` list decides which files exist, as each hunk applies.
A `files` hunk that adds a `written <path>` line makes that file, empty until a `file:<path>` hunk gives it lines.
One that removes a `written <path>` line drops the file and its content.
So a new file's `files` hunk goes before its `file:<path>` hunk, as `--draft` prints them.
A `file:<path>` hunk for a path the list does not write at that point is red.
A symbolic link cannot be changed by a hunk.

## Writing an entry

1. Run the old tree against your branch with `--draft`:

   ```bash
   bash tests/diff_run.sh --stage <n> --draft <old-tree> <your-tree>
   ```

   It prints each difference no entry covers as `##` headings and hunks.
2. Put the ones your story makes on purpose in `scripts/allow/stage-<n>/<slug>.md`, under the front matter.
3. Run it again without `--draft`. It should exit 0.
4. Check the entry alone against your story's own merge commit and its parent:

   ```bash
   bash tests/diff_run.sh --only <slug> <parent-tree> <merge-tree>
   ```

`tests/diff_allow_test.sh` parses every entry file on disk, so a malformed one fails CI.

## The stage run

When a stage exits, the lead runs the `diff-run` workflow by hand with two inputs, each optional:

- `stage`: the stage number `<n>`, so `stage-1/` through `stage-<n>/` apply.
- `from`: the tag tree a starts from, such as `v0.45.0`, the tag `stable` is on (`git ls-remote origin stable`).
  A value that is not a tag name, `v<x>.<y>.<z>`, fails the job with a line naming it.

An input left empty is read from `scripts/stage-from.txt`, one line `<n> <tag>` such as `3 v0.47.2`, through `scripts/stage-from.sh`.
A typed input wins, so the lead can run from `prerelease`'s tag before the file is bumped.
The lead bumps the file when `stable` moves.

The job runs this, with the tag checked out as tree a:

```bash
bash tests/diff_run.sh --stage <n> --moved <tag-tree> <new-tree>
```

An entry whose PR merged before the tag is a change the tag's output already has.
So the run skips each entry the tag holds: its checkout has the file `scripts/allow/stage-<n>/<slug>.md`, or its history has the entry's PR, a commit whose subject ends `(#<pr>)`.
A skipped entry is neither applied nor counted.
The run's summary names the skipped entries on one line, `skipped (in tree a): <slug> <slug> ...`, or says none were.
`--only` applies its one entry whatever tree a holds.

The tag may also lack a command that a fixture runs, so the run skips that fixture's compare.
Both trees still build and run it.
The compare is skipped only when tree b's `FX_CMD` has one of two shapes:

- a word `<tree>/bin/swarm.sh` whose next word is a command tree b's `swarm.sh` has and tree a's lacks, as `tests/swarm_commands.sh` reads each list;
- a word `<tree>/<path>` whose path exists in tree b and not in tree a.

Any other shape is compared as before: a number, a path or nothing after `swarm.sh`, a command inside a `bash -c` string, or a path that both trees have or neither has.
A skipped fixture prints none of its runs' lines and is never red, while a fixture that fails to build on either tree is still a BUILD-FAIL.
The run names the skipped fixtures on one line, `skipped (no such command in tree a): <fixture> <fixture> ...`, or `skipped (no such command in tree a): none`.
When either tree's command list cannot be read, the run stops with exit 2 before any fixture runs.
`--only` and `--base` skip nothing.

### Moved calls

`--moved` passes a read call that a background step made on the tag and the foreground makes on the new tree, as `gh pr list` moved in #1933.
A step the tag has and the new tree lacks passes when every call in it is a read and its calls are one unbroken run, in order, on the new tree's `calls:fg`.
Taking each passed run out of the new tree's `calls:fg` must then leave the tag's `calls:fg`.
Each pass prints `moved: <fixture> calls:[<argv>] <first call> -> calls:fg (<n> calls)` in the summary.
The read list is in `tests/diff_allow.py`'s header: `gh pr list`, `view` and `checks`, `gh repo view`, herdr's list and read calls, and a `gh api` call with no write flag.
These stay red:

- a call off the read list, such as `gh pr merge`, or a moved read with a call off the list before it on `calls:fg`;
- a run split by another call, reordered, with an extra or a dropped call, or kept in a step of the same label on the new tree;
- a call moved from the tag's foreground into a step;
- a change in `stdout`, `stderr`, `exit` or a file.

Each step the tag has and the new tree lacks that does not pass prints a `not moved:` line saying why.

Only the stage run takes it: `--base` and `--only` refuse `--moved` with exit 2, so a PR's own run stays exact.

## On each PR

The `diff-run` CI job runs the PR's base against its head:

```bash
bash tests/diff_run.sh --base --branch story/<slug> <base-tree> <head-tree>
```

`--base` applies only the entries of the stories `--branch` names, from any stage.
A PR on branch `story/<slug>` names its own story, so only its own entry applies.
A PR stacked on an unmerged parent also names that parent, since its head holds the parent's changes too: `scripts/diff-run-branches.sh` adds the branch of each parent up the story's `depends_on` and `stacked_on` chain that has an entry and whose head on origin the PR's checkout contains.
It prints one line on stderr for each parent, saying whether it added it and why.
Every other entry, on the base or added by the PR, is left to `--stage`, and is never applied, so it is never red either.
A branch that is not `story/<slug>` names no story, and then every difference is red.
A merge queue's group holds several PRs, so the job passes one `--branch` per PR in the group, as `scripts/diff-run-branches.sh` reads them.
It tries the queue read three times, five seconds apart, and fails when all three fail.
When no entry in the whole queue has the group's head commit, the group has left the queue (it merged or was dropped), and a rerun could never find it, so the script names no branch and says so on stderr.
That script skips the entry of a story whose PR has already merged into the base, since the base's output already has the entry's changes and applying them again would fail.
The queue can still list a PR for a short while after it merges.
It takes a story's PR as merged when the base has the story's entry at the same path with the same bytes.
It also takes it as merged when the story has left the board: the base has no `board/stories/<slug>.md`, though the base's history once had one.
A story the board never held, such as a fix-main build's, has not left it, so its entry still applies.
Each skip prints one line on stderr naming the entry and the reason.

### The tag run

The same job also runs the fixtures the PR added or edited against the stage's `from` tag, the one `scripts/stage-from.txt` names:

```bash
bash scripts/tag-run-pr.sh <base-tree> <head-tree>
```

It takes `scripts/stage-from.txt`, `scripts/stage-from.sh` and `scripts/tag-run.sh` from the base when the base has them, else from the head, and prints a line naming each copy it took.
So a PR is never judged by a tag or a pick it changed.
The job takes `scripts/tag-run-pr.sh` from the base the same way.
The wrapper checks the tag out by its exact `refs/tags/<tag>` name and runs `scripts/tag-run.sh --stage <n> <tag-tree> <head-tree> <base-tree>`.
A stage-from line that is not `<n> v<x>.<y>.<z>`, a tag the checkout cannot read and a base tree that is not there each fail the step, naming it.

`scripts/tag-run.sh` picks by file, under `tests/`.
A fixture is picked when its file changed since the base, or when its file names a changed file by path or uses a function or variable that a changed file defines.
A file picked that way counts as changed for the next pass, until a pass adds none.
The script's header gives the whole rule.
The picked fixtures run as a stage run runs them, with `tests/diff_run.sh --stage <n> --moved <tag-tree> <head-tree> <fixture>...`.
Every entry the tag lacks applies, the PR's own among them, and each entry the tag holds is skipped.
A read call moved onto the foreground passes.
With nothing picked, it prints `tag run: no fixture added or edited since <base-tree>` and passes.

A difference the PR's own change makes is in its own entry already, as its `--base` run needs.
When a merged story's change made the difference, the PR that the tag run turns red adds hunks for it to that story's entry under `scripts/allow/stage-<n>/`.
The PR's own entry cannot hold those: its `--base` run applies that entry to a base that already has the change, and the hunk fails there.

A dispatch with the `since` input, a tag such as `v0.47.2`, runs the fixtures added or edited since that tag against the `from` tag, in place of the stage run.
A `since` that is not a tag name fails the job with a line naming it.
