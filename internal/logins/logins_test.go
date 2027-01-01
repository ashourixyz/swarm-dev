package logins

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/dirlock"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// loginsAccount is a made-up account name that each stubbed reply carries.
const loginsAccount = "octo-made-up"

// loginsReply is gh's reply with this status line, an account name in a header.
func loginsReply(status string, exit int) iface.GhResult {
	return iface.GhResult{Stdout: []byte(status + "\r\nX-Account: " + loginsAccount + "\r\n\r\n{}\n"), Stderr: []byte(loginsAccount), Exit: exit}
}

// If a failed read were taken for an expired login, a start offline or during an outage at GitHub would be
// refused; if a 401 or gh's exit 4 were not, the agent would start and stop on it. Each goes red.
func TestGhState(t *testing.T) {
	for _, c := range []struct {
		name string
		got  iface.GhResult
		want State
	}{
		{"200", loginsReply("HTTP/2.0 200 OK", 0), Fine},
		{"401", loginsReply("HTTP/2.0 401 Unauthorized", 1), Bad},
		{"403", loginsReply("HTTP/2.0 403 Forbidden", 1), NotChecked},
		{"500", loginsReply("HTTP/2.0 500 Internal Server Error", 1), NotChecked},
		{"exit 4, no login", iface.GhResult{Exit: 4, Stderr: []byte("gh auth login")}, Bad},
		{"exit 1, no status", iface.GhResult{Exit: 1, Stderr: []byte("error connecting to 401")}, NotChecked},
		{"a 401 past the first line", loginsReply("warning\nHTTP/2.0 401 Unauthorized", 1), NotChecked},
		{"exit 0, no words", iface.GhResult{}, NotChecked},
		{"cut", iface.GhResult{Exit: -1, CutShort: true, Stdout: []byte("HTTP/2.0 401 Unauthorized\r\n")}, NotChecked},
		{"not started", iface.GhResult{Exit: -1, NoStart: errors.New("no gh")}, NotChecked},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := GhState(c.got); got != c.want {
				t.Errorf("GhState = %v, want %v", got, c.want)
			}
		})
	}
}

// If anything but a loggedIn that is false were a bad login, a Claude Code that fails, is slow or changes
// its words would stop every build; if its exit were read, a login could be called bad by it. Each goes red.
func TestClaudeState(t *testing.T) {
	for _, c := range []struct {
		name string
		got  iface.HerdrCall
		want State
	}{
		{"true", iface.HerdrCall{Stdout: `{"loggedIn": true, "email": "` + loginsAccount + `"}`}, Fine},
		{"true, exit 1", iface.HerdrCall{Stdout: `{"loggedIn": true}`, Exit: 1}, Fine},
		{"false", iface.HerdrCall{Stdout: `{"loggedIn": false}`}, Bad},
		{"false, exit 1", iface.HerdrCall{Stdout: `{"loggedIn": false}`, Exit: 1}, Bad},
		{"no loggedIn", iface.HerdrCall{Stdout: `{"email": "` + loginsAccount + `"}`}, NotChecked},
		{"loggedIn is no boolean", iface.HerdrCall{Stdout: `{"loggedIn": "false"}`}, NotChecked},
		{"nothing", iface.HerdrCall{}, NotChecked},
		{"no JSON", iface.HerdrCall{Stdout: "Not logged in\n", Exit: 1}, NotChecked},
		{"cut", iface.HerdrCall{Stdout: `{"loggedIn": false}`, Exit: -1, Err: context.DeadlineExceeded}, NotChecked},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := ClaudeState(c.got); got != c.want {
				t.Errorf("ClaudeState = %v, want %v", got, c.want)
			}
		})
	}
}

// If a provider's session were taken for one on a Claude login, its builds would wait on a login they do not
// use, and doctor would name the wrong login: this goes red.
func TestProvider(t *testing.T) {
	for env, want := range map[string]string{"": "", "CLAUDE_CODE_USE_BEDROCK=1": "Bedrock", "CLAUDE_CODE_USE_FOUNDRY=true": "Foundry",
		"CLAUDE_CODE_USE_VERTEX=1": "Vertex", "CLAUDE_CODE_USE_BEDROCK=0": ""} {
		name, value, _ := strings.Cut(env, "=")
		getenv := func(n string) string {
			if n == name {
				return value
			}
			return ""
		}
		if got := Provider(getenv); got != want || OnClaude(getenv) != (want == "") {
			t.Errorf("with %q: Provider = %q, want %q; OnClaude = %v", env, got, want, OnClaude(getenv))
		}
	}
}

// If the refusal left out a bad login or its exit, the user would log in to one and the build would still
// not start; if a login that was not checked refused, or went unsaid, nobody would know why. Each goes red.
func TestRefusalAndUnchecked(t *testing.T) {
	for _, c := range []struct {
		name       string
		gh, claude State
		refusal    string
		unchecked  []string
	}{
		{"fine", Fine, Fine, "", nil},
		{"gh", Bad, Fine, "s was not started: the gh login has expired or is missing, exit: gh auth login, then start it again", nil},
		{"Claude", Fine, Bad, "s was not started: the Claude login has expired or is missing, exit: /login, then start it again", nil},
		{"both", Bad, Bad, "s was not started: the gh login has expired or is missing, exit: gh auth login, and the Claude login has expired or is missing, exit: /login, then start it again", nil},
		{"neither checked", NotChecked, NotChecked, "", []string{"s: the gh login could not be checked, which does not stop its start",
			"s: the Claude login could not be checked, which does not stop its start"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			checked := []Checked{{Login: Gh, State: c.gh}, {Login: Claude, State: c.claude}}
			if got := Refusal("s", checked); got != c.refusal {
				t.Errorf("Refusal = %q, want %q", got, c.refusal)
			}
			if got := Unchecked("s", checked); !slices.Equal(got, c.unchecked) {
				t.Errorf("Unchecked = %q, want %q", got, c.unchecked)
			}
		})
	}
}

// loginsAt is the stopped clock's start.
var loginsAt = time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

// loginsFile is the file of a new project, its clock at *now, which each sleep moves on.
func loginsFile(t *testing.T, now *time.Time) File {
	return File{Store: store.Files{}, Now: func() time.Time { return *now }, Sleep: func(d time.Duration) { *now = now.Add(d) }, Project: t.TempDir()}
}

// If a second refusal took a new time, the list would say the user has waited 5 minutes for ever; if a read
// that was cut dropped the row, the list would say the login works; if a pass kept it, or a login no start checks any more
// kept its own, the list would never end. Each goes red.
func TestRecordKeepsTheFirstTime(t *testing.T) {
	now := loginsAt
	f := loginsFile(t, &now)
	first := "gh\t2027-01-01T12:00:00Z\n"
	for _, step := range []struct {
		name       string
		gh, claude State
		want       string
	}{
		{"refused", Bad, Fine, first},
		{"refused again", Bad, Fine, first},
		{"cut", NotChecked, NotChecked, first},
		{"the other refused too", Bad, Bad, first + "Claude\t2027-01-01T12:15:00Z\n"},
		{"gh passes", Fine, NotChecked, "Claude\t2027-01-01T12:15:00Z\n"},
		{"both pass", Fine, Fine, ""},
		{"Claude refused", Fine, Bad, "Claude\t2027-01-01T12:30:00Z\n"},
		{"Claude no longer used", NotChecked, Unused, ""},
		{"refused once more", Bad, Fine, "gh\t2027-01-01T12:40:00Z\n"},
	} {
		if err := f.Record([]Checked{{Login: Gh, State: step.gh}, {Login: Claude, State: step.claude}}); err != nil {
			t.Fatalf("%s: Record: %v", step.name, err)
		}
		data, err := os.ReadFile(f.Project + filePath)
		if err != nil || string(data) != step.want {
			t.Errorf("%s: the file holds %q, %v; want %q", step.name, data, err, step.want)
		}
		now = now.Add(5 * time.Minute)
	}
	if rows, err := f.Rows(); err != nil || !slices.Equal(rows, []Row{{Login: Gh, Since: loginsAt.Add(40 * time.Minute)}}) {
		t.Errorf("Rows = %v, %v; want gh's alone", rows, err)
	}
}

// If a start whose logins are fine made .swarm/ or took the lock, every start would wait on every other;
// if Record wrote past a held lock, two starts could drop each other's row; if a line it cannot read were
// dropped, a login that stops builds could leave the list unsaid. Each goes red.
func TestRecordLeavesWhatItShould(t *testing.T) {
	now := loginsAt
	f := loginsFile(t, &now)
	if err := f.Record([]Checked{{Login: Gh, State: Fine}}); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(f.Project); len(left) != 0 {
		t.Errorf("a start with nothing to record left %v", left)
	}
	lock := f.Project + lockPath
	if err := os.MkdirAll(lock, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(lock, now, now); err != nil {
		t.Fatal(err)
	}
	if err := f.Record([]Checked{{Login: Gh, State: Bad}}); !errors.Is(err, dirlock.ErrHeld) {
		t.Errorf("Record under a held lock = %v, want ErrHeld", err)
	}
	if f.Store.IsFile(f.Project + filePath) {
		t.Error("Record wrote the file under another's lock")
	}
	if err := os.WriteFile(filepath.Join(f.Project, ".swarm", "logins"), []byte("gh\tyesterday\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if rows, err := f.Rows(); err == nil {
		t.Errorf("Rows of a line with no time = %v, want an error", rows)
	}
}

// A row keeps the story whose env: names its check ran with, and one without a story has no third field. If the
// story were lost, a later check would run without its token and could take another login's answer for it: this
// goes red.
func TestRecordKeepsTheStory(t *testing.T) {
	now := loginsAt
	f := loginsFile(t, &now)
	if err := f.Record([]Checked{{Login: Gh, State: Bad, Story: "s1"}, {Login: Claude, State: Bad}}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(f.Project + filePath)
	if want := "gh\t2027-01-01T12:00:00Z\ts1\nClaude\t2027-01-01T12:00:00Z\n"; err != nil || string(data) != want {
		t.Errorf("the file holds %q, %v; want %q", data, err, want)
	}
	want := []Row{{Login: Gh, Since: loginsAt, Story: "s1"}, {Login: Claude, Since: loginsAt}}
	if rows, err := f.Rows(); err != nil || !slices.Equal(rows, want) {
		t.Errorf("Rows = %v, %v; want %v", rows, err, want)
	}
}

// A pass of one row's check drops that row alone. If it dropped the login's row whatever it was, a refusal that a
// start recorded while the check ran would leave the list unchecked: this goes red.
func TestRecordDropsTheRowItChecked(t *testing.T) {
	now := loginsAt
	f := loginsFile(t, &now)
	if err := f.Record([]Checked{{Login: Gh, State: Bad, Story: "s1"}}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name  string
		since time.Time
		story string
		left  int
	}{
		{"an older row", loginsAt.Add(-time.Hour), "s1", 1},
		{"another story's row", loginsAt, "s2", 1},
		{"this row", loginsAt, "s1", 0},
	} {
		if err := f.Record([]Checked{{Login: Gh, State: Fine, Story: c.story, Since: c.since}}); err != nil {
			t.Fatal(err)
		}
		if rows, err := f.Rows(); err != nil || len(rows) != c.left {
			t.Errorf("after the check of %s, Rows = %v, %v; want %d", c.name, rows, err, c.left)
		}
	}
}
