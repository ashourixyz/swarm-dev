---
kind: code
status: blocked
epic: port-reports
port: true
depends_on: [port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes]
needs: nothing: internal/report/fixes.go (isWord, boundary, literalAt) is on main as the precedent for hand-written matchers; the epics this one waits on (port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes): this epic is planned ahead of them, so every story waits until they land
touches: [internal/faillines/names.go, internal/faillines/names_test.go, internal/faillines/testdata/names.json, scripts/test-map.tsv:internal/faillines row]
estimate_lines: 290
easy: false
---

# Go that nothing runs yet: fail_lines' diff reading and test names, in internal/faillines

Needs nothing; internal/report/fixes.go's hand matchers are the precedent. Go that nothing runs yet: findings-port runs it. Planned ahead of its dependency epics (2026-12-04): it waits until foundation-exit, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes and port-board-readers land.
New rules package internal/faillines (names.go carries the package comment), from fail_lines' Python (bin/lib/reports.sh:644-696):
- Split(diff): each file's old and new paths (side_path: a/ and b/ cut, /dev/null as none, a trailing tab cut) and its hunk lines, as split();
- Kind(path): the four path patterns. They are RE2-safe, so each is a regexp.MustCompile of a literal;
- Named(path, lines, side) as named(): context and side lines, a hunk header ending a heredoc, and the heredoc skip in .sh files, `(?<!<)<<(?!<)-?\s*["']?([A-Za-z_]\w*)`;
- the four name rules, matched at the line's start as re.match does: Go `func Test\w*` but not TestMain followed by a non-word; Python `\s*(async\s+)?def test\w*`; shell `\s*check\s+"((\\.|[^"\\])*)"`; JS `.*?\b(it|test)\(\s*(["'`])((\\.|(?!\2)[^\\])*)\2`, the lazy prefix tried at every place.
Go's regexp has no lookbehind, lookahead or backreference, so those are hand-written. \w and \s are Unicode, as in a Python str pattern, not RE2's ASCII. internal/layers' variable-pattern check holds. The Go table test outlives the Python: each want is recorded from the Python's functions over the same diffs into internal/faillines/testdata/names.json, and the PR shows that run. Cases: fx_findings' diff, TestMain and TestMainX, `1<<3`, `<<<`, `<<-'EOF'`, a hunk opening inside a heredoc, a no-break space, a non-ASCII name, a JS name with an escaped quote of the other kind, and nested quotes.

**Done when:**
- (1) The table test passes, each want as the Python gave it.
- (2) On a worktree copy without .git, it goes red when TestMainX is dropped, when `1<<3` opens a heredoc, when \w is ASCII, and when the JS rule takes the first quote kind for every name. The PR quotes the FAIL lines.
- (3) internal/layers' checks, go test ./... and scripts/select-tests.sh --run pass.
