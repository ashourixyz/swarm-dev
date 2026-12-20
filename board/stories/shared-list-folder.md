---
kind: code
status: blocked
epic: shared-pr-read
fix: true
depends_on: [shared-login-dir]
needs: shared-login-dir: ghEnvShared, the private folder for one host, login and config, and SWARM_SHARED_CACHE set empty in the tests
touches: [internal/watch/reads.go:Reads, internal/watch/reads.go:REST, cmd/swarm/watch.go:loop, tests/watch_cache_test.sh:two-board cases, docs/port/locks.tsv:poll-cache lock row, docs/reference-logs.md:§ Flow and features poll-cache paragraph, docs/reference-building.md:§ Building watch poll-cache lines]
estimate_lines: 220
easy: false
---

# Watches of one repo under one login share its REST open-PR list across boards

This story needs shared-login-dir's ghEnvShared, the private folder for one host, login and config, and its SWARM_SHARED_CACHE set empty in the tests.

watch.Reads gains `Shared func() string`, which cmd/swarm/watch.go:loop fills with ghEnvShared.
It is called on every list read, never once for the watch's life (watch.go:362-383 builds Reads once), so after `gh auth switch` the next read goes to the new login's folder.
REST's list read (internal/watch/reads.go:317-318) goes through the poll cache in that folder when it is not "", else in PollCache as today.
The check-runs reads stay in PollCache, as next's queued: lines read them there (bin/lib/merge.sh:3232), and EpicList stays uncached (internal/watch/epic.go:30-33).

Docs:
- docs/reference-logs.md:422-434 and docs/reference-building.md:798 say where the open-PR list is kept, that boards share it under one host, login and gh config folder, and that `SWARM_SHARED_CACHE=` turns the sharing off.
- docs/port/locks.tsv:69's poll-cache lock row also names the machine-wide folder's lock, `<root>/<host>/<login>-<c>/<key>.lock`.

**Done when:**
- tests/watch_cache_test.sh, REST path (its stub answers no GraphQL): two `watch --epic` runs from two projects whose origin is o/svc, one GH_CONFIG_DIR whose hosts.yml names user tester for github.com, and SWARM_SHARED_CACHE in the test's root, make one `api --paginate repos/o/svc/pulls?` read per poll between them in the stub's log.
- The same pair with two hosts.yml files naming two logins makes two list reads per poll, one per watch. So does the pair with GH_HOST=ghe.example on one watch and a ghe.example block in its hosts.yml.
- With hosts.yml's user changed from tester to other between two polls, the next list read goes to other's folder, and the stub's log shows a read for it.
- A watch with SWARM_SHARED_CACHE unset and HOME at a temp dir keeps its list under `$HOME/.swarm/poll-cache/github.com/`. With SWARM_SHARED_CACHE as tests/test_helpers.sh leaves it, nothing appears under that HOME, and the list entry is in the project's .swarm/poll-cache.
- tests/watch_cache_test.sh's one-project cases pass unchanged.
- Each new case fails with its rule broken, in a worktree copy without .git, and the PR quotes the FAIL lines.
