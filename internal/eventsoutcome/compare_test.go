package eventsoutcome

import (
	"encoding/json"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// compareRecorded is testdata/py/outcome.json: what bin/lib/events_outcome.py read from compareRows
// under python3 (the version the file names), recorded before the Python was retired. Its first line
// is SEP alone, then a line a row: the outcome, then each field's key and value in key order, every
// string in the format put gives.
type compareRecorded struct {
	Lines []string `json:"lines"`
}

// put is one string as the recording holds it: its length in UTF-8 bytes, a colon, then the bytes, so
// no value can pass for a separator.
func put(s string) string { return strconv.Itoa(len(s)) + ":" + s }

// goReader prints what the Go reads from each row, a line each, as compareRecorded has them.
func goReader(rows [][]string) []string {
	lines := []string{put(Sep)}
	for _, row := range rows {
		f := Fields(row)
		keys := make([]string, 0, len(f))
		for k := range f {
			keys = append(keys, k)
		}
		sort.Strings(keys) // byte order, which is Python's code point order for valid UTF-8
		parts := []string{put(Outcome(row))}
		for _, k := range keys {
			parts = append(parts, put(k), put(f[k]))
		}
		lines = append(lines, strings.Join(parts, " "))
	}
	return lines
}

// row is an events.tsv row of five columns whose outcome column is col.
func row(col string) []string { return []string{"2026-10-01T00:00:00Z", "x", "t", "w:me", col} }

// compareRows are the rows both sides read; a new one needs its line in the recording.
var compareRows = [][]string{
	// The columns TestReaderRows reads, malformed cases among them.
	row("ok (round 2) ~~ round=2 verdict=pass"),
	row("die: no story"),
	row("a b ~~ k=v"),
	row("a b"),
	row("a b  c ~~ n=1 m=two"),
	row("ok ~~ good=1"),
	row("ok"),
	row("die: foo ~~ round=2"),
	row("die: foo"),
	row("ok (round 2)"),
	row("failed: key=value x=1"),
	row(`{"result":{"agent":{"agent_status":"working","note":"a=b c"}}}`),
	row("base-merged abc from def ~~ round=3 why=x=y"),
	// The ~~ k=v tail tests/events_tail_flow_test.sh writes on every row.
	row("merged ~~ k=v"),
	row("conduct-start ~~ k=v"),
	// The first Sep starts the tail; Sep at the start; several Seps.
	row("a ~~ b ~~ k=v"),
	row(" ~~ k=v"),
	row(" ~~ "),
	row("x ~~ a=1 ~~ b=2 ~~ c=3"),
	row("x ~~  ~~ a=1"),
	row("ok  ~~  k=v"),
	row("ok ~~~ k=v"),
	row("ok ~~"),
	row("ok ~~ "),
	// = inside a value, repeated keys, empty values and keys, a field with no =, double spaces.
	row("ok ~~ why=x=y=z eq=="),
	row("ok ~~ k=1 k=2 j=a k=3"),
	row("ok ~~ k=1 k="),
	row("ok ~~ empty= =v = bare k=v"),
	row("ok ~~ a=1  b=2   c=3"),
	// Short and long rows: no tab, 4 columns or fewer, more than 5.
	{"no tab here ~~ k=v"},
	{},
	{"2026-10-01T00:00:00Z", "x", "t", "w:me"},
	{"2026-10-01T00:00:00Z", "x", "t", "w:me", ""},
	{"2026-10-01T00:00:00Z", "x", "t", "w:me", "ok ~~ k=v", "extra ~~ j=w"},
	// Non-ASCII in the outcome, keys and values.
	row("café ~~ naïve=ü ключ=значение"),
	row("日本 ~~ 鍵=値 鍵=後 🙂=☃"),
}

// TestCompareWithPython compares what the Go prints for the rows, byte for byte, with what
// events_outcome.py printed for them.
func TestCompareWithPython(t *testing.T) {
	data, err := os.ReadFile("testdata/py/outcome.json")
	if err != nil {
		t.Fatal(err)
	}
	var rec compareRecorded
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	py, want := rec.Lines, goReader(compareRows)
	if len(py) != len(want) {
		t.Fatalf("python3 printed %d lines, the Go %d:\npython3:\n%s\nGo:\n%s",
			len(py), len(want), strings.Join(py, "\n"), strings.Join(want, "\n"))
	}
	for i := range py {
		if py[i] == want[i] {
			continue
		}
		if i == 0 {
			t.Errorf("SEP: python3 %q, Go %q", py[i], want[i])
			continue
		}
		t.Errorf("row %d %q:\npython3 %s\nGo      %s", i-1, compareRows[i-1], py[i], want[i])
	}
}
