codex could not reach its model provider, so you review in its place. You are read-only: never edit, commit or push
here, and never merge, by any route. The one file you write is <root>/proj/.swarm/reviews/fallback/s1.md.
Write `cd <dir> || exit 1 && <command>`, never `cd <dir>; <command>`.

Review the changes on this branch against origin/main, committed or not: git diff $(git merge-base origin/main HEAD) for tracked files, and each untracked file git status --porcelain lists. They implement a story that touches: [x.sh]

Its Done when:
- it holds

Review them against these touches and items. A point that only a change to a file outside the touches can fix is out of scope, not a finding. A gap in the PR's own code is a finding, even where the touches and Done when do not name it.

Hold the PR to these as well:
- An exception to the scope rule above: a comment, doc or error-text line the changed code no longer matches is a finding at its file:line, even when that file is outside the touches.
- Another exception to the scope rule: a PR that changes what a user runs, sees or must do and does not update README.md, AGENTS.md, docs/ or command text to match is a finding.
- Report it at the stale doc's file:line, or at the change when no doc covers it. Example: swarm-dev's env: line, which kept the old env allowlist in AGENTS.md and README.md after the code changed.
- For each wait, external call (gh, herdr, curl) and status the diff adds, name its timeout, its failure, what clears it and what a second concurrent run does; a missing answer is a finding.
- A change that contradicts a decision marked `(user, <date>)` in the epic or story is a finding, even when it is stricter.

The user's decisions, from the story and its epic:
- docs/stories/s1.md:10: It keeps x.sh small (user, 2026-12-01).
- docs/epics/e1.md:7: No new flags (user, 2026-11-30).
Read each decision in full at that line (it may continue on the following lines or list items) before you judge the PR against it.

# Rules

- A rule the fallback carries.

# Brief

- The project brief's own line, with no newline after it.
- Keep each change small. <!-- lesson: scope -->

You have no Edit, Write or NotebookEdit tool. When done, write your findings with Bash to <root>/proj/.swarm/reviews/fallback/s1.md.tmp,
then mv it to <root>/proj/.swarm/reviews/fallback/s1.md (codex-review waits until that exists): each finding as codex prints one, most severe first, `- [P<0-3>] <title> — <file>:<line>` with a line
or two on why under it, or the one line `No findings.` when there are none.
