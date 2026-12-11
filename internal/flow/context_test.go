package flow

import (
	"encoding/json"
	"io/fs"
	"os"
	"reflect"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/sections"
)

// contextJSON holds Context's cases, each want recorded from bash's flow_sections (bin/lib/reports.sh)
// as its "recorded" line says: the story texts the fixture board held, the .git folders it had, and
// for each case what Context is given, and the argv and environment bash handed the runner.
const contextJSON = "testdata/context.json"

type contextCase struct {
	Name     string
	Given    Given
	WantArgs []string          `json:"want_args"`
	WantEnv  map[string]string `json:"want_env"`
}

// contextStore is a store where only the paths it lists exist, for base.RepoDir.
type contextStore struct {
	iface.Store
	paths map[string]bool
}

func (s contextStore) Stat(p string) (fs.FileInfo, error) {
	if s.paths[p] {
		return nil, nil
	}
	return nil, fs.ErrNotExist
}

// TestContext checks Context against bash's flow_sections over each recorded case, with the story
// texts the board held and base.RepoDir over its .git folders. The window case holds quoted and
// spaced depends_on, a ] then a space, a ] inside the list, touches holding a tab, repos that do and
// do not resolve, slugs on the window's first and last days and outside it, a duplicate, a row with
// no slug, a slug that is not slug-shaped and slugs that sort differently by locale.
// If Context keeps quotes in depends_on, drops the window's last day, or loses a failed repo's !,
// the window case goes red.
func TestContext(t *testing.T) {
	b, err := os.ReadFile(contextJSON)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Texts   map[string]string
		GitDirs []string `json:"git_dirs"`
		Cases   []contextCase
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Cases) == 0 {
		t.Fatalf("%s holds no cases", contextJSON)
	}
	st := contextStore{paths: map[string]bool{}}
	for _, d := range doc.GitDirs {
		st.paths[d] = true
	}
	for _, c := range doc.Cases {
		g := c.Given
		g.Text = func(slug string) string { return doc.Texts[slug] }
		g.RepoDir = func(name string) (string, error) { return base.RepoDir(st, g.Project, g.ReposDir, name) }
		args, env := Context(g)
		if len(args) != len(sections.FlowKeys) || !reflect.DeepEqual(args, c.WantArgs) {
			t.Errorf("%s: args\n%q\nwant\n%q", c.Name, args, c.WantArgs)
		}
		got := map[string]string{}
		for _, f := range env {
			if _, dup := got[f.Key]; dup {
				t.Errorf("%s: %s is set twice", c.Name, f.Key)
			}
			got[f.Key] = f.Value
		}
		for k, want := range c.WantEnv {
			if v, ok := got[k]; !ok || v != want {
				t.Errorf("%s: %s = %q (set %v), want %q", c.Name, k, v, ok, want)
			}
		}
		for k := range got {
			if _, ok := c.WantEnv[k]; !ok {
				t.Errorf("%s: %s is set, and bash does not set it", c.Name, k)
			}
		}
	}
}
