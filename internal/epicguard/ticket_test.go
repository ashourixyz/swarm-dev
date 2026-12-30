package epicguard

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/hld"
)

// The files under testdata/ticket/: cases.txt holds the cases (its header gives the format), and
// expected.tsv and grants.tsv what bin/lib/board.sh printed on them (the recorder writes both).
const (
	ticketDataDir      = "testdata/ticket"
	ticketCasesFile    = "cases.txt"
	ticketExpectedFile = "expected.tsv"
	ticketGrantsFile   = "grants.tsv"
)

// A case's settings, as cases.txt and the recorder name them, and their defaults.
const (
	ticketFnDraft      = "draft"
	ticketFnUnticketed = "unticketed"
	ticketDefaultBoard = "board"
	ticketRootBoard    = "."
	ticketDefaultToday = "2026-12-10"
	ticketOn           = "on"
	ticketFrom         = "from"
	// ticketNULToken stands for a NUL byte in a case's file.
	ticketNULToken = "<NUL>"
	// ticketMacEnd ends a grants.tsv end for a file's lines as macOS's awk reads them.
	ticketMacEnd = "-mac"
	// ticketPinVar pins the clock's instant (internal/clock's nowVar).
	ticketPinVar = "SWARM_DASH_NOW"
	// ticketNoon puts the pin mid-day, where no zone's offset moves the day.
	ticketNoon = 12 * time.Hour
)

var (
	ticketCaseLine = regexp.MustCompile(`^== (.+) ==$`)
	ticketFileLine = regexp.MustCompile(`^-- (base|head) (.+) --$`)
	// ticketDieLine is hld_grants' die on stderr, with the file's path as the recorder writes it.
	ticketDieLine = regexp.MustCompile(`^swarm: <file>:([0-9]+): (.*)$`)
)

// ticketCase is one case of cases.txt. files and fail are keyed "<end> <path>".
type ticketCase struct {
	name, fn, board, today string
	lead                   bool
	paths, changed         []string
	from                   map[string]string
	fail                   map[string]bool
	files                  map[string][]byte
}

// ticketLoadCases parses cases.txt as the recorder splits it, each <NUL> a NUL byte.
func ticketLoadCases(t *testing.T) []*ticketCase {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(ticketDataDir, ticketCasesFile))
	if err != nil {
		t.Fatal(err)
	}
	var cases []*ticketCase
	var c *ticketCase
	file := ""
	for _, l := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		if m := ticketCaseLine.FindStringSubmatch(l); m != nil {
			c = &ticketCase{name: m[1], fn: ticketFnUnticketed, board: ticketDefaultBoard, today: ticketDefaultToday,
				from: map[string]string{}, fail: map[string]bool{}, files: map[string][]byte{}}
			cases, file = append(cases, c), ""
		} else if m := ticketFileLine.FindStringSubmatch(l); m != nil {
			file = m[1] + " " + m[2]
			c.files[file] = []byte{}
		} else if file != "" {
			c.files[file] = append(c.files[file], l+"\n"...)
		} else if c != nil && l != "" && !strings.HasPrefix(l, "#") {
			ticketSetting(t, c, l)
		}
	}
	for _, c := range cases {
		for k, b := range c.files {
			c.files[k] = bytes.ReplaceAll(b, []byte(ticketNULToken), []byte{0})
		}
	}
	return cases
}

// ticketSetting reads one setting line into c.
func ticketSetting(t *testing.T, c *ticketCase, l string) {
	t.Helper()
	k, v, _ := strings.Cut(l, ": ")
	switch k {
	case "fn":
		c.fn = v
	case "board":
		c.board = v
	case "today":
		c.today = v
	case "lead_epics":
		c.lead = v == ticketOn
	case "paths":
		c.paths = strings.Fields(v)
	case "changed":
		c.changed = strings.Fields(v)
	case "from":
		p, old, _ := strings.Cut(v, " ")
		c.from[p] = old
	case "fail":
		c.fail[v] = true
	default:
		t.Fatalf("%s: unknown setting: %s", c.name, l)
	}
}

// ticketRows reads a recorded file's rows, each field Go-quoted without its quotes.
func ticketRows(t *testing.T, name string, fields int) [][]string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(ticketDataDir, name))
	if err != nil {
		t.Fatal(err)
	}
	var rows [][]string
	for _, l := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		f := strings.Split(l, "\t")
		if len(f) != fields {
			t.Fatalf("%s: a row with %d fields: %q", name, len(f), l)
		}
		for i := range f {
			if f[i], err = strconv.Unquote(`"` + f[i] + `"`); err != nil {
				t.Fatalf("%s: %q: %v", name, l, err)
			}
		}
		rows = append(rows, f)
	}
	return rows
}

// ticketGrantsAnswer is what hld_grants gave on one HLD's bytes.
type ticketGrantsAnswer struct {
	grants []string
	line   int
	reason string
}

// ticketRecordedGrants is Grants answering from grants.tsv: bash's hld_grants on the same bytes, so
// the cases check the Go's hld_ticket against bash's, not against a second copy of hld_grants.
func ticketRecordedGrants(t *testing.T, cases []*ticketCase) Grants {
	t.Helper()
	byName := map[string]*ticketCase{}
	for _, c := range cases {
		byName[c.name] = c
	}
	answers := map[string]ticketGrantsAnswer{}
	for _, r := range ticketRows(t, ticketGrantsFile, 6) {
		end, mac := strings.CutSuffix(r[1], ticketMacEnd)
		c, key := byName[r[0]], end+" "+r[2]
		if c == nil || c.files[key] == nil {
			t.Fatalf("%s: no file %s in case %s", ticketGrantsFile, key, r[0])
		}
		var a ticketGrantsAnswer
		if r[3] == "0" {
			a.grants = strings.Fields(r[4])
		} else if m := ticketDieLine.FindStringSubmatch(r[5]); m != nil {
			a.line, _ = strconv.Atoi(m[1])
			a.reason = m[2]
		} else {
			t.Fatalf("%s: %s %s: hld_grants failed with %q", ticketGrantsFile, r[0], key, r[5])
		}
		data := string(c.files[key])
		if mac {
			data = string(ticketMacView(c.files[key]))
		}
		if old, ok := answers[data]; ok && (!slices.Equal(old.grants, a.grants) || old.line != a.line || old.reason != a.reason) {
			t.Fatalf("%s: two answers for the bytes of %s %s", ticketGrantsFile, r[0], key)
		}
		answers[data] = a
	}
	return func(name string, data []byte) ([]string, int, error) {
		a, ok := answers[string(data)]
		if !ok {
			t.Errorf("no recorded hld_grants answer for %s: %q", name, data)
			return nil, 0, errors.New("not recorded")
		}
		if a.reason != "" {
			return nil, a.line, errors.New(a.reason)
		}
		return a.grants, 0, nil
	}
}

// ticketCaseReader is the recorder's case_reader over one case.
type ticketCaseReader struct {
	t *testing.T
	c *ticketCase
}

func (r ticketCaseReader) Base(p string) ([]byte, error) { return r.read(ticketBase, p) }
func (r ticketCaseReader) Head(p string) ([]byte, error) { return r.read(ticketHead, p) }

func (r ticketCaseReader) From(p string) (string, error) {
	if r.c.fail[ticketFrom+" "+p] {
		return "", errors.New("cannot tell")
	}
	return r.c.from[p], nil
}

func (r ticketCaseReader) Ref() (string, error) {
	r.t.Error("the ticket rules asked for the base's ref")
	return "", errors.New("not asked")
}

func (r ticketCaseReader) read(end, p string) ([]byte, error) {
	if r.c.fail[end+" "+p] {
		return nil, errors.New("cannot read")
	}
	b, ok := r.c.files[end+" "+p]
	if !ok {
		return nil, ErrAbsent
	}
	return b, nil
}

// ticketPin sets time.Local to UTC and pins the clock to noon on day, for the test. Go reads TZ once
// per process, so no test that calls it may run in parallel.
func ticketPin(t *testing.T, day string) {
	t.Helper()
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		t.Fatal(err)
	}
	saved := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = saved })
	t.Setenv(ticketPinVar, strconv.FormatInt(d.Add(ticketNoon).Unix(), 10))
}

// ticketRun is the Go's exit and output for one case, as the recorder records the bash's.
func ticketRun(t *testing.T, c *ticketCase, grants Grants) (exit, out string) {
	t.Helper()
	ticketPin(t, c.today)
	rel := c.board + "/"
	if c.board == ticketRootBoard {
		rel = ""
	}
	if c.fn == ticketFnDraft {
		root := t.TempDir()
		for key, b := range c.files {
			p := filepath.Join(root, strings.TrimPrefix(key, ticketHead+" "))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, b, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		d := Draft{Store: store.Files{}, Board: strings.TrimSuffix(root+"/"+rel, "/"), Grants: grants, LeadEpics: c.lead}
		return "0", d.LeadWhy(root + "/" + c.paths[0])
	}
	tk := Ticket{Reader: ticketCaseReader{t: t, c: c}, Grants: grants, BoardRel: rel, LeadEpics: c.lead}
	lines, err := tk.Unticketed(c.paths, c.changed)
	if err != nil {
		return "1", err.Error()
	}
	return "0", strings.Join(lines, "\n")
}

// TestTicketRecorded: the Go gives what bash printed, and exits as it did, on every case. If someone
// removes a rule (the heading a rename must keep, the parent's head read, an end of the agreed:
// window, the hld: grant at either end), the case that shows it goes red.
func TestTicketRecorded(t *testing.T) {
	cases := ticketLoadCases(t)
	ticketCheckRecorded(t, cases, ticketRecordedGrants(t, cases))
}

// TestTicketRecordedHLDGrants: the same cases with internal/hld's GrantsData as the grants, as the
// binary's forms wire it, in place of bash's recorded hld_grants answers. If GrantsData read a grants:
// another way than hld_grants (a block list, a bad value and its line, a NUL), a case goes red.
func TestTicketRecordedHLDGrants(t *testing.T) {
	ticketCheckRecorded(t, ticketLoadCases(t), func(_ string, b []byte) ([]string, int, error) { return hld.GrantsData(b) })
}

// ticketCheckRecorded runs every case with grants and checks each against expected.tsv's row.
func ticketCheckRecorded(t *testing.T, cases []*ticketCase, grants Grants) {
	t.Helper()
	byName := map[string]*ticketCase{}
	for _, c := range cases {
		byName[c.name] = c
	}
	for _, r := range ticketRows(t, ticketExpectedFile, 3) {
		t.Run(r[0], func(t *testing.T) {
			c := byName[r[0]]
			if c == nil {
				t.Fatalf("%s names no case in %s", r[0], ticketCasesFile)
			}
			if exit, out := ticketRun(t, c, grants); exit != r[1] || out != r[2] {
				t.Errorf("exit %s, %q; bash: exit %s, %q", exit, out, r[1], r[2])
			}
		})
	}
}

// TestTicketEveryCaseRecorded: expected.tsv has a row for each case, in order, and grants.tsv one for
// each HLD a case holds, and a -mac one for each that holds a NUL. If someone adds a case without
// recording it, this goes red.
func TestTicketEveryCaseRecorded(t *testing.T) {
	cases := ticketLoadCases(t)
	var names, rows []string
	hlds := map[string]bool{}
	for _, c := range cases {
		names = append(names, c.name)
		for key := range c.files {
			if strings.Contains(key, "/hld/") && strings.HasSuffix(key, ticketSuffix) {
				hlds[c.name+" "+key] = true
				if end, path, _ := strings.Cut(key, " "); bytes.IndexByte(c.files[key], 0) >= 0 {
					hlds[c.name+" "+end+ticketMacEnd+" "+path] = true
				}
			}
		}
	}
	for _, r := range ticketRows(t, ticketExpectedFile, 3) {
		rows = append(rows, r[0])
	}
	if !slices.Equal(names, rows) {
		t.Errorf("%s has rows for %q; %s has the cases %q", ticketExpectedFile, rows, ticketCasesFile, names)
	}
	for _, r := range ticketRows(t, ticketGrantsFile, 6) {
		delete(hlds, r[0]+" "+r[1]+" "+r[2])
	}
	for k := range hlds {
		t.Errorf("%s has no row for %s", ticketGrantsFile, k)
	}
}

// TestTicketClockError: a clock that cannot be read fails an epic with a date-shaped agreed:, naming
// the clock, and is not read for one whose agreed: is not a date. If someone read the clock before the shape check, a
// bad pin would fail every epic; if someone dropped its error, the bad pin would read as no ticket.
func TestTicketClockError(t *testing.T) {
	t.Setenv(ticketPinVar, "not-a-number")
	c := &ticketCase{name: "clock", files: map[string][]byte{
		"head board/epics/dated.md":   []byte("---\nstatus: active\nagreed: 2026-12-10\n---\n"),
		"head board/epics/undated.md": []byte("---\nstatus: active\nagreed: soon\n---\n"),
	}}
	tk := Ticket{Reader: ticketCaseReader{t: t, c: c}, BoardRel: "board/"}
	if lines, err := tk.Unticketed([]string{"board/epics/undated.md"}, nil); err != nil || !slices.Equal(lines, []string{"undated"}) {
		t.Errorf("undated: %q, %v; want [undated] and no error", lines, err)
	}
	_, err := tk.Unticketed([]string{"board/epics/dated.md"}, nil)
	if err == nil || !strings.HasPrefix(err.Error(), "cannot tell today's date: ") {
		t.Errorf("dated: %v; want the clock's error", err)
	}
}

// TestTicketBoardReader: board_reader's absent is a path that does not stat, a dangling symlink too;
// a folder stats but cannot be read. If someone read a missing file as a failure, or a folder as
// absent, the row for it goes red.
func TestTicketBoardReader(t *testing.T) {
	dir := t.TempDir()
	file, folder, dangling := filepath.Join(dir, "a.md"), filepath.Join(dir, "d.md"), filepath.Join(dir, "l.md")
	if err := os.WriteFile(file, []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "none"), dangling); err != nil {
		t.Fatal(err)
	}
	r := BoardReader{Store: store.Files{}}
	for _, c := range []struct {
		path        string
		want        string
		absent, bad bool
	}{
		{path: file, want: "x\n"},
		{path: filepath.Join(dir, "missing.md"), absent: true},
		{path: dangling, absent: true},
		{path: folder, bad: true},
	} {
		for _, read := range []func(string) ([]byte, error){r.Base, r.Head} {
			b, err := read(c.path)
			if string(b) != c.want || errors.Is(err, ErrAbsent) != c.absent || (err != nil && !c.absent) != c.bad {
				t.Errorf("%s: %q, %v; want %q, absent %v, failure %v", c.path, b, err, c.want, c.absent, c.bad)
			}
		}
	}
	if old, err := r.From(file); old != "" || err != nil {
		t.Errorf("From = %q, %v; want no rename", old, err)
	}
	if _, err := r.Ref(); err == nil {
		t.Error("Ref did not fail")
	}
}

// TestTicketHLDNULAfterAgreed: an HLD whose status: is agreed, a NUL and more is no ticket. macOS's
// awk cuts the line at the NUL and reads agreed; gawk keeps the rest, and its bash reads agreedx, so
// cases.txt, recorded on macOS, cannot hold it. If someone read the status with macOS's cut alone,
// this goes red.
func TestTicketHLDNULAfterAgreed(t *testing.T) {
	hld := []byte("---\nstatus: agreed\x00x\ngrants: [epics]\n---\n")
	c := &ticketCase{name: "nul-after-agreed", files: map[string][]byte{
		"base board/hld/h.md": hld, "head board/hld/h.md": hld,
	}}
	grants := func(string, []byte) ([]string, int, error) { return []string{ticketGrant}, 0, nil }
	ok, err := HLDTicket(ticketCaseReader{t: t, c: c}, grants, "board/hld/h.md")
	if ok || err != nil {
		t.Errorf("HLDTicket = %v, %v; want false, as gawk's bash reads the status", ok, err)
	}
}

// TestTicketHLDGrantsBothViews: with a NUL in the HLD, grants must grant epics on the raw bytes and on
// the lines macOS's awk reads. If someone asked grants about the raw bytes alone, a grants: line that
// macOS's awk cuts short would still grant epics, and this goes red.
func TestTicketHLDGrantsBothViews(t *testing.T) {
	hld := []byte("---\nstatus: agreed\ngrants: [stories]\x00, epics]\n---\n")
	c := &ticketCase{name: "grants-views", files: map[string][]byte{
		"base board/hld/h.md": hld, "head board/hld/h.md": hld,
	}}
	grants := func(_ string, data []byte) ([]string, int, error) {
		if bytes.IndexByte(data, 0) >= 0 {
			return []string{"stories", ticketGrant}, 0, nil // the raw bytes, read as gawk's bash reads them
		}
		return []string{"stories"}, 0, nil // the line cut at its NUL, as macOS's awk reads it
	}
	ok, err := HLDTicket(ticketCaseReader{t: t, c: c}, grants, "board/hld/h.md")
	if ok || err != nil {
		t.Errorf("HLDTicket = %v, %v; want false, as macOS's bash reads the grants", ok, err)
	}
}

// TestTicketDraftNULStage: a draft whose stage: is a NUL and a version has a stage to gawk's bash,
// which keeps the version and drops the NUL, though macOS's awk cuts the value to nothing; so it is
// never the lead's, whatever lead_epics says. cases.txt, recorded on macOS, cannot hold it. If
// someone read the stage with macOS's cut alone, this goes red.
func TestTicketDraftNULStage(t *testing.T) {
	root := t.TempDir()
	epic := filepath.Join(root, "board", "epics", "a.md")
	if err := os.MkdirAll(filepath.Dir(epic), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(epic, []byte("---\nstatus: draft\nstage: \x00v1.0.0\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	d := Draft{Store: store.Files{}, Board: filepath.Join(root, "board"), LeadEpics: true}
	if got := d.LeadWhy(epic); got != "" {
		t.Errorf("LeadWhy = %q; want nothing, as gawk's bash reads the stage", got)
	}
}
