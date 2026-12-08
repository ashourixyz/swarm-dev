// This file holds the two notes a handover holds, snapshot.md and RESTORE.md, as bin/lib/handover.py
// wrote them.

package handover

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/merge"
)

// Env looks a variable up as os.LookupEnv does: its value, and whether it is set.
type Env func(key string) (string, bool)

// Skip is one path RESTORE.md lists as skipped, and why.
type Skip struct {
	Path, Why string
}

// Facts are what main in handover.py hands write_snapshot and write_restore.
type Facts struct {
	When      string // the time, as "%Y-%m-%d %H:%M UTC"
	Checkout  string // the board's checkout
	Commit    string // the commit board.patch is against
	Branch    string // the branch that commit is on
	Memory    string // the memory folder, or "" when none was named
	BoardRepo string // the board's checkout when it is not the project's, else ""
	PatchSize int64  // board.patch's size in bytes
	Logs      int    // how many session logs the copy left out
	Skipped   []Skip
}

// ErrRaises is a value handover stops on, writing no note from it, where handover.py raised.
var ErrRaises = errors.New("handover cannot write a note from this")

// The lines a read prints when it has nothing to show.
const (
	noReason    = "no reason given"
	noPRJSON    = "gh pr list gave no JSON"
	noAgentList = "herdr agent list gave no agent list"
	noPRs       = "none open"
	noAgents    = "none running in this project's panes"
)

// notRead is the one line a read prints when its JSON variable is empty: why, from errKey.
func notRead(env Env, errKey string) []string {
	why, ok := env(errKey)
	if !ok {
		why = noReason
	}
	return []string{"not read: " + why}
}

// truthy is Python's bool(v), as merge's own pyTruthy gives it.
func truthy(v any) bool {
	switch v := v.(type) {
	case nil:
		return false
	case bool:
		return v
	case merge.Int:
		return v != "0"
	case float64:
		return v != 0
	case string:
		return v != ""
	case []any:
		return len(v) > 0
	case *merge.Object:
		return merge.Repr(v) != "{}"
	}
	return true
}

// objects is the items of a for loop over v that calls .get on each: a list's items, each an
// object, or nothing for an empty object or string. A loop over a non-empty object or string calls
// .get on a str, and a loop over anything else cannot start, so Python raises on both. The error
// names no part of v, which may hold fields a note leaves out, such as an agent's session id.
func objects(v any) ([]*merge.Object, error) {
	if !truthy(v) {
		switch v.(type) {
		case *merge.Object, string, []any:
			return nil, nil
		}
	}
	items, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("%w: a loop over a value that is no list", ErrRaises)
	}
	out := make([]*merge.Object, len(items))
	for i, item := range items {
		if out[i], ok = item.(*merge.Object); !ok {
			return nil, fmt.Errorf("%w: .get on an item that is no object", ErrRaises)
		}
	}
	return out, nil
}

// get is Python's "%s" % o.get(key): "None" when o has no key.
func get(o *merge.Object, key string) string {
	v, _ := o.Get(key)
	return merge.Str(v)
}

// PRLines are snapshot.md's open PRs, as pr_lines gives them, from HANDOVER_PRS (gh pr list's JSON)
// or else HANDOVER_PRS_ERR. Only the number, title, branch, draft flag and URL are printed.
func PRLines(env Env) ([]string, error) {
	raw, _ := env("HANDOVER_PRS")
	if raw == "" {
		return notRead(env, "HANDOVER_PRS_ERR"), nil
	}
	v, err := merge.Loads(raw)
	if errors.Is(err, merge.ErrNotJSON) {
		return []string{"not read: " + noPRJSON}, nil
	}
	if err != nil { // too deep: Python's RecursionError, which pr_lines does not catch
		return nil, err
	}
	prs, err := objects(v)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, p := range prs {
		isDraft, _ := p.Get("isDraft")
		kind := "open"
		if truthy(isDraft) {
			kind = "draft"
		}
		out = append(out, fmt.Sprintf("#%s %s (%s, %s) %s",
			get(p, "number"), get(p, "title"), get(p, "headRefName"), kind, get(p, "url")))
	}
	if len(out) == 0 {
		return []string{noPRs}, nil
	}
	return out, nil
}

// agentList is json.loads(raw)["result"]["agents"], or ok false where agent_lines catches a
// ValueError, KeyError or TypeError.
func agentList(raw string) (v any, ok bool, err error) {
	v, err = merge.Loads(raw)
	if errors.Is(err, merge.ErrNotJSON) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	for _, key := range []string{"result", "agents"} {
		o, isObject := v.(*merge.Object)
		if !isObject {
			return nil, false, nil
		}
		if v, ok = o.Get(key); !ok {
			return nil, false, nil
		}
	}
	return v, true, nil
}

// AgentLines are snapshot.md's agents, as agent_lines gives them, from HANDOVER_AGENTS (herdr agent
// list's JSON) or else HANDOVER_AGENTS_ERR. Only an agent whose pane is in own is printed, with its
// name and pane.
func AgentLines(env Env, own map[string]bool) ([]string, error) {
	raw, _ := env("HANDOVER_AGENTS")
	if raw == "" {
		return notRead(env, "HANDOVER_AGENTS_ERR"), nil
	}
	v, ok, err := agentList(raw)
	if err != nil {
		return nil, err
	}
	if !ok {
		return []string{"not read: " + noAgentList}, nil
	}
	agents, err := objects(v)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, a := range agents {
		if own[get(a, "pane_id")] {
			out = append(out, fmt.Sprintf("%s, pane %s", get(a, "name"), get(a, "pane_id")))
		}
	}
	if len(out) == 0 {
		return []string{noAgents}, nil
	}
	return out, nil
}

// written is text as open(path, "w").write gives the file, which raises on a surrogate: a lone
// surrogate json.loads read, or a byte of an argument that is not UTF-8. Python has written the
// file up to that point; the error stands for the traceback.
func written(text string) (string, error) {
	if !utf8.ValidString(text) {
		return "", fmt.Errorf("%w: text that is not UTF-8", ErrRaises)
	}
	return text, nil
}

// bullets is lines as "- <line>\n" each.
func bullets(lines []string) string {
	var b strings.Builder
	for _, l := range lines {
		b.WriteString("- " + l + "\n")
	}
	return b.String()
}

// Snapshot is snapshot.md, as write_snapshot writes it: when and where the handover was taken, the
// open PRs and this project's agents, whose panes are own.
func Snapshot(f Facts, env Env, own map[string]bool) (string, error) {
	prs, err := PRLines(env)
	if err != nil {
		return "", err
	}
	agents, err := AgentLines(env, own)
	if err != nil {
		return "", err
	}
	return written(fmt.Sprintf("# Snapshot\n\nTaken %s from %s, at commit %s on %s.\n", f.When, f.Checkout, f.Commit, f.Branch) +
		"\n## Open PRs\n\n" + bullets(prs) + "\n## Agents\n\n" + bullets(agents))
}

// here is the handover's folder as RESTORE.md's commands name it.
const here = `"${HANDOVER_DIR:?set HANDOVER_DIR to this folder}"`

// Restore is RESTORE.md, as write_restore writes it: how to restore each part into a fresh clone,
// and every path the copy skipped. HANDOVER_BOARD names the board's folder.
func Restore(f Facts, env Env) (string, error) {
	keep := ""
	if f.Memory != "" {
		keep = ", as memory/ holds the lead's own notes"
	}
	at := fmt.Sprintf("check out %s at commit %s (the board patch is against that commit)", f.Branch, f.Commit)
	clone := "Clone the project and " + at + "."
	if f.BoardRepo != "" {
		clone = fmt.Sprintf("Clone the project. Its board is in a repo of its own (%s): clone that too and %s.", f.BoardRepo, at)
	}
	lines := []string{
		"# Restoring this handover", "",
		fmt.Sprintf("Written by swarm.sh handover at %s. It holds what another machine needs that git does not carry.", f.When),
		fmt.Sprintf("Keep it private: never commit it or push it anywhere%s.", keep),
		"", "## Restore", "", clone,
		"Set HANDOVER_DIR to this folder's path on the new machine, then run each block from the project clone's root.", "",
	}
	if f.BoardRepo != "" {
		board, ok := env("HANDOVER_BOARD")
		if !ok {
			board = "the board's folder"
		}
		lines = append(lines, fmt.Sprintf("The project's board_dir in .claude/swarm/config names %s on the old machine. If the board's clone", board),
			"sits anywhere else, set board_dir to the same folder in it, or swarm.sh reads no board.", "")
	}
	lines = append(lines, "The project's .swarm/, which git ignores:", "", "```sh",
		"mkdir -p .swarm", "cp -Rp "+here+"/swarm/. .swarm/", "```", "")
	if f.PatchSize != 0 {
		where := "the clone's root"
		if f.BoardRepo != "" {
			where = "the board repo's clone's root, not the project's"
		}
		lines = append(lines, "The main checkout's uncommitted board edits, run from "+where+":", "", "```sh",
			"git apply --binary "+here+"/board.patch", "```", "")
	} else {
		lines = append(lines, "The main checkout had no uncommitted board edits, so board.patch is empty.", "")
	}
	if f.Memory != "" {
		lines = append(lines, "The lead's memory folder, into the one Claude Code reads for this clone:", "", "```sh",
			`dest="${CLAUDE_PROJECTS_DIR:-${CLAUDE_CONFIG_DIR:-$HOME/.claude}/projects}/$(pwd -P | sed 's/[^A-Za-z0-9]/-/g')/memory"`,
			`mkdir -p "$dest"`, `cp -Rp `+here+`/memory/. "$dest/"`, "```", "")
	}
	plural := "s"
	if f.Logs == 1 {
		plural = ""
	}
	lines = append(lines, "snapshot.md lists the PRs that were open and the agents that ran. The PRs are on GitHub",
		"already; the agents do not move, so start each one's work again on this machine.", "",
		"## Skipped", "",
		"- "+strconv.Itoa(f.Logs)+" session log"+plural+": no *.jsonl or *.jsonl.gz file, and nothing under a sessions folder. "+
			"agents.tsv's session column, and every UUID in the files copied, is -.")
	for _, s := range f.Skipped {
		lines = append(lines, "- "+s.Path+": "+s.Why)
	}
	return written(strings.Join(lines, "\n") + "\n")
}
