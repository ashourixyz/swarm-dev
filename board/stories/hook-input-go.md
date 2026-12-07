---
kind: code
status: blocked
epic: port-hooks
port: true
depends_on: [readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers]
needs: the epics this one waits on (readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers): this epic is planned ahead of them, so every story waits until they land
touches: [internal/hookinput/hookinput.go, internal/hookinput/hookinput_test.go, internal/hookinput/testdata/, scripts/test-map.tsv:internal/hookinput row]
estimate_lines: 170
easy: false
---

# Go reads a hook's JSON input as the three hooks read it, each caller's trim included, with no caller yet

Needs nothing from this epic or another. New rules package internal/hookinput, with no caller: hook-reminder-switch, hook-state-switch and hook-stop-switch use it, so the three hooks share one copy. Fields(input) gives what the python3 snippets print (hooks/lead-stop.sh:42-51, hooks/agent-state.sh:26-36, hooks/user-caught-reminder.sh:14-21): stop_hook_active set only for JSON true; cwd, session_id, hook_event_name, source and reason each a string with no LF, else empty; input that is not JSON, or not an object, gives all of them empty. It decodes with internal/pyjson, as json.load does, and reads bytes that are not UTF-8 as the hooks' python3 reads them. Each caller then reads the fields its own way (codex). lead-stop and agent-state read them with `read -r` under the default IFS, which strips leading and trailing spaces and tabs (lead-stop.sh:52, agent-state.sh:37): ShellRead(v) does exactly that, only spaces and tabs, never unicode.TrimSpace. The reminder takes cwd from a command substitution, which keeps them (user-caught-reminder.sh:14): it uses the field as Fields gives it. Go testdata records, for each case, what each hook's shell holds after its read, recorded from the bash, since the switch stories delete the python3: an object, a list, a number, bad JSON, a string holding LF and one holding CR, a value that is not a string, stop_hook_active 1, 'true' and true, a duplicate key, bytes that are not UTF-8, and session_id, cwd, hook_event_name, source and reason padded with spaces and with tabs.

**Done when:**
- (1) go test ./internal/hookinput/ passes, each want as the bash's read left it. (2) On a worktree copy without .git, the test goes red with a value holding LF kept, with stop_hook_active set for 1, with ShellRead also trimming CR, and with the reminder's cwd trimmed; the PR quotes the FAIL lines. (3) gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
