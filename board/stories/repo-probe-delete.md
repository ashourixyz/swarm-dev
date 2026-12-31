---
kind: code
status: ready
port: true
depends_on: []
touches: [internal/iface/iface.go:Repo.Probe, cmd/swarm/dropped_test.go, cmd/swarm/findings_test.go, cmd/swarm/grants_test.go, cmd/swarm/lead_bases_test.go, cmd/swarm/lead_stop_test.go, cmd/swarm/stable_reads_test.go, cmd/swarm/stable_test.go, cmd/swarm/stalls_test.go, cmd/swarm/story_text_test.go, internal/adapter/git/git.go, internal/allowrule/allowrule_test.go, internal/base/base_test.go, internal/base/refs_test.go, internal/boardpr/done_test.go, internal/boardpr/start_test.go, internal/boardpull/keys_test.go, internal/closepanes/tabs_test.go, internal/findings/findings_test.go, internal/finished/finished_test.go, internal/initproject/board_test.go, internal/merge/dropped_reads_test.go, internal/merge/prfetch_test.go, internal/mergeins/git_test.go, internal/outcomesjoin/join_test.go, internal/prqueue/repos_test.go, internal/release/origintag_test.go, internal/retro/reads_test.go, internal/reviewagent/athead_test.go, internal/story/story_test.go, internal/storytext/storytext_test.go, internal/waitagent/past_test.go]
estimate_lines: 200
easy: true
---

# The Repo interface loses its unused Probe

**Scope:**

`Repo.Probe` in internal/iface/iface.go has no caller: `grep -rn '\.Probe(' --include='*.go' .` finds only `signing.Probe`, another function, which stays. Found by the conductor of bash-tools-out.

- Delete the method from the interface, its implementation in internal/adapter/git/git.go, that implementation's own tests, and the method on every test double.
- Delete the `Probe` type, its constants and any helper or import that only this method used. Check each for another user first.
- Change no behaviour, and touch nothing else in those files.

**Done when:**
- `grep -rnE '\) Probe\(' --include='*.go' .` finds nothing, and `signing.Probe` still builds and passes its tests.
- `go vet ./...` passes, and CI is green.
- The diff only removes lines, apart from gofmt's realignment and imports.
