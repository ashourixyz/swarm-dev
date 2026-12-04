---
kind: code
status: blocked
epic: helpers-panes
costs: none
port: true
depends_on: [helpers-shared-base, helpers-shared-report]
needs: Nothing from helpers-shared: the herdr adapter and its layers checks are on main.; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [internal/iface/iface.go:AgentRunner, internal/adapter/herdr/herdr.go:package comment, internal/adapter/herdr/procs.go, internal/adapter/herdr/held.go, internal/adapter/herdr/read.go, internal/adapter/herdr/events.go, internal/adapter/herdr/herdr_test.go]
estimate_lines: 290
easy: false
---

# The agent runner lists processes, says whether a file is held open, reads a pane and opens herdr's event stream

No deps. iface.AgentRunner is empty (internal/iface/iface.go:16) and the herdr adapter is a stub (internal/adapter/herdr/herdr.go). Add the four methods this epic's ports call, each bounded by what the caller passes: Processes(columns, bound) runs `ps -A -o <columns>` (panes.py:529, longest_child.py:26; 10 s). FileHeld(path, bound) says whether a process holds path open, over /proc/*/fd where it exists, else `lsof -t -w -- <path>`, with lsof's exit 1 and no output as the only 'not held' and anything else 'not known' (panes.py:121-144; 10 s). ReadPane(pane, bound) runs `herdr agent read <pane> --source recent-unwrapped` under context.WithTimeout and says whether the bound cut it (panes.py:368). Events(socket, deadline) dials herdr's unix socket, with a line Send and a ReadLine that each end by the deadline given (herdr_events.py:33-70). Each goes in its own file under internal/adapter/herdr/; the package comment says it also runs ps and lsof and dials herdr's socket. Deadlines come from the caller, read through internal/clock; the adapter reads no time. herdr pane process-info stays in bash, passed in as today. No test double of AgentRunner exists (internal/layers/classes_test.go:202 maps the type alone), so none changes. Nothing calls the methods yet. Edits no line of iface.go outside AgentRunner. The package comment names no interface's methods since go-store-files merged (internal/iface/iface.go:5), so it needs no edit.

**Done when:**
- (1) Adapter tests: Processes returns a stub ps's output and fails past the bound; FileHeld says held for a file a child holds open, not held once the child exits, and not known when lsof errors; ReadPane returns a stub herdr's text and reports a cut at the bound; Events reads lines from a test socket server and times out at the deadline. (2) Each test goes red with its method's bound or exit rule broken, shown on a worktree copy without.git. (3) internal/layers' process-start and deadline checks pass, and go vet./... and go test./... pass.
