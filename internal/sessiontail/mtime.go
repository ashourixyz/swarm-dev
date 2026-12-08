// Package sessiontail decides when an agent last did its own work, from the end of its Claude Code
// session log and its Task subagents' logs, rule for rule as the Python it replaced (own_work, last_work
// and newest) read them. It reads the logs only through Reader.
package sessiontail

import (
	"bytes"
	"fmt"
	"io/fs"
	"math"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/pytext"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// Reader is what LastWork and Newest read a log through. The store satisfies it as it is.
type Reader interface {
	// ReadTail returns the last n bytes of path, or all of it when it is shorter, and its size.
	ReadTail(path string, n int64) (tail []byte, size int64, err error)
	// Stat returns path's file info, following a symlink.
	Stat(path string) (fs.FileInfo, error)
}

// The blocks LastWork reads from a log's end: the first is 64 KB, and each pass reads one this many
// times larger, until it has the whole log.
const (
	firstBlock  = 64 << 10
	blockGrowth = 4
)

// The values OwnWork compares a log entry's fields with.
const (
	assistantType  = "assistant"
	userType       = "user"
	toolResultType = "tool_result"
	syntheticModel = "<synthetic>" // the model Claude Code names on an assistant message it wrote itself
)

// microsPerSecond is how many microseconds a second holds: a Python datetime's resolution.
const microsPerSecond = 1_000_000

// nanosToSeconds turns a stat's nanoseconds into seconds, as CPython's st_mtime does.
const nanosToSeconds = 1e-9

// OwnWork reports whether the log entry d is the agent's own work: an assistant message (not Claude
// Code's synthetic one) or a tool result. A compaction, summary or background-task notice is not,
// though the session writes them while idle. d is a value pyjson.Decode gave.
func OwnWork(d any) bool {
	o, isObject := d.(pyjson.Object)
	if !isObject || truthy(field(o, "isCompactSummary")) || truthy(field(o, "isMeta")) {
		return false
	}
	m, isObject := field(o, "message").(pyjson.Object)
	if !isObject {
		m = pyjson.Object{}
	}
	kind := field(o, "type")
	if isString(kind, assistantType) {
		return !isString(field(m, "model"), syntheticModel)
	}
	content, isList := field(m, "content").([]any)
	if !isString(kind, userType) || !isList {
		return false
	}
	for _, x := range content {
		if x, isObject := x.(pyjson.Object); isObject && isString(field(x, "type"), toolResultType) {
			return true
		}
	}
	return false
}

// LastWork is the epoch second of the newest own-work entry in the log at path, read from its end
// back, and true; or false with none. An entry with no timestamp, or one with no offset, is dated by
// the log's mtime. It reads blocks from the end, the first firstBlock bytes and each next one
// blockGrowth times larger, and splits them on "\n" alone, so a U+2028 that Node's JSON writer leaves
// raw inside a string stays in its line. A block that does not reach the log's start drops its first
// line, which may be cut. The error is the read's or the stat's.
func LastWork(r Reader, path string) (int64, bool, error) {
	for n := int64(firstBlock); ; n *= blockGrowth {
		tail, size, err := r.ReadTail(path, n)
		if err != nil {
			return 0, false, err
		}
		lines := bytes.Split(tail, []byte("\n"))
		if size > n {
			lines = lines[1:]
		}
		for i := len(lines) - 1; i >= 0; i-- {
			d, err := pyjson.Decode([]byte(pytext.DecodeReplace(lines[i])))
			if err != nil || !OwnWork(d) {
				continue
			}
			return entryTime(r, path, d.(pyjson.Object))
		}
		if n >= size || n > math.MaxInt64/blockGrowth {
			return 0, false, nil
		}
	}
}

// Newest is the newest own work across paths, the session log and its Task subagents' logs, and
// true; or false with none. A path that cannot be read, such as one removed since the glob that
// found it, gives no sign.
func Newest(r Reader, paths []string) (int64, bool) {
	var best int64
	found := false
	for _, p := range paths {
		t, ok, err := LastWork(r, p)
		if err != nil || !ok {
			continue
		}
		if !found || t > best {
			best, found = t, true
		}
	}
	return best, found
}

// entryTime is the own-work entry d's time, as last_work gives it: its timestamp's epoch second, cut
// toward zero, or, for an entry with none that report.MergeTime reads, the log's mtime's.
func entryTime(r Reader, path string, d pyjson.Object) (int64, bool, error) {
	// str(d.get("timestamp") or ""): a value that is not a string never reads as a time.
	if s, isString := field(d, "timestamp").(string); isString {
		if t, ok := report.MergeTime(s); ok {
			return epochSecond(t.Unix(), t.Nanosecond()/1000)
		}
	}
	info, err := r.Stat(path)
	if err != nil {
		return 0, false, err
	}
	mtime := info.ModTime()
	// os.path.getmtime is the float CPython makes of sec + nsec*1e-9; each conversion here rounds, as C's
	// operations do, so Go fuses no multiply-add that C would round twice.
	seconds := float64(mtime.Unix()) + float64(float64(mtime.Nanosecond())*nanosToSeconds)
	return int64(seconds), true, nil
}

// epochSecond is int(t.timestamp()) for a time sec seconds and micros microseconds past the epoch,
// sec cut down: Python divides the whole microseconds by a million into the nearest float, then cuts
// toward zero. strconv.ParseFloat rounds the decimal to the nearest float just as Python's division
// does, so a time a microsecond short of a second can round up to it.
func epochSecond(sec int64, micros int) (int64, bool, error) {
	total := sec*microsPerSecond + int64(micros)
	sign := ""
	if total < 0 {
		sign, total = "-", -total
	}
	f, err := strconv.ParseFloat(fmt.Sprintf("%s%d.%06d", sign, total/microsPerSecond, total%microsPerSecond), 64)
	if err != nil {
		return 0, false, err
	}
	return int64(f), true, nil
}

// field is o's value for key, or nil without it, as Python's d.get(key) gives.
func field(o pyjson.Object, key string) any {
	v, _ := o.Get(key)
	return v
}

// isString reports whether v is the string s, as Python's v == s does for a decoded JSON value.
func isString(v any, s string) bool {
	got, ok := v.(string)
	return ok && got == s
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
