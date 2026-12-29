package herdrwait

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// pollSlice is each slice's length here, short so that pollSlices of them run fast.
const pollSlice = 10 * time.Millisecond

// pollSlices is how many slices away the deadline of every run here is: 2 s, so a run to the deadline
// still has room for many slices on a loaded runner, where one slice has taken 250 ms.
const pollSlices = 200

// pollStall is the stall_minutes setting every run here has.
const pollStall = 105

// pollSession is the session id of the agent every run here waits on.
const pollSession = "sess-poll"

// pollWorking is the pane's screen while the agent works; pollUsageWaiting is it on the usage limit,
// as Claude Code says it waits the limit out itself.
const (
	pollWorking      = "⏺ Working on it.\n"
	pollUsageWaiting = "⏺ Working on it.\n\n⚠ Usage limit reached · limit resets 3pm\n  Continuing shortly\n"
)

// pollHerdr is a herdr socket that acks every subscription, answers agent.get with status and the
// name name gives for the nth agent.get, and agent.read with the screen screen gives for the nth read
// ("" for an error reply), and counts each request, keeping when each read came. Its embedded runner
// is nil, so any call that would start a process (an agent list, ps, a pane read through the CLI)
// panics.
type pollHerdr struct {
	iface.AgentRunner
	dialErr error
	dialOK  int // with dialErr, how many connections succeed before it
	dials   int
	status  string
	screen  func(n int) string
	name    func(n int) string
	mu      sync.Mutex
	counts  map[string]int
	reads   []time.Time
}

func (h *pollHerdr) Events(string, time.Time) (iface.EventStream, error) {
	h.mu.Lock()
	h.dials++
	n := h.dials
	h.mu.Unlock()
	if h.dialErr != nil && n > h.dialOK {
		return nil, h.dialErr
	}
	return &pollConn{h: h}, nil
}

func (h *pollHerdr) count(method string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.counts[method]
}

// pollConn is one connection to pollHerdr: it sends its reply, then nothing, so a later read times out.
type pollConn struct {
	h     *pollHerdr
	reply string
}

func (c *pollConn) Send(line []byte, _ time.Time) error {
	req, err := pyjson.Decode(line)
	if err != nil {
		return err
	}
	method, _ := req.(pyjson.Object).Get("method")
	name, _ := method.(string)
	c.h.mu.Lock()
	c.h.counts[name]++
	n := c.h.counts[name]
	if name == "agent.read" {
		c.h.reads = append(c.h.reads, time.Now())
	}
	c.h.mu.Unlock()
	switch name {
	case "events.subscribe":
		c.reply = ack
	case "agent.get":
		who, err := pyjson.Encode(c.h.name(n))
		if err != nil {
			return err
		}
		c.reply = `{"id": "swarm-get", "result": {"agent": {"pane_id": "w:7", "name": ` + string(who) + `, "agent_status": "` + c.h.status + `"}}}`
	case "agent.read":
		if c.h.screen(n) == "" {
			c.reply = `{"id": "swarm-read", "error": {"code": "agent_not_found"}}`
			return nil
		}
		text, err := pyjson.Encode(c.h.screen(n))
		if err != nil {
			return err
		}
		c.reply = `{"id": "swarm-read", "result": {"type": "agent_read", "read": {"pane_id": "w:7", "text": ` + string(text) + `}}}`
	default:
		return fmt.Errorf("pollHerdr has no method %q", name)
	}
	return nil
}

func (c *pollConn) ReadLine(deadline time.Time) ([]byte, error) {
	if c.reply != "" {
		line := c.reply
		c.reply = ""
		return []byte(line), nil
	}
	time.Sleep(time.Until(deadline))
	return nil, fmt.Errorf("read: %w", os.ErrDeadlineExceeded)
}

func (c *pollConn) Close() error { return nil }

// pollScene is one run's files: Claude Code's session files, the pane file, the board and events.tsv.
type pollScene struct {
	dir    string
	newest int64 // the session logs' newest own work; 0 for none
}

// pollSetup is a scene where every read is quiet: the session busy in a file of this process's pid,
// the pane changed a minute ago, the story on the board, and the wait just begun.
func pollSetup(t *testing.T) *pollScene {
	t.Helper()
	s := &pollScene{dir: t.TempDir()}
	for _, d := range []string{"sessions", "panes", "stories"} {
		if err := os.MkdirAll(filepath.Join(s.dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	s.session(t, "1.json", pollSession, "busy", os.Getpid())
	s.paneAt(t, time.Now().Add(-time.Minute))
	s.write(t, "stories/s-poll.md", "---\nstatus: ready\n---\n")
	s.write(t, "events.tsv", "")
	return s
}

func (s *pollScene) write(t *testing.T, rel, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(s.dir, rel), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// session writes Claude Code's file for session sid in status, its process pid.
func (s *pollScene) session(t *testing.T, file, sid, status string, pid int) {
	t.Helper()
	s.write(t, "sessions/"+file, fmt.Sprintf(`{"pid":%d,"sessionId":%q,"status":%q,"kind":"interactive"}`, pid, sid, status))
}

// paneAt writes pane_check's file for the agent: the working screen read last, changed at at.
func (s *pollScene) paneAt(t *testing.T, at time.Time) {
	t.Helper()
	s.paneRecord(t, pollWorking, at)
}

// paneRecord writes pane_check's file for the agent: screen read last, its pane changed at at.
func (s *pollScene) paneRecord(t *testing.T, screen string, at time.Time) {
	t.Helper()
	s.write(t, "panes/s-poll", PollCksum(strings.TrimRight(screen, "\n"))+"\t"+strconv.FormatInt(at.Unix(), 10)+"\t\n")
}

// loop is a PollLoop on h over the scene, a wait --stall begun at since, with its deadline pollSlices
// slices from now.
func (s *pollScene) loop(h *pollHerdr, since time.Time) PollLoop {
	return PollLoop{
		Runner: h, Store: store.Files{}, Socket: "/fake/h.sock", Pane: pane, Slice: pollSlice,
		Deadline: time.Now().Add(pollSlices * pollSlice),
		Watch: PollWatch{
			Session: pollSession, Sessions: filepath.Join(s.dir, "sessions"), PaneFile: filepath.Join(s.dir, "panes", "s-poll"),
			StallMinutes: pollStall, Since: strconv.FormatInt(since.Unix(), 10), Slug: "s-poll",
			StoryFile: filepath.Join(s.dir, "stories", "s-poll.md"), Events: filepath.Join(s.dir, "events.tsv"), Name: "s-poll",
			Newest: func() (int64, bool) { return s.newest, s.newest > 0 },
		},
	}
}

// pollHerdrWorking is a herdr that reads the agent s-poll working on a working screen.
func pollHerdrWorking() *pollHerdr {
	return &pollHerdr{status: "working", screen: pollScreenAlways(pollWorking), name: pollNameAlways("s-poll"),
		counts: map[string]int{}}
}

func pollScreenAlways(text string) func(int) string { return func(int) string { return text } }
func pollNameAlways(name string) func(int) string   { return func(int) string { return name } }

// pollRenamedAfter names the agent s-poll for k agent.get reads, and s-poll-done1, its retired name, after.
func pollRenamedAfter(k int) func(int) string {
	return func(n int) string {
		if n <= k {
			return "s-poll"
		}
		return "s-poll-done1"
	}
}

func (h *pollHerdr) readAt(n int) time.Time {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.reads[n-1]
}

// pollRun runs l's loop from a first slice and gives how long it took and what it gave.
func pollRun(t *testing.T, l PollLoop) (time.Duration, PollEnd, error) {
	t.Helper()
	start := time.Now()
	end, err := l.Run(pollSlice)
	return time.Since(start), end, err
}

// If someone made the loop hand back after every slice, or made a quiet slice start a process (an
// agent list, ps, a pane read through herdr's CLI), this goes red: a quiet wait runs every slice to its
// deadline in one call, on the socket alone, one subscription and one screen read a slice, the last too.
func TestPollLoopQuietSlicesStartNothing(t *testing.T) {
	t.Parallel() // it runs to the 2 s deadline, as the other runs to it do, so they share one wait
	s := pollSetup(t)
	h := pollHerdrWorking()
	l := s.loop(h, time.Now())
	took, _, err := pollRun(t, l)
	if err != nil {
		t.Fatalf("Run gave %v, want nil", err)
	}
	subs, reads := h.count("events.subscribe"), h.count("agent.read")
	if subs < 3 || time.Now().Before(l.Deadline) {
		t.Errorf("Run ran %d slices in %v, want a run of many slices to the deadline", subs, took)
	}
	if reads != subs {
		t.Errorf("Run read the screen %d times over %d slices, want once a slice", reads, subs)
	}
}

// If someone dropped one of the quiet reads, the case that reads it goes red: the loop must hand back
// to bash after the first slice that reads something today's bash pass would end the wait on.
func TestPollLoopHandsBackWhenAPassMayEnd(t *testing.T) {
	old := time.Now().Add(-2 * pollStall * time.Minute)
	cases := []struct {
		name   string
		since  time.Time
		edit   func(t *testing.T, s *pollScene, h *pollHerdr)
		slices int // the slice it hands back after; 0 for the first
	}{
		{"the session file says idle", time.Now(), func(t *testing.T, s *pollScene, _ *pollHerdr) {
			s.session(t, "1.json", pollSession, "idle", os.Getpid())
		}, 0},
		{"a second live file of the session says waiting", time.Now(), func(t *testing.T, s *pollScene, _ *pollHerdr) {
			s.session(t, "2.json", pollSession, "waiting", os.Getpid())
		}, 0},
		{"the session's only file is a dead process's", time.Now(), func(t *testing.T, s *pollScene, _ *pollHerdr) {
			s.session(t, "1.json", pollSession, "busy", 0)
		}, 0},
		{"no pane file yet", time.Now(), func(t *testing.T, s *pollScene, _ *pollHerdr) {
			if err := os.Remove(filepath.Join(s.dir, "panes", "s-poll")); err != nil {
				t.Fatal(err)
			}
		}, 0},
		{"the pane last changed stall_minutes ago", time.Now(), func(t *testing.T, s *pollScene, _ *pollHerdr) {
			s.paneAt(t, time.Now().Add(-pollStall*time.Minute))
		}, 0},
		{"the pane shows the usage limit's waiting line", time.Now(), func(_ *testing.T, _ *pollScene, h *pollHerdr) {
			h.screen = pollScreenAlways(pollUsageWaiting)
		}, 0},
		{"herdr gives no screen", time.Now(), func(_ *testing.T, _ *pollScene, h *pollHerdr) {
			h.screen = pollScreenAlways("")
		}, 0},
		{"herdr stops giving the screen after the first read", time.Now(), func(_ *testing.T, _ *pollScene, h *pollHerdr) {
			h.screen = func(n int) string {
				if n > 1 {
					return ""
				}
				return pollWorking
			}
		}, 2},
		{"the pane holds another agent's name", time.Now(), func(_ *testing.T, _ *pollScene, h *pollHerdr) {
			h.name = pollNameAlways("s-poll-done1")
		}, 0},
		{"the story left the board", time.Now(), func(t *testing.T, s *pollScene, _ *pollHerdr) {
			if err := os.Remove(filepath.Join(s.dir, "stories", "s-poll.md")); err != nil {
				t.Fatal(err)
			}
		}, 0},
		{"no sign of life for stall_minutes", old, func(*testing.T, *pollScene, *pollHerdr) {}, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := pollSetup(t)
			h := pollHerdrWorking()
			c.edit(t, s, h)
			_, _, err := pollRun(t, s.loop(h, c.since))
			if err != nil {
				t.Fatalf("Run gave %v, want nil", err)
			}
			if subs := h.count("events.subscribe"); subs != max(c.slices, 1) {
				t.Errorf("Run ran %d slices, want it to hand back after %d", subs, max(c.slices, 1))
			}
		})
	}
}

// If someone made a stale wait start, or an old pane, hand back while the builder still works, or
// read only busy as a busy session, these go red: each is a quiet run to the deadline.
func TestPollLoopStaysQuiet(t *testing.T) {
	t.Parallel() // it runs to the 2 s deadline, as the other runs to it do, so they share one wait
	old := time.Now().Add(-2 * pollStall * time.Minute)
	cases := []struct {
		name  string
		since time.Time
		edit  func(t *testing.T, s *pollScene, l *PollLoop)
	}{
		{"a Bash tool call runs: the file says shell", time.Now(), func(t *testing.T, s *pollScene, _ *PollLoop) {
			s.session(t, "1.json", pollSession, "shell", os.Getpid())
		}},
		{"another session's file says idle", time.Now(), func(t *testing.T, s *pollScene, _ *PollLoop) {
			s.session(t, "2.json", "sess-other", "idle", os.Getpid())
		}},
		{"a dead process's file of the session says idle", time.Now(), func(t *testing.T, s *pollScene, _ *PollLoop) {
			s.session(t, "2.json", pollSession, "idle", 0)
		}},
		{"an old wait, its session log written a minute ago", old, func(_ *testing.T, s *pollScene, _ *PollLoop) {
			s.newest = time.Now().Add(-time.Minute).Unix()
		}},
		{"an old wait, events.tsv's start of the story a minute ago", old, func(t *testing.T, s *pollScene, _ *PollLoop) {
			at := time.Now().UTC().Add(-time.Minute).Format("2006-01-02T15:04:05Z")
			s.write(t, "events.tsv", at+"\tstory\ts-poll\tw:1\tok\n")
		}},
		{"a wait with no stall, its story gone", time.Now(), func(t *testing.T, s *pollScene, l *PollLoop) {
			l.Watch.Since = ""
			if err := os.Remove(filepath.Join(s.dir, "stories", "s-poll.md")); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := pollSetup(t)
			h := pollHerdrWorking()
			l := s.loop(h, c.since)
			c.edit(t, s, &l)
			took, _, err := pollRun(t, l)
			if err != nil {
				t.Fatalf("Run gave %v, want nil", err)
			}
			// The deadline was set as the loop was built, before the case's edits: Run ends at or past it.
			if subs := h.count("events.subscribe"); subs < 3 || time.Now().Before(l.Deadline) {
				t.Errorf("Run ran %d slices in %v, want a run of many slices to the deadline", subs, took)
			}
		})
	}
}

// If someone ran the quiet reads after herdr already gave a word, or slept on past it, this goes red:
// herdr's idle ends the first slice, which hands back after one subscription and one screen read,
// with no name read past Wait's own.
func TestPollLoopHerdrWordHandsBack(t *testing.T) {
	s := pollSetup(t)
	h := pollHerdrWorking()
	h.status = Idle
	_, _, err := pollRun(t, s.loop(h, time.Now()))
	subs, reads, gets := h.count("events.subscribe"), h.count("agent.read"), h.count("agent.get")
	if err != nil || subs != 1 || reads != 1 || gets != 1 {
		t.Errorf("Run gave %v after %d subscriptions, %d screen reads and %d agent reads; want nil after one of each",
			err, subs, reads, gets)
	}
}

// If someone ended the wait on a stream that failed, or gave the caller no time to wait out, this
// goes red: the error comes back with what was left of the slice.
func TestPollLoopStreamFails(t *testing.T) {
	s := pollSetup(t)
	h := pollHerdrWorking()
	h.dialErr = errors.New("no socket")
	_, end, err := pollRun(t, s.loop(h, time.Now()))
	if err == nil || end.Left < 1 || end.Left > pollSlice.Milliseconds() {
		t.Errorf("Run gave %d ms left and %v, want 1 to %d ms and the dial's error", end.Left, err, pollSlice.Milliseconds())
	}
}

// If someone dropped the pane's clock when the stream failed, this goes red: a screen that changed on
// the second read, before the stream failed some slices later, comes back with the error, so
// pane_check keeps the change while bash polls herdr agent wait.
func TestPollLoopStreamFailsKeepsTheScreen(t *testing.T) {
	s := pollSetup(t)
	h := pollHerdrWorking()
	h.screen = func(n int) string { return pollWorking + strconv.Itoa(min(n, 2)) }
	h.dialErr, h.dialOK = errors.New("herdr went away"), 20 // four connections a slice: five slices
	_, end, err := pollRun(t, s.loop(h, time.Now()))
	if err == nil || end.Left < 1 || end.Sum != PollCksum(pollWorking+"2") || end.Seen.After(h.readAt(2)) || !end.Seen.After(h.readAt(1)) {
		t.Errorf("Run gave Seen %v, sum %q, %d ms left and %v; want the second read's slice and screen, and the error",
			end.Seen, end.Sum, end.Left, err)
	}
}

// If someone gave bash the hand-back's own time as when the pane changed, or the time of a read that
// saw nothing new, or another screen's checksum, this goes red: a screen that changed on the loop's
// third read and then held is handed back, once the agent is renamed, as changed at that third read.
func TestPollLoopSeenIsTheLastChange(t *testing.T) {
	s := pollSetup(t)
	h := pollHerdrWorking()
	h.screen = func(n int) string { return pollWorking + strconv.Itoa(min(n, 3)) }
	h.name = pollRenamedAfter(20)
	_, end, err := pollRun(t, s.loop(h, time.Now()))
	if err != nil || h.count("agent.read") < 6 {
		t.Fatalf("Run gave %v after %d screen reads, want nil after six or more", err, h.count("agent.read"))
	}
	third, fourth := h.readAt(3), h.readAt(4)
	if end.Sum != PollCksum(pollWorking+"3") || end.Seen.After(third) || !end.Seen.After(h.readAt(2)) || !fourth.After(end.Seen) {
		t.Errorf("Run gave Seen %v and sum %q, want the third read's slice and screen (reads at %v, %v and %v)",
			end.Seen, end.Sum, h.readAt(2), third, fourth)
	}
}

// If someone started the loop's clock from its first read when pane_check's file holds that same
// screen, or from the file when it holds another, this goes red: the same screen keeps the file's
// time, and another one starts at the first read, as pane_check would set it.
func TestPollLoopClockStartsFromTheFile(t *testing.T) {
	s := pollSetup(t)
	at := time.Now().Add(-10 * time.Minute).Truncate(time.Second)
	s.paneAt(t, at)
	h := pollHerdrWorking()
	h.name = pollRenamedAfter(10)
	if _, end, err := pollRun(t, s.loop(h, time.Now())); err != nil || !end.Seen.Equal(at) || end.Sum != PollCksum(strings.TrimRight(pollWorking, "\n")) {
		t.Errorf("Run on the file's screen gave Seen %v, sum %q and %v; want the file's %v", end.Seen, end.Sum, err, at)
	}
	s.paneRecord(t, "another screen", at)
	h = pollHerdrWorking()
	h.name = pollRenamedAfter(10)
	if _, end, err := pollRun(t, s.loop(h, time.Now())); err != nil || end.Seen.After(h.readAt(1)) || !end.Seen.After(at) {
		t.Errorf("Run on another screen gave Seen %v and %v; want the first read's slice (%v)", end.Seen, err, h.readAt(1))
	}
}

// If someone went by the checksum alone, a screen that changes and changes back would keep the file's
// old time, and this goes red: the loop's clock is the time the screen came back.
func TestPollLoopClockTakesAChangeBack(t *testing.T) {
	s := pollSetup(t)
	s.paneAt(t, time.Now().Add(-10*time.Minute))
	h := pollHerdrWorking()
	h.screen = func(n int) string {
		if n == 2 {
			return "another screen"
		}
		return pollWorking
	}
	h.name = pollRenamedAfter(20)
	_, end, err := pollRun(t, s.loop(h, time.Now()))
	if err != nil || end.Seen.After(h.readAt(3)) || !end.Seen.After(h.readAt(2)) {
		t.Errorf("Run gave Seen %v and %v, want the third read's slice, where the screen came back", end.Seen, err)
	}
}

// If someone dropped the screen's change at the deadline, or gave bash a clock with no screen read,
// this goes red: a run to its deadline gives the change it saw, and one whose screen herdr did not
// give gives none, so pane_check takes its own.
func TestPollLoopSeenAtTheDeadline(t *testing.T) {
	t.Parallel() // it runs to the 2 s deadline, as the other runs to it do, so they share one wait
	s := pollSetup(t)
	h := pollHerdrWorking()
	h.screen = func(n int) string { return pollWorking + strconv.Itoa(min(n, 3)) }
	_, end, err := pollRun(t, s.loop(h, time.Now()))
	if err != nil || end.Seen.After(h.readAt(3)) || !end.Seen.After(h.readAt(2)) {
		t.Errorf("Run to the deadline gave Seen %v and %v, want the third read's slice", end.Seen, err)
	}
	h = pollHerdrWorking()
	h.screen = pollScreenAlways("")
	if _, end, err := pollRun(t, s.loop(h, time.Now())); err != nil || !end.Seen.IsZero() || end.Sum != "" {
		t.Errorf("Run with no screen gave Seen %v, sum %q and %v, want zero, none and nil", end.Seen, end.Sum, err)
	}
}

// If someone changed the checksum's rule, pane_check would never find the loop's screen its own, and
// this goes red: each line is what macOS's cksum printed for `printf '%s' <text> | cksum`.
func TestPollCksumIsPosixCksum(t *testing.T) {
	cases := map[string]string{
		"working":                "1146923452 7",
		"":                       "4294967295 0",
		"a\nb":                   "3645402214 3",
		strings.Repeat("x", 300): "3786917833 300",
	}
	for text, want := range cases {
		if got := PollCksum(text); got != want {
			t.Errorf("PollCksum(%q) = %q, want %q", text, got, want)
		}
	}
}

// The last entries of a session log: a background shell launched, then the reply that ended the
// turn; and a tool call that has no result yet.
const (
	pollLogTurnOver = `{"type":"assistant","message":{"stop_reason":"tool_use","content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"make test","run_in_background":true}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"Command running in background with ID: b1"}]}}
{"type":"assistant","message":{"stop_reason":"end_turn","content":[{"type":"text","text":"The tests run in the background."}]}}
`
	pollLogAsked = `{"type":"assistant","message":{"stop_reason":"end_turn","content":[{"type":"text","text":"Should I push? The tests run in the background."}]}}
`
	pollLogMidTool = `{"type":"assistant","message":{"stop_reason":"tool_use","content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"make test"}}]}}
`
)

// If someone dropped the session log from a wait --idle's quiet reads, the first case goes red: a
// builder whose turn is over, its background shell keeping the session busy, must hand back to bash
// after the first slice, which then ends the wait idle. If someone read any log as a turn over, the
// second goes red: one mid tool call stays quiet to the deadline. On a wait --stall (Question), a turn
// that ended on a question hands back, and one that ended to wait on its shell stays quiet.
func TestPollLoopIdleWaitReadsTheLog(t *testing.T) {
	t.Parallel() // it runs to the 2 s deadline, as the other runs to it do, so they share one wait
	cases := []struct {
		name, log string
		question  bool
		quiet     bool
	}{
		{"the log ends the turn", pollLogTurnOver, false, false},
		{"the log ends on a tool call", pollLogMidTool, false, true},
		{"on a wait --stall, the log ends on a question", pollLogAsked, true, false},
		{"on a wait --stall, the log ends to wait on its shell", pollLogTurnOver, true, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := pollSetup(t)
			s.write(t, "sess-poll.jsonl", c.log)
			h := pollHerdrWorking()
			l := s.loop(h, time.Now())
			l.Watch.Question = c.question
			l.Watch.Log = func() string { return filepath.Join(s.dir, "sess-poll.jsonl") }
			_, _, err := pollRun(t, l)
			if err != nil {
				t.Fatalf("Run gave %v, want nil", err)
			}
			subs := h.count("events.subscribe")
			if c.quiet && (subs < 3 || time.Now().Before(l.Deadline)) {
				t.Errorf("Run ran %d slices, want a run of many slices to the deadline", subs)
			}
			if !c.quiet && subs != 1 {
				t.Errorf("Run ran %d slices, want it to hand back after the first", subs)
			}
		})
	}
}

// If someone found a wait --idle's session log once, as the wait began, this goes red: a log that is
// not there on the first slice and ends the turn by the third hands back to bash then.
func TestPollLoopIdleWaitFindsALateLog(t *testing.T) {
	s := pollSetup(t)
	h := pollHerdrWorking()
	l := s.loop(h, time.Now())
	looks := 0
	l.Watch.Log = func() string {
		looks++
		if looks < 3 {
			return ""
		}
		s.write(t, "sess-poll.jsonl", pollLogTurnOver)
		return filepath.Join(s.dir, "sess-poll.jsonl")
	}
	if _, _, err := pollRun(t, l); err != nil {
		t.Fatalf("Run gave %v, want nil", err)
	}
	if subs := h.count("events.subscribe"); subs != 3 {
		t.Errorf("Run ran %d slices, want it to hand back after the third, once the log is there", subs)
	}
}
