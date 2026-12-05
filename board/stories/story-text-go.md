---
kind: code
status: blocked
epic: port-reports
port: true
depends_on: [nopy-expect, port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes]
needs: nopy-expect: FX_EXPECT, which the body fixture sets; the epics this one waits on (port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes): this epic is planned ahead of them, so every story waits until they land
touches: [internal/storytext/storytext.go, internal/storytext/storytext_test.go, internal/storytext/testdata/cases.json, bin/lib/agents.sh:story_text, cmd/swarm/story_text.go, cmd/swarm/story_text_test.go, bin/ported/_story-text, tests/diff_fixtures_storytext.sh, tests/nopy_list.txt:storytext_body line, scripts/test-map.tsv:internal/storytext row]
estimate_lines: 210
easy: false
---

# story_text runs in Go as the binary's _story-text entry, and bash's story_text runs it

Needs FX_EXPECT from nopy-expect. Planned ahead of its dependency epics (2026-12-04): it waits until foundation-exit, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes and port-board-readers land.
outcomes, dataset and flow_sections read each story with story_text (bin/lib/agents.sh:1059-1064), and so does lifecycle.sh:1538. The Python copy in flow_lead_queue.py:87-93 (lq-go-board's StoryText) is another rule: it falls back to HEAD and drops bad bytes. So this is bash's rule, kept apart.
New rules package internal/storytext: Text(store, repo, board, slug) returns the board file's bytes, or else the version before the last commit that deleted stories/<slug>.md:
- `git -C <board> log --diff-filter=D -1 --format=%H -- stories/<slug>.md`, then `git show <c>^:./stories/<slug>.md`;
- both through iface.Repo.Run, with STORY_GIT_SECONDS 30 s (none today);
- it returns found, absent (no file and no deleting commit) and failed (git fails or is cut) as three results.
Entry `_story-text <slug>` in cmd/swarm/story_text.go prints the text, with marker bin/ported/_story-text. It is its own entry, not a `_reader` form: a marker must name an entry (cmd/swarm/frame_test.go:166-171), and _reader's one marker is on both trees once plugin-repo-go lands, so it cannot tell the base from the head. Only binary_run runs it, so it stays out of READ_ONLY_COMMANDS, as _ci-gate does. It exits 0 with nothing on absent and on failed, as story_text's `|| return 0` and `|| true` do. bash story_text becomes one `binary_run _story-text "$1"` line, so its four callers run the one copy (P3). A comparison test records bash story_text's output for each case as testdata, so the Go test outlives the bash: a board file with CRLF and no final newline, a byte that is not UTF-8, a story a merge deleted, one deleted twice, one never on the board, a board not in git, and a git show that fails. Body fixture fx_storytext_body in tests/diff_fixtures_storytext.sh, over a board story and a story a merge deleted, two-tree, both trees running the same read: on a tree without bin/ported/_story-text it runs that tree's own bash story_text, a `bash -c` that evals the function's lines from bin/lib/agents.sh (sed over them) with the frame's values set, so the base runs its bash and not a copy; on a tree with the marker, the tree's binary directly as `_story-text ...` with the SWARMDEV_ frame the fixture sets, never through swarm.sh, whose frame starts awk (port-frame's). Stdout, stderr, exit and calls are all compared, nothing dropped. Once this PR merges every base has the marker, so the bash side runs only in this PR's own run. tests/diff_run.sh sources the fixture files by glob, so no test names this one and it adds no docs/port/tests.tsv reach (tests/port_tests_list_test.sh:15). It sets FX_EXPECT to a line of the story's text (nopy-expect). tests/nopy_list.txt gains `storytext_body python3 awk sed perl`.

**Done when:**
- (1) The Go test passes, each want as the bash gave it.
- (2) tests/outcomes_test.sh, dataset_test.sh, flow_test.sh and the step-up brief's test pass through the binary.
- (3) tests/diff_run.sh --base <base> <head> is clean on fx_outcomes and fx_storytext_body, and tests/nopy_test.sh passes with its line.
- (4) On a worktree copy without .git, the Go test goes red when Text reads the deleting commit's own tree, not its parent's, and when a failed git is read as absent; and tests/nopy_test.sh and the fixture's diff go red with the _story-text entry dropped from the table, its marker kept. The PR quotes the FAIL lines.
- (5) go test ./... and scripts/select-tests.sh --run pass.
