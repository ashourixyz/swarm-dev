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

Needs nothing from this epic or another. New rules package internal/ghshim, with no caller: ghshim-switch wires it. This story owns the package's doc.go; ghshim-cond-go and ghshim-reply-go add files with no package comment. (1) RealGh(PATH): the first folder on PATH, not empty and not ending /gh-shim, that holds an executable gh which is not a folder (bin/gh-shim/gh:58-65), read through iface.Store; with none, the 127 line (:65) word for word. (2) LogLine: the 7 columns of :257-318. The time from internal/clock; agent SWARM_GH_CALLER else SWARM_AGENT else -; via; the subcommand by word() (the first word that is not a flag, -R/--repo's value skipped, ? when it is not a lowercase word), `api <path>` with a full URL cut to its path and each segment holding a digit as :id, the second word for the listed groups; the budget (graphql, rest, none, or 304 for a served kept answer); many (paginate, watch, run watch, else -); the exit code. Tabs, LF and CR in agent and via become spaces. The caller passes the variables' values, so the package names none. (3) Trim(log, keep): past keep lines, keep the newest keep, through a temp file renamed over the log, best effort (bin/gh-shim/gh:320-326). The caller draws the one-in-every chance and reads SWARM_GH_TRIM_EVERY and SWARM_GH_LOG_KEEP as :79-81 does. A log that cannot be written is an error the caller ignores. Go testdata records the bash's line for each case.

Re-read (2026-12-24, reread-port-hooks, main dba9f730f): the shim refuses to run itself, or a chain of shims (#1721, bin/gh-shim/gh:66-78). After RealGh, (4) Refuse(found, self, depth) gives the exit-1 line or none, word for word: the gh found is the shim itself (`-ef`, through iface.SameStore's SameFile, the caller passing the shim's own path), or the depth is SHIM_DEPTH_MAX (4) or more, the depth being SWARM_GH_SHIM_DEPTH when it is 1 to 3 digits, else 0. It also gives the depth plus one, which the caller exports for the gh it starts. The caller passes the variable's value, so the package names none, and docs/port/swarm-names.tsv's SWARM_GH_SHIM_DEPTH row is ghshim-switch's.

**Done when:**
- (1) go test ./internal/ghshim/ passes, each line as the bash wrote it: pr view, pr diff (rest), api graphql, the GHES full URL forms, api with {owner}, -R o/r pr list, run watch, --paginate, --help, --version alone, bare gh, auth token, search issues, a tab in SWARM_GH_VIA; RealGh skipping an empty entry, a /gh-shim folder, a folder named gh and a gh that is not executable; Refuse on the shim found as itself (each line as bin/gh-shim/gh:71 and :76 print it), a depth of 4, 3, 999, a word and empty, and the depth it gives on. (2) On a worktree copy without .git, the test goes red with -R's value not skipped, with a segment holding a digit kept, with the trim keeping the oldest lines, and with Refuse passing a depth of 4; the PR quotes the FAIL lines. (3) gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
