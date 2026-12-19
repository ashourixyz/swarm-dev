---
kind: code
status: blocked
epic: port-reconcile
risk: high
port: true
depends_on: [story-note-go, conductor-note-port, nopy-expect, readers-exit, port-tell]
needs: story-note-go: StoryNote. conductor-note-port: Note and its wiring. nopy-expect: FX_EXPECT.; the epics this one waits on (readers-exit, port-tell): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/story_note.go, cmd/swarm/story_note_test.go, bin/ported/_story-note, bin/lib/merge.sh:story_note, tests/diff_fixtures_story_note.sh, tests/nopy_list.txt:story_note_body line, docs/port/exit-codes.tsv:_story-note rows, scripts/test-map.tsv:cmd/swarm/story_note.go row]
estimate_lines: 160
easy: false
---

# story_note runs in Go, and bash's story_note is one binary_run line

Needs story-note-go's StoryNote, conductor-note-port's Note and newConductorNote wiring, and nopy-expect's FX_EXPECT. P2's port PR for story_note. Entry `_story-note <url> <target> <group> [why]` with its marker, in cmd/swarm/story_note.go, reached by binary_run; StoryNote calls Note in-process. Bash story_note (bin/lib/merge.sh:1719-1770) becomes one binary_run line, so merge_pr's call (:1525) and merge_landed's (:1561) do not change; merge-calls-swap swaps them. Body fixture fx_story_note_body in tests/diff_fixtures_story_note.sh with FX_EXPECT.

**Done when:**
- (1) story_note is one binary_run line. (2) tests/diff_run.sh --base <the tree before> <head> is clean for fx_merge_direct, fx_merge_queue, fx_merge_red_main and fx_story_note_body. (3) tests/merge_note_test.sh and merge_test.sh pass. (4) On a worktree copy without .git, fx_merge_direct differs with the why argument dropped from the shim; the PR quotes the diff lines. (5) tests/nopy_test.sh passes with `story_note_body python3 awk sed perl`, its FX_EXPECT met. gofmt -l . prints nothing; go vet ./... and go test ./... pass, the layer checks included. shellcheck and make check pass; scripts/select-tests.sh --run passes.
