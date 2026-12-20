---
kind: code
status: blocked
epic: shared-pr-read
fix: true
depends_on: [pollcache-share, shared-list-folder]
needs: pollcache-share: merge.Share.Read, bounded by the caller's ctx, with a pinnable Now. shared-list-folder: watch.Reads.Shared, called on every list read, and its two-board cases in tests/watch_cache_test.sh
touches: [internal/watch/reads.go:ListArgv, internal/watch/reads.go:GraphQL, internal/watch/reads_test.go:GraphQL share cases, tests/watch_cache_test.sh:GraphQL path, scripts/allow/stage-3/shared-graphql-list.md, docs/reference-models.md:§ Settings watch_poll, docs/reference-building.md:§ Building GraphQL poll line]
estimate_lines: 280
easy: false
---

# Watches of one repo under one login share its GraphQL open-PR list, at most once a watch_poll

This story needs pollcache-share's merge.Share.Read, bounded by the caller's ctx, with a Now a test pins. It needs shared-list-folder's watch.Reads.Shared, called on every list read, and its two-board cases in tests/watch_cache_test.sh.

Add `ListArgv(owner, name string) []string` in internal/watch/reads.go, the GraphQL list's argv (`api graphql -f query=<readsGraphQL> -f o=<owner> -f r=<name>`).
GraphQL (internal/watch/reads.go:142-156) builds its call from ListArgv, and keys the cache by it, so the key and the argv cannot drift.
The query itself is unchanged, so internal/watch/testdata/reads/graphql.query stays as it is.

GraphQL reads through `merge.Share{Store, Dir, Age: Share, Pid, Pause, Now}`.
Dir is Shared(). When that is "", the login cannot be told (a GH_TOKEN, no hosts.yml), so the GraphQL list is read uncached, as today: never through the project's PollCache, whose key holds no login, so two tokens on one board never share a reply.
- fetch runs r.Plain under the cut bound as today, and returns an error for any run that does not exit 0, so a failed, cut or unstarted run is never kept, and readsRunWhy gives its reason as today.
- A wait on another reader's lock that the bound cuts gives readsCut's reason, and the parent ctx's end still returns ctx's error.
- A reply that exited 0 is kept whole, rateLimit block and all. A watch that takes it keeps that budget in its own .swarm/gh-rate, as loopRead does (internal/watch/loop.go:218-220): the budget is the login's, so it holds for every board, up to one watch_poll old.
- A reply past one page is kept too, so the other boards take that failure without spending points and fall back to the shared REST list.
- Reads gains the cache's Now (nil is real), for the Go test.

The epic's Done when 3, a wait-pr or wait that reads no PR head the copy holds, is not met by this story; decide-done-when-3 asks the user to restate it.
This story's PR lists each read of a PR's head that wait-pr and wait still make themselves, and why, as that Done when's second sentence asks: wait-pr's per-PR GraphQL checks query (internal/merge/poll.go pollGQLRead), its REST head read (internal/waitpr/head.go:54-72), wait --past's `gh pr view` (bin/lib/agents.sh:1129-1146), and wait --lead's heads readers (internal/prqueue/heads.go).

Docs:
- docs/reference-models.md:301-312 (watch_poll) says the GraphQL list is shared per repo under one host, login and gh config folder, so its cost grows with repos and logins, not with watches. The per-watch sum and the 54-watch example go, or are restated per login.
- docs/reference-building.md:797 ("A GraphQL poll is never shared") states the shared rule, and keeps "never conditional".

**Done when:**
- tests/watch_cache_test.sh's gh stub answers the GraphQL list (the shape of internal/watch/testdata/reads/graphql_list.json), and its claims run on the GraphQL path: two `watch --epic` runs from two boards under one login make one `api graphql` list read per poll between them in the stub's log.
- On that path, two logins make two reads per poll, and so does GH_HOST=ghe.example on one watch. Two watches of one board with two different GH_TOKEN values make two, and nothing is written for either.
- A failed GraphQL read (HTTP 502) is not kept: the other watch reads again, and each says its REST fallback once. A head that moves is listed on the next poll. ON=0.2 and allow's write-by-rename stay (https://github.com/ashourixyz/swarm-dev/pull/1119).
- The REST-path cases from shared-list-folder still pass, run by a stub that refuses GraphQL.
- internal/watch/reads_test.go, the cache's Now pinned: a second GraphQL call within Share seconds takes the copy and starts no gh. At Share seconds it reads again. A run that exits non-zero, or one the bound cuts, is not kept. The taker gets the same rows and budget as the reader. GraphQL's argv equals ListArgv's.
- diff-run passes. If a fixture now takes a kept list, scripts/allow/stage-3/shared-graphql-list.md names each line that differs; with none, the PR says so and adds no entry.
- The speed job counts no more process starts on watch_finished or watch_waiting.
- The PR lists the head reads wait-pr and wait still make, as above.
- Each new case fails with its rule broken, in a worktree copy without .git, and the PR quotes the FAIL lines.
