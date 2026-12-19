---
kind: code
status: blocked
epic: port-reconcile
port: true
depends_on: [state-drop-port, readers-exit, port-tell]
needs: state-drop-port: DeleteItem.; the epics this one waits on (readers-exit, port-tell): this epic is planned ahead of them, so every story waits until they land
touches: [internal/fixmain/reds.go, internal/fixmain/reds_test.go, internal/fixmain/testdata/reds/]
estimate_lines: 300
easy: false
---

# Go that nothing runs yet: the red-main log's readers and the retire of superseded fixes, in internal/fixmain

Needs state-drop-port's DeleteItem (the state and the story file, bin/lib/merge.sh:2086), not its state-only Drop. New internal/fixmain/reds.go, rule for rule from bin/lib/merge.sh:2079-2220 and :2299-2306: KeyReds (all, and live: those no main-green cleared since, a main-green naming no red clearing all before it); RedMains (each key's last live red, a superseded red giving way to the one covering it, oldest first); MainRed (the newest red whose fix-main story is buildable with no build); RetireFixes (each unstarted fix a newer red covers, or every one with `-`, deleted through DeleteItem with its event and retired: line); FixAncestry (1 only when the key's repo is the clone's origin, read within ANCESTRY_WAIT, the base fetched through a func when a red is missing, which mainfix-switch fills with internal/base's FetchBranch); FixUnstarted; FixSuperseded (ancestry in the clone, no network). Outcomes are read through internal/eventsoutcome, without their key=value tail. It takes one_off_started and buildable_story as funcs; port-next put them on main (internal/next's OneOffStarted and BuildableStory). This epic owns these rules: next and lead_bases, Go on main, reach them through bash until fix-reads-switch, said under contradictions. MainKey is fix-logs-go's. Its unexported package-level names start with its file's stem, so stories sharing the package cannot collide.

Re-read (2026-12-19, reread-port-reconcile, main 19ba193f): three rules changed or landed. FixUnstarted counts a one_off_started check that fails as started (bin/lib/merge.sh:2124-2129). FixMovable and FixOpen are new (:2135-2149): a movable fix is unstarted, buildable, with no held_for: and no lead hold (a hold read that fails counts as held), and FixOpen gives the base's red when its fix is movable; mainfix-go takes both as funcs. KeyReds gives an error for an events.tsv that cannot be read, since red_base refuses on it.

**Done when:**
- (1) Go tests on fixture events and a fixture repo cover: key_reds and live with greens naming a red and naming none; red_mains' supersede and order; main_red skipping an escalated or started fix; retire with `-` and by ancestry, the story file and its state both gone and a started fix kept; a red the clone lacks retiring nothing; fix_ancestry for another repo and for a missing red. (2) Each goes red on a worktree copy without .git with its rule broken; the PR quotes the FAIL lines. (3) For tests/events_tail_merge_test.sh's fixture events, KeyReds and RedMains give the bash's lines, recorded as testdata. gofmt -l . prints nothing; go vet ./... and go test ./... pass, the layer checks included.
- Go tests cover FixUnstarted with a failing started check, FixMovable's four refusals and a failed hold read, FixOpen with a movable and a held story, and KeyReds on an unreadable events.tsv. Each goes red on a worktree copy without .git with its rule broken; the PR quotes the FAIL lines.
