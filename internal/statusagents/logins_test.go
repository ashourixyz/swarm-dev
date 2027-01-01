package statusagents

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// loginsProject is four agents, each with a session: a busy one, an idle one, one idle on an expired login
// and a retired one on an expired login, which herdr has as gone-done and agents.tsv as gone. Every log but
// the idle one's ends on the failed login.
func loginsProject(t *testing.T) Input {
	t.Helper()
	agent := func(pane, name, status string) string {
		return `{"pane_id":"` + pane + `","name":"` + name + `","agent_status":"` + status + `"}`
	}
	in := project(t, "w:1 busy\nw:2 idle\nw:3 expired\nw:4 gone\n", strings.Join([]string{agent("w:1", "busy", "working"),
		agent("w:2", "idle", "idle"), agent("w:3", "expired", "idle"), agent("w:4", "gone-done", "idle")}, ","), "w:1", "w:2", "w:3", "w:4")
	expired, err := os.ReadFile("../../tests/fixtures/login-expired.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	var log, list []string
	for name, status := range map[string]string{"busy": "busy", "idle": "idle", "expired": "idle", "gone": "idle"} {
		log = append(log, "2026-12-01\tcode\t"+name+"\tclaude\topus\thigh\ts-"+name+"\n")
		list = append(list, `{"sessionId":"s-`+name+`","status":"`+status+`"}`)
		if name == "idle" {
			betweenLog(t, in, "s-idle", "true")
			continue
		}
		p := filepath.Join(in.Projects, "p", "s-"+name+".jsonl")
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, expired, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(in.Log, []byte(strings.Join(log, "")), 0o600); err != nil {
		t.Fatal(err)
	}
	in.Sessions, in.All = "["+strings.Join(list, ",")+"]", true
	return in
}

// Logins is the agents the Agents section calls auth, and no other. If either judged an agent its own way,
// if Logins read a pane, or lost the time of the entry that failed, this goes red.
func TestLoginsAgreeWithTheRows(t *testing.T) {
	in := loginsProject(t)
	pane := &readRunner{}
	got, err := Logins(Deps{Store: store.Files{}, Runner: pane, Now: at(0)}, in)
	failed := time.Date(2026, 10, 13, 15, 45, 31, 853e6, time.UTC)
	if want := []Login{{Agent: "expired", Pane: "w:3", At: failed}}; err != nil || !slices.Equal(got, want) {
		t.Errorf("Logins() = %v, %v; want %v", got, err, want)
	}
	if len(pane.panes) != 0 {
		t.Errorf("Logins read panes %q; want none", pane.panes)
	}
	rows, err := Report(Deps{Store: store.Files{}, Runner: pane, Now: at(0)}, in)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"busy", "idle", "expired", "gone"} {
		auth, row := false, false
		for l := range strings.SplitSeq(rows, "\n") {
			if f := strings.Fields(l); len(f) > 1 && strings.HasPrefix(f[0], name) {
				row, auth = true, strings.HasPrefix(f[1], stateAuth)
			}
		}
		login := slices.ContainsFunc(got, func(l Login) bool { return strings.HasPrefix(l.Agent, name) })
		if !row || auth != login {
			t.Errorf("%s: a row %v, auth in it %v, in Logins %v; want a row and the two alike in\n%s", name, row, auth, login, rows)
		}
	}
}

// A list that cannot be read is an error. If Logins gave no login for it, status would say that none waits.
func TestLoginsUnread(t *testing.T) {
	for _, c := range []struct {
		name string
		edit func(*Input)
		want error
	}{
		{"no session list", func(in *Input) { in.Sessions = "" }, ErrSessionList},
		{"sessions that are no list", func(in *Input) { in.Sessions = "{}" }, ErrSessionList},
		{"no agent list", func(in *Input) { in.Agents = "" }, ErrNoList},
		{"no pane list", func(in *Input) { in.Panes = "" }, ErrNoList},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := loginsProject(t)
			c.edit(&in)
			if got, err := Logins(Deps{Store: store.Files{}, Runner: &readRunner{}, Now: at(0)}, in); got != nil || !errors.Is(err, c.want) {
				t.Errorf("Logins() = %v, %v; want none and %v", got, err, c.want)
			}
		})
	}
}
