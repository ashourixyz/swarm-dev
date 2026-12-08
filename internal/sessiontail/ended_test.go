package sessiontail

import (
	"io/fs"
	"strings"
	"testing"
)

// The log entries the Ended tests build logs from, one line each.
const (
	endedEntry     = `{"type":"assistant","message":{"model":"claude-opus-5-5","stop_reason":"end_turn"}}`
	toolUseEntry   = `{"type":"assistant","message":{"model":"claude-opus-5-5","stop_reason":"tool_use"}}`
	syntheticEntry = `{"type":"assistant","message":{"model":"<synthetic>","stop_reason":"end_turn"}}`
	promptEntry    = `{"type":"user","message":{"content":"carry on"}}`
	toolResult     = `{"type":"user","message":{"content":[{"type":"tool_result"}]}}`
	systemEntry    = `{"type":"system","subtype":"turn_duration"}`
)

// sidechain is entry marked as a Task subagent's.
func sidechain(entry string) string { return `{"isSidechain":true,` + entry[1:] }

// errReader is a Reader whose every read fails, as a log removed since it was found does.
type errReader struct{}

func (errReader) ReadTail(string, int64) ([]byte, int64, error) { return nil, 0, fs.ErrNotExist }
func (errReader) Stat(string) (fs.FileInfo, error)              { return nil, fs.ErrNotExist }

// TestEnded goes red if someone reads a turn as over on a tool call, a later user entry, a synthetic
// message or a missing stop_reason, lets a Task subagent's entry or a system entry decide it, or stops
// passing over a line that is not a JSON object.
func TestEnded(t *testing.T) {
	for _, c := range []struct {
		name string
		log  []string
		want bool
	}{
		{"an assistant message that ended its turn", []string{promptEntry, endedEntry}, true},
		{"system entries after it", []string{endedEntry, systemEntry, systemEntry}, true},
		{"a line that is not JSON, or not an object, after it", []string{endedEntry, "not json", `["x"]`, ""}, true},
		{"a tool call waiting on its result", []string{endedEntry, toolUseEntry}, false},
		{"a user prompt after it", []string{endedEntry, promptEntry}, false},
		{"a tool result after it", []string{endedEntry, toolResult}, false},
		{"a synthetic message", []string{toolUseEntry, syntheticEntry}, false},
		{"an assistant message with no stop_reason", []string{`{"type":"assistant","message":{"model":"m"}}`}, false},
		{"an assistant entry whose message is not an object", []string{`{"type":"assistant","message":"end_turn"}`}, false},
		{"a sidechain's tool call after it, skipped", []string{endedEntry, sidechain(toolUseEntry)}, true},
		{"a sidechain's end_turn after a tool call, skipped", []string{toolUseEntry, sidechain(endedEntry)}, false},
		{"a sidechain flag that is false", []string{toolUseEntry, `{"isSidechain":false,` + endedEntry[1:]}, true},
		{"no assistant or user entry", []string{systemEntry}, false},
		{"an empty log", nil, false},
	} {
		r := &memReader{log: strings.Join(c.log, "\n")}
		if len(c.log) > 0 {
			r.log += "\n"
		}
		if got := Ended(r, "log"); got != c.want {
			t.Errorf("%s: Ended = %v, want %v", c.name, got, c.want)
		}
	}
}

// TestEndedReadsTheLastMegabyte goes red if someone reads more or less than the log's last megabyte,
// or keeps the first line of a tail that does not reach the log's start, which may be cut.
func TestEndedReadsTheLastMegabyte(t *testing.T) {
	filler := func(n int) string { return strings.Repeat("x", n-1) + "\n" }
	inside := &memReader{log: endedEntry + "\n" + filler(endedTail-len(endedEntry)-1)}
	if !Ended(inside, "log") || inside.reads[0] != endedTail {
		t.Errorf("an entry inside the last megabyte: not ended, or read %v bytes", inside.reads)
	}
	past := &memReader{log: endedEntry + "\n" + filler(endedTail)}
	if Ended(past, "log") {
		t.Error("an entry before the last megabyte: ended, want not ended")
	}
	// The tail starts one byte into the entry's line: what is left of it would parse as an object, so
	// only dropping the cut first line keeps it out.
	cut := &memReader{log: " " + endedEntry + "\n" + filler(endedTail-len(endedEntry)-1)}
	if Ended(cut, "log") {
		t.Error("an entry whose line the tail cuts: ended, want not ended")
	}
}

// TestEndedUnreadable goes red if a log that cannot be read reads as ended.
func TestEndedUnreadable(t *testing.T) {
	if Ended(errReader{}, "log") {
		t.Error("an unreadable log: ended, want not ended")
	}
}
