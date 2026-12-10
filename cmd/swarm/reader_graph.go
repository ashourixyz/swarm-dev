package main

import (
	"io"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The graph forms. Each runs the bin/lib/board.sh function of its name, with _ for -.
const (
	readerGraphBlockedWhy    = "blocked-why"
	readerGraphOpenDeps      = "open-deps"
	readerGraphOpenParents   = "open-parents"
	readerGraphOpenItem      = "open-item"
	readerGraphHasChildEpics = "has-child-epics"
	readerGraphEpicAfterOnly = "epic-after-only"
	readerGraphMoneyWalk     = "money-walk"
	readerGraphMoneyWhy      = "money-why"
	readerGraphCostsMoney    = "costs-money"
	readerGraphCostsValue    = "costs-value"
)

// The line a yes-or-no form prints for each argument.
const (
	readerGraphYes = "yes"
	readerGraphNo  = "no"
)

// readerGraphNotMoney is costs-money's exit for a story whose costs: does not hold its merge, or for a
// file that is no story: 3, never bash's die (1) or a Go panic (2), so costs_money reads every exit but
// this one as money.
const readerGraphNotMoney = 3

func init() {
	repo := git.Repo{}
	for name, answer := range map[string]readerGraphAnswer{
		readerGraphBlockedWhy:    func(g graph.Graph, _ graph.MoneyBoard, a string) (string, error) { return g.BlockedWhy(a) },
		readerGraphOpenDeps:      func(g graph.Graph, _ graph.MoneyBoard, a string) (string, error) { return g.OpenDeps(a) },
		readerGraphOpenParents:   func(g graph.Graph, _ graph.MoneyBoard, a string) (string, error) { return g.OpenParents(a) },
		readerGraphOpenItem:      readerGraphBool(graph.Graph.OpenItem),
		readerGraphHasChildEpics: readerGraphBool(graph.Graph.HasChildEpics),
		readerGraphEpicAfterOnly: readerGraphBool(graph.Graph.EpicAfterOnly),
		readerGraphMoneyWalk:     func(_ graph.Graph, m graph.MoneyBoard, a string) (string, error) { return graph.MoneyWalk(m, a) },
		readerGraphMoneyWhy:      readerGraphWhyAnswer,
		readerGraphCostsValue: func(g graph.Graph, _ graph.MoneyBoard, a string) (string, error) {
			return graph.CostsValue(g.Reader, a), nil
		},
	} {
		registerReader(name, readerForm{run: func(c *call) int { return readerGraphLines(c, repo, name, answer) }})
	}
	registerReader(readerGraphCostsMoney, readerForm{run: readerGraphCostsMoneyForm})
}

// readerGraphAnswer is one graph form's answer for one argument, read over the board g and m name.
type readerGraphAnswer func(g graph.Graph, m graph.MoneyBoard, arg string) (string, error)

// readerGraphBool is a yes-or-no form's answer: readerGraphYes when read holds for the argument, else
// readerGraphNo.
func readerGraphBool(read func(graph.Graph, string) (bool, error)) readerGraphAnswer {
	return func(g graph.Graph, _ graph.MoneyBoard, a string) (string, error) {
		ok, err := read(g, a)
		if ok {
			return readerGraphYes, err
		}
		return readerGraphNo, err
	}
}

// readerGraphWhyAnswer is money_why's answer: MoneyWalk with no merge or merge_costs setting, which
// lifts nothing, so it always walks, as pr_held raw reads it.
func readerGraphWhyAnswer(_ graph.Graph, m graph.MoneyBoard, a string) (string, error) {
	m.Merge, m.MergeCosts = "", ""
	return graph.MoneyWalk(m, a)
}

// readerGraphBoards is the board the graph forms read: the frame's board and project through the
// store, and repo for the board's git history.
func readerGraphBoards(c *call, repo iface.Repo) (graph.Graph, graph.MoneyBoard) {
	g := graph.Graph{Reader: frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}, Repo: repo}
	return g, graph.MoneyBoard{Reader: g.Reader, Merge: c.frame.setting(mergeKey),
		MergeCosts: c.frame.setting(mergeCostsKey), Open: g.OpenItem}
}

// readerGraphLines is a graph form that answers each argument in turn, which bash runs as
// `binary_run _reader <form> <arg>...` so that a loop over many items starts the binary once:
//
//	blocked-why <story-file>...        why each blocked story waits (blocked_why)
//	open-deps <slugs>...               the slugs of each list still open, space-separated (open_deps)
//	open-parents <story-file>...       each story's open parents, space-separated (open_parents)
//	open-item <file>...                yes or no: the item is open (open_item)
//	has-child-epics <epic>...          yes or no: an open epic names it as its parent (has_child_epics)
//	epic-after-only <epic-file>...     yes or no: an active epic counts as done (epic_after_only)
//	money-walk <slugs>...              why the PRs of each list's stories wait for the user's merge,
//	                                   or nothing (money_walk: none under merge = agent and merge_costs = on)
//	money-why <slugs>...               money-walk's walk, which those settings do not empty (money_why)
//	costs-value <story-file>...        each story's costs: value (costs_value)
//
// It prints one line for each argument, in their order, its answer and a LF, and exits 0. Each read
// that fails, which bash read as no value after printing an error, is a `swarm: _reader <form>: <why>`
// line on stderr, after the answers. It writes nothing. With no argument it exits exitUsage with one
// line; a stdout that fails to take the answers exits 1.
func readerGraphLines(c *call, repo iface.Repo, form string, answer readerGraphAnswer) int {
	if len(c.args) == 0 {
		return c.die(exitUsage, "_reader "+form+" takes one or more arguments, one line of answer for each, and was given none")
	}
	g, m := readerGraphBoards(c, repo)
	var out, errs strings.Builder
	for _, a := range c.args {
		v, err := answer(g, m, a)
		out.WriteString(v + "\n")
		if err != nil {
			for _, l := range strings.Split(err.Error(), "\n") {
				errs.WriteString("swarm: _reader " + form + ": " + l + "\n")
			}
		}
	}
	if _, err := io.WriteString(c.stdout, out.String()); err != nil {
		return c.die(1, "_reader "+form+": cannot print: "+err.Error())
	}
	// The answers are out; a stderr that fails to take the reads' errors cannot change them.
	_, _ = io.WriteString(c.stderr, errs.String())
	return 0
}

// readerGraphCostsMoneyForm is `_reader costs-money <file>`, which bash's costs_money runs: it prints
// nothing, and exits 0 when the file is a story whose costs: holds its merge (graph.CostsMoney), else
// readerGraphNotMoney. Any number of arguments but one exits exitUsage with one line.
func readerGraphCostsMoneyForm(c *call) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, "_reader "+readerGraphCostsMoney+" takes one item file, and was given "+strconv.Itoa(len(c.args)))
	}
	g, _ := readerGraphBoards(c, nil)
	if graph.CostsMoney(g.Reader, c.args[0]) {
		return 0
	}
	return readerGraphNotMoney
}
