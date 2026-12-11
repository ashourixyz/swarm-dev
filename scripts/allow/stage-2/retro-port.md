---
story: retro-port
kind: stage
---

# swarm.sh retro runs in Go, and bash's message for a missing plugin.json goes

swarm.sh retro runs in the binary, in place of retro_report in bin/lib/reports.sh.
Every other fixture of the port shows no difference.
On fx_retro_writer, one plugin copy has no .claude-plugin/plugin.json.
The bash read it with a `<` redirect, which failed, so bash printed its own line naming the file and a line of reports.sh.
The Go reads the file through the store and prints nothing when it is missing.
The writer line after it is the same on both trees: `version unknown (no readable .claude-plugin/plugin.json), not a git checkout`.
retro still exits 0, and no row, figure or other line changes.
The fixture is in tests/diff_fixtures_retro_cmd.sh.

## retro_writer stdout

```diff
-<root>/plugin-nofile/bin/lib/reports.sh: line <n>: <root>/plugin-nofile/.claude-plugin/plugin.json: No such file or directory
```
