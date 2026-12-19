---
kind: code
status: blocked
epic: port-reconcile
port: true
depends_on: [pr-stories-go, readers-exit, port-tell]
needs: pr-stories-go: the internal/storyprs package.; the epics this one waits on (readers-exit, port-tell): this epic is planned ahead of them, so every story waits until they land
touches: [internal/storyprs/words.go, internal/storyprs/words_test.go, cmd/swarm/pr_words.go, bin/ported/_pr-words, bin/lib/lifecycle.sh:pr_words, tests/diff_fixtures_pr_words.sh, tests/nopy_list.txt:pr_words_body line, docs/port/exit-codes.tsv:_pr-words rows, scripts/test-map.tsv:internal/storyprs/words.go row]
estimate_lines: 150
easy: false
---

# pr_words runs in Go, the one lossless splitter of a prs: value, and bash's pr_words runs the binary

Needs pr-stories-go's internal/storyprs, which this joins in a file of its own. No planned story ports pr_words (bin/lib/lifecycle.sh:4070), and pr-stories-go's rules fold case and leading zeroes, which review --head must not (it compares exact URLs). P2's port PR for pr_words: internal/storyprs/words.go Words(value), rule for rule (brackets, commas, quotes, blanks, each URL kept as written). Entry `_pr-words` reads the value on stdin, with its marker, reached only by binary_run; bash pr_words becomes one binary_run line, so its callers (review_heads, bin/lib/board.sh:1792, and story_prs, bin/lib/lifecycle.sh:4077) do not change. Body fixture fx_pr_words_body in tests/diff_fixtures_pr_words.sh with FX_EXPECT; tests/nopy_list.txt gains `pr_words_body python3 awk sed perl`. Its unexported package-level names start with its file's stem, so stories sharing the package cannot collide.

**Done when:**
- (1) bash pr_words is one binary_run line. (2) Go tests cover brackets, commas, quotes, mixed case and leading zeroes kept, an empty value and two URLs; each goes red on a worktree copy without .git with its rule broken, and the PR quotes the FAIL lines. (3) tests/diff_run.sh --base <the tree before> <head> is clean for fx_pr_words_body; tests/nopy_test.sh passes, its FX_EXPECT met. gofmt -l . prints nothing; go vet ./... and go test ./... pass, the layer checks included. shellcheck and make check pass; scripts/select-tests.sh --run passes.
