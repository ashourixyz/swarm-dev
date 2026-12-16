// Package prompt holds deliver_prompt from bin/lib/agents.sh (Deliver, in deliver.go) and its reads:
// prompt_once's verdict on herdr's reply (Once, with last_json's reader LastJSON), agent_info's read of
// herdr agent get (Info), prompt_settle's reads after a prompt (Settle) and start_agent's fable rule
// (FableReads).
package prompt

import (
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// The verdicts Once and Settle give, and the states they read.
const (
	Sent    = "sent"   // herdr sent it, or may have, and named no status
	Unread  = "unread" // herdr failed with nothing it could read: whether it sent anything is unknown
	Taken   = "taken"  // Settle: the agent shows it took the prompt
	again   = "again " // Settle: no turn ran, then the status
	unsure  = "unsure "
	working = "working"
	blocked = "blocked"
	idle    = "idle"
	done    = "done"
	none    = "-" // Info's word for a status or completion herdr did not give
)

// keyStatus is the key herdr's replies give an agent's status under: deliver_prompt's taken-up gate
// reads it (internal/layers's agent_status check allows it here).
const keyStatus = "agent_status"

// settleNap is how many seconds, scaled, Settle sleeps before each read.
const settleNap = 5

// fableTry is how many ms each of FableReads's reads stands for: settleNap's 5 s.
const fableTry = 5000

// refused are herdr's codes for a prompt it refused before sending anything.
var refused = []string{"agent_blocked", "agent_not_found", "pane_not_found", "server_unavailable"}

// LastJSON is last_json: "<agent_status>:<error code>" from the last line of text that is a JSON
// object (json.loads's), either part empty when it has none. Lines end where Python's splitlines ends
// them. A "result", "agent" or "error" that is set and no object made the Python raise, and gives ":".
func LastJSON(text string) string {
	var r pyjson.Object
	for _, line := range strings.FieldsFunc(text, pyLineEnd) {
		if v, err := pyjson.Decode([]byte(line)); err == nil {
			if o, ok := v.(pyjson.Object); ok {
				r = o
			}
		}
	}
	a, ok1 := objectOr(r, "result")
	e, ok2 := objectOr(r, "error")
	agent, ok3 := objectOr(a, "agent")
	if !ok1 || !ok2 || !ok3 {
		return ":"
	}
	return text0(agent, keyStatus) + ":" + text0(e, "code")
}

// Once is prompt_once's verdict on herdr's reply to one waiting prompt: working or blocked; herdr's
// code when it refused before sending anything (refused); Unread when herdr failed with no JSON it
// could read; else Sent (a timeout, agent_prompt_stalled, a newer code, or a reply with no status).
// bash read herdr's stdout and stderr as one stream; here stderr's lines come after stdout's, where
// herdr writes its error.
func Once(call iface.HerdrCall) string {
	r := LastJSON(call.Stdout + "\n" + call.Stderr)
	switch {
	case strings.HasPrefix(r, working+":"), strings.HasPrefix(r, blocked+":"):
		return r[:strings.IndexByte(r, ':')]
	case refusedCode(r):
		return r[strings.IndexByte(r, ':')+1:]
	case r == ":" && (call.Exit != 0 || call.Err != nil):
		return Unread
	}
	return Sent
}

// refusedCode is the *:agent_blocked|*:agent_not_found|... arm of prompt_once's case.
func refusedCode(r string) bool {
	for _, code := range refused {
		if strings.HasSuffix(r, ":"+code) {
			return true
		}
	}
	return false
}

// Info is agent_info over herdr agent get's reply: the agent's status and completion_seq, each "-"
// when herdr gives none, or both "-" when its stdout is no JSON with result.agent an object. herdr
// 0.9.5 gives completion_seq only to a done agent. A status holding whitespace splits as bash's read
// split the Python's line.
func Info(call iface.HerdrCall) (status, completion string) {
	return readTwo(infoLine(call.Stdout))
}

// infoLine is the line agent_info's Python printed: "<status or -> <completion_seq or ->", "" where
// it raised.
func infoLine(stdout string) string {
	v, err := pyjson.Decode([]byte(stdout))
	d, ok := v.(pyjson.Object)
	if err != nil || !ok {
		return ""
	}
	res, _ := d.Get("result")
	ro, ok := res.(pyjson.Object)
	if !ok {
		return ""
	}
	ag, _ := ro.Get("agent")
	a, ok := ag.(pyjson.Object)
	if !ok {
		return ""
	}
	s, c := none, none
	if v, _ := a.Get(keyStatus); truthy(v) {
		s = pyStr(v)
	}
	if v, held := a.Get("completion_seq"); held {
		c = pyStr(v)
	}
	return s + " " + c
}

// readTwo is `read -r s c <<< line; echo "${s:--} ${c:--}"`: the first line, its first word and the
// rest, each "-" when empty.
func readTwo(line string) (string, string) {
	line, _, _ = strings.Cut(line, "\n")
	s, c := strings.Trim(line, " \t"), ""
	if i := strings.IndexAny(s, " \t"); i >= 0 {
		s, c = s[:i], strings.TrimLeft(s[i:], " \t")
	}
	if s == "" {
		s = none
	}
	if c == "" {
		c = none
	}
	return s, c
}

// SettleDeps are Settle's reads: herdr, the scaled sleep (clock.Nap), and, for an agent with a
// Claude session on record, whether that session shows it took the prompt (session_took); nil
// for none.
type SettleDeps struct {
	Agents iface.Prompts
	Nap    func(seconds float64) error
	Took   func() bool
}

// SettleArgs are prompt_settle's: the agent, agent_info's read of it before the prompt, and how many
// reads to make (SETTLE_READS).
type SettleArgs struct {
	Target, Status, Completion string
	Reads                      int
}

// Settle is prompt_settle: after a prompt that went out (or may have) with no status in herdr's
// reply, it reads the agent up to a.Reads times, settleNap seconds apart, and gives Taken on working,
// blocked, a completion_seq that was not there before (a turn finished since) or d.Took. "again
// <status>" when no turn ran: idle before and on the last read with the same completion_seq, or done
// with the same one. Else "unsure <why>": two failed reads in a row (herdr down), no baseline (a status
// before that is not idle, done, working or blocked), or anything else.
func Settle(d SettleDeps, a SettleArgs) string {
	s, c, misses := none, none, 0
	known := a.Status == idle || a.Status == done || a.Status == working || a.Status == blocked
	for i := 1; i <= a.Reads; i++ {
		// bin/swarm.sh checked the scale at startup, and bash's nap carried on past a failed sleep too.
		_ = d.Nap(settleNap)
		s, c = Info(d.Agents.AgentGet(a.Target))
		if s == working || s == blocked {
			return Taken
		}
		if s == none {
			if misses++; misses >= 2 {
				break
			}
			continue
		}
		misses = 0
		if known && c != none && c != a.Completion {
			return Taken
		}
		if d.Took != nil && d.Took() {
			return Taken
		}
	}
	switch {
	case known && c == a.Completion && (s == idle && a.Status == idle || s == done && c != none):
		return again + s
	case s == none:
		return unsure + "herdr gave no status for it"
	case !known:
		return unsure + "herdr reads it " + s + ", with nothing from before the prompt to compare it with"
	}
	return unsure + "herdr reads it " + s + " with no turn finished since"
}

// Timeouts are start_agent's prompt timeouts in ms (PROMPT_TIMEOUT_MS and SLOW_PROMPT_TIMEOUT_MS), and
// whether the user set the prompt timeout (its setting is set and not empty).
type Timeouts struct {
	PromptMs, SlowMs int
	Set              bool
}

// FableReads is start_agent's fable rule for its brief's reads: SlowMs in all, herdr's wait as it is
// and the reads after it making each of deliver_prompt's two tries half of it, so (SlowMs/2 -
// PromptMs) / fableTry, as bash's integer division gives it. Any other model, and a prompt timeout
// the user set, keep reads.
func FableReads(model string, reads int, t Timeouts) int {
	if model != "fable" || t.Set {
		return reads
	}
	return (t.SlowMs/2 - t.PromptMs) / fableTry
}

// objectOr is `(o.get(key) or {})` for an object o (nil reads as {}): the value, or an empty object
// when it is unset or falsy; false when it is set, truthy and no object, where the Python's .get raised.
func objectOr(o pyjson.Object, key string) (pyjson.Object, bool) {
	v, _ := o.Get(key)
	if !truthy(v) {
		return nil, true
	}
	got, ok := v.(pyjson.Object)
	return got, ok
}

// text0 is `"%s" % (o.get(key) or "")`.
func text0(o pyjson.Object, key string) string {
	v, _ := o.Get(key)
	if !truthy(v) {
		return ""
	}
	return pyStr(v)
}

// pyStr is Python's str(v) for a decoded JSON scalar, as "%s" gives it.
// ponytail: a list or object prints as its JSON, not as Python's repr; herdr sends neither here.
func pyStr(v any) string {
	switch v := v.(type) {
	case nil, bool, float64, string:
		return merge.Str(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case pyjson.BigInt:
		return string(v)
	}
	b, _ := pyjson.Encode(v)
	return string(b)
}

// truthy is Python's bool(v) for a decoded JSON value.
func truthy(v any) bool {
	switch v := v.(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != ""
	case int64:
		return v != 0
	case float64:
		return v != 0
	case []any:
		return len(v) > 0
	case pyjson.Object:
		return len(v) > 0
	}
	return true // a BigInt is past int64, so never 0
}

// pyLineEnd is a character Python's str.splitlines ends a line at.
func pyLineEnd(r rune) bool {
	switch r {
	case '\n', '\r', '\v', '\f', '\x1c', '\x1d', '\x1e', '\u0085', ' ', ' ':
		return true
	}
	return false
}
