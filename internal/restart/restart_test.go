package restart

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/hold"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// restartTestData holds the cases of record.sh, the rows bash gave for them, and the AGENT_KINDS
// it ran with.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/restart/testdata/restart/record.sh
const restartTestData = "testdata/restart/"

// restartTestHerdrWait is HERDR_LIST_WAIT (bin/lib/merge.sh), which record.sh ran with.
const restartTestHerdrWait = 30

// restartTestHoldExit is the exit record.sh's stub of the holds read gave for holds it cannot read.
const restartTestHoldExit = 3

// restartTestBound bounds the fakes' list reads, so the hang case ends quickly.
const restartTestBound = 100 * time.Millisecond

// restartDefaults are record.sh's defaults, which a cases.tsv row's pairs change.
var restartDefaults = map[string]string{
	"slug": "rs-a", "mode": "build", "lock": "free", "hold": "none", "marker": "0", "wt": "1", "gitdir": "ok",
	"step": "-", "branch": "", "list": `{"result":{"agents":[{"name":"other"}]}}`, "agents": "", "prs": "[]",
	"env": "A B", "ready": "ok", "argv": "none", "took": "1", "manual": "-", "wait": "-", "story": "",
}

// restartCase is one cases.tsv row, its defaults filled as record.sh fills them.
type restartCase struct {
	name string
	c    map[string]string
}

// restartRow is one expected.tsv row: bash's status and transcript.
type restartRow struct {
	status     int
	transcript string
}

// TestRestart runs Restart, or Check for a check row, over each case record.sh ran the bash over, and
// wants bash's status and transcript. cases.tsv's names say what each holds: still-listed goes red if a
// listed builder is let through, manual-earlier-session if an earlier session's mark reads as manual,
// lead-hold if the lead's hold is ignored, holds-unread if holds that cannot be read read as none,
// check-listed if the check mode reads herdr's list, and check if it starts anything.
func TestRestart(t *testing.T) {
	kinds := strings.TrimSpace(restartRead(t, "kinds"))
	want := restartRows(t)
	cases := restartCases(t)
	if len(want) != len(cases) {
		t.Fatalf("cases.tsv has %d cases and expected.tsv %d rows", len(cases), len(want))
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w, ok := want[c.name]
			if !ok {
				t.Fatalf("expected.tsv has no row for %s", c.name)
			}
			got := restartRun(t, c, kinds, nil)
			if got != w {
				t.Errorf("status %d, transcript:\n%s\nwant status %d, transcript:\n%s", got.status, got.transcript, w.status, w.transcript)
			}
		})
	}
}

// If a stop during either start (the context's cause) leaves the step lock held, or drops the manual
// mark as a finished restart does, this goes red.
func TestRestartStopFreesTheLock(t *testing.T) {
	kinds := strings.TrimSpace(restartRead(t, "kinds"))
	stop := errors.New("restart: stopped by SIGTERM")
	for _, name := range []string{"manual-this-session", "manual-earlier-session"} {
		t.Run(name, func(t *testing.T) {
			i := slices.IndexFunc(restartCases(t), func(c restartCase) bool { return c.name == name })
			if i < 0 {
				t.Fatalf("cases.tsv has no %s case", name)
			}
			got := restartRun(t, restartCases(t)[i], kinds, stop)
			if got.status != 1 || !strings.Contains(got.transcript, stop.Error()+"\n") ||
				!strings.HasSuffix(got.transcript, "lock: free\nmark: there\n") || strings.Contains(got.transcript, "event ") {
				t.Errorf("a stop mid-start: status %d, transcript:\n%s\nwant 1, the stop's line, no event, the lock freed and the mark kept",
					got.status, got.transcript)
			}
		})
	}
}

// If the wait stops taking the read-wait setting's value over HERDR_LIST_WAIT, or an empty one over
// the default, the lines name the wrong wait: this goes red.
func TestReadWait(t *testing.T) {
	for _, tc := range []struct{ setting, want string }{{"", "30"}, {"7", "7"}, {"0.5", "0.5"}} {
		if got := ReadWait(tc.setting, restartTestHerdrWait); got != tc.want {
			t.Errorf("ReadWait(%q, %d) = %q; want %q", tc.setting, restartTestHerdrWait, got, tc.want)
		}
	}
}

// restartFakes is what the fakes keep: the transcript, whether the lock is held, and the stop a start gives.
type restartFakes struct {
	c      map[string]string
	out    strings.Builder
	held   bool
	stop   error
	cancel context.CancelCauseFunc
}

func (f *restartFakes) log(line string) { f.out.WriteString(line + "\n") }

// restartRun lays case c out under a new root, runs it, and gives what it gave as record.sh wrote it,
// the root written ROOT. A non-nil stop is a stop during the start: the start cancels the context with
// it and returns its cause.
func restartRun(t *testing.T, rc restartCase, kinds string, stop error) restartRow {
	t.Helper()
	c, root := rc.c, t.TempDir()
	project, slug := root+"/project", c["slug"]
	board, wt, gd := project+"/board", root+"/project-wt/"+slug, root+"/gitdir"
	leadManual, resumeDir := project+"/.swarm/lead/manual", root+"/resume"
	for _, dir := range []string{board + "/stories", project + "/.git", project + "/.swarm/briefs", root + "/repos", resumeDir, leadManual, gd} {
		restartNoErr(t, os.MkdirAll(dir, 0o755))
	}
	restartLayout(t, c, root, wt, gd, leadManual, resumeDir)
	f := &restartFakes{c: c, held: c["lock"] == "held", stop: stop}
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	f.cancel = cancel
	wait := c["wait"]
	if wait == "-" {
		wait = ""
	}
	d := Deps{
		FM:       frontmatter.Reader{Store: store.Files{}, Board: board, ProjectDir: project},
		ReposDir: root + "/repos", Kinds: kinds, NameMax: 32, EventsLog: project + "/.swarm/events.tsv",
		HoldExit: restartTestHoldExit, AgentsLog: project + "/.swarm/agents.tsv", ResumeDir: resumeDir, LeadManual: leadManual,
		Wait: ReadWait(wait, restartTestHerdrWait), Bound: restartTestBound, Repo: restartRepo{wt: wt, gd: gd, c: c},
		Stderr: &strings.Builder{},
	}
	f.bind(&d)
	run := Restart
	if c["mode"] == "check" {
		run = Check
	}
	status := 0
	if err := run(ctx, d, slug); err != nil {
		status = 1
		f.log(err.Error())
	}
	f.log(map[bool]string{true: "lock: held", false: "lock: free"}[f.held])
	f.log(map[bool]string{true: "mark: there", false: "mark: gone"}[d.FM.Store.IsFile(leadManual+"/"+slug)])
	return restartRow{status: status, transcript: strings.ReplaceAll(f.out.String(), root, "ROOT")}
}

// restartLayout writes case c's files as record.sh does.
func restartLayout(t *testing.T, c map[string]string, root, wt, gd, leadManual, resumeDir string) {
	t.Helper()
	project, slug := root+"/project", c["slug"]
	if c["marker"] == "1" {
		restartWrite(t, project+"/.swarm/briefs/"+slug+".step-up", "")
	}
	if c["wt"] == "1" {
		restartNoErr(t, os.MkdirAll(wt, 0o755))
	}
	if c["step"] != "-" {
		restartWrite(t, gd+"/"+c["step"], "")
	}
	if c["story"] != "-" {
		restartWrite(t, project+"/board/stories/"+slug+".md", c["story"])
	}
	restartWrite(t, project+"/.swarm/agents.tsv", c["agents"])
	switch log := project + "/.swarm/events.tsv"; {
	case c["hold"] == "fail":
		restartNoErr(t, os.Mkdir(log, 0o755)) // a log that cannot be read
	case strings.HasPrefix(c["hold"], "lead:"):
		restartWrite(t, log, "2026-12-22T10:00:00Z\t"+hold.Command+"\t"+slug+"\tw:lead\t"+hold.LeadOutcome(strings.TrimPrefix(c["hold"], "lead:"))+"\n")
	}
	switch c["argv"] {
	case "ok":
		restartWrite(t, resumeDir+"/sess-1.argv", strings.Join([]string{"python3", "-I", resumeDir + "/sess-1.py", "claude", "--resume", "sess-2", "--model", "opus"}, "\n")+"\n")
	case "bad":
		restartWrite(t, resumeDir+"/sess-1.argv", "not a resume command\n")
	}
	if c["manual"] != "-" {
		restartWrite(t, leadManual+"/"+slug, c["manual"]+"\n")
	}
}

// bind sets d's funcs to the fakes, each a stub of record.sh's.
func (f *restartFakes) bind(d *Deps) {
	c := f.c
	d.Lock = func() bool { ok := !f.held; f.held = true; return ok }
	d.Unlock = func() { f.held = false }
	d.List = func(ctx context.Context) ([]byte, error) {
		f.log("herdr agent list")
		switch c["list"] {
		case "fail":
			return nil, errors.New("exit 1")
		case "hang":
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return []byte(c["list"]), nil
	}
	d.PRs = func(_ context.Context, _, slug string) ([]byte, error) {
		if c["prs"] == "fail" || slug != c["slug"] {
			return nil, errors.New("exit 1")
		}
		return []byte(c["prs"]), nil
	}
	d.StoryEnv = func(string) ([]string, error) {
		if c["env"] == "fail" {
			return nil, errors.New("story_env: bad env: line")
		}
		return strings.Fields(c["env"]), nil
	}
	d.Took = func(string) bool { return c["took"] == "1" }
	d.Ready = func(slug, src, role string) error {
		f.log("ready " + slug + " " + src + " " + role)
		if c["ready"] != "ok" {
			return errors.New("restart: ready refused")
		}
		return nil
	}
	d.Resume = func(ctx context.Context, r StartResumed) error {
		f.log("resume " + strings.Join([]string{r.Slug, r.Tab, r.Worktree, r.Session + " " + r.ID, strings.Join(r.Names, " ")}, " | "))
		return f.stopped(ctx)
	}
	d.Fresh = func(ctx context.Context, s StartFresh, pr string) error {
		manual := ""
		if s.Manual {
			manual = "manual"
		}
		f.log("fresh " + strings.Join([]string{s.Slug, s.Tab, s.Src, s.Role + " " + s.Model + " " + manual, strings.Join(s.Names, " "), "pr=" + pr}, " | "))
		return f.stopped(ctx)
	}
	d.Record = func(kind, target, outcome string) { f.log("event " + kind + " " + target + " " + outcome) }
	d.Out = f.log
}

// stopped is a start's end: with a stop, the context cancelled with it and its cause returned.
func (f *restartFakes) stopped(ctx context.Context) error {
	if f.stop == nil {
		return nil
	}
	f.cancel(f.stop)
	return context.Cause(ctx)
}

// restartRepo is the git record.sh stubs: the worktree's git dir and its branch.
type restartRepo struct {
	iface.Repo
	wt, gd string
	c      map[string]string
}

func (r restartRepo) Run(c iface.GitCall) (iface.GitResult, error) {
	switch {
	case c.Dir != r.wt || c.Bound <= 0:
	case slices.Equal(c.Args, []string{"rev-parse", "--absolute-git-dir"}):
		if r.c["gitdir"] != "ok" {
			return iface.GitResult{Code: 128}, nil
		}
		return iface.GitResult{Stdout: r.gd + "\n"}, nil
	case slices.Equal(c.Args, []string{"symbolic-ref", "-q", "--short", "HEAD"}):
		return iface.GitResult{Stdout: r.c["branch"] + "\n"}, nil
	}
	return iface.GitResult{Code: 99, Stderr: "unexpected git -C " + c.Dir + " " + strings.Join(c.Args, " ") + "\n"}, nil
}

// restartCases reads cases.tsv as record.sh does, its defaults filled.
func restartCases(t *testing.T) []restartCase {
	t.Helper()
	var out []restartCase
	for line := range strings.SplitSeq(strings.TrimRight(restartRead(t, "cases.tsv"), "\n"), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		c := map[string]string{}
		maps.Copy(c, restartDefaults)
		for _, kv := range fields[1:] {
			k, v, ok := strings.Cut(kv, "=")
			if _, known := restartDefaults[k]; !ok || !known {
				t.Fatalf("cases.tsv: %s: no key=value in %q", fields[0], kv)
			}
			c[k] = strings.NewReplacer(`\n`, "\n", `\t`, "\t").Replace(v)
		}
		if c["branch"] == "" {
			c["branch"] = "story/" + c["slug"]
		}
		if c["agents"] == "" {
			c["agents"] = "2026-12-22T10:00:00Z\tbuilder\t" + c["slug"] + "\tclaude\topus\tw:1\tsess-1\n"
		}
		if c["story"] == "" {
			c["story"] = "---\nkind: code\nstatus: ready\nepic: ep\n---\n"
		}
		out = append(out, restartCase{name: fields[0], c: c})
	}
	return out
}

// restartRows reads expected.tsv, keyed by case.
func restartRows(t *testing.T) map[string]restartRow {
	t.Helper()
	rows := map[string]restartRow{}
	for line := range strings.SplitSeq(strings.TrimRight(restartRead(t, "expected.tsv"), "\n"), "\n") {
		f := strings.Split(line, "\t")
		if len(f) != 3 {
			t.Fatalf("expected.tsv: %d fields in %q", len(f), line)
		}
		n, err := strconv.Atoi(f[1])
		restartNoErr(t, err)
		text, err := strconv.Unquote(`"` + f[2] + `"`)
		restartNoErr(t, err)
		rows[f[0]] = restartRow{status: n, transcript: text}
	}
	return rows
}

func restartRead(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.FromSlash(restartTestData + name))
	restartNoErr(t, err)
	return string(b)
}

func restartWrite(t *testing.T, path, text string) {
	t.Helper()
	restartNoErr(t, os.MkdirAll(filepath.Dir(path), 0o755))
	restartNoErr(t, os.WriteFile(path, []byte(text), 0o644))
}

func restartNoErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
