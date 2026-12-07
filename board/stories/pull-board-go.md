---
kind: code
status: blocked
epic: port-board-pr
risk: high
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/boardpull/pull.go, internal/boardpull/pull_test.go, internal/boardpull/testdata/pull/, scripts/test-map.tsv:internal/boardpull pull row]
estimate_lines: 290
easy: false
---

# Go that nothing runs yet: reconcile's fast-forward pull of the main checkout, in internal/boardpull

Needs no story: the key rules, the board-path matcher, the state write and the bounds come from the caller, so this lands beside pull-keys-go in wave 1. risk high: it checks out, removes and puts back files in the user's main checkout, and a failed pull must change nothing. internal/boardpull/pull.go (no package comment; every unexported name starts with pull): Pull, rule for rule from pull_board_repo (bin/lib/lifecycle.sh:401-469) with blob_of and put_back. Its input PullIn holds Repo, Store, NetBound for the fetch, LocalBound for every other git call, Project, BoardRel, BoardPaths, and funcs for KeysOnly, KeyMoves, KeysMeetBase and BoardStory, for the board-path match (merge.OnBoard, which pull-switch passes), for the state write and for the incident line. The steps: fetch ('cannot fetch; pull it by hand'); nothing to pull; local commits (their short SHAs); the incoming names (diff --name-only --no-renames); each tracked change the pull touches sorted into stop, meet or keys by KeysOnly and KeysMeetBase. A stop logs its pull-failed incident once while the same stop lasts (.swarm/pull-failed), with slug= when it names one story file. Its why splits board files (under BOARD_REL, or for a board at the root on its paths through the match func), other files and meet files, in bash's words. Each keys file's bytes and its state's are kept as blobs (hash-object -w --no-filters) before its keys move into state and the file is checked out, and are put back on a failure. Untracked board files whose bytes are upstream's are removed. Then merge -q --ff-only @{upstream}: every change is put back when git refuses it or the bound kills it. .swarm/pull-failed is removed, and each given key gets its line and its key-dropped incident. Incidents are internal/events lines (incident, target -, slug= as record_incident gives it for no agent). No caller yet: pull-switch wires it. Testdata recorded from the bash over a clone and its bare origin; the test's key-rule funcs give, for each fixture file, the answer bash's key rules gave (pull-switch's fixtures check the real ones together). scripts/test-map.tsv gains a row for this story's files.

**Done when:**
- (1) go test ./internal/boardpull/ passes with each want recorded from the bash: a fetch that fails; nothing to pull; local commits; a changed board file and a changed file outside the board; the same stop twice (one incident) and then another; a keys-only edit moved to state; one whose upstream changes depends_on; a dropped status (its line and incident); an untracked board file with upstream's bytes removed, and one with other bytes kept; a merge git refuses, and one past its bound, each with every file and state put back; a board at the root. (2) On a worktree copy without .git, FAIL lines with put_back skipped on a refused merge, with a meet file let through, and with the pull-failed incident logged on every call; the PR quotes them. (3) gofmt -l . prints nothing; go vet ./... and go test ./... pass.
