package sessiontail

import (
	"bytes"

	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/pytext"
)

// endedTail is how much of a log's end Ended reads: its last megabyte. An entry past it reads as not
// ended.
const endedTail = 1 << 20

// endTurn is the stop_reason Claude Code writes on each entry of an assistant message that ended its
// turn.
const endTurn = "end_turn"

// Ended reports whether the session log at path ends its turn: over the log's last endedTail bytes,
// the last assistant or user entry that is not a Task subagent's (isSidechain) must be an assistant
// message, not Claude Code's synthetic one, with stop_reason end_turn. So no tool call waits for its
// result, and no user entry (a prompt, a scheduled one included, or a tool result) followed. The tail
// is split on "\n" alone, as LastWork splits it, and a tail that does not reach the log's start drops
// its first line, which may be cut. A line that is not JSON, or not an object, is passed over. No such
// entry, or a log that cannot be read, is false: busy.
func Ended(r Reader, path string) bool {
	_, ended := endedMessage(r, path)
	return ended
}

// endedMessage is Ended's read, with the assistant message the turn ended on; nil and false when the
// log does not end its turn.
func endedMessage(r Reader, path string) (pyjson.Object, bool) {
	tail, size, err := r.ReadTail(path, endedTail)
	if err != nil {
		return nil, false
	}
	lines := bytes.Split(tail, []byte("\n"))
	if size > endedTail {
		lines = lines[1:]
	}
	for i := len(lines) - 1; i >= 0; i-- {
		d, err := pyjson.Decode([]byte(pytext.DecodeReplace(lines[i])))
		if err != nil {
			continue
		}
		o, isObject := d.(pyjson.Object)
		if !isObject || truthy(field(o, "isSidechain")) {
			continue
		}
		kind := field(o, "type")
		if !isString(kind, assistantType) && !isString(kind, userType) {
			continue
		}
		m, isObject := field(o, "message").(pyjson.Object)
		if !isObject {
			m = pyjson.Object{}
		}
		if isString(kind, assistantType) && !isString(field(m, "model"), syntheticModel) && isString(field(m, "stop_reason"), endTurn) {
			return m, true
		}
		return nil, false
	}
	return nil, false
}
