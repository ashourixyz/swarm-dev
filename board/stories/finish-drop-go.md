---
kind: code
status: blocked
epic: port-board-writers
risk: high
port: true
depends_on: [grants-port, hld-plan-go, board-lists-go, base-port, readers-exit]
needs: grants-port: item_file's Go copy. hld-plan-go: hld_epics in internal/hld. board-lists-go: SlugList. base-port: internal/base's base read.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/boarditem/boarditem.go, internal/boarditem/boarditem_test.go, internal/boarditem/testdata/, docs/port/fields.tsv:epic-hld row, docs/port/fields.tsv:hld-planned row, docs/port/fields.tsv:hld-status row]
estimate_lines: 300
easy: false
---

# Go that nothing runs yet: finish's and drop's checks and board-PR delete, in internal/boarditem

Needs grants-port's Go item_file, hld-plan-go's hld_epics (internal/hld), board-lists-go's SlugList and base-port's internal/base. Planned ahead of its dependency epics (2026-12-06): it waits on readers-exit and the epics before it. Reuses frontmatter's GetFMText (on main) and next_step's Go worktree_for, hld_pr_open and is_escalated, which port-next adds (contradictions: the lead names the slugs before this story is written). risk high: these rules delete board files, worktrees and branches, local and on origin. New rules package internal/boarditem, rule for rule from bin/lib/board.sh: Finish (finish_item, :3059), Drop (drop_story, :3181), HLDUnfinished (:3078), RemoveItem (:3095) and Unstart (:3135). It takes three things from the caller, so it waits on none of their stories: DeleteItem (state-drop-port's), the board PR's Start(name) and Open(name, title, body file) (port-board-pr's Go board_pr), and the git bound (writer-bounds' REMOVE_WAIT, 60 s). Git goes through iface.Repo: cat-file -e, ls-tree and show on origin/<base>, rm, worktree remove, branch -D, ls-remote and push --delete. The body file is made with Store.CreateExclusive under TMPDIR and removed after, as mktemp's was. docs/port/fields.tsv's epic hld (:38), hld planned (:46) and hld status (:47) rows point read_by at the Go in place of remove_item and hld_unfinished. Testdata is recorded from the bash over fixture boards and a local bare origin, and the PR shows that run.

**Done when:**
- (1) go test ./internal/boarditem/ passes with each want recorded from the bash: finish of a story and an epic on a board outside the repo (deleted: line, DeleteItem called); an HLD that is a draft, superseded, unplanned, and with epics left; an earlier run's finish worktree unstarted; a file not on origin's base; an HLD gone from, or unfinished on, origin's base; git rm failing; Open failing (Unstart runs, the body file is removed); drop of an escalated story and a refused plain one. (2) On a worktree copy without .git, FAIL lines with the HLD check reading the worktree in place of origin's base, with Unstart skipped on a refusal, and with the body file left; the PR quotes them. (3) The PR adds no Go copy of worktree_for, hld_pr_open or is_escalated: it calls the ones port-next added. tests/port_fields_test.sh passes. gofmt -l . prints nothing; go vet ./... and go test ./... pass.
