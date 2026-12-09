package leadstop

import (
	"time"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// stopSeconds is hooks/lead-stop.sh's LEAD_STOP_SECONDS: how long the whole hook may run, under
// hooks.json's 60, before it allows the stop.
const stopSeconds = 45

// minWindow is the deadline's floor, as the hook's perl has it: however small the scale, the hook
// gets a second.
const minWindow = time.Second

// Deadline is when lead-stop gives up and allows the stop: now plus stopSeconds times
// SWARM_SLEEP_SCALE, through clock.Scaled, and minWindow at least. A scale that fails bin/swarm.sh's
// startup check (clock.Scale's error) gives minWindow, as the hook's perl read such a scale: as 0, or
// as the number it starts with. The swarm.sh call after it then fails that same check, so the stop is
// allowed with the verdict logged for step -; a swarm.sh that checks no scale, as a test's stub, gets
// its second. The error is for a scale too large to count, which Scaled refuses.
func Deadline(now time.Time) (time.Time, error) {
	if _, err := clock.Scale(); err != nil {
		return now.Add(minWindow), nil
	}
	d, err := clock.Scaled(stopSeconds)
	if err != nil {
		return time.Time{}, err
	}
	return now.Add(max(d, minWindow)), nil
}

// The block's reason is the step line between these two.
const (
	reasonHead = "next says: "
	reasonTail = ". Start it now, or tell the user why it cannot start."
)

// Block is the decision lead-stop prints to keep the lead's turn going, byte for byte as the hook's
// python3 prints it: json.dumps of {"decision": "block", "reason": ...} and an LF, the reason naming
// line. A byte of line that is not UTF-8 is read as python3 reads the environment, through
// surrogateescape, so it is written \udcXX.
func Block(line string) ([]byte, error) {
	b, err := pyjson.Encode(pyjson.Object{
		{Key: "decision", Value: "block"},
		{Key: "reason", Value: reasonHead + surrogateEscaped(line) + reasonTail},
	})
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// lowSurrogate is where surrogateescape puts a byte that is not UTF-8: U+DC00 plus the byte.
const lowSurrogate = 0xDC00

// surrogateEscaped is s as python3 decodes it with surrogateescape, in pyjson's string form: valid
// UTF-8 kept, and each byte of an invalid sequence (an encoded surrogate among them) as U+DC00 plus
// the byte, held in its three-byte form.
func surrogateEscaped(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	var b []byte
	for i := 0; i < len(s); {
		r, w := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && w == 1 {
			u := lowSurrogate + rune(s[i])
			b = append(b, 0xed, byte(0x80|u>>6&0x3f), byte(0x80|u&0x3f))
		} else {
			b = append(b, s[i:i+w]...)
		}
		i += w
	}
	return string(b)
}

// Verdict is what lead-stop did with the stop, the outcome of its events.tsv line.
type Verdict string

// The two verdicts.
const (
	Blocked Verdict = "blocked"
	Allowed Verdict = "allowed"
)

// verdictCommand is the line's command column.
const verdictCommand = "lead-stop"

// roleField is the tail field that marks the line as the lead's.
const roleField = "role=lead"

// LogVerdict appends the hook's verdict line through a, as the hook's log does:
// `lead-stop <step> blocked|allowed ~~ role=lead version=<v>`, at now. The step is -, the hook's
// own default, when the step was not read. It returns Append's error, which names
// SWARM_FORBID_PROJECT when a's project is the checkout the tests run from, or a worktree of it.
// The hook drops every error, and so may its caller.
func LogVerdict(a *events.Appender, now time.Time, step string, verdict Verdict) error {
	return a.Append(now, verdictCommand, step, string(verdict), roleField)
}
