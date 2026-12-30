package start

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/agentrecord"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// A session id that cannot be had stops the start, named, before any pane opens. If the start went on
// with no id, this goes red.
func TestStartSession(t *testing.T) {
	p := t.TempDir()
	brief := filepath.Join(p, "brief.md")
	if err := os.WriteFile(brief, []byte("Build story s.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := &startFake{}
	d := Deps{Store: store.Files{}, Repo: startRepo{}, Runner: f, Quiet: func() {}, Stderr: &bytes.Buffer{},
		Policy:  func(string) (string, error) { return "claude opus high", nil },
		Session: func() (string, error) { return "", errors.New("no random bytes") },
		// Only a start that goes on past the refusal uses these: it fails below, on the pane it opened.
		Names:  agentnames.Deps{Store: store.Files{}, Names: f, List: func() []byte { return nil }, State: p, Max: 32},
		Record: func(agentrecord.Agent) error { return errors.New("it went on") },
		Now:    time.Now, Nap: func(float64) error { return nil }, Sleep: func(time.Duration) {}}
	c := Config{Project: p, StateDir: p + "/state", ResumeDir: p + "/resume", HerdrWorkspace: "w", PerTab: 4, NameMax: 32}
	err := Start(d, c, Request{Name: "s", Role: "code", Tab: "t", PromptFile: brief, ClaudeChecked: true, HerdrChecked: true})
	if want := "s: could not work out its session id and start flags (no random bytes)"; err == nil || err.Error() != want {
		t.Errorf("the start gave %v; want %q", err, want)
	}
	if f.n != 0 {
		t.Errorf("calls %q; want no pane opened", f.log)
	}
}

// A pane herdr calls busy is tried again as it is: the same pane, the same session id and nothing
// closed. If the retry took the not-ready path (close it, open another) or minted a new id, this goes red.
func TestStartSessionBusyPane(t *testing.T) {
	f := &startFake{starts: []iface.HerdrCall{startRefused(`{"error":{"code":"agent_pane_busy"}}`)}}
	if run := startTest(t, f, "claude opus high", Request{Role: "code"}); run.err != nil {
		t.Fatalf("Start: %v", run.err)
	}
	var starts []string
	for _, l := range f.log {
		if strings.HasPrefix(l, "start ") {
			starts = append(starts, l)
		}
	}
	if len(starts) != 2 || starts[0] != starts[1] || !strings.HasPrefix(starts[0], "start s claude w:1 --session-id "+startSession+" ") {
		t.Errorf("starts %q; want the same one twice, in w:1 with session %s", starts, startSession)
	}
	if f.n != 1 || slices.Contains(f.log, "close w:1") {
		t.Errorf("calls %q; want one pane opened and none closed", f.log)
	}
}

// startSessionRepo is git in the repo whose top level is its text.
type startSessionRepo struct {
	iface.Repo
	top string
}

func (r startSessionRepo) Run(iface.GitCall) (iface.GitResult, error) {
	return iface.GitResult{Stdout: r.top + "\n"}, nil
}

// Codex stops at its trust dialog in a repo it does not know, so its start trusts the repo it runs in,
// for that session. One codex's own config marks untrusted gets no such override. If the start lost the
// repo's top level or stopped reading that config, a row goes red.
func TestStartSessionCodexTrust(t *testing.T) {
	const top = "/work/repo"
	for _, c := range []struct {
		name, config string
		trusts       bool
	}{
		{"a repo codex does not know", "", true},
		{"one its config marks untrusted", "[projects.\"" + top + "\"]\ntrust_level = \"untrusted\"\n", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			config := filepath.Join(t.TempDir(), "config.toml")
			if err := os.WriteFile(config, []byte(c.config), 0o600); err != nil {
				t.Fatal(err)
			}
			a := &agent{kind: kindCodex, name: "s", effort: "high", r: Request{Cwd: top + "/sub"}}
			d := Deps{Store: store.Files{}, Repo: startSessionRepo{top: top}, Stderr: &bytes.Buffer{}}
			if err := codexArgs(d, Config{CodexConfig: config}, a); err != nil {
				t.Fatal(err)
			}
			if got := slices.Contains(a.args, `projects={"`+top+`"={trust_level="trusted"}}`); got != c.trusts {
				t.Errorf("args %q; trusts %s: %v, want %v", a.args, top, got, c.trusts)
			}
		})
	}
}
