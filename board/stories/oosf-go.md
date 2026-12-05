---
kind: code
status: blocked
epic: port-reports
port: true
depends_on: [nopy-expect, port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes]
needs: nopy-expect: FX_EXPECT, which fx_oosf_body sets; Store, Repo and the frame's board are on main; the epics this one waits on (port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes): this epic is planned ahead of them, so every story waits until they land
touches: [internal/findingsopen/open.go, internal/findingsopen/open_test.go, internal/findingsopen/testdata/open.json, cmd/swarm/oosf.go, cmd/swarm/oosf_test.go, bin/ported/_out-of-scope-findings, tests/diff_fixtures_oosf_body.sh, tests/nopy_list.txt:oosf_body line, scripts/test-map.tsv:internal/findingsopen row]
estimate_lines: 260
easy: false
---

# Go that bash does not run yet: out_of_scope_findings in internal/findingsopen, and the binary's _out-of-scope-findings entry

Needs FX_EXPECT from nopy-expect. Go that bash does not run yet: retro-port switches both callers and deletes the bash. Planned ahead of its dependency epics (2026-12-04): it waits until foundation-exit, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes and port-board-readers land.
New rules package internal/findingsopen, Open(store, repo, findings, board, since), as out_of_scope_findings (bin/lib/reports.sh:95-115):
- findings.tsv's rows split as awk -F'\t' splits them (a short row's missing fields are empty), the newest row per text wins, and it is kept when it is a decline with reason out-of-scope or deferred and its day is since or later, newest first, as `<reason> TAB <day> <kind> <pr>: <text>`;
- dropped when a board story file holds the text as a fixed string (Store.Glob stories/*.md, then ReadFile). With no story file grep matches nothing, and an empty text matches any file;
- dropped when the board is in git and `git log --all -1 --since="<day> 00:00" -S<text> --format=%h -- stories` names a commit. A git that fails or is cut keeps the line, as `2>/dev/null` does: the reader returns failed apart from absent, and Open keeps the line on both;
- the default since is IDLE_FINDING_DAYS 30 days before today's local date, from the real clock (clock.Real). bash's `date -v-30d` ignores SWARM_DASH_NOW, so a pinned clock would change output. A since that is not YYYY-MM-DD dies with today's text.
Git through iface.Repo.Run with OOSF_GIT_SECONDS 30 s (none today). Entry `_out-of-scope-findings <findings> [<day>]` in cmd/swarm/oosf.go, the board from the frame. Marker bin/ported/_out-of-scope-findings. It writes nothing and only binary_run will run it, so it stays out of READ_ONLY_COMMANDS, as _ci-gate does. The Go test outlives the bash: each want is recorded from the bash function over the same files into internal/findingsopen/testdata/open.json. Cases: a later fixed row, an 8- and a 9-field row, a short row, an empty text, a text a story carries, a story added on another branch since the day, one added before it, a board not in git, and a git that fails. Body fixture fx_oosf_body in tests/diff_fixtures_oosf_body.sh, over findings rows on a named day, so neither side reads the clock, two-tree, both trees running the same read: on a tree without bin/ported/_out-of-scope-findings it runs that tree's own bash out_of_scope_findings, a `bash -c` that evals the function's lines from bin/lib/reports.sh, with IDLE_FINDING_DAYS (sed over them) with the frame's values set, so the base runs its bash and not a copy; on a tree with the marker, the tree's binary directly as `_out-of-scope-findings ...` with the SWARMDEV_ frame the fixture sets, never through swarm.sh, whose frame starts awk (port-frame's). Stdout, stderr, exit and calls are all compared, nothing dropped. Once this PR merges every base has the marker, so the bash side runs only in this PR's own run. tests/diff_run.sh sources the fixture files by glob, so no test names this one and it adds no docs/port/tests.tsv reach (tests/port_tests_list_test.sh:15). It sets FX_EXPECT to an out-of-scope line (nopy-expect). tests/nopy_list.txt gains `oosf_body python3 awk sed perl`.

**Done when:**
- (1) The Go test passes, each want as the bash gave it.
- (2) tests/diff_run.sh --base <base> <head> is clean on fx_oosf_body, and tests/nopy_test.sh passes with its line.
- (3) On a worktree copy without .git, the Go test goes red when the oldest row per text wins, when a failed git drops the line, and when the window counts from SWARM_DASH_NOW; and tests/nopy_test.sh and the fixture's diff go red with the entry dropped from the table, its marker kept. The PR quotes the FAIL lines.
- (4) go test ./... and scripts/select-tests.sh --run pass.
