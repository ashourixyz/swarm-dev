package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/drive"
	"github.com/redscaresu/swarm-dev/internal/sessions"
)

// tidyState writes a tab record folder with one file per tab, each holding its lines, and returns it.
func tidyState(t *testing.T, tabs map[string]string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "state")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, body := range tabs {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// tidyLists is herdr's agent list holding agents, and its pane list holding a pane for each id.
func tidyLists(agents string, ids ...string) (string, string) {
	ps := make([]string, len(ids))
	for i, id := range ids {
		ps[i] = `{"pane_id":"` + id + `"}`
	}
	return `{"result":{"agents":[` + agents + `]}}`, `{"result":{"panes":[` + strings.Join(ps, ",") + `]}}`
}

// tidyRun runs tidyPanes over environ's frame, with own as the project's panes, herdr's two lists and the
// pane tidy runs in, as tidy.go runs it. It gives the panes it picked, one per line as tabbed fields, a
// pane it keeps with keep last, and its error.
func tidyRun(environ []string, own, state, agents, panes, me string) (string, error) {
	st, f := store.Files{}, readFrame(environ)
	ids, _ := ownPanes(envOf(map[string]string{envOwn: own}))
	picked, err := tidyPanes(st, tidyInput{State: state, Agents: agents, Panes: panes, Me: me, Own: ids,
		Origin: &tidyOrigin{repo: git.Repo{}, store: st, project: f.project, board: f.board, bases: f.setting(tidyBasesKey),
			sess: sessions.Sessions{Store: st, Projects: f.claudeProjects}, agentsLog: f.agentsLog, runner: herdr.Runner{}}})
	var b strings.Builder
	for _, p := range picked {
		b.WriteString(p.Pane + "\t" + p.Name + "\t" + p.Reason + "\t" + p.Tab)
		if p.Keep {
			b.WriteString("\tkeep")
		}
		b.WriteString("\n")
	}
	return b.String(), err
}

// The panes tidy lists, and the ones it must never list. If the -done check moved before herdr's
// working or blocked, w:4 or w:5 would be listed. If herdr's done read as retired, w:7 would be. If
// the pane list or own_panes stopped bounding the list, w:8 or w:9 would be, and if the pane tidy
// runs in were not kept, w:1 would be. If herdr's empty name stopped falling back to the record's,
// w:6's row would name no one. Any of these turns the output red.
func TestTidyPanesLists(t *testing.T) {
	state := tidyState(t, map[string]string{
		"ta":      "w:1 lead\nw:2 tb\nw:3 tc\nw:4 td\n",
		"tb":      "w:5 te\nw:6 tf-done\nw:7 tg\nw:8 th\nw:2 again\n",
		".hidden": "w:10 x\n",
		"tc.tmp":  "w:11 x\n",
	})
	agents, panes := tidyLists(`{"pane_id":"w:3","name":"tc-done","agent_status":"idle"},`+
		`{"pane_id":"w:4","name":"td-done","agent_status":"working"},`+
		`{"pane_id":"w:5","name":"te-done2","agent_status":"blocked"},`+
		`{"pane_id":"w:6","name":"","agent_status":"idle"},`+
		`{"pane_id":"w:7","name":"tg","agent_status":"done"},`+
		`{"pane_id":"w:12","name":"tz-done","agent_status":"idle"}`,
		"w:1", "w:2", "w:3", "w:4", "w:5", "w:6", "w:7", "w:9", "w:10", "w:11", "w:12")
	got, err := tidyRun(handoff(), "w:1 w:2 w:3 w:4 w:5 w:6 w:7 w:8 w:9 w:10 w:11", state, agents, panes, "w:1")
	want := "w:2\ttb\tempty: no agent started\tta\n" +
		"w:3\ttc-done\tretired\tta\n" +
		"w:6\ttf-done\tretired\ttb\n"
	if err != nil || got != want {
		t.Errorf("tidyPanes picked %q, %v; want %q", got, err, want)
	}
}

// Lists tidy_panes.py raised on, so tidy closes nothing and dies. If a bad list read as an empty one,
// or as no agents, the run would list w:2 or nothing, and a row goes red. The lists it
// read as no entries (an empty object or string under result) list w:2 as empty.
func TestTidyPanesBadLists(t *testing.T) {
	state := tidyState(t, map[string]string{"ta": "w:2 tb\n"})
	_, livePanes := tidyLists("", "w:2")
	goodAgents, _ := tidyLists("")
	for _, c := range []struct {
		name, agents, panes, why string
	}{
		{"agents not JSON", "herdr: no server", livePanes, "herdr's agent list: "},
		{"agents with no result.agents", `{"result":{}}`, livePanes, "herdr's agent list has no result.agents"},
		{"agents a list at the top", `[]`, livePanes, "herdr's agent list has no result.agents"},
		{"agents null", `{"result":{"agents":null}}`, livePanes, "herdr's agent list has no list under result.agents"},
		{"agents an object with keys", `{"result":{"agents":{"a":1}}}`, livePanes, "herdr's agent list has no list under result.agents"},
		{"agents a string", `{"result":{"agents":"x"}}`, livePanes, "herdr's agent list has no list under result.agents"},
		{"an agent that is no object", `{"result":{"agents":["w:2"]}}`, livePanes, "herdr's agent list holds an agent that is no object"},
		{"an agent's pane_id a list", `{"result":{"agents":[{"pane_id":[]}]}}`, livePanes, "herdr's agent list holds a pane_id that is a list or an object"},
		{"panes not JSON", goodAgents, "", "herdr's pane list: "},
		{"panes null", goodAgents, `{"result":{"panes":null}}`, "herdr's pane list has no list under result.panes"},
		{"a pane with no pane_id", goodAgents, `{"result":{"panes":[{}]}}`, "herdr's pane list holds a pane with no pane_id"},
		{"a pane that is no object", goodAgents, `{"result":{"panes":["w:2"]}}`, "herdr's pane list holds a pane that is no object"},
		{"a pane_id an object", goodAgents, `{"result":{"panes":[{"pane_id":{}}]}}`, "herdr's pane list holds a pane_id that is a list or an object"},
	} {
		got, err := tidyRun(handoff(), "w:2", state, c.agents, c.panes, "w:1")
		if err == nil || got != "" || !strings.HasPrefix(err.Error(), c.why) || strings.Contains(err.Error(), "\n") {
			t.Errorf("%s: picked %q, %v; want nothing and one line starting %q", c.name, got, err, c.why)
		}
	}
	for _, empty := range []string{`{}`, `""`} {
		agents := `{"result":{"agents":` + empty + `}}`
		panes := `{"result":{"panes":[{"pane_id":"w:2"},{"pane_id":7},{"pane_id":null}]}}`
		got, err := tidyRun(handoff(), "w:2", state, agents, panes, "w:1")
		if want := "w:2\ttb\tempty: no agent started\tta\n"; err != nil || got != want {
			t.Errorf("agents %s: picked %q, %v; want %q", empty, got, err, want)
		}
	}
}

// An agent's name and status as tidy_panes.py read them: a falsy name falls back to the record's, and
// a truthy name that is no string fails, unless herdr has the agent working or blocked, where the
// Python returned before it read the name. A status that is a list or an object that is not empty
// fails, unless the name is retired. If the fallback or either failure went, a row goes red, and
// if a number or an empty list failed too, so does its row.
func TestTidyPanesAgentName(t *testing.T) {
	state := tidyState(t, map[string]string{"ta": "w:2 tb-done\n"})
	for _, c := range []struct {
		name, status string
		fails        bool
		want         string
	}{
		{"null", `"idle"`, false, "w:2\ttb-done\tretired\tta\n"},
		{"0", `"idle"`, false, "w:2\ttb-done\tretired\tta\n"},
		{"false", `"idle"`, false, "w:2\ttb-done\tretired\tta\n"},
		{"[]", `"idle"`, false, "w:2\ttb-done\tretired\tta\n"},
		{"5", `"idle"`, true, ""},
		{"true", `"idle"`, true, ""},
		{`["x"]`, `"idle"`, true, ""},
		{"5", `"working"`, false, ""},
		{"5", `"blocked"`, false, ""},
		// The status as tidy_panes.py's dict lookup took it: a list or an object that is not empty
		// raised, unless the name read retired first; a number, true or an empty list did not.
		{`"tb"`, `{"state":"idle"}`, true, ""},
		{`"tb"`, `["idle"]`, true, ""},
		{`"tb-done"`, `{"state":"idle"}`, false, "w:2\ttb-done\tretired\tta\n"},
		{`"tb"`, `7`, false, ""},
		{`"tb"`, `true`, false, ""},
		{`"tb"`, `[]`, false, ""},
	} {
		agents, panes := tidyLists(`{"pane_id":"w:2","name":`+c.name+`,"agent_status":`+c.status+`}`, "w:2")
		got, err := tidyRun(handoff(), "w:2", state, agents, panes, "")
		if (err != nil) != c.fails || got != c.want {
			t.Errorf("name %s, status %s: picked %q, %v; want %q, failing %v", c.name, c.status, got, err, c.want, c.fails)
		}
	}
}

// tidyWorld is a project at <root>/proj whose origin board, as the clone last fetched it, holds story
// on-board alone; agents.tsv and the session logs under <root>/claude/projects; and the frame
// bin/swarm.sh hands over for it. git reads no config of the user's.
type tidyWorld struct {
	root, proj, projects, agentsLog string
	frame                           []string
}

func tidyBoardWorld(t *testing.T) tidyWorld {
	t.Helper()
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t",
	} {
		t.Setenv(k, v)
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w := tidyWorld{root: root, proj: filepath.Join(root, "proj"), projects: filepath.Join(root, "claude", "projects")}
	w.agentsLog = filepath.Join(w.proj, ".swarm", "agents.tsv")
	for _, d := range []string{filepath.Join(w.proj, "docs", "stories"), filepath.Join(w.projects, "p"), filepath.Dir(w.agentsLog)} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(w.proj, "docs", "stories", "on-board.md"), []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	baseGit(t, w.proj, "init", "-q", "-b", "main")
	baseGit(t, w.proj, "add", "docs")
	baseGit(t, w.proj, "commit", "-q", "-m", "board")
	baseGit(t, w.proj, "update-ref", "refs/remotes/origin/main", "HEAD")
	baseGit(t, w.proj, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	for _, kv := range handoff() {
		switch k, _, _ := strings.Cut(kv, "="); k {
		case "SWARMDEV_PROJECT":
			kv = k + "=" + w.proj
		case "SWARMDEV_BOARD", "SWARMDEV_CFG_board_dir":
			kv = k + "=" + filepath.Join(w.proj, "docs")
		case "SWARMDEV_CLAUDE_PROJECTS":
			kv = k + "=" + w.projects
		case "SWARMDEV_AGENTS_LOG":
			kv = k + "=" + w.agentsLog
		}
		w.frame = append(w.frame, kv)
	}
	return w
}

// tidySessionLog writes session sid's log: a background Bash task running command, its launch naming
// out as its output file ("" for none), then the turn's end.
func (w tidyWorld) tidySessionLog(t *testing.T, sid, command, out string) {
	t.Helper()
	text := "Command running in background with ID: b-" + sid
	if out != "" {
		text += ". Output is being written to: " + out + ". You will be notified when it completes"
	}
	lines := `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"u-` + sid + `","name":"Bash","input":{"command":"` +
		command + `","run_in_background":true}}]}}` + "\n" +
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"u-` + sid + `","content":"` + text +
		`"}]},"toolUseResult":{"backgroundTaskId":"b-` + sid + `"}}` + "\n" +
		`{"type":"assistant","message":{"content":[{"type":"text","text":"waiting"}],"stop_reason":"end_turn"}}` + "\n"
	if err := os.WriteFile(filepath.Join(w.projects, "p", sid+".jsonl"), []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A done or idle agent whose story left the board closes only while its session log shows its turn
// ended with only swarm.sh waits live. w:2 has only a watch live, and closes. w:3's live merge, w:4's
// live make test and w:5's missing log each keep the pane, named. w:6's story is on the board, so it
// is not listed. w:7's agents.tsv session runs a merge, but herdr names another session for its pane,
// which has only a watch: it closes. w:8's merge writes to a file no process holds, which the real
// runner reads as ended: it closes. If the guard went, w:3, w:4 and w:5 would close; if a missing log
// read as between turns, w:5 would; if herdr's session stopped winning over agents.tsv's, w:7 would be
// kept; if tidyPanes used no working runner, w:8 would be kept. Each turns the output red.
func TestTidyPanesLiveTasks(t *testing.T) {
	w := tidyBoardWorld(t)
	ended := filepath.Join(w.root, "tasks", "b-s8.output")
	if err := os.MkdirAll(filepath.Dir(ended), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ended, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	merge := "swarm.sh merge https://github.com/o/r/pull/1"
	w.tidySessionLog(t, "s2", "swarm.sh watch --epic e", "")
	w.tidySessionLog(t, "s3", merge, "")
	w.tidySessionLog(t, "s4", "make test", "")
	w.tidySessionLog(t, "s6", merge, "")
	w.tidySessionLog(t, "s7", merge, "")
	w.tidySessionLog(t, "s7h", "swarm.sh wait-pr --head abc https://github.com/o/r/pull/1", "")
	w.tidySessionLog(t, "s8", merge, ended)
	var tsv strings.Builder
	for _, a := range [][2]string{{"watcher", "s2"}, {"review-merger", "s3"}, {"tester", "s4"}, {"nolog", "s5"},
		{"on-board", "s6"}, {"review-switched", "s7"}, {"review-ended", "s8"}} {
		tsv.WriteString("2026-12-14\tcode\t" + a[0] + "\tclaude\topus\thigh\t" + a[1] + "\n")
	}
	if err := os.WriteFile(w.agentsLog, []byte(tsv.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	state := tidyState(t, map[string]string{"epic-a": "w:2 watcher\nw:3 review-merger\nw:4 tester\nw:5 nolog\n" +
		"w:6 on-board\nw:7 review-switched\nw:8 review-ended\n"})
	wt := filepath.Join(w.root, "proj-wt") + "/"
	agent := func(pane, name, status, slug, session string) string {
		s := `{"pane_id":"` + pane + `","name":"` + name + `","agent_status":"` + status + `","cwd":"` + wt + slug + `"`
		if session != "" {
			s += `,"agent_session":{"value":"` + session + `"}`
		}
		return s + "}"
	}
	agents, panes := tidyLists(strings.Join([]string{
		agent("w:2", "watcher", "done", "watcher", ""), agent("w:3", "review-merger", "idle", "merger", ""),
		agent("w:4", "tester", "done", "tester", ""), agent("w:5", "nolog", "done", "nolog", ""),
		agent("w:6", "on-board", "done", "on-board", ""), agent("w:7", "review-switched", "idle", "switched", "s7h"),
		agent("w:8", "review-ended", "done", "ended", ""),
	}, ","), "w:2", "w:3", "w:4", "w:5", "w:6", "w:7", "w:8")
	got, err := tidyRun(w.frame, "w:2 w:3 w:4 w:5 w:6 w:7 w:8", state, agents, panes, "w:1")
	left := "done; its story left the board"
	want := "w:2\twatcher\t" + left + "\tepic-a\n" +
		"w:3\treview-merger\t" + left + ", but a background swarm.sh merge of its still runs\tepic-a\tkeep\n" +
		"w:4\ttester\t" + left + ", but a background task of its that is no swarm.sh wait still runs\tepic-a\tkeep\n" +
		"w:5\tnolog\t" + left + ", but no session log of its could be read, so whether a background task of its still runs is unknown\tepic-a\tkeep\n" +
		"w:7\treview-switched\t" + left + "\tepic-a\n" +
		"w:8\treview-ended\t" + left + "\tepic-a\n"
	if err != nil || got != want {
		t.Errorf("tidyPanes picked\n%s\n%v; want\n%s", got, err, want)
	}
}

// Two done builders whose story left the board, each between turns in a clean worktree with a commit of
// its own: w:2's is not on origin, so its pane is kept, and w:3's is on origin's story/pushed, so its
// pane closes. If tidy stopped asking what a worktree holds, w:2 would close with its commit unpushed.
func TestTidyPanesKeepsUnpushedWork(t *testing.T) {
	w := tidyBoardWorld(t)
	var agents []string
	for pane, slug := range map[string]string{"w:2": "unpushed", "w:3": "pushed"} {
		wt := filepath.Join(w.root, "proj-wt", slug)
		baseGit(t, w.proj, "worktree", "add", "-q", "-b", "story/"+slug, wt)
		baseGit(t, wt, "commit", "-q", "--allow-empty", "-m", slug)
		w.tidySessionLog(t, slug, "swarm.sh watch --epic e", "")
		agents = append(agents, `{"pane_id":"`+pane+`","agent_status":"done","cwd":"`+wt+`","agent_session":{"value":"`+slug+`"}}`)
	}
	baseGit(t, w.proj, "update-ref", "refs/remotes/origin/story/pushed", "story/pushed")
	state := tidyState(t, map[string]string{"epic-a": "w:2 unpushed\nw:3 pushed\n"})
	list, panes := tidyLists(strings.Join(agents, ","), "w:2", "w:3")
	got, err := tidyRun(w.frame, "w:2 w:3", state, list, panes, "w:1")
	want := "w:2\tunpushed\tdone; its story left the board, but its worktree has commits not on origin\tepic-a\tkeep\n" +
		"w:3\tpushed\tdone; its story left the board\tepic-a\n"
	if err != nil || got != want {
		t.Errorf("tidyPanes picked\n%s\n%v; want\n%s", got, err, want)
	}
}

// Three done conductors, each between turns: w:2's epic is on origin's board and w:3 is the backlog's,
// which has no epic, so tidy lists neither. w:4's epic is not on it, so its pane closes. If tidy read no
// epic off the board, w:2 would be listed; if it took the backlog's tab for an epic's, w:3 would be.
func TestTidyPanesLeavesALiveEpicsConductor(t *testing.T) {
	w := tidyBoardWorld(t)
	guardWrite(t, filepath.Join(w.proj, "docs", "epics", "live-epic.md"), "x\n")
	baseGit(t, w.proj, "add", "docs")
	baseGit(t, w.proj, "commit", "-q", "-m", "epic")
	baseGit(t, w.proj, "update-ref", "refs/remotes/origin/main", "HEAD")
	var agents []string
	for _, pane := range []string{"w:2", "w:3", "w:4"} {
		sid := "s" + strings.TrimPrefix(pane, "w:")
		w.tidySessionLog(t, sid, "swarm.sh watch --epic e", "")
		agents = append(agents, `{"pane_id":"`+pane+`","agent_status":"done","cwd":"`+w.proj+`","agent_session":{"value":"`+sid+`"}}`)
	}
	state := tidyState(t, map[string]string{"live-epic": "w:2 conductor\n",
		drive.BacklogConductor(w.proj): "w:3 conductor\n", "old-epic": "w:4 conductor\n"})
	list, panes := tidyLists(strings.Join(agents, ","), "w:2", "w:3", "w:4")
	got, err := tidyRun(w.frame, "w:2 w:3 w:4", state, list, panes, "w:1")
	if want := "w:4\tconductor\tdone; its epic left the board\told-epic\n"; err != nil || got != want {
		t.Errorf("tidyPanes picked\n%s\n%v; want\n%s", got, err, want)
	}
}
