---
kind: code
status: blocked
epic: port-board-pr
risk: high
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/boardpull/doc.go, internal/boardpull/keys.go, internal/boardpull/keys_test.go, internal/boardpull/testdata/keys/, scripts/test-map.tsv:internal/boardpull keys row]
estimate_lines: 260
easy: false
---

# Go that nothing runs yet: which board edits reconcile's pull may move into board state, in internal/boardpull

Needs no story. risk high: these rules decide which of the user's uncommitted board edits the pull checks out. New rules package internal/boardpull with its doc.go, rule for rule from bin/lib/lifecycle.sh:289-346 and :377-399. KeysOnly (keys_only): HEAD's bytes and the file's compare equal once every SET_FM_KEYS line of the front matter is dropped. KeyMoves (key_moves): each SET_FM_KEYS key whose value, read through the item's state, differs from HEAD's, with status and prs left out when the upstream changes either. With given, it gives instead the status and prs values the checkout drops for a different incoming one: (none) for an empty one, and none when the incoming status is done over review, building or held. KeysMeetBase (keys_meet_base): the upstream keeps the file and changes its depends_on, or sets a moved key to another value than the one moved. BoardStory (board_story): the slug of one story file under the board, nothing for any other path. SET_FM_KEYS is frontmatter.SetFMKeys and the values are read with internal/frontmatter's Reader, both on main, so neither is copied. git show HEAD:<p> and @{upstream}:<p> run through iface.Repo under the bound the caller gives (PULL_LOCAL_WAIT's). It shares internal/boardpull with pull-board-go, which lands in either order: this story owns doc.go, and every unexported name here starts with keys, so the two never declare one name. No caller yet: pull-switch wires it to pull-board-go's Pull. Testdata recorded from the bash over a clone and its bare origin. scripts/test-map.tsv gains a row for this story's files.

**Done when:**
- (1) go test ./internal/boardpull/ passes with each want recorded from the bash: a keys-only edit to a story and to an epic; an edit to the body; a key line after the front matter; a value in state newer than the file's; the upstream changing status, prs and depends_on; a moved key set upstream to the same value and to another; given with done over review and over ready; an empty value; BoardStory on a story, an epic, the README, a nested path and a name with a space. (2) On a worktree copy without .git, FAIL lines with KeysOnly dropping key lines past the front matter, with given ignoring the done-over-review rule, and with KeysMeetBase ignoring depends_on; the PR quotes them. (3) gofmt -l . prints nothing; go vet ./... and go test ./... pass.
