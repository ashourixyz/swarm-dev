package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// TestRedScanStoryEnvSkipsTheBridgeOnlyWhereBashPasses pins redScanStoryEnv against bash's story_env:
// for each story, the Go's verdict is what `swarm.sh _story-env <story>` exits (0 passes), and the bridge
// runs only for a story whose front matter has an env: key. A story with none, or with env: only in its
// body, passes with no bridge, as story_env passes it with no names.
func TestRedScanStoryEnvSkipsTheBridgeOnlyWhereBashPasses(t *testing.T) {
	fx := nextArmsSetup(t)
	stories := []struct {
		name, text string
		bridged    bool
	}{
		{"none", "---\nkind: code\n---\n\n# none\n", false},
		{"body", "---\nkind: code\n---\n\nenv: [NOT_SET_RED_SCAN]\n", false},
		{"other-key", "---\nenvironment: [NOT_SET_RED_SCAN]\n---\n", false},
		{"empty-list", "---\nenv: []\n---\n", true},
		{"unset", "---\nenv: [NOT_SET_RED_SCAN]\n---\n", true},
		{"block", "---\nenv:\n  - NOT_SET_RED_SCAN\n---\n", true},
		{"bare", "---\nenv: NOT_SET_RED_SCAN\n---\n", true},
	}
	fm := frontmatter.Reader{Store: store.Files{}, Board: fx.proj + "/docs", ProjectDir: fx.proj}
	for _, s := range stories {
		t.Run(s.name, func(t *testing.T) {
			f := filepath.Join(fx.proj, "docs", "stories", s.name+".md")
			nextArmsWrite(t, f, s.text)
			bash := redScanTestStoryEnv(t, fx, f)
			bridged := false
			got := redScanStoryEnv(fm, f, func() int {
				bridged = true
				return redScanTestStoryEnv(t, fx, f)
			})
			if bridged != s.bridged {
				t.Errorf("bridge run = %v, want %v", bridged, s.bridged)
			}
			if got != (bash == 0) {
				t.Errorf("verdict = %v, but story_env exits %d", got, bash)
			}
		})
	}
}

// redScanTestStoryEnv runs `swarm.sh _story-env <file>` in the fixture's project and returns its exit.
func redScanTestStoryEnv(t *testing.T, fx nextArmsFx, file string) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), nextArmsTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", fx.swarm, "_story-env", file)
	cmd.Dir, cmd.Env = fx.proj, nextArmsEnv(fx)
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode()
	}
	if err != nil {
		t.Fatal(err)
	}
	return 0
}

// redScanTestCall is a call on a project in a temp folder, with the frame's agents.tsv there.
func redScanTestCall(t *testing.T) *call {
	t.Helper()
	p := t.TempDir()
	if err := os.MkdirAll(p+"/.swarm/state", 0o755); err != nil {
		t.Fatal(err)
	}
	return &call{frame: frame{project: p, agentsLog: p + "/.swarm/agents.tsv", agentNameMax: "32"}, store: store.Files{}, stderr: &bytes.Buffer{}}
}

// TestRedScanPaneNameIsTheOneReviewName pins pane_review_name's reading of the tab records: the pane's one
// name, when it is review-<slug> and not retired.
func TestRedScanPaneNameIsTheOneReviewName(t *testing.T) {
	cases := []struct {
		name, records, want string
	}{
		{"one record", "w:r review-s\n", "review-s"},
		{"another pane's", "w:b review-s\n", ""},
		{"a builder's name", "w:r s\n", ""},
		{"retired", "w:r review-s-done2\n", ""},
		{"two names", "w:r review-s\nw:r review-t\n", ""},
		{"three words", "w:r review-s extra\n", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := redScanTestCall(t)
			redScanTestWrite(t, c.frame.project+"/.swarm/state/tab", tc.records)
			redScanTestWrite(t, c.frame.project+"/.swarm/state/old.tmp", "w:r review-x\n")
			if got := redScanPaneName(c, "w:r"); got != tc.want {
				t.Errorf("redScanPaneName = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestRedScanRoleIsTheNewestLine pins the role review_pane reads: the newest agents.tsv line for the name.
func TestRedScanRoleIsTheNewestLine(t *testing.T) {
	c := redScanTestCall(t)
	log := "2026-10-18\treview\treview-s\tclaude\n2026-10-19\tbuild\treview-s\tclaude\n2026-10-19\treview\tother\tclaude\n"
	redScanTestWrite(t, c.frame.agentsLog, log)
	if got := redScanRole(c, "review-s"); got != "build" {
		t.Errorf("redScanRole(review-s) = %q, want build", got)
	}
	if got := redScanRole(c, "none"); got != "" {
		t.Errorf("redScanRole(none) = %q, want none", got)
	}
}

// TestRedScanInPaneIsPythonsAny pins review_pane's any() over herdr's list, including where the Python
// raised and so printed no True.
func TestRedScanInPaneIsPythonsAny(t *testing.T) {
	for list, want := range map[string]bool{
		`{"result":{"agents":[{"name":"x","pane_id":"w:b"},{"name":"review-s","pane_id":"w:r"}]}}`: true,
		`{"result":{"agents":[{"name":"review-s","pane_id":"w:b"}]}}`:                              false,
		`{"result":{"agents":[1,{"name":"review-s","pane_id":"w:r"}]}}`:                            false,
		`not json`: false,
	} {
		if got := redScanInPane([]byte(list), "w:r", "review-s"); got != want {
			t.Errorf("redScanInPane(%s) = %v, want %v", list, got, want)
		}
	}
}

// TestRedScanKeptIsTheLastGoodLine pins repo_name get and put: the last owner/name kept for the origin,
// and a put only of a good pair into an existing .swarm.
func TestRedScanKeptIsTheLastGoodLine(t *testing.T) {
	c := redScanTestCall(t)
	names := c.frame.project + redScanRepoNames
	redScanTestWrite(t, names, "u o/a\nu o/b\nu bad\nv o/c x\n")
	for origin, want := range map[string]string{"u": "o/b", "v": "", "": ""} {
		if got := redScanKept(c, origin); got != want {
			t.Errorf("redScanKept(%q) = %q, want %q", origin, got, want)
		}
	}
	redScanKeep(c, "w", "o/d")
	redScanKeep(c, "w x", "o/e")
	redScanKeep(c, "y", "no-slash")
	data, err := os.ReadFile(names)
	if want := "u o/a\nu o/b\nu bad\nv o/c x\nw o/d\n"; err != nil || string(data) != want {
		t.Errorf("repo-names = %q (%v), want %q", data, err, want)
	}
}

// redScanTestWrite writes body to path, failing the test on an error.
func redScanTestWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
