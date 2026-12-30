package bgtasks

import (
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// betweenStates are herdr's agent_status values for an agent whose turn has ended.
var betweenStates = []string{"done", "idle"}

// The values betweenTurnOver reads a log entry by: its two kinds, the stop_reason of an assistant
// message that ended its turn, Claude Code's synthetic model, and the tag of a background-task notice.
const (
	betweenAssistant = "assistant"
	betweenUser      = "user"
	betweenEndTurn   = "end_turn"
	betweenSynthetic = "<synthetic>"
	betweenNotice    = "<task-notification>"
	betweenMerge     = "merge"
)

// The reasons BetweenWhy gives for an agent that is not between turns. Each is fixed text, never a
// word of the log, so a caller can put it in a tab-separated line.
const (
	BetweenWhyHerdr = "herdr has it in no ended turn"
	BetweenWhyTurn  = "its session log shows a turn under way"
	BetweenWhyMerge = "a background swarm.sh merge of its still runs"
	BetweenWhyTask  = "a background task of its that is no swarm.sh wait still runs"
)

// Between reports whether an agent is between turns, though Claude Code may read its session busy,
// over the lines of its session log and herdr's status for it. All three must hold:
//   - herdr's status is done or idle;
//   - the log's turn has ended (betweenTurnOver), since herdr can read idle all through a turn;
//   - every live task is a swarm.sh wait, watch or wait-pr (SwarmWait, with shell glue, and no
//     swarm.sh merge in it: betweenNoMerge), which returns on its own, so a prompt can reach the agent
//     while it runs. Any other live task keeps the agent busy, at any age, unless no process holds its
//     output file any more (it has ended, as Running reads it). A background merge counts as busy,
//     since after its PR merges it still waits for CI on main and reconciles, and a close then would
//     kill it.
//
// Its error is Scan's, where the Python raised.
func Between(lines []string, status string, runner iface.AgentRunner) (bool, error) {
	why, err := BetweenWhy(lines, status, runner)
	return err == nil && why == "", err
}

// BetweenWhy is Between with its reason: "" where Between holds, and otherwise the first of its three
// rules that fails, checked in Between's order. herdr's status that is not done or idle is
// BetweenWhyHerdr, a turn the log shows under way is BetweenWhyTurn, and the first live task that
// keeps the agent busy is BetweenWhyMerge for a swarm.sh wait with a merge in it and BetweenWhyTask for
// any other. It asks runner about a task's output file only as Between does, task by task in launch
// order, stopping at the first that keeps the agent busy. Its error is Scan's.
func BetweenWhy(lines []string, status string, runner iface.AgentRunner) (string, error) {
	return betweenWhy(lines, status, runner, func(*Tasks, string) bool { return false })
}

// BetweenPast is Between for a tell's delivery: a live task that would keep the agent busy lets it
// through too once its launch was logged past seconds or more before now (epoch seconds), as a launch
// with no timestamp (logged at 0) always was. Claude Code takes a prompt while a background task runs,
// and a hung one never ends (issue 2317). Close, tidy and status keep Between, since a close mid-task
// would kill the task. Its error is Scan's.
func BetweenPast(lines []string, status string, runner iface.AgentRunner, now, past int64) (bool, error) {
	why, err := betweenWhy(lines, status, runner, func(t *Tasks, id string) bool { return now-t.at[id] >= past })
	return err == nil && why == "", err
}

// betweenWhy is BetweenWhy with through: a live task through lets pass, asked before its output file.
func betweenWhy(lines []string, status string, runner iface.AgentRunner, through func(t *Tasks, id string) bool) (string, error) {
	switch {
	case !slices.Contains(betweenStates, status):
		return BetweenWhyHerdr, nil
	case !betweenTurnOver(lines):
		return BetweenWhyTurn, nil
	}
	t, err := Scan(lines)
	if err != nil {
		return "", err
	}
	for _, id := range t.order {
		switch {
		case t.waits[id] && betweenNoMerge(t.waitCmds[id]), through(t, id), t.betweenEnded(id, runner):
		case t.waits[id]:
			return BetweenWhyMerge, nil
		default:
			return BetweenWhyTask, nil
		}
	}
	return "", nil
}

// Stopped reports whether an agent's turn is over with nothing left to wake it, over the lines of its
// session log and herdr's status for it. It is Between with no task let through: herdr's status is
// done or idle, the log's turn has ended (betweenTurnOver), and no task is live, a swarm.sh wait
// included, unless no process holds its output file any more (it has ended, as Between reads it).
// A conductor's wait --idle ends on it: such a conductor writes no report until someone prompts it.
// So does any other agent's wait --stall, or its wait with neither --stall nor --idle.
// Its error is Scan's, where the Python raised.
func Stopped(lines []string, status string, runner iface.AgentRunner) (bool, error) {
	return endedWith(lines, status, func(t *Tasks, id string) bool {
		return !t.betweenEnded(id, runner)
	})
}

// endedWith reports whether herdr's status is done or idle, the log's turn has ended and no live task
// keeps the agent busy, as keeps reads each.
func endedWith(lines []string, status string, keeps func(t *Tasks, id string) bool) (bool, error) {
	if !slices.Contains(betweenStates, status) || !betweenTurnOver(lines) {
		return false, nil
	}
	t, err := Scan(lines)
	if err != nil {
		return false, err
	}
	return !slices.ContainsFunc(t.order, func(id string) bool { return keeps(t, id) }), nil
}

// betweenNoMerge reports whether a swarm.sh wait's command has no part that runs swarm.sh merge, split
// as SwarmWait splits it.
func betweenNoMerge(cmd string) bool {
	for _, part := range parts.Split(redirect.ReplaceAllLiteralString(cmd, " "), -1) {
		words, _ := shlexSplit(part)
		for len(words) > 0 && assignment.MatchString(words[0]) {
			words = words[1:]
		}
		if len(words) > 1 && words[0][strings.LastIndexByte(words[0], '/')+1:] == swarmScript && words[1] == betweenMerge {
			return false
		}
	}
	return true
}

// betweenTurnOver reports whether the log's last turn has ended: read from its end, past entries that
// are no JSON object, Task subagents' (isSidechain), kinds other than assistant and user, and a
// background-task check-in (a user entry, or an attachment's prompt, holding a <task-notification>
// with no <status>, which ends nothing), the first entry left must be an assistant message, not Claude
// Code's synthetic one, with stop_reason end_turn. A prompt (in a user entry, or an attachment's, such
// as a queued_command), a tool result, a notice that ends a task (which starts a turn) or a tool call
// waiting on its result is a turn under way.
func betweenTurnOver(lines []string) bool {
	for i := len(lines) - 1; i >= 0; i-- {
		v, err := pyjson.Decode([]byte(lines[i]))
		d, ok := v.(pyjson.Object)
		if err != nil || !ok || truthy(get(d, "isSidechain")) {
			continue
		}
		if a, ok := get(d, "attachment").(pyjson.Object); ok && truthy(get(a, "prompt")) {
			// A queued prompt (a queued_command), or a notice that ends a task, starts a turn.
			if text := merge.Dumps(toMerge(get(a, "prompt"))); !strings.Contains(text, betweenNotice) || strings.Contains(text, statusTag) {
				return false
			}
			continue
		}
		m, _ := get(d, "message").(pyjson.Object)
		switch {
		case isText(get(d, "type"), betweenAssistant):
			return !isText(get(m, "model"), betweenSynthetic) && isText(get(m, "stop_reason"), betweenEndTurn)
		case isText(get(d, "type"), betweenUser):
			text := merge.Dumps(toMerge(get(m, "content")))
			if !strings.Contains(text, betweenNotice) || strings.Contains(text, statusTag) {
				return false
			}
		}
	}
	return false
}

// betweenEnded reports whether task id's output file is one no process holds (runner.FileHeld within
// TaskBound): the task has ended, notified or not. A task with no output file named, or a check that
// fails, has not.
func (t *Tasks) betweenEnded(id string, runner iface.AgentRunner) bool {
	out, ok := t.outs[id]
	if !ok {
		return false
	}
	held, err := runner.FileHeld(out, TaskBound)
	return err == nil && !held
}
