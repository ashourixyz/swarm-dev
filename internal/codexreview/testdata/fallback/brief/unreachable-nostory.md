codex could not reach its model provider, so you review in its place. You are read-only: never edit, commit or push
here, and never merge, by any route. The one file you write is <root>/proj/.swarm/reviews/fallback/proj.md.
Write `cd <dir> || exit 1 && <command>`, never `cd <dir>; <command>`.

Review the changes on this branch against origin/main, committed or not: git diff $(git merge-base origin/main HEAD) for tracked files, and each untracked file git status --porcelain lists.

Hold the PR to these as well:
- An exception to the scope rule above: a comment, doc or error-text line the changed code no longer matches is a finding at its file:line, even when that file is outside the touches.
- Another exception to the scope rule: a PR that changes what a user runs, sees or must do and does not update README.md, AGENTS.md, docs/ or command text to match is a finding.
- Report it at the stale doc's file:line, or at the change when no doc covers it. Example: swarm-dev's env: line, which kept the old env allowlist in AGENTS.md and README.md after the code changed.
- For each wait, external call (gh, herdr, curl) and status the diff adds, name its timeout, its failure, what clears it and what a second concurrent run does; a missing answer is a finding.

# Rules

- A rule the fallback carries.

# Brief

- The project brief's own line, with no newline after it.
- Keep each change small. <!-- lesson: scope -->

You have no Edit, Write or NotebookEdit tool. When done, write your findings with Bash to <root>/proj/.swarm/reviews/fallback/proj.md.tmp,
then mv it to <root>/proj/.swarm/reviews/fallback/proj.md (codex-review waits until that exists): each finding as codex prints one, most severe first, `- [P<0-3>] <title> — <file>:<line>` with a line
or two on why under it, or the one line `No findings.` when there are none.
