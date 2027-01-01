// Package logins decides whether a login an agent needs works, from what gh and Claude Code say of it, and
// keeps the ones that stopped a build in .swarm/logins. It reads gh's exit and status line and Claude Code's
// loggedIn field alone, and gives back no other word of either: both name the user's account.
package logins

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/dirlock"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// Login is a login an agent needs, by the name the user reads.
type Login string

// The logins a command can check. A Bedrock, Foundry or Vertex login has none.
const (
	Gh     Login = "gh"
	Claude Login = "Claude"
)

// Exit is what the user runs to log in again.
func (l Login) Exit() string {
	if l == Claude {
		return "/login"
	}
	return "gh auth login"
}

// State is what a check says of a login.
type State int

// NotChecked is the zero State, so a read nobody understood never stops a build.
const (
	NotChecked State = iota // the read was cut, did not start, or said nothing the check knows
	Fine
	Bad    // expired or missing
	Unused // this session's agents run on a provider, so no start checks it
)

// Checked is one login and what its check said. Story is the story whose env: names the check ran with, "" for
// one that names none. Since is set when the check was of one row, to that row's time: a pass then drops no other.
type Checked struct {
	Login Login
	State State
	Story string
	Since time.Time
}

// What gh says of its login: its exit when it has none, and the status GitHub answers a good and a bad one with.
const (
	ghNoLogin    = 4
	ghProto      = "HTTP/"
	ghOK         = "200"
	ghBadLogin   = "401"
	statusFields = 2
)

// GhState reads `gh api --hostname github.com --include rate_limit`: its exit and the status on its first line.
func GhState(r iface.GhResult) State {
	if r.Exit < 0 {
		return NotChecked
	}
	line, _, _ := strings.Cut(string(r.Stdout), "\n")
	status := ""
	if f := strings.Fields(line); len(f) >= statusFields && strings.HasPrefix(f[0], ghProto) {
		status = f[1]
	}
	switch {
	case r.Exit == ghNoLogin || status == ghBadLogin:
		return Bad
	case status == ghOK:
		return Fine
	}
	return NotChecked
}

// ClaudeState reads `claude auth status --json`: its loggedIn field alone, whatever its exit, since the exit
// of a session that is logged out is not known.
func ClaudeState(r iface.HerdrCall) State {
	var said struct {
		LoggedIn *bool `json:"loggedIn"`
	}
	if r.Exit < 0 || json.Unmarshal([]byte(r.Stdout), &said) != nil || said.LoggedIn == nil {
		return NotChecked
	}
	if *said.LoggedIn {
		return Fine
	}
	return Bad
}

// useVertex is Claude Code's switch to Google Vertex.
const useVertex = "CLAUDE_CODE_USE_VERTEX"

// Provider is the provider a session with getenv's environment runs on, by the name the user reads, or ""
// on a Claude login. Each is on only as 1 or true, as agentenv.AgentEnvNames reads them.
func Provider(getenv func(string) string) string {
	for _, p := range []struct{ name, use string }{{"Bedrock", agentenv.UseBedrock}, {"Foundry", agentenv.UseFoundry}, {"Vertex", useVertex}} {
		if v := getenv(p.use); v == "1" || v == "true" {
			return p.name
		}
	}
	return ""
}

// OnClaude reports whether a session with getenv's environment runs on a Claude login: no provider is on.
func OnClaude(getenv func(string) string) bool { return Provider(getenv) == "" }

// Refusal is why slug's build does not start, naming each bad login and its exit, or "" with none bad.
func Refusal(slug string, checked []Checked) string {
	var bad []string
	for _, c := range checked {
		if c.State == Bad {
			bad = append(bad, fmt.Sprintf("the %s login has expired or is missing, exit: %s", c.Login, c.Login.Exit()))
		}
	}
	if len(bad) == 0 {
		return ""
	}
	return slug + " was not started: " + strings.Join(bad, ", and ") + ", then start it again"
}

// Unchecked is a line for each login whose check said nothing, which stops no build.
func Unchecked(slug string, checked []Checked) []string {
	var lines []string
	for _, c := range checked {
		if c.State == NotChecked {
			lines = append(lines, fmt.Sprintf("%s: the %s login could not be checked, which does not stop its start", slug, c.Login))
		}
	}
	return lines
}

// The file and its lock, under the project's .swarm/.
const (
	swarmDir = "/.swarm"
	filePath = swarmDir + "/logins"
	lockPath = swarmDir + "/logins.lock"
)

const (
	lockWait  = 10 * time.Second // how long Record waits for the lock, at most
	lockStale = time.Minute      // the age past which a lock a killed start left is cleared
)

// File is a project's .swarm/logins: each login that stopped a build, and since when.
type File struct {
	Store   iface.Store
	Now     func() time.Time
	Sleep   func(time.Duration)
	Project string
	Wait    time.Duration // how long Record waits for the lock when that is under lockWait, 0 for lockWait
}

// Row is one line of the file: the login, a tab and the time in RFC 3339, UTC, then, when the refused check ran
// with a story's env: names, a tab and that story, so a later check can run with them too.
type Row struct {
	Login Login
	Since time.Time
	Story string
}

// Rows gives the file's rows, none when there is no file. A line it cannot read is an error.
func (f File) Rows() ([]Row, error) {
	b, err := f.Store.ReadFile(f.Project + filePath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var rows []Row
	for line := range strings.Lines(string(b)) {
		name, rest, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "\t")
		at, story, _ := strings.Cut(rest, "\t")
		since, err := time.Parse(time.RFC3339, at)
		if name == "" || err != nil {
			return nil, fmt.Errorf("line %d is not a login and a time", len(rows)+1)
		}
		rows = append(rows, Row{Login: Login(name), Since: since, Story: story})
	}
	return rows, nil
}

// Record adds a row for each bad login that has none, so the first time stays, and drops each fine or unused one's. A
// login that was not checked keeps what it has. With nothing to change it takes no lock and writes nothing.
func (f File) Record(checked []Checked) error {
	now := f.Now().UTC().Truncate(time.Second)
	rows, err := f.Rows()
	if err != nil || slices.Equal(rows, apply(rows, checked, now)) {
		return err
	}
	if err := f.Store.MkdirAll(f.Project + swarmDir); err != nil {
		return err
	}
	wait := lockWait
	if f.Wait > 0 {
		wait = min(wait, f.Wait)
	}
	d := dirlock.Deps{Store: f.Store, Now: f.Now, Sleep: f.Sleep}
	if err := dirlock.Take(d, dirlock.Lock{Path: f.Project + lockPath, Wait: wait, StaleAfter: lockStale}); err != nil {
		return err
	}
	defer func() { _ = dirlock.Release(f.Store, f.Project+lockPath) }() // one left behind goes stale in a minute
	if rows, err = f.Rows(); err != nil {                               // again, as another start may have written it
		return err
	}
	var b strings.Builder
	for _, r := range apply(rows, checked, now) {
		b.WriteString(string(r.Login) + "\t" + r.Since.Format(time.RFC3339))
		if r.Story != "" {
			b.WriteString("\t" + r.Story)
		}
		b.WriteString("\n")
	}
	return f.Store.WriteAtomic(f.Project+filePath, []byte(b.String()))
}

// apply is rows once checked is recorded at now.
func apply(rows []Row, checked []Checked, now time.Time) []Row {
	out := slices.Clone(rows)
	for _, c := range checked {
		is := func(r Row) bool { return r.Login == c.Login }
		switch {
		case c.State == Fine, c.State == Unused:
			out = slices.DeleteFunc(out, func(r Row) bool {
				return is(r) && (c.Since.IsZero() || r.Since.Equal(c.Since) && r.Story == c.Story)
			})
		case c.State == Bad && !slices.ContainsFunc(out, is):
			out = append(out, Row{Login: c.Login, Since: now, Story: c.Story})
		}
	}
	return out
}
