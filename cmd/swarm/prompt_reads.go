package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/prompt"
)

// The argument counts of _prompt-once and _agent-info, and the least and most of _prompt-settle:
// <target> <status> <completion> <reads>, then [<name> <mark> <line> [<logonly>]].
const (
	promptReadsOnceArgs    = 3
	promptReadsSettleLeast = 4
	promptReadsSettleMost  = 8
)

// promptReadsDeps are the reads the entries make: herdr, Claude Code's listing (claude agents --json,
// what it printed even on a failed exit, as session_took's `claude_agents || true` piped it) and the
// scaled sleep.
type promptReadsDeps struct {
	agents iface.Prompts
	claude func() []byte
	nap    func(seconds float64) error
}

func init() {
	// bash's prompt_once, prompt_settle and agent_info (bin/lib/agents.sh) run them in place of their
	// own herdr calls and Python; deliver_prompt still calls those three.
	real := func(run func(*call, promptReadsDeps) int) func(*call) int {
		return func(c *call) int {
			signalsKeepBackground()
			return run(c, promptReadsDeps{agents: herdr.Runner{}, nap: clock.Nap, claude: func() []byte {
				out, _ := herdr.Runner{}.ClaudeAgents(context.Background())
				return out
			}})
		}
	}
	register("_prompt-once", entry{needsFrame: true, run: real(promptReadsOnce)})
	register("_prompt-settle", entry{needsFrame: true, run: real(promptReadsSettle)})
	register("_agent-info", entry{needsFrame: true, run: real(promptReadsInfo)})
}

// promptReadsOnce is the _prompt-once entry, which bash's prompt_once runs as `binary_run _prompt-once
// <target> <prompt-file> <timeout-ms>`. It sends <target> the file's text, its trailing newlines
// dropped as $(cat) drops them, through herdr agent prompt --wait --until working --until blocked
// --timeout <timeout-ms>, prints prompt.Once's verdict on herdr's reply and exits 0. A file it cannot
// read ends it with exit 1 and one line, sending nothing. Other arguments exit exitUsage with one line.
func promptReadsOnce(c *call, d promptReadsDeps) int {
	if len(c.args) != promptReadsOnceArgs {
		return c.die(exitUsage, "_prompt-once takes <target> <prompt-file> <timeout-ms>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	ms, err := strconv.Atoi(c.args[2])
	if err != nil || ms <= 0 {
		return c.die(exitUsage, "_prompt-once: the timeout "+c.args[2]+" is not a whole number of ms over 0")
	}
	data, err := c.store.ReadFile(c.args[1])
	if err != nil {
		return c.die(1, "_prompt-once: reading the prompt: "+err.Error())
	}
	// bash's $(cat) drops a NUL with a warning, and herdr's argv could not hold one.
	text := strings.TrimRight(strings.ReplaceAll(string(data), "\x00", ""), "\n")
	_, _ = fmt.Fprintln(c.stdout, prompt.Once(d.agents.AgentPrompt(c.args[0], text, time.Duration(ms)*time.Millisecond)))
	return 0
}

// promptReadsSettle is the _prompt-settle entry, which bash's prompt_settle runs as `binary_run
// _prompt-settle <target> <status> <completion> <reads> [<name> <mark> <line> [<logonly>]]`. It prints
// prompt.Settle's verdict (taken, again <status> or unsure <why>) over up to <reads> reads of
// <target>, against <status> and <completion> read before the prompt, and exits 0. With <name> set,
// the session that agents.tsv records for it decides as session_took (_session-took's sessionTookFor)
// past <mark>, for <line>; with <logonly> its log alone. Other arguments exit exitUsage with one line.
func promptReadsSettle(c *call, d promptReadsDeps) int {
	n := len(c.args)
	if n < promptReadsSettleLeast || n > promptReadsSettleMost {
		return c.die(exitUsage, "_prompt-settle takes <target> <status> <completion> <reads> [<name> <mark> <line> [<logonly>]], and was given "+
			strconv.Itoa(n)+" argument(s)")
	}
	reads, err := strconv.Atoi(c.args[3])
	if err != nil {
		return c.die(exitUsage, "_prompt-settle: the reads "+c.args[3]+" are not a whole number")
	}
	arg := func(i int) string {
		if i < n {
			return c.args[i]
		}
		return ""
	}
	deps := prompt.SettleDeps{Agents: d.agents, Nap: d.nap}
	if name := arg(4); name != "" {
		ask := sessionTookAsk{agents: c.frame.agentsLog, name: name, projects: c.frame.claudeProjects, mark: arg(5), line: arg(6)}
		var listing func() ([]byte, error)
		if arg(7) == "" {
			listing = func() ([]byte, error) { return d.claude(), nil }
		}
		deps.Took = func() bool { return sessionTookFor(c, ask, listing) }
	}
	_, _ = fmt.Fprintln(c.stdout, prompt.Settle(deps, prompt.SettleArgs{Target: c.args[0], Status: c.args[1], Completion: c.args[2], Reads: reads}))
	return 0
}

// promptReadsInfo is the _agent-info entry, which bash's agent_info runs as `binary_run _agent-info
// <target>`. It prints "<status> <completion_seq>" from herdr agent get (prompt.Info), either one -
// when herdr gives none, and exits 0. Other arguments exit exitUsage with one line.
func promptReadsInfo(c *call, d promptReadsDeps) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, "_agent-info takes <target>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	s, seq := prompt.Info(d.agents.AgentGet(c.args[0]))
	_, _ = fmt.Fprintln(c.stdout, s+" "+seq)
	return 0
}
