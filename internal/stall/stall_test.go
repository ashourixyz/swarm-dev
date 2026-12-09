package stall

import (
	"errors"
	"io/fs"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The values these tests expect are what bin/lib/stall.py gave on the same inputs, under python3
// 3.14, before it was deleted.

// fileStore is an iface.Store that holds one file's bytes; every other path is missing.
type fileStore struct {
	iface.Store
	path string
	data []byte
}

func (s fileStore) ReadFile(path string) ([]byte, error) {
	if path != s.path {
		return nil, fs.ErrNotExist
	}
	return s.data, nil
}

// row is an events.tsv row of five columns at the time Python read as 1792663200.
func row(kind, outcome string) []string {
	return []string{"2026-10-22T10:00:00Z", kind, "t", "w:me", outcome}
}

// rowTime is the epoch Python read from row's time.
const rowTime = 1792663200.0

// If a kind is dropped from the skipped list, or a tell's outcome is read with its tail, a row here
// changes side.
func TestSignTime(t *testing.T) {
	signs := map[string][]string{
		"a story line":                     row("story", "ok"),
		"an ok tell with a tail":           row("tell", "ok ~~ n=2"),
		"an ok tell of findings":           row("tell:findings", "ok"),
		"a failed review: not a tell":      row("review", "die: x"),
		"tellx: a word that is not tell":   row("tellx", "no"),
		"an epoch time in the time column": {"1700000000", "story", "t", "w", "ok"},
	}
	for name, r := range signs {
		if _, ok := SignTime(r); !ok {
			t.Errorf("%s (%q): no sign of life, want one", name, r)
		}
	}
	if got, _ := SignTime(row("story", "ok")); got != rowTime {
		t.Errorf("a story line's time: %v, want %v", got, float64(rowTime))
	}
	none := map[string][]string{
		"a tell that failed":        row("tell", "failed"),
		"a tell of findings not ok": row("tell:findings", "no"),
		"a tell:nudge":              row("tell:nudge", "ok"),
		"a tell:note":               row("tell:note", "ok"),
		"a board-pr:<step>":         row("board-pr:merge", "ok"),
		"a bare board-pr":           row("board-pr", "ok"),
		"a first-green":             row("first-green", "ok"),
		"a pr-opened":               row("pr-opened", "ok"),
		"an incident":               row("incident", "x"),
		"a pane-closed":             row("pane-closed", "ok"),
		"a usage-limit":             row("usage-limit", "ok"),
		"a nudge":                   row("nudge", "ok"),
		"a resume":                  row("resume", "ok"),
		"a resend":                  row("resend", "ok"),
		"a time no reader takes":    {"x", "story", "t", "w", "ok"},
		"a row of four columns":     {"2026-10-22T10:00:00Z", "story", "t", "w"},
		"a row of six columns":      {"2026-10-22T10:00:00Z", "story", "t", "w", "ok", "extra"},
	}
	for name, r := range none {
		if got, ok := SignTime(r); ok {
			t.Errorf("%s (%q): a sign of life at %v, want none", name, r, got)
		}
	}
}

// If Epoch stops reading a form Python's float() or fromisoformat reads, or starts reading one they
// refuse, a case here fails.
func TestEpoch(t *testing.T) {
	read := []struct {
		in   string
		want float64
	}{
		{"1700000000", 1700000000}, {" 17_000 ", 17000}, {"1e5", 100000}, {"١٢٣", 123}, {"1 ", 1},
		{"1.", 1}, {".5", 0.5}, {"1e1_0", 1e10}, {"2026-10-22T10:00:00Z", 1792663200},
		{"20261022T100000Z", 1792663200}, {"2026-10-22T10:00:00.123456+05:30", 1792643400.123456},
		{"inf", math.Inf(1)}, {"-Infinity", math.Inf(-1)}, {"1e400", math.Inf(1)},
	}
	for _, c := range read {
		got, ok := Epoch(c.in)
		if !ok || got != c.want {
			t.Errorf("Epoch(%q) = %v, %v; want %v, true", c.in, got, ok, c.want)
		}
	}
	if got, ok := Epoch("nan"); !ok || !math.IsNaN(got) {
		t.Errorf(`Epoch("nan") = %v, %v; want NaN, true`, got, ok)
	}
	for _, in := range []string{"1__0", "_1", "x", "", "0x10", "1\x7f", "\xff1"} {
		if got, ok := Epoch(in); ok {
			t.Errorf("Epoch(%q) = %v, true; want false", in, got)
		}
	}
}

// If the -done end is cut another way, or a done story stops ranking last, a name maps to the wrong
// story.
func TestStoryFor(t *testing.T) {
	stories := [][]string{{"s1", "a", "done"}, {"s2", "a", "ready"}, {"s3", "a-done1", "ready"}, {"s4", "a\n", "ready"}, {"s5", "", "ready"}}
	cases := map[string]string{
		"a": "s2", "a-done": "s2", "a-done2": "s2", "a-done٣": "s2", "a-done\n": "s4", "a-done1-done2": "s3",
		"a-don": "", "a-done-x": "", "-done": "s5",
	}
	for name, want := range cases {
		if got := StoryFor(name, stories); got != want {
			t.Errorf("StoryFor(%q) = %q, want %q", name, got, want)
		}
	}
	if got := StoryFor("b", [][]string{{"d1", "b", "done"}, {"d2", "b", "done"}}); got != "d1" {
		t.Errorf("two done stories: %q, want the first, d1", got)
	}
}

// If the rows are split at \n alone, or a line with one tab counts, the rows differ.
func TestStoryRows(t *testing.T) {
	got := StoryRows("s1\ta\tready\t-\r\ns2\tb\tdone\rone\ttab\n\ns3\tc\tready\u2028s4\td\tready\u0085s5\te\tready")
	want := [][]string{{"s1", "a", "ready", "-"}, {"s2", "b", "done"}, {"s3", "c", "ready"}, {"s4", "d", "ready"}, {"s5", "e", "ready"}}
	if len(got) != len(want) {
		t.Fatalf("StoryRows: %q, want %q", got, want)
	}
	for i := range want {
		if strings.Join(got[i], "|") != strings.Join(want[i], "|") {
			t.Errorf("row %d: %q, want %q", i, got[i], want[i])
		}
	}
	// A lone 0x85 byte is no UTF-8, so no U+0085, and Python's surrogateescape read it as no break.
	if got := StoryRows("s1\ta\x85\tready"); len(got) != 1 || got[0][1] != "a\x85" {
		t.Errorf("a 0x85 byte inside a row: %q, want one row whose name ends in it", got)
	}
}

// If LastSeen drops a tailed row, keeps an older time over a newer one or reads a skipped row, its
// map differs.
func TestLastSeen(t *testing.T) {
	data := "2026-10-22T09:00:00Z\tstory\tzz\tw:me\tok\r\n" +
		"2026-10-22T10:00:00Z\ttell\tzz\tw:me\tok ~~ n=2\n" +
		"2026-10-22T09:30:00Z\tstory\tzz\tw:me\tok\n" +
		"2026-10-22T11:00:00Z\tfirst-green\tzz\tw:me\tok\n" +
		"2026-10-22T11:00:00Z\ttell\tno\tw:me\tno \xff\n" +
		"-5\tstory\tneg\tw:me\tok\n" +
		"2026-10-22T08:00:00Z\tstory\tlast\tw:me\tok"
	seen := LastSeen(fileStore{path: "/e.tsv", data: []byte(data)}, "/e.tsv")
	if len(seen) != 2 || seen["zz"] != rowTime || seen["last"] != rowTime-2*3600 {
		t.Errorf("LastSeen: %v, want zz at %v and last at %v", seen, float64(rowTime), float64(rowTime-2*3600))
	}
	if seen := LastSeen(fileStore{path: "/e.tsv"}, "/other.tsv"); len(seen) != 0 {
		t.Errorf("a missing file: %v, want none", seen)
	}
}

// now is the time the Age cases are read at: 1800000000.5 epoch seconds.
var now = time.Unix(1800000000, int64(time.Second/2))

// If Age stops taking the newest sign, rounds the minutes another way, or reads an empty sign, a case
// here fails.
func TestAge(t *testing.T) {
	seen := map[string]float64{"s": 1799990000, "n": 1799999000}
	huge := "16666666666666667541746004253407004145074476351802652581930901925196707633148469929772856251340797734061740730548064636282375387256007176260746536413111783047473120015442930062297170563246468167656149220582846665751351983982794014667910879046335708242987646480334280713968594491203273114424323342336"
	cases := []struct {
		slug, name string
		signs      []string
		want       string
	}{
		{"s", "n", nil, "16"},
		{"s", "y", []string{"1799999999"}, "0"},
		{"x", "y", []string{"2026-10-22T10:00:00Z"}, "122280"},
		{"x", "y", []string{"-1e300"}, huge},
		{"x", "y", []string{"1e300"}, "0"},
		{"x", "y", []string{"1", "nan"}, "29999999"},
		{"x", "y", []string{"1800000000.5"}, "0"},
		{"x", "y", []string{"1799999940.5"}, "1"},
		{"x", "y", []string{"1799999940.6"}, "0"},
	}
	for _, c := range cases {
		got, ok, err := Age(seen, c.slug, c.name, c.signs, now)
		if err != nil || !ok || got != c.want {
			t.Errorf("Age(%q, %q, %q) = %q, %v, %v; want %q", c.slug, c.name, c.signs, got, ok, err, c.want)
		}
	}
	for _, signs := range [][]string{nil, {""}, {"bad"}} {
		if got, ok, err := Age(seen, "x", "y", signs, now); ok || err != nil {
			t.Errorf("no sign (%q): %q, %v, %v; want none", signs, got, ok, err)
		}
	}
	// A NaN first is max()'s answer, and int() raised on it; an infinity too.
	for _, signs := range [][]string{{"nan", "1"}, {"-inf"}, {"inf"}} {
		if got, _, err := Age(seen, "x", "y", signs, now); !errors.Is(err, ErrNoInteger) {
			t.Errorf("Age(%q) = %q, %v; want ErrNoInteger", signs, got, err)
		}
	}
}

// If floorDiv rounds toward zero, a negative quotient is one too high.
func TestFloorDiv(t *testing.T) {
	cases := []struct{ vx, want float64 }{{119.9, 1}, {120, 2}, {-0.5, -1}, {-60, -1}, {-60.5, -2}, {0, 0}}
	for _, c := range cases {
		if got := floorDiv(c.vx, secondsPerMinute); got != c.want {
			t.Errorf("floorDiv(%s, 60) = %v, want %v", strconv.FormatFloat(c.vx, 'g', -1, 64), got, c.want)
		}
	}
	if got := floorDiv(math.Copysign(0, -1), secondsPerMinute); got != 0 || !math.Signbit(got) {
		t.Errorf("floorDiv(-0, 60) = %v, want -0", got)
	}
}
