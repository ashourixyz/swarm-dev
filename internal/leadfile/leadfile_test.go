package leadfile

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// leadfileTestPath is the lead file every fake store holds.
var leadfileTestPath = Path("/proj")

// leadfileTestStart is a start as ps's lstart prints it, with the two spaces it puts before a
// one-digit day.
const leadfileTestStart = "Sat Dec  6 10:00:00 2026"

// errLeadfileTestAppend is the error a failing AppendLine gives.
var errLeadfileTestAppend = errors.New("disk full")

// leadfileTestStore is a store holding one file in memory. ReadFile reads it, or gives
// fs.ErrNotExist while it is missing. AppendLine records each call and adds the line and a newline
// to the file, or fails with failAppend.
type leadfileTestStore struct {
	iface.Store
	data       []byte
	missing    bool
	failAppend bool
	appends    []string
}

func (s *leadfileTestStore) ReadFile(path string) ([]byte, error) {
	if path != leadfileTestPath {
		return nil, fmt.Errorf("read of %s, not the lead file", path)
	}
	if s.missing {
		return nil, fmt.Errorf("open %s: %w", path, fs.ErrNotExist)
	}
	return s.data, nil
}

func (s *leadfileTestStore) AppendLine(path, line string) error {
	s.appends = append(s.appends, path+" "+line)
	if s.failAppend {
		return errLeadfileTestAppend
	}
	s.missing = false
	s.data = append(s.data, line+"\n"...)
	return nil
}

// leadfileTestAt is the n-th minute of a fixed day, the time of the n-th row a test writes.
func leadfileTestAt(n int) time.Time {
	return time.Date(2026, 12, 13, 10, n, 0, 0, time.UTC)
}

// leadfileTestFile gives a lead file on a new empty store.
func leadfileTestFile() (File, *leadfileTestStore) {
	st := &leadfileTestStore{missing: true}
	return File{Store: st, Path: leadfileTestPath}, st
}

// leadfileTestState reads the file and replays it, failing the test on a read error.
func leadfileTestState(t *testing.T, f File) State {
	t.Helper()
	rows, err := f.Read()
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	return Replay(rows)
}

// leadfileTestAppend appends an outcome's row, failing the test when it has none or the append fails.
func leadfileTestAppend(t *testing.T, f File, out Outcome) {
	t.Helper()
	if out.Row == nil {
		t.Fatalf("outcome %+v has no row to append", out)
	}
	if err := f.Append(*out.Row); err != nil {
		t.Fatalf("Append: %v", err)
	}
}

// leadfileTestSuperseded fails the test unless id is superseded at at, by by.
func leadfileTestSuperseded(t *testing.T, s State, id string, at time.Time, by string) {
	t.Helper()
	sup, ok := s.Superseded(id)
	if !ok || !sup.At.Equal(at) || sup.By != by {
		t.Errorf("Superseded(%s) = %+v, %v; want at %s by %s", id, sup, ok, at, by)
	}
}

// If a claim on an empty log wrote no row, a second session's claim did not supersede the first,
// the first session's later claim took the lead back, or the lead's own claim wrote a row, a step
// here goes red.
func TestClaimTakesOverAndRefusesTheSuperseded(t *testing.T) {
	f, st := leadfileTestFile()

	out := leadfileTestState(t, f).Claim("sess-a", 4242, leadfileTestStart, leadfileTestAt(1))
	if out.Result != Took || out.Row == nil {
		t.Fatalf("first claim = %+v, want Took with a row", out)
	}
	want := Row{Kind: KindClaim, Session: "sess-a", Pid: 4242, Start: leadfileTestStart, At: leadfileTestAt(1)}
	if *out.Row != want {
		t.Fatalf("first claim's row = %+v, want %+v", *out.Row, want)
	}
	leadfileTestAppend(t, f, out)

	out = leadfileTestState(t, f).Claim("sess-b", 77, NoStart, leadfileTestAt(2))
	if out.Result != TookOver || out.From.Session != "sess-a" || out.From.Pid != 4242 || out.Row == nil {
		t.Fatalf("second claim = %+v, want TookOver from sess-a (pid 4242) with a row", out)
	}
	leadfileTestAppend(t, f, out)

	s := leadfileTestState(t, f)
	if s.Lead != "sess-b" {
		t.Errorf("lead after the take-over = %q, want sess-b", s.Lead)
	}
	leadfileTestSuperseded(t, s, "sess-a", leadfileTestAt(2), "sess-b")
	if _, ok := s.Superseded("sess-b"); ok {
		t.Errorf("sess-b is superseded, want the lead")
	}

	before := string(st.data)
	out = s.Claim("sess-a", 4242, leadfileTestStart, leadfileTestAt(3))
	if out.Result != Refused || !out.At.Equal(leadfileTestAt(2)) || out.Row != nil {
		t.Errorf("superseded sess-a's claim = %+v, want Refused at %s and no row", out, leadfileTestAt(2))
	}
	out = s.Claim("sess-b", 77, NoStart, leadfileTestAt(3))
	if out.Result != Already || out.Row != nil {
		t.Errorf("lead sess-b's claim = %+v, want Already and no row", out)
	}
	if string(st.data) != before {
		t.Errorf("the file changed with no append: %q, was %q", st.data, before)
	}
}

// Two sessions that both claim on the same state both get rows, and both rows land. If the replay
// kept the first of two claims in place of the last, or lost a superseded session, this goes red.
func TestInterleavedClaimsKeepEverySupersededSession(t *testing.T) {
	f, st := leadfileTestFile()
	leadfileTestAppend(t, f, leadfileTestState(t, f).Claim("sess-a", 1, NoStart, leadfileTestAt(1)))

	s := leadfileTestState(t, f)
	b := s.Claim("sess-b", 2, NoStart, leadfileTestAt(2))
	c := s.Claim("sess-c", 3, NoStart, leadfileTestAt(3))
	for _, out := range []Outcome{b, c} {
		if out.Result != TookOver || out.From.Session != "sess-a" || out.Row == nil {
			t.Fatalf("claim on sess-a's state = %+v, want TookOver from sess-a with a row", out)
		}
	}
	leadfileTestAppend(t, f, b)
	leadfileTestAppend(t, f, c)

	s = leadfileTestState(t, f)
	if s.Lead != "sess-c" {
		t.Errorf("lead = %q, want sess-c", s.Lead)
	}
	leadfileTestSuperseded(t, s, "sess-b", leadfileTestAt(3), "sess-c")
	leadfileTestSuperseded(t, s, "sess-a", leadfileTestAt(2), "sess-b")
	for _, id := range []string{"sess-a", "sess-b", "sess-c"} {
		if !strings.Contains(string(st.data), "\t"+id+"\t") {
			t.Errorf("the file lost %s's row: %q", id, st.data)
		}
	}
	if out := s.Claim("sess-b", 2, NoStart, leadfileTestAt(4)); out.Result != Refused || out.Row != nil {
		t.Errorf("sess-b's next tick = %+v, want Refused and no row", out)
	}
}

// A stale writer can append a claim after its session was superseded. If the replay let that claim
// take the lead, this goes red.
func TestReplayIgnoresAClaimBySupersededSession(t *testing.T) {
	s := Replay([]Row{
		{Kind: KindClaim, Session: "sess-a", Start: NoStart, At: leadfileTestAt(1)},
		{Kind: KindClaim, Session: "sess-b", Start: NoStart, At: leadfileTestAt(2)},
		{Kind: KindClaim, Session: "sess-a", Start: NoStart, At: leadfileTestAt(3)},
	})
	if s.Lead != "sess-b" {
		t.Errorf("lead = %q, want sess-b", s.Lead)
	}
	leadfileTestSuperseded(t, s, "sess-a", leadfileTestAt(2), "sess-b")
}

// If a take-back were refused like a claim, kept its own superseded mark, did not supersede the lead,
// or wrote a row for the lead's own take-back, a case here goes red.
func TestTakeBack(t *testing.T) {
	f, _ := leadfileTestFile()
	leadfileTestAppend(t, f, leadfileTestState(t, f).Claim("sess-a", 1, NoStart, leadfileTestAt(1)))
	leadfileTestAppend(t, f, leadfileTestState(t, f).Claim("sess-b", 2, NoStart, leadfileTestAt(2)))

	out := leadfileTestState(t, f).TakeBack("sess-a", 1, NoStart, leadfileTestAt(3))
	if out.Result != TookBack || out.From.Session != "sess-b" || out.Row == nil || out.Row.Kind != KindTakeBack {
		t.Fatalf("superseded sess-a's take-back = %+v, want TookBack from sess-b with a take-back row", out)
	}
	leadfileTestAppend(t, f, out)

	s := leadfileTestState(t, f)
	if s.Lead != "sess-a" {
		t.Errorf("lead after the take-back = %q, want sess-a", s.Lead)
	}
	if sup, ok := s.Superseded("sess-a"); ok {
		t.Errorf("sess-a is still superseded (%+v) after its take-back", sup)
	}
	leadfileTestSuperseded(t, s, "sess-b", leadfileTestAt(3), "sess-a")
	if out := s.Claim("sess-b", 2, NoStart, leadfileTestAt(4)); out.Result != Refused {
		t.Errorf("sess-b's claim after the take-back = %+v, want Refused", out)
	}

	if out := s.TakeBack("sess-a", 1, NoStart, leadfileTestAt(4)); out.Result != Already || out.Row != nil {
		t.Errorf("the lead's take-back = %+v, want Already and no row", out)
	}
	if out := Replay(nil).TakeBack("sess-a", 1, NoStart, leadfileTestAt(1)); out.Result != Took || out.Row == nil {
		t.Errorf("a take-back on an empty log = %+v, want Took with a row", out)
	}
}

// next's took-over line names the session the lead took the lead from. If TookFrom named it for a
// session that is not the lead, for a lead that took from nobody, or gave the wrong row, this goes red.
func TestTookFrom(t *testing.T) {
	s := Replay([]Row{{Kind: KindClaim, Session: "sess-a", Pid: 4242, Start: leadfileTestStart, At: leadfileTestAt(1)}})
	if _, _, ok := s.TookFrom("sess-a"); ok {
		t.Errorf("TookFrom(sess-a) is set for a lead that took from nobody")
	}
	s = Replay([]Row{
		{Kind: KindClaim, Session: "sess-a", Pid: 4242, Start: leadfileTestStart, At: leadfileTestAt(1)},
		{Kind: KindClaim, Session: "sess-a", Pid: 9, Start: NoStart, At: leadfileTestAt(2)},
		{Kind: KindClaim, Session: "sess-b", Pid: 77, Start: NoStart, At: leadfileTestAt(3)},
	})
	from, at, ok := s.TookFrom("sess-b")
	if !ok || from.Session != "sess-a" || from.Pid != 4242 || from.Start != leadfileTestStart || !at.Equal(leadfileTestAt(3)) {
		t.Errorf("TookFrom(sess-b) = %+v, %s, %v; want sess-a's first row (pid 4242) at %s", from, at, ok, leadfileTestAt(3))
	}
	for _, id := range []string{"sess-a", "sess-c", "sess-", ""} {
		if _, _, ok := s.TookFrom(id); ok {
			t.Errorf("TookFrom(%q) is set, want only the lead's", id)
		}
	}
}

// A lead that took over and was then resumed has its new process in LeadRow, and still took the lead from the
// same session at the same time. If Replay put the whole new row in LeadRow, the time would be the resume's;
// if it skipped the row, or took a row with no pid or no start, the process would be wrong: red.
func TestReplayResumedLead(t *testing.T) {
	const resumed = "Sun Dec 14 11:00:00 2026"
	s := Replay([]Row{
		{Kind: KindClaim, Session: "sess-a", Pid: 4242, Start: leadfileTestStart, At: leadfileTestAt(1)},
		{Kind: KindClaim, Session: "sess-b", Pid: 77, Start: leadfileTestStart, At: leadfileTestAt(2)},
		{Kind: KindClaim, Session: "sess-b", Pid: 88, Start: resumed, At: leadfileTestAt(3)},
		{Kind: KindClaim, Session: "sess-b", Pid: 99, Start: NoStart, At: leadfileTestAt(4)},
		{Kind: KindClaim, Session: "sess-b", Pid: 0, Start: leadfileTestStart, At: leadfileTestAt(5)},
	})
	want := Row{Kind: KindClaim, Session: "sess-b", Pid: 88, Start: resumed, At: leadfileTestAt(2)}
	if s.Lead != "sess-b" || s.LeadRow != want {
		t.Errorf("lead = %q, %+v; want sess-b, %+v", s.Lead, s.LeadRow, want)
	}
	from, at, ok := s.TookFrom("sess-b")
	if !ok || from.Session != "sess-a" || from.Pid != 4242 || !at.Equal(leadfileTestAt(2)) {
		t.Errorf("TookFrom(sess-b) = %+v, %s, %v; want sess-a (pid 4242) at %s", from, at, ok, leadfileTestAt(2))
	}
	leadfileTestSuperseded(t, s, "sess-a", leadfileTestAt(2), "sess-b")
}

// If a session were matched by a prefix of its id, or a ps row by a prefix of its pid, a case here
// goes red.
func TestMatchesWholeIDsAndPids(t *testing.T) {
	s := Replay([]Row{
		{Kind: KindClaim, Session: "sess-10", Start: NoStart, At: leadfileTestAt(1)},
		{Kind: KindClaim, Session: "sess-2", Start: NoStart, At: leadfileTestAt(2)},
	})
	if sup, ok := s.Superseded("sess-1"); ok {
		t.Errorf("Superseded(sess-1) = %+v from sess-10's row", sup)
	}
	if out := s.Claim("sess-1", 1, NoStart, leadfileTestAt(3)); out.Result != TookOver {
		t.Errorf("sess-1's claim = %+v, want TookOver: sess-10's mark is not its own", out)
	}
	if out := s.Claim("sess-", 1, NoStart, leadfileTestAt(3)); out.Result != TookOver {
		t.Errorf("sess-'s claim = %+v, want TookOver: the lead sess-2 is not it", out)
	}

	ps := "   42 Fri Dec  5 09:00:00 2026\n    4 " + leadfileTestStart + "\n  400 Sun Dec  7 08:00:00 2026\n"
	cases := []struct {
		pid  int
		want string
		ok   bool
	}{
		{4, leadfileTestStart, true},
		{42, "Fri Dec  5 09:00:00 2026", true},
		{40, "", false},
		{0, "", false},
		{-4, "", false},
	}
	for _, c := range cases {
		got, ok := StartOf(ps, c.pid)
		if got != c.want || ok != c.ok {
			t.Errorf("StartOf(pid %d) = %q, %v; want %q, %v", c.pid, got, ok, c.want, c.ok)
		}
	}
	if got, ok := StartOf("    4\n", 4); ok {
		t.Errorf("StartOf a row with no start = %q, want none", got)
	}
}

// If Led gave the last lead alone, moved a lead's start on a row that only resumes it, gave a term to a claim
// that Replay ignores, kept one that ended by since, or gave a time before since, this goes red.
func TestLed(t *testing.T) {
	row := func(kind, session string, at int) Row {
		return Row{Kind: kind, Session: session, Pid: 1, Start: leadfileTestStart, At: leadfileTestAt(at)}
	}
	rows := []Row{row(KindClaim, "a", 1), row(KindClaim, "a", 2), row(KindClaim, "b", 5), row(KindClaim, "a", 6),
		row(KindTakeBack, "a", 8), row(KindClaim, "c", 9)}
	for since, want := range map[int][]Term{
		0:  {{"a", leadfileTestAt(1), leadfileTestAt(5)}, {"b", leadfileTestAt(5), leadfileTestAt(8)}, {"a", leadfileTestAt(8), leadfileTestAt(9)}, {"c", leadfileTestAt(9), time.Time{}}},
		5:  {{"b", leadfileTestAt(5), leadfileTestAt(8)}, {"a", leadfileTestAt(8), leadfileTestAt(9)}, {"c", leadfileTestAt(9), time.Time{}}},
		7:  {{"b", leadfileTestAt(7), leadfileTestAt(8)}, {"a", leadfileTestAt(8), leadfileTestAt(9)}, {"c", leadfileTestAt(9), time.Time{}}},
		30: {{"c", leadfileTestAt(30), time.Time{}}},
	} {
		if got := Led(rows, leadfileTestAt(since)); !slices.Equal(got, want) {
			t.Errorf("Led since minute %d = %v\nwant %v", since, got, want)
		}
	}
	if got := Led(nil, leadfileTestAt(0)); got != nil {
		t.Errorf("Led of no rows = %v, want none", got)
	}
}

// If a missing file were an error, or a bad row were read as a row or failed without naming its
// line, a case here goes red.
func TestRead(t *testing.T) {
	f, _ := leadfileTestFile()
	rows, err := f.Read()
	if err != nil || len(rows) != 0 {
		t.Errorf("Read of a missing file = %v, %v; want an empty log and no error", rows, err)
	}

	good := Row{Kind: KindTakeBack, Session: "sess-a", Pid: 12, Start: leadfileTestStart, At: leadfileTestAt(5)}.Line()
	st := &leadfileTestStore{data: []byte(good + "\n")}
	rows, err = File{Store: st, Path: leadfileTestPath}.Read()
	if err != nil || len(rows) != 1 || rows[0].Kind != KindTakeBack || rows[0].Pid != 12 ||
		rows[0].Start != leadfileTestStart || !rows[0].At.Equal(leadfileTestAt(5)) {
		t.Errorf("Read of one good row = %+v, %v", rows, err)
	}

	// A good row with no newline: the next append would join to it, so the read fails.
	st = &leadfileTestStore{data: []byte(good + "\n" + good)}
	_, err = File{Store: st, Path: leadfileTestPath}.Read()
	if want := leadfileTestPath + ": line 2: no newline at its end"; err == nil || err.Error() != want {
		t.Errorf("Read of a last row with no newline = %v, want %q", err, want)
	}

	cases := []struct{ name, line, why string }{
		{"too few fields", "claim\tsess-a\t1\t-", "4 fields, not 5"},
		{"too many fields", good + "\textra", "6 fields, not 5"},
		{"an empty line", "", "1 fields, not 5"},
		{"an unknown kind", "grab\tsess-a\t1\t-\t2026-12-13T10:00:00Z", `unknown kind "grab"`},
		{"a pid that is not a number", "claim\tsess-a\tx1\t-\t2026-12-13T10:00:00Z", `pid "x1" is not a number`},
		{"a negative pid", "claim\tsess-a\t-1\t-\t2026-12-13T10:00:00Z", `pid "-1" is not a number`},
		{"a bad time", "claim\tsess-a\t1\t-\t2026-12-13 10:00:00", `time "2026-12-13 10:00:00"`},
		{"a bad session", "claim\tsess a\t1\t-\t2026-12-13T10:00:00Z", `session "sess a"`},
		{"an empty start", "claim\tsess-a\t1\t\t2026-12-13T10:00:00Z", `start ""`},
	}
	for _, c := range cases {
		st := &leadfileTestStore{data: []byte(good + "\n" + c.line + "\n")}
		_, err := File{Store: st, Path: leadfileTestPath}.Read()
		want := leadfileTestPath + ": line 2: "
		if err == nil || !strings.HasPrefix(err.Error(), want) || !strings.Contains(err.Error(), c.why) {
			t.Errorf("%s: Read error = %v, want %q then %q", c.name, err, want, c.why)
		}
	}
}

// If ValidID let through a character that breaks a row or an id past 64, a case here goes red.
func TestValidID(t *testing.T) {
	cases := []struct {
		id   string
		want bool
	}{
		{"0b1c2d3e-4f5a-6789-abcd-ef0123456789", true},
		{strings.Repeat("a", 64), true},
		{"", false},
		{"sess\ta", false},
		{"sess\na", false},
		{strings.Repeat("a", 65), false},
		{"sess_a", false},
	}
	for _, c := range cases {
		if got := ValidID(c.id); got != c.want {
			t.Errorf("ValidID(%q) = %v, want %v", c.id, got, c.want)
		}
	}
}

// If Append wrote more than one call, lost the row's text, swallowed the store's error, wrote for the
// forbidden checkout or wrote a row Read cannot read back, a case here goes red.
func TestAppend(t *testing.T) {
	row := Row{Kind: KindClaim, Session: "sess-a", Pid: 4242, Start: leadfileTestStart, At: leadfileTestAt(1)}
	line := "claim\tsess-a\t4242\t" + leadfileTestStart + "\t2026-12-13T10:01:00Z"

	f, st := leadfileTestFile()
	if err := f.Append(row); err != nil {
		t.Fatalf("Append: %v", err)
	}
	if len(st.appends) != 1 || st.appends[0] != leadfileTestPath+" "+line || string(st.data) != line+"\n" {
		t.Errorf("Append made calls %q and file %q, want one call with %q", st.appends, st.data, line)
	}

	st = &leadfileTestStore{missing: true, failAppend: true}
	if err := (File{Store: st, Path: leadfileTestPath}).Append(row); !errors.Is(err, errLeadfileTestAppend) {
		t.Errorf("Append on a failing store = %v, want %v", err, errLeadfileTestAppend)
	}

	st = &leadfileTestStore{missing: true}
	if err := (File{Store: st, Path: leadfileTestPath, Forbidden: true}).Append(row); err != nil || len(st.appends) != 0 {
		t.Errorf("Append for the forbidden checkout = %v with calls %q, want nil and none", err, st.appends)
	}

	bad := row
	bad.Session = "sess\ta"
	st = &leadfileTestStore{missing: true}
	if err := (File{Store: st, Path: leadfileTestPath}).Append(bad); err == nil || len(st.appends) != 0 {
		t.Errorf("Append of a row with a tab in its id = %v with calls %q, want an error and none", err, st.appends)
	}
}

// swarm.sh lead and next print this one line. If its text or its time's zone changed, this goes red.
func TestSupersededLine(t *testing.T) {
	at := time.Date(2026, 12, 13, 11, 4, 5, 0, time.FixedZone("CET", 3600))
	want := "superseded: another lead took over at 2026-12-13T10:04:05Z, exit: end this session"
	if got := SupersededLine(at); got != want {
		t.Errorf("SupersededLine = %q, want %q", got, want)
	}
}

// Path gives the file under .swarm/lead, with the project as given.
func TestPath(t *testing.T) {
	if got := Path("/a/b/../c"); got != "/a/b/../c/.swarm/lead/leads.tsv" {
		t.Errorf("Path = %q", got)
	}
}

// If a mark counted anywhere but at the start of the process's or its parent's command line, or a pid
// matched by its first digits, a session in a terminal would be refused the lead: a case here goes red.
func TestBackground(t *testing.T) {
	const ps = "    1     0 /sbin/launchd\n" +
		"   20     1 claude bg-pty-host --bg-pty-host /tmp/1.sock 200 50 -- /v/claude --bg-spare /tmp/1.claim\n" +
		"   21    20 claude bg-spare --bg-spare /tmp/1.claim\n" +
		"   22    20 /v/claude --resume x\n" +
		"   23     1 claude bg-spare --bg-spare /tmp/2.claim\n" +
		"   24    21 /bin/zsh -c x\n" +
		"   25    24 claude\n" +
		"   26     1 claude explain claude bg-spare --bg-spare to me\n" +
		"  210     1 claude\n"
	for _, c := range []struct {
		name string
		pid  int
		want bool
	}{
		{"both marks", 21, true},
		{"the parent's alone", 22, true},
		{"its own alone", 23, true},
		{"a session a background session's shell started", 25, false},
		{"a prompt that quotes the mark", 26, false},
		{"no mark", 210, false},
		{"a pid ps does not list", 2, false},
		{"no pid", 0, false},
	} {
		if got := Background(ps, c.pid); got != c.want {
			t.Errorf("Background of %s (pid %d) = %v, want %v", c.name, c.pid, got, c.want)
		}
	}
}
