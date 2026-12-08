package leadstop

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/events"
)

// The variables these tests pin.
const (
	scaleEnv  = "SWARM_SLEEP_SCALE"
	forbidEnv = "SWARM_FORBID_PROJECT"
	paneEnv   = "HERDR_PANE_ID"
)

// The block JSON hooks/lead-stop.sh's python3 printed for each line, LF included. If the Go stops
// escaping as json.dumps does (ensure_ascii off, a short escape lost, a bad byte kept raw), a case
// goes red.
func TestBlock(t *testing.T) {
	const head = `{"decision": "block", "reason": "next says: `
	const tail = `. Start it now, or tell the user why it cannot start."}` + "\n"
	cases := []struct{ name, line, want string }{
		{"quote", `story a"b`, `story a\"b`},
		{"backslash", `story a\b`, `story a\\b`},
		{"e acute", "story café", `story caf\u00e9`},
		{"a byte that is not UTF-8", "story a\xffb", `story a\udcffb`},
		{"an encoded surrogate", "story \xed\xa0\x80", `story \udced\udca0\udc80`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := Block(c.line)
			if err != nil {
				t.Fatal(err)
			}
			if want := head + c.want + tail; string(got) != want {
				t.Errorf("Block(%q)\n got %q\nwant %q", c.line, got, want)
			}
		})
	}
}

// The deadline the hook's perl set for each scale, as seconds past now. If the 1 s floor goes, or
// the scale stops counting, a case goes red.
func TestDeadline(t *testing.T) {
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		scale string
		want  time.Duration
	}{
		{"0.01", time.Second},
		{"0.0222", time.Second},
		{"0.03", 1350 * time.Millisecond},
		{"1", 45 * time.Second},
		{"", 45 * time.Second},
		{"2", 90 * time.Second},
	}
	for _, c := range cases {
		t.Run("scale "+c.scale, func(t *testing.T) {
			t.Setenv(scaleEnv, c.scale)
			got, err := Deadline(now)
			if err != nil {
				t.Fatal(err)
			}
			if d := got.Sub(now); d != c.want {
				t.Errorf("deadline now+%v, want now+%v", d, c.want)
			}
		})
	}
}

// A scale bin/swarm.sh refuses at startup gives the 1 s floor, as the hook's perl read it, so a
// swarm.sh that checks no scale still gets its second: tests/lead_stop_test.sh's SWARM_SLEEP_SCALE=0
// case blocks on its stub's step. If Deadline fails on such a scale, the caller allows at once and
// these go red.
func TestDeadlineBadScale(t *testing.T) {
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	for _, v := range []string{"abc", "0"} {
		t.Setenv(scaleEnv, v)
		got, err := Deadline(now)
		if err != nil || got.Sub(now) != time.Second {
			t.Errorf("scale %q: deadline now+%v, err %v; want now+1s and no error", v, got.Sub(now), err)
		}
	}
}

// project is a temp project with a plugin root whose plugin.json holds version 0.40.0, nothing
// forbidden and the pane %7.
func project(t *testing.T) (dir, root string) {
	t.Helper()
	t.Setenv(forbidEnv, "")
	t.Setenv(paneEnv, "%7")
	dir, root = t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".claude-plugin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".claude-plugin", "plugin.json"), []byte(`{"version": "0.40.0"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, root
}

// The verdict lines the hook's log wrote, past the time column. If the command, the role field or
// the step's - changes, a line goes red.
func TestLogVerdict(t *testing.T) {
	dir, root := project(t)
	a := events.New(store.Files{}, dir, root, &bytes.Buffer{})
	now := time.Date(2026, 12, 8, 11, 4, 5, 0, time.FixedZone("east", 3600))
	if err := LogVerdict(a, now, "story", Blocked); err != nil {
		t.Fatal(err)
	}
	if err := LogVerdict(a, now, "-", Allowed); err != nil {
		t.Fatal(err)
	}
	t.Setenv(paneEnv, "")
	if err := LogVerdict(a, now, "hld", Allowed); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, events.LogFile))
	if err != nil {
		t.Fatal(err)
	}
	want := "2026-12-08T10:04:05Z\tlead-stop\tstory\t%7\tblocked ~~ role=lead version=0.40.0\n" +
		"2026-12-08T10:04:05Z\tlead-stop\t-\t%7\tallowed ~~ role=lead version=0.40.0\n" +
		"2026-12-08T10:04:05Z\tlead-stop\thld\t-\tallowed ~~ role=lead version=0.40.0\n"
	if string(b) != want {
		t.Errorf("events.tsv\n got %q\nwant %q", b, want)
	}
}

// The checkout the tests run from gets no line and no .swarm, as the hook's log skips it.
func TestLogVerdictForbidden(t *testing.T) {
	dir, root := project(t)
	t.Setenv(forbidEnv, dir)
	err := LogVerdict(events.New(store.Files{}, dir, root, &bytes.Buffer{}), time.Now(), "story", Blocked)
	if err == nil || !strings.Contains(err.Error(), forbidEnv) {
		t.Errorf("err %v, want one naming %s", err, forbidEnv)
	}
	if _, serr := os.Lstat(filepath.Join(dir, ".swarm")); !errors.Is(serr, os.ErrNotExist) {
		t.Errorf("a refused verdict left .swarm: %v", serr)
	}
}
