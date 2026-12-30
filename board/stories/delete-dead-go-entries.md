---
kind: chore
status: blocked
port: true
depends_on: [delete-unused-fixtures, delete-dead-go-funcs]
needs: delete-unused-fixtures (the fixture files left, which decide which entries still have a user); delete-dead-go-funcs (its deletions, so the tool's list starts clean)
touches: [cmd/swarm:register, internal, tests/swarm_commands.sh, docs/port/names.tsv, scripts/test-map.tsv, tests/readonly/_base-merges-only, tests/readonly/_base-moved, tests/readonly/_base-pr-now, tests/readonly/_base-union, tests/readonly/_base-update, tests/readonly/_dropped-hold, tests/readonly/_pane-gone, tests/readonly/_pull-first, tests/readonly/_refs-drop, tests/readonly/_remerge-git, tests/readonly/_stack-parents]
estimate_lines: 1500
---

# Delete the internal commands nothing runs any more

The user asked for this on 2026-12-30. `cmd/swarm` registers 229 commands. Go's deadcode tool counts every one as used, because `register(` names it.
Some are only there because the bash or the comparison run called them, and their comments say so, such as "the fixtures run it alone". port-leftovers' report names three: `_ci-red-scan`, `_review-red-scan` and `_base-merged`.

**Scope:**
- For each registered name that starts with `_`, find what runs it: bin/, hooks/, commands/, skills/, rules.md, .github/, scripts/, and Go that starts swarm.sh or the binary with it, including names built from parts and names written into briefs and notes. An older installed version's bash or a running session may still call one after an upgrade: where that can happen, keep it and say so.
- Delete each entry with no such user, then the code only it reached. Run `golang.org/x/tools/cmd/deadcode ./...` for darwin and linux until it names nothing new.
- An entry that a test needs to reach code that stays is kept, unless the test can call that code directly.
- Fix the Go comments that name a deleted fixture file or a deleted entry.
- Never delete a command a user can type.
- This story's `touches` lists each `tests/` path the PR changes, by its exact path, before the PR is ready.

**Done when:**
- The PR has a table of every `_` command: kept with its caller, or deleted.
- Each test deleted checked only deleted code, and the PR lists it.
- The deadcode tool names nothing new, and CI is green.
