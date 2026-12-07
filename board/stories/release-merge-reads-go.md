---
kind: code
status: blocked
epic: port-release
risk: high
port: true
depends_on: [patch-rules-go, readers-exit]
needs: patch-rules-go: Deps and gitBound; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/release/mergereads.go, internal/release/mergereads_test.go, internal/release/testdata/mergereads.json]
estimate_lines: 250
easy: false
---

# Go that nothing runs yet: the release's base read, its merge-queue read and its first-parent check

Needs patch-rules-go (port-release-gates): Deps (Repo, Host, the project dir) and gitBound. Listed for the user (carve-out): it ports release checks. Ports rule for rule, each line as bash prints it: Base, release_base (bin/lib/merge.sh:3650): the fetch of origin/<base> through a func the caller gives (base.Fetch, which the lead has base-port export: contradictions), then `git rev-parse --verify -q origin/<base>^{commit}`; it fails when either does. QueueEmpty, release_queue_empty (:3667-3678): the GraphQL query text; the PRs other than <pr> as #n and `<k> more` past the first 100; its three refusal texts. bash ran gh with 2>&1 and took the merged text's last line, and parsed the merged text; iface.GhResult keeps the two apart, so a failed read names stderr's last line, else stdout's (gh writes its error after any body), and a read that exits 0 with any stderr text refuses as an answer with no queue entries, as the merged text then was not JSON (contradictions). The read is bounded, as bash's was not (contradictions). Parent, release_parent (:3685-3699): the merge commit's first parent read within PARENT_READ_WAIT (30 s); equal to RELEASE_BASE passes; else, for a 40-hex parent, the fetch through the func with its failure ignored (as `|| true`, :3690), then `git log --format=%h <base>..<parent>` joined by spaces in the why, or the range `<base7>..<parent7>` when git log fails or prints nothing (:3692); else the unreadable why. It returns the why; the caller logs it and prints the warning. Unexported names start with mergereads. Testdata recorded from the bash into internal/release/testdata/mergereads.json, from a fake gh that writes to both streams for the queue cases.

**Done when:**
- `go test ./internal/release/` passes, each want as the bash gave it, through a fake CodeHost and a git fixture: the queue empty; holding only <pr>; holding two others; 101 entries; an answer with no entries; gh failing with a body on stdout and an error on stderr; gh exiting 0 with a stderr warning; the parent equal; another commit (the commits between, short SHAs); the fetch failing while git still reads them (named); git log failing (the range); unreadable; Base with the fetch failing and with rev-parse failing.
- On a worktree copy without .git each break fails a case, and the PR quotes the FAIL lines: totalCount ignored; the parent compared with the head; Parent returning the unreadable why when the fetch fails; a successful read with stderr text accepted.
- `go test ./internal/layers/` passes.
