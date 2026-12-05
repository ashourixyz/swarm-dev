---
kind: code
status: blocked
epic: port-reports
port: true
depends_on: [base-port, port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes]
needs: base-port: internal/base.RepoDir, repo_dir's one copy; nothing in this epic: the story text and the per-folder gh host come in as functions, so it waits for neither; outcomes-cmd-fixtures (same wave, no edge needed): fx_outcomes_empty_text names the cases this test records; the epics this one waits on (port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes): this epic is planned ahead of them, so every story waits until they land
touches: [internal/outcomes/meta.go, internal/outcomes/meta_test.go, internal/outcomes/testdata/meta.json, scripts/test-map.tsv:internal/outcomes row]
estimate_lines: 290
easy: false
---

# Go that nothing runs yet: outcomes' per-story fields, gh PRs and outcomes-prs.tsv cache, in internal/outcomes

Needs RepoDir from base-port. Go that nothing runs yet: outcomes-port runs it. Planned ahead of its dependency epics (2026-12-04): it waits until foundation-exit, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes and port-board-readers land.
New rules package internal/outcomes, Meta(rows, in), outcomes_report's per-slug loop (bin/lib/reports.sh:189-232), one meta line per slug:
- the slugs: the rows' second field, sorted, unique, matching ^[a-z0-9][a-z0-9_-]*$;
- the text comes from a func(slug) (text, found, failed), which outcomes-port wires to storytext.Text;
- kind and escalated_from: through frontmatter.Reader's fm, state file first, for a story on the board; else the text's first `kind:` and `escalated_from:` lines. kind is code when the text is not empty and kind is empty, and a kind: lead story with escalated_from takes it, less ` (default)`. risk and epic come from the text's first lines;
- finished means the story is off the board and its text is not empty.
The text tests are bash's exactly (bin/lib/reports.sh:199,202,210): kind's default, finished and asked (`${text:+1}`) test the text as $(...) leaves it, its trailing newlines cut. So a found story whose file is zero bytes or only newlines counts as no text. found, absent and failed stay apart only for what reads them apart: a failed read is no text, as bash's `|| return 0` is The cache key is `<newest day>/<builds that day>` from the rows;
- a cache hit is the first .swarm/outcomes-prs.tsv line with that slug and key, read when finished, the GH cache is on and fresh is off;
- otherwise RepoDir of the text's repo:, then `gh pr list --head story/<slug> --state all --json url,state,mergedAt,createdAt,baseRefName,commits,statusCheckRollup,closedAt --jq <filter>`. The filter is outcomes_report's text byte for byte, so gh evaluates it as today and the shim logs the same call. It runs through a func(dir) iface.CodeHost with OUTCOMES_GH_SECONDS 60 s (none today). A cut or failing call leaves no PRs and asked empty, as a failing gh does;
- the PRs are fields 1-8 joined. Once no PR is OPEN and no check is pending (field 9 above 0), the slug's line is replaced: the other lines and the new one, written with Store.WriteAtomic, renamed over as `.$$` and mv are. When that fails, or the path is a folder, stderr gets `swarm: outcomes: cannot write <file>; <slug>'s PRs are read from gh again next run` and the run goes on.
The format and the rename are bash's, so an older session's bash and the Go read each other's file (P4). No lock is taken. The Go test drives a fake CodeHost and store. Each want is recorded once from the bash loop over the same board, cache and gh answers into internal/outcomes/testdata/meta.json, so it outlives the bash; the PR shows that run. Its cases include fx_outcomes_empty_text's: a zero-byte and a newline-only story on the board, and a deleted story whose last version was each.

**Done when:**
- (1) The Go test passes, each want as the bash gave it.
- (2) On a worktree copy without .git, it goes red when the key drops the build count, when an open PR is cached, when a failed write fails the run, when escalated_from keeps ` (default)`, and when the kind default, finished or asked tests found rather than the text. The PR quotes the FAIL lines.
- (3) internal/layers' checks, go test ./... and scripts/select-tests.sh --run pass.
