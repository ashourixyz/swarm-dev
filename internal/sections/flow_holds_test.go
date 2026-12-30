package sections

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The section's two headers.
const (
	flowHoldsRowHead   = "story\tepic\treason\theld_min"
	flowHoldsClassHead = "class\theld_min"
)

// flowHoldsStoryText is a ready story of epic.
func flowHoldsStoryText(epic string) string {
	return "---\nkind: code\nstatus: ready\nepic: " + epic + "\n---\n"
}

// Each case is an events.tsv over a board whose stories s-a to s-c are in epic e1 and s-e in e2, and the
// section's whole text. A hold that runs from its second line or to a failed start or a reset, shows a
// later reason, or falls in the wrong class, epic or window turns its case red. No case reads git: its
// Repo is nil, and each story file is there.
func TestFlowHolds(t *testing.T) {
	board := fstest.MapFS{}
	for slug, epic := range map[string]string{"s-a": "e1", "s-b": "e1", "s-c": "e1", "s-e": "e2"} {
		board["p/docs/stories/"+slug+".md"] = &fstest.MapFile{Data: []byte(flowHoldsStoryText(epic))}
	}
	at := func(clock, rest string) string { return "2026-10-01T" + clock + ":00Z " + rest }
	two := []string{at("10:00", "hold s-a ok (the lead asked)"), at("10:20", "story s-a ok"), at("11:00", "hold s-e ok (the lead asked)"), at("11:05", "story s-e ok")}
	for _, c := range []struct {
		name, since, epic string
		events            []string
		want              []string
	}{
		{"to the next ok build start", "", "", []string{
			at("10:00", "hold s-a ok (the lead asked)"), at("10:40", "story s-a failed (exit 1)"), at("10:50", "story s-a ok"), at("11:30", "story s-a ok"),
		}, []string{flowHoldsRowHead, "s-a\te1\tthe lead asked\t50", "", flowHoldsClassHead, "clash\t0", "other\t50"}},
		{"a repeat is the same hold, with the first reason", "", "", []string{
			at("10:10", "hold s-c ok (waits on PR #12)"), at("10:20", "hold s-c ok (the lead asked)"), at("11:00", "story s-c ok"),
		}, []string{flowHoldsRowHead, "s-c\te1\twaits on PR #12\t50", "", flowHoldsClassHead, "clash\t50", "other\t0"}},
		{"open and dropped", "", "", []string{
			at("10:30", "hold s-a ok (waits on #13)"), at("14:00", "hold s-b ok (the lead asked)"), at("14:10", "drop s-b ok (no longer needed)"),
		}, []string{flowHoldsRowHead, "s-a\te1\twaits on #13\topen", "s-b\te1\tthe lead asked\tdropped", "", flowHoldsClassHead, "clash\t0", "other\t0"}},
		{"a reset ends no hold", "", "", []string{
			at("15:00", "hold s-a ok (the lead asked)"), at("15:10", "reset s-a ok (attempts cleared)"), at("15:30", "story s-a ok"),
		}, []string{flowHoldsRowHead, "s-a\te1\tthe lead asked\t30", "", flowHoldsClassHead, "clash\t0", "other\t30"}},
		{"a clash names a PR or a story that had started", "", "", []string{
			at("09:00", "story s-b ok"),
			at("10:00", "hold s-a ok (clashes with s-b on flow.sh:holds)"), at("10:03", "story s-a ok"),
			at("11:00", "hold s-c ok (waits on PR #12)"), at("11:04", "story s-c ok"),
		}, []string{flowHoldsRowHead, "s-a\te1\tclashes with s-b on flow.sh:holds\t3", "s-c\te1\twaits on PR #12\t4", "", flowHoldsClassHead, "clash\t7", "other\t0"}},
		{"other for a word that is a slug and a story started later", "", "", []string{
			at("08:00", "story merge ok"),
			at("12:10", "hold s-a ok (waits for the merge)"), at("12:20", "story s-a ok"),
			at("12:30", "hold s-c ok (shares a file with s-late)"), at("12:35", "story s-late ok"), at("12:40", "story s-c ok"),
		}, []string{flowHoldsRowHead, "s-a\te1\twaits for the merge\t10", "s-c\te1\tshares a file with s-late\t10", "", flowHoldsClassHead, "clash\t0", "other\t20"}},
		{"other for not held, a give-up and closed this wave, though they name a PR", "", "", []string{
			at("13:00", "hold s-a ok (not held: a PR merged or merging, #20)"), at("13:10", "story s-a ok"),
			at("13:20", "hold s-b ok (the give-up rule: PR #21 failed twice)"), at("13:30", "story s-b ok"),
			at("13:40", "hold s-c ok (closed this wave after s-b's PR #22)"), at("13:50", "story s-c ok"),
		}, []string{flowHoldsRowHead, "s-a\te1\tnot held: a PR merged or merging, #20\t10", "s-b\te1\tthe give-up rule: PR #21 failed twice\t10",
			"s-c\te1\tclosed this wave after s-b's PR #22\t10", "", flowHoldsClassHead, "clash\t0", "other\t30"}},
		{"one epic's holds", "", "e1", two, []string{flowHoldsRowHead, "s-a\te1\tthe lead asked\t20", "", flowHoldsClassHead, "clash\t0", "other\t20"}},
		{"an empty window", "2026-10-02", "", two, []string{"no hold in the window"}},
		{"an epic with no hold", "", "e9", two, []string{"no hold of epic e9 in the window"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			fsys := fstest.MapFS{"p/.swarm/events.tsv": &fstest.MapFile{Data: []byte(flowEventsLog(c.events...))}}
			for name, f := range board {
				fsys[name] = f
			}
			in := Input{Store: eventsStore{fsys: fsys}, Getenv: flowHoldsEnv("/p/docs")}
			flowEventsCheck(t, flowEventsStdout(t, flowHolds, flowEventsRun{since: c.since, epic: c.epic}, in, "/p"), c.want...)
		})
	}
}

// flowHoldsEnv is the section's environment with its board at board.
func flowHoldsEnv(board string) func(string) string {
	return func(key string) string {
		if key == flowHoldsEnvBoard {
			return board
		}
		return ""
	}
}

// flowHoldsRepo is a git repo with a board under docs/.
type flowHoldsRepo struct {
	t   *testing.T
	dir string
}

// git runs git in the repo as if at clock on 2026-10-01, with a fixed author and no signing.
func (r flowHoldsRepo) git(clock string, args ...string) {
	r.t.Helper()
	at := "2026-10-01T" + clock + ":00Z"
	got, err := git.Repo{}.Run(iface.GitCall{Dir: r.dir, Bound: 30 * time.Second, Env: []string{"GIT_AUTHOR_DATE=" + at, "GIT_COMMITTER_DATE=" + at},
		Args: append([]string{"-c", "user.name=t", "-c", "user.email=t@t.invalid", "-c", "commit.gpgsign=false"}, args...)})
	if err != nil || got.Code != 0 || got.TimedOut {
		r.t.Fatalf("git %q: %v %+v", args, err, got)
	}
}

// A hold of a story whose file a board commit deleted is removed when that commit reached main after the
// hold, and its epic is the one the file had. s-g's file is deleted on main; s-p's on a branch before the
// hold, merged after it; s-q's by a commit git reads as a rename. s-x never had a file, so it is open
// with epic -. A section that stops reading the deletions, dates one by its own commit in place of its
// merge, or misses a rename or the file's old epic turns this red.
func TestFlowHoldsRemoved(t *testing.T) {
	r := flowHoldsRepo{t, t.TempDir()}
	stories := filepath.Join(r.dir, "docs", "stories")
	for _, d := range []string{stories, filepath.Join(r.dir, ".swarm")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{filepath.Join(r.dir, ".swarm", "events.tsv"): flowEventsLog(
		"2026-10-01T14:20:00Z hold s-g ok (the lead asked)", "2026-10-01T14:40:00Z hold s-p ok (the lead asked)",
		"2026-10-01T14:45:00Z hold s-q ok (the lead asked)", "2026-10-01T14:46:00Z hold s-x ok (the lead asked)")}
	for _, slug := range []string{"s-g", "s-p", "s-q"} {
		files[filepath.Join(stories, slug+".md")] = flowHoldsStoryText("e1")
	}
	for path, text := range files {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r.git("00:00", "init", "-q", "-b", "main")
	r.git("00:00", "add", "docs")
	r.git("00:00", "commit", "-qm", "board")
	r.git("14:30", "rm", "-q", "docs/stories/s-g.md")
	r.git("14:30", "commit", "-qm", "drop s-g")
	r.git("14:30", "switch", "-qc", "side")
	r.git("14:30", "rm", "-q", "docs/stories/s-p.md")
	r.git("14:30", "commit", "-qm", "drop s-p")
	r.git("14:50", "switch", "-q", "main")
	r.git("14:50", "merge", "-q", "--no-ff", "-m", "merge side", "side")
	r.git("14:55", "mv", "docs/stories/s-q.md", "docs/stories/s-q2.md")
	r.git("14:55", "commit", "-qm", "re-split s-q")

	in := Input{Store: store.Files{}, Repo: git.Repo{}, Getenv: flowHoldsEnv(filepath.Join(r.dir, "docs"))}
	removed := []string{flowHoldsRowHead, "s-g\te1\tthe lead asked\tremoved", "s-p\te1\tthe lead asked\tremoved", "s-q\te1\tthe lead asked\tremoved"}
	totals := []string{"", flowHoldsClassHead, "clash\t0", "other\t0"}
	open := append(removed[:len(removed):len(removed)], "s-x\t-\tthe lead asked\topen")
	flowEventsCheck(t, flowEventsStdout(t, flowHolds, flowEventsRun{}, in, r.dir), append(open, totals...)...)
	flowEventsCheck(t, flowEventsStdout(t, flowHolds, flowEventsRun{epic: "e1"}, in, r.dir), append(removed, totals...)...)
}
