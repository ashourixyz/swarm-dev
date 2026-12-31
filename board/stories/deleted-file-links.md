---
kind: code
status: ready
fix: true
depends_on: []
touches: [internal/boardpr/open.go:Open, docs/reference-lead.md:board-pr open's warnings]
estimate_lines: 150
easy: false
---

# board-pr open names the links to a file its PR deletes

**Scope:**

A board-only PR skips the docs tests on its head, so a link to a file it deletes is found only in the merge queue. #3314 failed there twice on 2026-12-31: AGENTS.md linked to the design it deleted.

- In `Open`, which finish, drop and hand edits all go through, take each file the board PR deletes against the base. Find every relative Markdown link to it in the worktree's tracked `.md` files and `llms.txt`.
- Print one line for each on stderr: `warning: <file>:<line> links to <deleted file>, exit: change that link in a PR that merges first`. The PR still opens, as a project may have no test that fails on the link.
- A moved file counts as deleted at its old path. A link with a `#heading` counts; one inside a code fence does not.
- With no deleted file it reads nothing more than today.

**Done when:**
- A test: a board PR that deletes a file linked from AGENTS.md prints the line with its file and line number and still opens. One whose file nothing links to prints none.
- Break the link match and the test goes red.
