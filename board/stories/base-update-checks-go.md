---
kind: code
status: blocked
epic: port-merge-base
risk: high
port: true
depends_on: [ci-gate-go-behind, merge-deps-context, readers-exit, port-wait-pr]
needs: ci-gate-go-behind: the merged mode, run in-process. merge-deps-context: Deps.Context, the deadline each read runs under.; the epics this one waits on (readers-exit, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [internal/merge/basecheck.go, internal/merge/basecheck_test.go]
estimate_lines: 260
easy: false
---

# Go that nothing runs: merge's checks on the head GitHub made by merging the base in

Needs the merged mode run in-process (ci-gate-go-behind; merge-deps-context's switch implies it) and Deps.Context (merge-deps-context). Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit, port-wait-pr and the epics before them. risk high: it decides whether merge waits on and merges a head no review read. internal/merge/basecheck.go, rule for rule from merge_base_update's checks after the head moved (bin/lib/merge.sh:784-813). NewHeadCheck takes the repo, head, new, base, the URL and the wait, and gives ok with the second parent, or the refusal word for word, each starting `base merge unchecked: <url>'s head moved from <head7> to <new7>`: new is no 40-hex SHA; gh cannot read the commit; the committer is not web-flow, or the signature not verified True (`-` for a missing login); the parents are not <head> then one SHA; gh cannot read the base's tip; the second parent is not the tip and the compare cannot be read, or is neither ahead nor identical; then the merged mode: 1 (its output in the text), cut by the deadline (the `did not say within <n>s` text, read from the context, since a cut in-process mode does not exit 142), any other end (its error). ShortSHAs, short_shas' rule (merge.sh:1499), is exported here as the copy port-merge's Go reuses; bash short_shas keeps its other callers until then. gh through CodeHost.Run under the deadline.

**Done when:**
- Go tests through a stub host, each want recorded from the bash with the commands in the PR: accepted with the tip as second parent, and with a compare ahead and identical; a head that is no SHA; the commit unreadable; the committer wrong; the signature unverified; three parents; a first parent not <head>; the base tip unreadable; the compare unreadable, and behind; the merged mode red, past its deadline, and unreadable; ShortSHAs over none, one and three SHAs.
- Each goes red on a worktree copy without .git with one rule broken (the verified check dropped, compare's identical refused, the deadline read as an error); the PR quotes the FAIL lines.
- gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
