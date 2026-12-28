package main

// lead_agent_lines.go holds three entries from bash's lead queue (bin/lib/lifecycle.sh):
// _reported-lines is reported_lines, the reported: line of a conductor that wrote its report while its
// group still has agent work; _sign-blocked-lines is sign_blocked_lines, the sign-blocked: line of the
// builders whose signing key is locked; and _restack-lines is restack_lines, the restack: line of a
// stacked child no builder was told to restack. Their rules are internal/leadagents' (reported.go,
// sign.go and restack.go). Each entry's reads are a func of its own (leadAgentLinesReported,
// leadAgentLinesSign and leadAgentLinesRestack) over a nextWire, so the queue's own entry can run them
// in-process. This file hands them their reads:
//   - the board, events.tsv, the lead's seen file (LEAD_SEEN), the heads pass's PR list (LEAD_PRS),
//     the conductors' reports and .swarm/restack through the store;
//   - agent_work_left's count (internal/next's AgentWorkCount), open_item (internal/graph), fm and
//     repo_dir (internal/frontmatter and internal/base) and own_panes, all through next's wiring;
//   - the poll's herdr list on stdin for _sign-blocked-lines, an empty stdin being a poll with no list
//     (LEAD_AGENTS_OK empty), as _stop-lines reads it: bash's here-string always gives a newline;
//   - LEAD_PRS_AT, the epoch second the last heads pass started, as _restack-lines' one argument;
//   - git through the git adapter, each read under the bound internal/leadagents gives it.
//
// No entry asks bash for anything. A read that fails is a warning on stderr, as the bash's was, and
// the lines stand. An entry fails only when it is given the wrong arguments, cannot read its stdin or
// cannot set up its store; the lead queue's _lead-queue (lead_queue.go), which runs each in-process,
// then fails with its status, so wait --lead keeps LEAD_SEEN as the last good poll left it.

import (
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/leadagents"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// The entries.
const (
	leadAgentLinesReportedEntry = "_reported-lines"
	leadAgentLinesSignEntry     = "_sign-blocked-lines"
	leadAgentLinesRestackEntry  = "_restack-lines"
)

// leadAgentLinesRestackDir is where internal/restack keeps its records under the project: one file a stacked child.
const leadAgentLinesRestackDir = "/.swarm/restack"

// leadAgentLinesRepoKey is the story key sign_blocked_lines read with fm for the story's repo.
const leadAgentLinesRepoKey = "repo"

// leadAgentLinesOpenItem is the reader form bash's open_item ran, which named itself on each line of a
// read that failed.
const leadAgentLinesOpenItem = "_reader open-item: "

// The keys of herdr's agent list that list_field reads: {"result": {"agents": [{"name", "pane_id"}]}}.
const (
	leadAgentLinesResult = "result"
	leadAgentLinesAgents = "agents"
	leadAgentLinesName   = "name"
	leadAgentLinesPaneID = "pane_id"
)

func init() {
	register(leadAgentLinesReportedEntry, entry{needsFrame: true, run: leadAgentLinesReportedRun})
	register(leadAgentLinesSignEntry, entry{needsFrame: true, run: leadAgentLinesSignRun})
	register(leadAgentLinesRestackEntry, entry{needsFrame: true, run: leadAgentLinesRestackRun})
}

// leadAgentLinesReportedRun is the _reported-lines entry: leadagents.ReportedLines' lines, and exit 0.
// It exits exitUsage when given an argument, and 1 with one line when its store cannot be set up.
func leadAgentLinesReportedRun(c *call) int {
	if len(c.args) != 0 {
		return c.die(exitUsage, leadAgentLinesReportedEntry+" takes no argument, and was given "+strconv.Quote(strings.Join(c.args, " ")))
	}
	w, err := newNextWire(c, nextMode{})
	if err != nil {
		return c.die(1, leadAgentLinesReportedEntry+": "+err.Error())
	}
	defer w.close(false)
	lines := leadAgentLinesReported(w)
	w.flush()
	return leadLinesPrint(c, lines)
}

// leadAgentLinesSignRun is the _sign-blocked-lines entry: leadagents.SignBlockedLines' line, if any,
// with herdr's list on stdin, and exit 0. It exits exitUsage when given an argument, and 1 with one
// line when stdin cannot be read or its store cannot be set up.
func leadAgentLinesSignRun(c *call) int {
	if len(c.args) != 0 {
		return c.die(exitUsage, leadAgentLinesSignEntry+" takes no argument, and was given "+strconv.Quote(strings.Join(c.args, " ")))
	}
	list, err := io.ReadAll(c.stdin)
	if err != nil {
		return c.die(1, leadAgentLinesSignEntry+": reading herdr's agent list: "+err.Error())
	}
	w, err := newNextWire(c, nextMode{})
	if err != nil {
		return c.die(1, leadAgentLinesSignEntry+": "+err.Error())
	}
	defer w.close(false)
	lines := leadAgentLinesSign(w, list)
	w.flush()
	return leadLinesPrint(c, lines)
}

// leadAgentLinesRestackRun is the _restack-lines entry: `_restack-lines <LEAD_PRS_AT>`,
// leadagents.RestackLines' lines, and exit 0. Any other number of arguments, or one that is not a
// whole number, exits exitUsage; a store that cannot be set up exits 1, with one line.
func leadAgentLinesRestackRun(c *call) int {
	usage := leadAgentLinesRestackEntry + " takes LEAD_PRS_AT, the epoch second the last heads pass started (0 for none), and was given "
	if len(c.args) != 1 {
		return c.die(exitUsage, usage+strconv.Quote(strings.Join(c.args, " ")))
	}
	prsAt, err := strconv.ParseInt(c.args[0], 10, 64)
	if err != nil {
		return c.die(exitUsage, usage+strconv.Quote(c.args[0]))
	}
	w, err := newNextWire(c, nextMode{})
	if err != nil {
		return c.die(1, leadAgentLinesRestackEntry+": "+err.Error())
	}
	defer w.close(false)
	lines := leadAgentLinesRestack(w, prsAt)
	w.flush()
	return leadLinesPrint(c, lines)
}

// leadAgentLinesReported is reported_lines over w: each report's group counted through
// agent_work_left <group> count, whose read errors are warnings, as _next-form agent-work-left's were.
func leadAgentLinesReported(w *nextWire) []string {
	holds := w.holds()
	return leadagents.ReportedLines(leadagents.ReportedDeps{
		Store: w.c.store, ProjectDir: w.c.frame.project, Board: w.c.frame.board,
		WorkCount: func(group string) int {
			n, err := holds.AgentWorkCount(group)
			w.warn(err)
			return n
		},
	})
}

// leadAgentLinesSign is sign_blocked_lines over w and list, herdr's agent list as the poll read it,
// empty for a poll with no list. A story's repo is `repo_dir "$(fm <story> repo 2>/dev/null)"`: fm's
// error is dropped and what it printed stands, its trailing newlines cut as $( ) cuts them.
func leadAgentLinesSign(w *nextWire, list []byte) []string {
	return leadagents.SignBlockedLines(leadagents.SignDeps{
		Store: w.c.store, EventsLog: w.c.frame.eventsLog, Board: w.c.frame.board,
		LeadSeen: w.c.frame.project + leadLinesDir + leadLinesSeenFile,
		AgentsOK: len(list) > 0,
		Pane:     func(name string) string { return leadAgentLinesPane(list, w.ownPanes(), name) },
		RepoDir: func(story string) (string, error) {
			out, _, _ := w.reader.FM(story, leadAgentLinesRepoKey)
			return w.repoDir(nextTrim(out))
		},
		Worktree: boardstate.WorktreeFor,
		Git:      git.Repo{}.Run,
	})
}

// leadAgentLinesRestack is restack_lines over w, with prsAt as LEAD_PRS_AT. open_item's read errors
// are warnings, each line naming the reader form, as _reader open-item said them; its answer stands.
func leadAgentLinesRestack(w *nextWire, prsAt int64) []string {
	return leadagents.RestackLines(leadagents.RestackDeps{
		Store: w.c.store, Dir: w.c.frame.project + leadAgentLinesRestackDir, Board: w.c.frame.board,
		LeadPRs: w.c.frame.project + leadLinesDir + leadLinesPRsFile, PRsAt: prsAt,
		Open: func(item string) bool {
			open, err := w.graph.OpenItem(item)
			if err != nil {
				for _, l := range strings.Split(err.Error(), "\n") {
					w.warn(errors.New(leadAgentLinesOpenItem + l))
				}
			}
			return open
		},
	})
}

// leadAgentLinesPane is `list_field <name> pane_id` over list, with own as own_panes: the pane_id of
// the first agent called name whose pane_id is one of own, "" for none. list_field's Python takes them
// in the list's order and prints nothing when it raises: on a list that is not JSON or has no
// result.agents, on agents that is not a list (an empty object or string reads as no agents), and on
// an agent before the match that is not an object.
func leadAgentLinesPane(list []byte, own []string, name string) string {
	agents, ok := leadAgentLinesList(list)
	if !ok {
		return ""
	}
	for _, e := range agents {
		a, isObj := e.(pyjson.Object)
		if !isObj {
			return ""
		}
		if n, _ := a.Get(leadAgentLinesName); n != name {
			continue
		}
		p, _ := a.Get(leadAgentLinesPaneID)
		for _, o := range own {
			if pane, isText := p.(string); isText && pane == o {
				return pane
			}
		}
	}
	return ""
}

// leadAgentLinesList is d['result']['agents'] of herdr's list, and false where Python raised on it.
func leadAgentLinesList(list []byte) ([]any, bool) {
	v, err := pyjson.Decode(list)
	if err != nil {
		return nil, false
	}
	d, _ := v.(pyjson.Object)
	r, _ := d.Get(leadAgentLinesResult)
	res, isObj := r.(pyjson.Object)
	if !isObj {
		return nil, false
	}
	a, has := res.Get(leadAgentLinesAgents)
	if !has {
		return nil, false
	}
	switch agents := a.(type) {
	case []any:
		return agents, true
	case pyjson.Object:
		return nil, len(agents) == 0
	case string:
		return nil, agents == ""
	}
	return nil, false
}
