---
kind: code
status: blocked
epic: helpers-reports
port: true
depends_on: [sections-input-files, retro-diff-fixtures, retro-go-sections, helpers-shared-base, helpers-shared-sections]
needs: sections-input-files: Input.Store. retro-diff-fixtures: fx_retro_lists, fx_retro_lists_empty and fx_retro_lists_fail. retro-go-sections (no PR yet): Register under the retro runner, the context's keys, and retro_report.py running a marked section through _section.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/sections/retro_findings.go, internal/sections/retro_memories.go, internal/sections/retro_notes_test.go, internal/sections/testdata/notes.json, bin/sections/retro/findings, bin/sections/retro/memories, bin/lib/retro_findings.py, bin/lib/retro_memories.py, scripts/allow/stage-2/retro-findings-memories-go.md]
estimate_lines: 240
easy: false
---

# retro's findings and memories lists run as Go sections, and retro_findings.py and retro_memories.py are gone

Needs Input.Store from sections-input-files, retro-diff-fixtures' fixtures, and retro-go-sections' retro runner and context. Two lists run as Go through retro_report.py, as retro-go-sections set it up.
- internal/sections/retro_findings.go is retro_findings.py (:7-12): findings_open's non-blank lines as they come, the first tab a space, else the none line naming the tag.
- internal/sections/retro_memories.go is retro_memories.py (:11-74): <memory>/*.md except MEMORY.md, regular files only, in name order (Store.Glob skips a dot name, as glob.glob does); front, field, tagged (top level or under metadata:, a blank or # line keeps its block, a trailing # comment is not the value) and swarm_note; each name and description line; the skipped count; the missing-folder and empty-folder lines.
Files are read with errors='replace' (pytext.DecodeReplace), and memories splits lines as str.splitlines does: \v, \f, \x1c-\x1e, \x85, U+2028 and U+2029 end a line too. Markers bin/sections/retro/findings and bin/sections/retro/memories. Delete bin/lib/retro_findings.py and bin/lib/retro_memories.py; neither has a copies.tsv row.
On fx_retro_lists_fail, the note retro_memories.py could not open (:63) raised, and retro_report.py printed `error: memories: <message>` and a traceback. The Go section prints the path and the OS error on stderr, one line, and exits 1, so the runner prints `error: memories: exit 1`. The cause still shows, and the Python traceback is gone. Those exact lines are in scripts/allow/stage-2/retro-findings-memories-go.md (P14).
The Go test starts no python3, so it outlives the .py (internal/trust/trust_test.go's pattern): each case's answer sits in internal/sections/testdata/notes.json, recorded once from each .py run as retro_report.py runs it, over the same files, and the PR shows that python3 run. No body fixture: internal/sections is a rules package, which can start no process (internal/layers), and oj-switch puts fx_retro_lists, which runs every list, on tests/nopy_list.txt once the runner is Go.

**Done when:**
- (1) tests/diff_run.sh --base <base> <head> is clean on fx_retro_lists and fx_retro_lists_empty, and on fx_retro_lists_fail but for the memories lines in the allow entry. (2) tests/retro_test.sh and tests/retro_findings_test.sh pass. (3) The mutation proofs, repeated on the Go on a worktree copy without .git: retro_test.sh's memories checks go red when tagged() ignores metadata: and when a subfolder's note is listed; retro_findings_test.sh goes red when the first tab is not replaced. The PR quotes the FAIL lines. (4) The Go test passes over the recorded cases. (5) go test ./internal/layers/, go test ./... and scripts/select-tests.sh --run pass.
