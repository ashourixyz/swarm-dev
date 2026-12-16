package main

import (
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/codexstart"
)

// The argument counts of the three entries: _codex-out-dir <project> <tab>, _plan-mark <project> <tab>
// <name> and _codex-distrusts <config.toml> <root>.
const (
	codexstartOutDirArgs    = 2
	codexstartMarkArgs      = 3
	codexstartDistrustsArgs = 2
)

// codexstartNotDistrusted is _codex-distrusts' exit when the config does not mark the root untrusted.
const codexstartNotDistrusted = 1

func init() {
	// bash's codex_out_dir, plan_mark and codex_distrusts (bin/lib/agents.sh), which start_agent runs.
	register("_codex-out-dir", entry{run: codexstartOutDir})
	register("_plan-mark", entry{run: codexstartMark})
	register("_codex-distrusts", entry{run: codexstartDistrusts})
}

// codexstartOutDir is the _codex-out-dir entry, which bash's codex_out_dir runs as
// `binary_run _codex-out-dir <project> <tab>`. It prints codexstart.OutDir's folder, then a newline,
// or nothing for a tab that plans nothing, and exits 0. A stdout that fails to take the line exits 1;
// any other number of arguments exits exitUsage with one line.
func codexstartOutDir(c *call) int {
	if len(c.args) != codexstartOutDirArgs {
		return c.die(exitUsage, "_codex-out-dir takes <project> <tab>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	dir := codexstart.OutDir(c.args[0], c.args[1])
	if dir == "" {
		return 0
	}
	if _, err := c.stdout.Write([]byte(dir + "\n")); err != nil {
		return c.die(1, "_codex-out-dir: cannot print: "+err.Error())
	}
	return 0
}

// codexstartMark is the _plan-mark entry, which bash's plan_mark runs as
// `binary_run _plan-mark <project> <tab> <name>` before an agent's pane opens. It writes
// codexstart.Mark's started/<name> mark. A mark that cannot be written is said in one stderr line and
// stops no start, so it exits 0 then too; any other number of arguments exits exitUsage with one line.
func codexstartMark(c *call) int {
	if len(c.args) != codexstartMarkArgs {
		return c.die(exitUsage, "_plan-mark takes <project> <tab> <name>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	project, tab, name := c.args[0], c.args[1], c.args[2]
	if codexstart.Mark(c.store, project, tab, name) != nil {
		// A stderr that fails to take the line leaves the start as it is, as bash's echo did.
		_, _ = c.stderr.Write([]byte("swarm: could not write " + codexstart.MarkPath(project, tab, name) +
			", so wait --lead will not say if " + name + " ends without its output\n"))
	}
	return 0
}

// codexstartDistrusts is the _codex-distrusts entry, which bash's codex_distrusts runs as
// `binary_run _codex-distrusts <config.toml> <root>`. It exits 0 when codexstart.Distrusts finds
// <root> marked untrusted in <config.toml>, read through the store, and codexstartNotDistrusted when
// not, or when the file cannot be read, as bash's [[ -f ]] test and awk answered. It prints nothing;
// any other number of arguments exits exitUsage with one line.
func codexstartDistrusts(c *call) int {
	if len(c.args) != codexstartDistrustsArgs {
		return c.die(exitUsage, "_codex-distrusts takes <config.toml> <root>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	data, err := c.store.ReadFile(c.args[0])
	if err != nil || !codexstart.Distrusts(string(data), c.args[1]) {
		return codexstartNotDistrusted
	}
	return 0
}
