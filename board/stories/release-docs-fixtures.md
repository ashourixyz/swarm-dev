---
kind: code
status: blocked
epic: port-release
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_release_docs.sh]
estimate_lines: 200
easy: false
---

# The differential run covers the release's docs gate and its Docs: none line, on the bash

Needs no story. Tests only, on the bash. New tests/diff_fixtures_release_docs.sh, on diff_fixtures_release_gates.sh's helpers as main has them (it edits none), each fixture the same `swarm.sh merge --release <url>` on both trees, under merge = agent so the grant does not run. release_docs and docs_none (bin/lib/merge.sh:3896-3932): bin/ changed with no doc and no Docs: none line in a foreign repo; only commands/x.md changed, and only commands/sub/x.md (both pass: the grep's `.*` crosses /, :3908); a change under board_paths counts as no doc; plugin.json naming no repository (the Go tree counts, with its why); a minor under merge = agent, where no tag is given, so the tag is read only once docs_none fails and its refusal carries the Docs: none hint; accepted lines (plain, `- ` and `* ` bullets, -, -- and the em dash, a CRLF body, `Docs: none — é`, whose one letter is two bytes and so passes awk's length > 1, :3929) and refused ones (inside a ``` fence, a > quote, a <placeholder> reason, a one-letter ASCII reason). The PR names the awk the run used (macOS awk or mawk).

**Done when:**
- `tests/diff_run.sh --base origin/main HEAD` runs every new fixture and is clean, on the bash.
- On a worktree copy without .git, each break shows a difference, and the PR quotes the lines: docs_none taking a line inside a fence; release_docs counting board_paths as docs; the commands rule written as `^commands/[^/]*\.md$` (the commands/sub/x.md fixture differs); docs_none needing a reason of three bytes (the é fixture differs).
- scripts/select-tests.sh --run passes.
