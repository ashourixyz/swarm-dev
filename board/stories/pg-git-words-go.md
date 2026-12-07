---
kind: code
status: blocked
epic: port-guard
risk: high
port: true
depends_on: [readers-exit, port-merge, port-upgrade]
needs: the epics this one waits on (readers-exit, port-merge, port-upgrade): this epic is planned ahead of them, so every story waits until they land
touches: [internal/guard/words.go, internal/guard/words_test.go, internal/guard/testdata/words.json]
estimate_lines: 240
easy: false
---

# Go that no hook runs: the guard's readers of gh and git arguments

Needs no story. risk high: the merge guard. Pure functions over words, ported to internal/guard/words.go: gh_words, reads_only, clean_args, long_option, restore_args and dry_run (hooks/merge-guard.sh). Each reads its words as the Python does: a separate -R or --repo takes a value; clusters split; -e and --exclude are joined to their pattern; -s and --source take the rest of the word or the next one; long options may be cut short (--dry for --dry-run, but never a bare --); the last of -n and --no-dry-run wins; dry_run drops -i, -q and --no-dry-run and keeps -f. Wave 1 shares the package with six other stories: every test helper and fake this story adds is named for its file, and it uses none from a story it does not depend on. Go tests over internal/guard/testdata/words.json, recorded from the Python functions, with each rule above as a case. The PR body carries the recording script verbatim and names the python3 version it ran. Break points: long_option taking `--` alone; restore_args reading -sHEAD's source from the next word; dry_run keeping -i.

**Done when:**
- (1) go test ./internal/guard/ passes, each want as the Python gave it; gofmt -l . prints nothing; go vet ./... and go test ./internal/layers/ pass. (2) The recording script, rerun on the PR's base tree, writes testdata/words.json byte for byte. (3) On a copy of the package, each break point turns a named case red; the PR quotes the FAIL lines.
