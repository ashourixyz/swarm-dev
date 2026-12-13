---
kind: code
status: ready
epic: hold-reasons
touches: [tests/grants_test.sh:board outside a repo - prs: in the state file]
estimate_lines: 70
easy: true
---

# Pin that grants finds a story whose prs: is only in its state file, on a board outside a repo

The trace for https://github.com/ashourixyz/swarm-dev/issues/2041. A tests/grants_test.sh case: a board outside a git repo (BOARD_IN_REPO=0, bin/swarm.sh:574); story s under an agreed HLD granting stories and merge, with `repo:` naming a sibling repo and no prs: in its front matter; its PR only in .swarm/board-state/stories/s, as swarm.sh review writes it (bin/lib/board.sh:1935-1937). Write it through swarm.sh review where the test's gh stub allows, so the real writer is tested. Expected to pass with no code change: storyprs reads the state file before the front matter (internal/storyprs/storyprs.go:27-31). If (1) cannot pass, stop and close the story impossible, saying what grants printed. The lead then plans the story/<slug> branch fallback as its own risk: high story in storyprs.Stories (shared by cmd/swarm/reader_prhld.go:118, lead_plans.go:319 and reader_storyprs.go:40), and lists it for the user on its board PR, where it waits for their go. The HLD rejects the fallback as a default, since any branch of that name would take the story's grant (HLD:417). The PR body says which way it went, for the lead's note on 2041. Test only, no docs. Put the case beside the board-repo cases, not at the file's end: grants-held-lines edits the same file and rewrites check (2).

**Done when:**
- (1) tests/grants_test.sh: on a board outside a git repo, `grants <PR URL>` for a story whose prs: is only in its state file prints exactly the HLD's file and its two grants, one a line, in the form the board-repo cases expect, exit 0.
- (2) With that state file's prs: line gone, the same call prints exactly `none`, exit 0, as it does today; grants-held-lines turns this into its held: line.
- (3) On a worktree copy without .git, making storyprs read the front matter alone turns (1) red; the PR quotes the FAIL line.
