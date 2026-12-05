---
kind: code
status: blocked
epic: helpers-reports
port: true
depends_on: [sections-input-files, retro-diff-fixtures, retro-go-sections, helpers-shared-base, helpers-shared-sections]
needs: sections-input-files: Input.Store. retro-diff-fixtures: fx_retro_lists, fx_retro_lists_empty and fx_retro_lists_fail. retro-go-sections (no PR yet): Register under the retro runner and the context's keys. eventsoutcome's Outcome and Fields and report's StepUp, MergeTime and LocalDay are on main.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/sections/retro_incidents.go, internal/sections/retro_reaped.go, internal/sections/retro_events_test.go, internal/sections/testdata/events.json, bin/sections/retro/incidents, bin/sections/retro/reaped, bin/lib/retro_incidents.py, bin/lib/retro_reaped.py, docs/port/copies.tsv:retro_incidents.py rows, docs/port/copies.tsv:retro_reaped.py rows, scripts/allow/stage-2/retro-incidents-reaped-go.md]
estimate_lines: 270
easy: false
---

# retro's incidents and reaped lists run as Go sections, and retro_incidents.py and retro_reaped.py are gone

Needs Input.Store from sections-input-files, retro-diff-fixtures' fixtures, and retro-go-sections' retro runner and context. Two lists run as Go through retro_report.py.
- internal/sections/retro_incidents.go is retro_incidents.py (:12-66): 5-field incident and escalate lines; a stalled step-up (report.StepUp) as `stalled step-up`, cause -; lead-hand and user-caught lines in full, oldest first, as TSV; the other kinds counted by kind and cause with their first and last local day; a line before the window's day left out by its local day; the missing-file and none lines. The file is read with errors='ignore' in text mode, so \r\n and \r end a line.
- internal/sections/retro_reaped.go is retro_reaped.py (:10-36): reap lines read as csv.reader reads them with a tab and QUOTE_NONE (newline='', so a lone \r ends a row); times through MergeTime and LocalDay; slug= and role= through eventsoutcome.Fields; the per-target counts, most first; the closing line. A path that is no regular file prints the does-not-exist line (:17, :23).
Markers bin/sections/retro/incidents and bin/sections/retro/reaped. Delete bin/lib/retro_incidents.py and bin/lib/retro_reaped.py, and their docs/port/copies.tsv rows (events_outcome :44-45, report :95-96).
On fx_retro_lists_fail, events.tsv is a folder: retro_incidents.py's open raised, and retro_report.py printed `error: incidents: <message>` and a traceback. The Go section prints the path and the OS error on stderr, one line, and exits 1, so the runner prints `error: incidents: exit 1`. Those exact lines are in scripts/allow/stage-2/retro-incidents-reaped-go.md (P14).
The Go test starts no python3, so it outlives the .py (internal/trust/trust_test.go's pattern): each case's answer sits in internal/sections/testdata/events.json, recorded once from each .py run as retro_report.py runs it, over the same files, and the PR shows that python3 run. No body fixture: internal/sections is a rules package, which can start no process (internal/layers), and oj-switch puts fx_retro_lists, which runs every list, on tests/nopy_list.txt once the runner is Go.

**Done when:**
- (1) tests/diff_run.sh --base <base> <head> is clean on fx_retro_lists and fx_retro_lists_empty, and on fx_retro_lists_fail but for the incidents lines in the allow entry. (2) tests/retro_test.sh, retro_incidents_test.sh and retro_reaped_test.sh pass. (3) The mutation proofs, repeated on the Go on a worktree copy without .git: retro_incidents_test.sh goes red when a stalled step-up is dropped and when a line before the window's day is kept; retro_reaped_test.sh goes red when the counts are not sorted most first. The PR quotes the FAIL lines. (4) The Go test passes over the recorded cases. (5) tests/port_copies_test.sh, go test ./internal/layers/, go test ./... and scripts/select-tests.sh --run pass.
