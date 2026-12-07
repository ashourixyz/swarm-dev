---
kind: code
status: blocked
epic: port-hooks
port: true
depends_on: [readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers]
needs: the epics this one waits on (readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers): this epic is planned ahead of them, so every story waits until they land
touches: [internal/ghshim/doc.go, internal/ghshim/log.go, internal/ghshim/log_test.go, internal/ghshim/realgh.go, internal/ghshim/realgh_test.go, internal/ghshim/testdata/log/, scripts/test-map.tsv:internal/ghshim row]
estimate_lines: 260
easy: false
---

# Go finds the real gh and writes the shim's log line and its trim, with no caller yet

Needs nothing from this epic or another. New rules package internal/ghshim, with no caller: ghshim-switch wires it. This story owns the package's doc.go; ghshim-cond-go and ghshim-reply-go add files with no package comment. (1) RealGh(PATH): the first folder on PATH, not empty and not ending /gh-shim, that holds an executable gh which is not a folder (bin/gh-shim/gh:52-59), read through iface.Store; with none, the 127 line (:59) word for word. (2) LogLine: the 7 columns of :238-299. The time from internal/clock; agent SWARM_GH_CALLER else SWARM_AGENT else -; via; the subcommand by word() (the first word that is not a flag, -R/--repo's value skipped, ? when it is not a lowercase word), `api <path>` with a full URL cut to its path and each segment holding a digit as :id, the second word for the listed groups; the budget (graphql, rest, none, or 304 for a served kept answer); many (paginate, watch, run watch, else -); the exit code. Tabs, LF and CR in agent and via become spaces. The caller passes the variables' values, so the package names none. (3) Trim(log, keep): past keep lines, keep the newest keep, through a temp file renamed over the log, best effort (:301-307). The caller draws the one-in-every chance and reads SWARM_GH_TRIM_EVERY and SWARM_GH_LOG_KEEP as :60-62 does. A log that cannot be written is an error the caller ignores. Go testdata records the bash's line for each case.

**Done when:**
- (1) go test ./internal/ghshim/ passes, each line as the bash wrote it: pr view, pr diff (rest), api graphql, the GHES full URL forms, api with {owner}, -R o/r pr list, run watch, --paginate, --help, --version alone, bare gh, auth token, search issues, a tab in SWARM_GH_VIA; RealGh skipping an empty entry, a /gh-shim folder, a folder named gh and a gh that is not executable. (2) On a worktree copy without .git, the test goes red with -R's value not skipped, with a segment holding a digit kept, and with the trim keeping the oldest lines; the PR quotes the FAIL lines. (3) gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
