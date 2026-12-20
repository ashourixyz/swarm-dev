---
kind: code
status: ready
epic: port-story
risk: high
port: true
depends_on: []
touches: [internal/oldbuild/oldbuild.go, internal/oldbuild/oldbuild_test.go, scripts/test-map.tsv:internal/oldbuild row]
estimate_lines: 260
easy: false
---

# Go that nothing runs yet: what keeps an old build, and clearing it

Two bash functions whose only caller is build_story: old_build_hold and clear_old_build (bin/lib/build.sh:259-318 at 5038f55a). build-exists-go was to move them and was dropped on 2026-12-18, when build_exists turned out to be in Go already, so no story names them. Nothing runs this package until story-port. risk high: it decides when a worktree and a branch are deleted.

A new rules package, internal/oldbuild, through the four interfaces (P5):

- `Why`: what keeps `<slug>`'s old build from being cleared, as one phrase, or nothing. The bash's checks, in its order and words: herdr gives no agent list, or lists the builder or review-`<slug>`; herdr gives no pane list, or a pane is open in the worktree or a folder under it (by the path as named or resolved); git does not know the folder; git has it locked; git status fails or prints anything; the worktree's HEAD or the branch's tip is on neither origin/story/<slug> nor origin/<base>; no origin; gh cannot list the open PRs, or lists one. A read that fails keeps the build: it never counts as nothing found.
- `Clear`: `git worktree remove` with no --force, `git worktree prune`, then the local branch. It returns the line saying what it removed, or the refusal when git refuses, which starts nothing.

internal/tidy's Worktrees has near-equal checks (tidyRun.keep, internal/tidy/tidy.go:369). Read it first. Share code only if both keep their own words and order; changing tidy is out of scope.

Every gh, herdr and git call keeps a time bound.

**Done when:**
- (1) go test ./internal/oldbuild/ has a case for each reason (a failed git status and a missing origin have no shell test, so these cases are their only cover), two reasons at once to hold the order, a build with nothing holding it, a folder removed by hand (only the branch left), a symlinked worktree path, and a worktree git refuses to remove. Each expected phrase is the bash's, recorded from a run of it.
- (2) On a worktree copy without .git, each goes red and is quoted: a failed agent list read as none, a failed gh read as no PR, the tip checked against origin/<base> alone, and --force added to the remove.
- (3) No bash changes, nothing registers an entry, and the layer checks pass. The PR changes no file under tests/.
