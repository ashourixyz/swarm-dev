package main

import (
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/codexstart"
)

// codexWebArgs is how many arguments _codex-web takes: <name> <effort> <config.toml>.
const codexWebArgs = 3

// codexWebSetting is the setting that sets a pane codex's web search.
const codexWebSetting = "codex_web"

func init() {
	// bash's codex_web_search (bin/lib/agents.sh) runs it in place of codex_provider's awk and the
	// flags start_agent wrote out.
	register("_codex-web", entry{needsFrame: true, run: codexWeb})
}

// codexWeb is the _codex-web entry, which bash's codex_web_search runs as
// `binary_run _codex-web <name> <effort> <config.toml>` when it starts the pane codex <name>. It
// prints the web_search value the codex starts with (codexstart.WebSearch, over the codex_web
// setting and the provider codexstart.Provider reads from <config.toml>, read through the store; a
// file it cannot read sets none), then each of codexstart.Args' words, one a line. When a Bedrock
// provider turns search off, it says so on stderr, naming <name>. It writes nothing and exits 0; a
// stdout that fails to take the lines exits 1. With any other number of arguments it exits
// exitUsage with one line.
func codexWeb(c *call) int {
	if len(c.args) != codexWebArgs {
		return c.die(exitUsage, "_codex-web takes <name> <effort> <config.toml>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	name, effort, path := c.args[0], c.args[1], c.args[2]
	provider := ""
	if data, err := c.store.ReadFile(path); err == nil {
		provider = codexstart.Provider(string(data))
	}
	setting := c.frame.setting(codexWebSetting)
	if codexstart.SaysWhy(setting, provider) {
		// A stderr that fails to take the line leaves the start as it is, as bash's echo did.
		_, _ = c.stderr.Write([]byte("swarm: " + name + ": codex starts with web search off, as its provider (" +
			provider + ") cannot run it\n"))
	}
	web := codexstart.WebSearch(setting, provider)
	lines := append([]string{web}, codexstart.Args(web, effort)...)
	if _, err := c.stdout.Write([]byte(strings.Join(lines, "\n") + "\n")); err != nil {
		return c.die(1, "_codex-web: writing the flags: "+err.Error())
	}
	return 0
}
