package conduct

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// envKinds is bin/lib/build.sh's AGENT_KINDS, as the frame hands it.
var envKinds = []string{"code", "docs", "chore"}

// envSet is the session's environment: every FX_ name the board's stories give but FX_UNSET.
var envSet = []string{"FX_A=1", "FX_B=1", "FX_C=1", "FX_D=1", "FX_E=1", "FX_F=1", "FX_G=1", "FX_H=1", "FX_I=1", "FX_J=1",
	"FX_K=1", "FX_R=1"}

// envBoard is a project whose board's stories (each its front-matter lines) are, in board order:
// a done story and a lead one of epic e; one in review; a ready one with no kind; one of an unknown
// kind; one whose board state says done while its file says ready, and one whose state says review
// while its file says done; a blocked docs story with two names; one of epic other; a backlog chore;
// one whose epic, status and kind are past its front matter, where fm still reads them; a ready one with
// no env:, whose empty names bash still joined after a space; a backlog lead story; and epic r's three,
// the second naming FX_UNSET and the third a bad name. README.md, which names FX_R, is no story.
func envBoard(t *testing.T) frontmatter.Reader {
	t.Helper()
	root := t.TempDir()
	r := frontmatter.Reader{Store: store.Files{}, Board: root + "/docs", ProjectDir: root}
	items := []struct{ slug, text, state string }{
		{"a-done", envItem("status: done", "kind: code", "epic: e", "env: [FX_A]"), ""},
		{"b-lead", envItem("status: ready", "kind: lead", "epic: e", "env: [FX_B]"), ""},
		{"c-review", envItem("status: review", "kind: code", "epic: e", "env: [FX_C]"), ""},
		{"d-nokind", envItem("status: ready", "epic: e", "env: [FX_D]"), ""},
		{"e-odd", envItem("status: ready", "kind: design", "epic: e", "env: [FX_E]"), ""},
		{"f-statedone", envItem("status: ready", "kind: code", "epic: e", "env: [FX_F]"), "status: done\nstatus@base: ready\n"},
		{"g-statereview", envItem("status: done", "kind: code", "epic: e", "env: [FX_G]"), "status: review\nstatus@base: done\n"},
		{"h-blocked", envItem("status: blocked", "kind: docs", "epic: e", "env: [FX_H, FX_A]"), ""},
		{"i-other", envItem("status: ready", "kind: code", "epic: other", "env: [FX_I]"), ""},
		{"j-backlog", envItem("status: ready", "kind: chore", "env: [FX_J]"), ""},
		{"k-body", "---\nenv: [FX_K]\n---\n\n# k\nepic: e\nstatus: ready\nkind: code\n", ""},
		{"l-plain", envItem("status: ready", "kind: code", "epic: e"), ""},
		{"m-backlog-lead", envItem("status: ready", "kind: lead", "env: [FX_B]"), ""},
		{"README", envItem("status: ready", "kind: code", "epic: e", "env: [FX_R]"), ""},
		{"r1-ok", envItem("status: ready", "kind: code", "epic: r", "env: [FX_C]"), ""},
		{"r2-unset", envItem("status: ready", "kind: code", "epic: r", "env: [FX_UNSET]"), ""},
		{"r3-bad", envItem("status: ready", "kind: code", "epic: r", "env: [bad-name]"), ""},
	}
	for _, it := range items {
		envWrite(t, filepath.Join(root, "docs/stories", it.slug+".md"), it.text)
		if it.state != "" {
			envWrite(t, filepath.Join(root, ".swarm/board-state/stories", it.slug), it.state)
		}
	}
	return r
}

// envItem is a story file: its front matter holds lines, then a title.
func envItem(lines ...string) string {
	return "---\n" + strings.Join(lines, "\n") + "\n---\n\n# t\n"
}

func envWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// envCheck is story_env as cmd/swarm's storyEnvNames reads it, short of its block-list scan: the
// story's env: through get_fm, checked by agentenv's StoryEnv over envSet.
func envCheck(t *testing.T, r frontmatter.Reader) func(string) (string, error) {
	t.Helper()
	l, err := agentenv.Load()
	if err != nil {
		t.Fatal(err)
	}
	return func(story string) (string, error) {
		value, _, err := r.GetFM(story, "env")
		if err != nil {
			t.Fatalf("get_fm %s env: %v", story, err)
		}
		epic, _, _ := r.FM(story, envEpic)
		return l.StoryEnv(agentenv.Story{File: story, Value: strings.TrimRight(string(value), "\n"),
			Epic: strings.TrimRight(string(epic), "\n"), Env: envSet})
	}
}

// TestEpicEnv: the names, or the refusal, for each epic of envBoard. Each want is what
// bin/lib/build.sh's epic_env printed on the same board (bash 3.2, macOS, 2026-12-22): epic e
// counts its review story, its story with no kind, the one whose state says review, its blocked story
// and the one read past its front matter, in board order, with l-plain's empty names after a space; it
// leaves out the done, lead and unknown-kind stories, the one whose state says done, other's story and
// README.md. The backlog counts its chore and not its lead story.
func TestEpicEnv(t *testing.T) {
	rows := []struct{ name, epic, want, refused string }{
		{name: "epic e", epic: "e", want: "FX_C FX_D FX_G FX_H FX_A FX_K "},
		{name: "the backlog", epic: "", want: "FX_J"},
		{name: "another epic", epic: "other", want: "FX_I"},
		{name: "an epic with no stories", epic: "none", want: ""},
		{name: "the first refusal of epic r", epic: "r", refused: "/docs/stories/r2-unset.md: env: FX_UNSET is not set here, " +
			"so its builder would start without it. Export it in the session that runs swarm.sh, then try again. A conductor " +
			"has only the names its stories had when it started: if one runs this, the lead restarts it with " +
			"`swarm.sh conduct r` so it picks the name up"},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			r := envBoard(t)
			got, err := EpicEnv(r, envKinds, row.epic, envCheck(t, r))
			refused, msg := "", ""
			if row.refused != "" {
				refused = r.ProjectDir + row.refused
			}
			if err != nil {
				msg = err.Error()
			}
			if got != row.want || msg != refused {
				t.Errorf("EpicEnv(%q) = %q, error %q; want %q, error %q", row.epic, got, msg, row.want, refused)
			}
		})
	}
}

// TestEpicEnvReadFails: a story of the epic whose board state cannot be read fails EpicEnv with the
// read's error, which names the state file, and no story past it is checked; a story of another epic
// is not read past its epic:, so its unreadable state stops nothing.
func TestEpicEnvReadFails(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file with mode 000")
	}
	r := envBoard(t)
	state := r.ProjectDir + "/.swarm/board-state/stories/f-statedone"
	if err := os.Chmod(state, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(state, 0o644) })
	var checked []string
	_, err := EpicEnv(r, envKinds, "e", func(story string) (string, error) {
		checked = append(checked, filepath.Base(story))
		return "", nil
	})
	if err == nil || !strings.Contains(err.Error(), "board state: cannot read "+state) {
		t.Errorf("EpicEnv(e) with %s unreadable: error %v; want one naming it", state, err)
	}
	if want := []string{"c-review.md", "d-nokind.md"}; !slices.Equal(checked, want) {
		t.Errorf("EpicEnv(e) checked %q; want %q, none past the failed read", checked, want)
	}
	if got, err := EpicEnv(r, envKinds, "other", envCheck(t, r)); err != nil || got != "FX_I" {
		t.Errorf("EpicEnv(other) = %q, %v; want \"FX_I\", nil", got, err)
	}
}
