---
kind: code
status: blocked
epic: port-reports
port: true
depends_on: [port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes]
needs: nothing: internal/report/fixes.go is the precedent; faillines-go-names owns the package comment and the test-map row; the epics this one waits on (port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes): this epic is planned ahead of them, so every story waits until they land
touches: [internal/faillines/match.go, internal/faillines/match_test.go, internal/faillines/testdata/match.json]
estimate_lines: 230
easy: false
---

# Go that nothing runs yet: fail_lines' FAIL-line matchers, in internal/faillines

Needs nothing. Go that nothing runs yet: findings-port runs it. Planned ahead of its dependency epics (2026-12-04): it waits until foundation-exit, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes and port-board-readers land.
internal/faillines/match.go (no package comment: names.go carries it), from fail_lines' Python (bin/lib/reports.sh:697-723):
- NamePat(name) as name_pat(): the name split on each unescaped expansion (`$` then a word, `{...}` or `(...)`), each part with `\X` unescaped for a non-word X, the parts joined by any run of characters, and no word character just before or after the whole;
- FilePat(path) as file_pat: the path or its bare file name, maybe after `./`, with none of `[\w./-]` before it, and neither `[\w/-]` nor `.\w` after it;
- Covered(matchers, body): whether any body line holding FAIL matches any of them, with re.search's semantics. The `.*` joins are greedy and back off, so the matcher tries every split, not the first.
All are hand-written: the lookbehinds and lookaheads have no RE2 form, and \w is Unicode. The Go table test outlives the Python: each want is recorded from name_pat and file_pat over the same names and FAIL lines into internal/faillines/testdata/match.json, and the PR shows that run. Cases: a name inside a longer word, `${x}` and `$(y)` and `$z` parts, an escaped `\$`, a path's tail inside another path, `./` before it, a full stop after it, and a name that appears twice on one line.

**Done when:**
- (1) The table test passes, each want as the Python gave it.
- (2) On a worktree copy without .git, it goes red when the leading word check is dropped, when a full stop after a path counts as an extension, and when only the first split is tried. The PR quotes the FAIL lines.
- (3) internal/layers' checks, go test ./... and scripts/select-tests.sh --run pass.
