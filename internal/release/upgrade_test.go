package release

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// upgradeJSON holds Upgrade's cases, each recorded from bin/lib/merge.sh's release_upgrade,
// release_move, agent_projects and within under /bin/bash 3.2 and python3: those four cut from
// merge.sh and run over the fixture upgradeBuild makes, with claude, herdr and the new copy's swarm.sh
// stubbed, plugin_repo, plugin_installed, release_confirmed (which set RELEASE_UNMET to the case's
// unmet), release_path (`<new bin>:/usr/bin:/bin`) and find_project (pwd) stood in for, SWARMDEV_BIN
// and SWARMDEV_HOME exported, and stdin a pty for a case with a terminal. Here Confirmed runs for real
// over the stand-in gh's answers, which give that unmet. Its quote table is bash 5.2's printf %q in a
// C.UTF-8 locale.
const upgradeJSON = "testdata/upgrade.json"

// upgradeRootMark stands for the fixture's root, its symlinks resolved, in the testdata.
const upgradeRootMark = "{root}"

// upgradeList is what the stand-in build.sh --list prints.
const upgradeList = "asset\tlinux/amd64\tswarm-x\nchecksums\tSHA256SUMS\tsha256\n"

// upgradeFrameSeen is what the stub swarm.sh logged of the frame's names when they reach it.
const upgradeFrameSeen = "SWARMDEV_BIN SWARMDEV_HOME"

type upgradeData struct {
	Merge       string            `json:"merge"`
	Version     string            `json:"version"`
	Base        string            `json:"base"`
	Plugin      string            `json:"plugin"`
	Marketplace string            `json:"marketplace"`
	Cases       []upgradeCase     `json:"cases"`
	Quote       []upgradeQuoteRow `json:"quote"`
}

type upgradeQuoteRow struct {
	In   string `json:"in"`
	Want string `json:"want"`
}

// upgradeStub is what the stub swarm.sh does in one project: print Out, then Err on stderr, sleep
// past the start wait when Sleep is set, and exit Exit.
type upgradeStub struct {
	Out   string `json:"out"`
	Err   string `json:"err"`
	Sleep string `json:"sleep"`
	Exit  int    `json:"exit"`
}

// upgradeCase is one recorded run. Gh replaces the stand-in gh's answer for the tag, the release or
// the branch read, null for a read that fails with nothing. Build is ok, missing or fails. Herdr
// lists one agent for each folder under the root, by cwd, unless HerdrFails. Answer is what was typed
// on the pty, \x04 for an end of input.
type upgradeCase struct {
	Name         string                 `json:"name"`
	Own          string                 `json:"own"`
	Repo         string                 `json:"repo"`
	Green        bool                   `json:"green"`
	Checked      bool                   `json:"checked"`
	Upgrade      bool                   `json:"upgrade"`
	Exact        string                 `json:"exact"`
	Cached       bool                   `json:"cached"`
	InstalledID  string                 `json:"installed_id"`
	InstalledWhy string                 `json:"installed_why"`
	ConfigUnset  bool                   `json:"config_unset"`
	Unmet        string                 `json:"unmet"`
	Gh           map[string]*string     `json:"gh"`
	Build        string                 `json:"build"`
	NewCopy      bool                   `json:"new_copy"`
	Claude       []int                  `json:"claude"`
	Herdr        []string               `json:"herdr"`
	HerdrFails   bool                   `json:"herdr_fails"`
	Projects     map[string]upgradeStub `json:"projects"`
	Terminal     bool                   `json:"terminal"`
	Answer       string                 `json:"answer"`
	StartWait    string                 `json:"start_wait"`
	Want         upgradeWant            `json:"want"`
}

// upgradeWant is what the bash gave: its stdout and stderr, release_confirmed's arguments and
// RELEASE_EXACT (null when it was not called), each claude call's arguments, and each upgrade as the
// stub logged it: SWARM_PROJECT, PATH, its arguments and the frame's names it saw.
type upgradeWant struct {
	Stdout   string     `json:"stdout"`
	Stderr   string     `json:"stderr"`
	Confirm  []string   `json:"confirm"`
	Claude   []string   `json:"claude"`
	Upgrades [][]string `json:"upgrades"`
}

// upgradePlugin is the stand-in iface.Plugin: build.sh --list, claude answering the case's exits in
// turn, and each project's upgrade as its stub does. It checks each call's form, and keeps what it
// was asked and the bound of each upgrade.
type upgradePlugin struct {
	t      *testing.T
	root   string
	c      upgradeCase
	lists  int
	claude []string
	runs   [][]string
	bounds []time.Duration
	// onClaude, when set, runs before claude call n (from 1) answers, with that call's ctx.
	onClaude func(n int, ctx context.Context)
}

func (p *upgradePlugin) Claude(ctx context.Context, call iface.StartCall) iface.StartResult {
	p.claude = append(p.claude, strings.Join(call.Args, " "))
	if call.Grace != 0 || call.Stdin || call.Path != "" || call.Env != nil {
		p.t.Errorf("claude call %+v; want grace 0, stdin closed, no path and no env", call)
	}
	if p.onClaude != nil {
		p.onClaude(len(p.claude), ctx)
	}
	if ctx.Err() != nil {
		return iface.StartResult{Exit: -1, Stop: context.Cause(ctx)}
	}
	exit := 0
	if n := len(p.claude); n <= len(p.c.Claude) {
		exit = p.c.Claude[n-1]
	}
	return iface.StartResult{Exit: exit}
}

func (p *upgradePlugin) Script(ctx context.Context, call iface.StartCall) iface.StartResult {
	if call.Path == p.root+"/home/scripts/build.sh" {
		p.lists++
		if !slices.Equal(call.Args, []string{"--list"}) || call.Output != iface.OutputStdout || call.Stdin {
			p.t.Errorf("build.sh call %+v; want --list, stdout alone, stdin closed", call)
		}
		if p.c.Build == "fails" {
			return iface.StartResult{Exit: 1}
		}
		return iface.StartResult{Output: []byte(upgradeList)}
	}
	if call.Output != iface.OutputMerged || call.Stdin || call.Grace != 0 || len(call.Env) != 2 {
		p.t.Errorf("upgrade call %+v; want output merged, stdin closed, grace 0, SWARM_PROJECT and PATH", call)
	}
	project := strings.TrimPrefix(call.Env[0], "SWARM_PROJECT=")
	frame := upgradeFrameSeen
	if call.UnsetPrefix == upgradeFrame {
		frame = ""
	}
	p.runs = append(p.runs, []string{project, strings.TrimPrefix(call.Env[1], "PATH="), strings.Join(call.Args, " "), frame})
	if dl, ok := ctx.Deadline(); ok {
		p.bounds = append(p.bounds, time.Until(dl).Round(time.Second))
	}
	stub := p.c.Projects[strings.TrimPrefix(project, p.root+"/")]
	out := []byte(stub.Out + stub.Err)
	if stub.Sleep != "" {
		return iface.StartResult{Output: out, Exit: -1, Cut: true}
	}
	return iface.StartResult{Output: out, Exit: stub.Exit}
}

func (p *upgradePlugin) Fetch(context.Context, string) ([]byte, error) {
	p.t.Error("Upgrade fetched a URL")
	return nil, errors.New("no fetch here")
}

// upgradeHerdr is herdr with only its agent list: list, or a failure.
type upgradeHerdr struct {
	iface.AgentRunner
	list []byte
	fail bool
}

func (h upgradeHerdr) Agents(time.Duration) ([]byte, error) {
	if h.fail {
		return nil, errors.New("herdr: exit 1")
	}
	return h.list, nil
}

// upgradeFixture is one case's run: its root, its fakes and its input.
type upgradeFixture struct {
	root           string
	run            *confirmRun
	plugin         *upgradePlugin
	d              Deps
	in             UpgradeIn
	stdout, stderr *bytes.Buffer
}

// upgradeBuild makes c's fixture as the recording did, under a new root: this project (self) and
// each of c's projects with a .claude/swarm/config, build.sh unless it is missing, and the new copy
// when c has one; and the fakes and input over it.
func upgradeBuild(t *testing.T, data upgradeData, c upgradeCase) *upgradeFixture {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range append([]string{"self"}, slices.Sorted(maps.Keys(c.Projects))...) {
		upgradeWrite(t, root+"/"+d+"/.claude/swarm/config")
	}
	if c.Build != "missing" {
		upgradeWrite(t, root+"/home/scripts/build.sh")
	}
	config, id := root+"/config", data.Plugin
	if c.ConfigUnset {
		config = ""
	}
	if !c.Cached && c.InstalledID != "" {
		id = c.InstalledID
	}
	if c.NewCopy {
		upgradeWrite(t, cmp.Or(config, root+"/userhome/.claude")+"/plugins/cache/"+upgradeAfterAt(id)+"/"+upgradeName(id)+"/"+data.Version+upgradeCopy)
	}
	f := &upgradeFixture{root: root, stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}}
	f.run = &confirmRun{now: confirmStart, gh: upgradeGh(data, c), asked: map[string]int{}}
	f.plugin = &upgradePlugin{t: t, root: root, c: c}
	f.d = Deps{Host: f.run, Store: store.Files{}, Clock: func() time.Time { return f.run.now },
		Reads: nonfixRulesReads{pluginRepo: c.Own, pluginFails: c.Own == ""}, ProjectDir: root + "/self"}
	f.in = UpgradeIn{
		Repo: c.Repo, Merge: data.Merge, Version: data.Version, Base: data.Base, Green: c.Green, Checked: c.Checked,
		Upgrade: c.Upgrade, Exact: c.Exact, Wait: "0", Poll: "1", Sleep: f.run.sleep, StartWait: c.StartWait,
		Home: root + "/home", Plugin: data.Plugin, Marketplace: data.Marketplace, Cached: c.Cached,
		InstalledID: c.InstalledID, InstalledWhy: strings.ReplaceAll(c.InstalledWhy, upgradeRootMark, root),
		ConfigDir: config, UserHome: root + "/userhome",
		Path:   func(newBin string) string { return newBin + ":/usr/bin:/bin" },
		Agents: AgentsIn{Herdr: upgradeHerdr{list: upgradeAgents(t, root, c.Herdr), fail: c.HerdrFails}, ResumeDir: root + "/resume", Find: upgradeFind},
		Run:    f.plugin, Terminal: c.Terminal, Stdin: strings.NewReader(strings.ReplaceAll(c.Answer, "\x04", "")),
		Stdout: f.stdout, Stderr: f.stderr,
	}
	return f
}

// upgradeGh is the stand-in gh's answers: the tag on the merge commit, a published release with both
// files uploaded, and prerelease at the tag, each replaced by c's.
func upgradeGh(data upgradeData, c upgradeCase) map[string][]confirmGh {
	at := `{"object": {"sha": "` + data.Merge + `"}}`
	answers := map[string]string{
		"tag":     at,
		"release": `{"draft": false, "assets": [{"name": "swarm-x", "state": "uploaded"}, {"name": "SHA256SUMS", "state": "uploaded"}]}`,
		"branch":  at,
	}
	paths := map[string]string{
		"tag":     "repos/" + c.Repo + "/git/ref/tags/v" + data.Version,
		"release": "repos/" + c.Repo + "/releases/tags/v" + data.Version,
		"branch":  "repos/" + c.Repo + "/git/ref/heads/" + confirmBranch,
	}
	gh := map[string][]confirmGh{}
	for k, path := range paths {
		v, set := c.Gh[k]
		switch {
		case !set:
			gh[path] = []confirmGh{{Stdout: answers[k]}}
		case v != nil:
			gh[path] = []confirmGh{{Stdout: *v}}
		}
	}
	return gh
}

// upgradeAgents is herdr's list, as the recording wrote it: an agent with each folder's path as cwd.
func upgradeAgents(t *testing.T, root string, dirs []string) []byte {
	t.Helper()
	agents := []map[string]string{}
	for _, d := range dirs {
		agents = append(agents, map[string]string{"cwd": root + "/" + d})
	}
	b, err := json.Marshal(map[string]any{"result": map[string]any{"agents": agents}})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// upgradeFind is the stand-in find_project, pwd in a folder that is there.
func upgradeFind(cwd string) (string, bool) {
	info, err := os.Stat(cwd)
	return cwd, err == nil && info.IsDir()
}

func upgradeWrite(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

func upgradeRead(t *testing.T) upgradeData {
	t.Helper()
	b, err := os.ReadFile(upgradeJSON)
	if err != nil {
		t.Fatal(err)
	}
	var data upgradeData
	if err := json.Unmarshal(b, &data); err != nil {
		t.Fatalf("%s: %v", upgradeJSON, err)
	}
	if len(data.Cases) == 0 || len(data.Quote) == 0 {
		t.Fatalf("%s has no cases or no quote rows", upgradeJSON)
	}
	return data
}

// TestUpgrade runs each recorded case through Upgrade and checks what it printed on stdout and
// stderr, whether it confirmed the release, each claude call, and each project's upgrade with its
// PATH and the frame's names unset, against the bash's. It goes red when the second claude update
// runs after the first fails, when a cut upgrade reads as a failure, when a project path is quoted
// other than as %q quotes it, when the exact commit is not passed on, and when a line or its order
// moves.
func TestUpgrade(t *testing.T) {
	data := upgradeRead(t)
	for _, c := range data.Cases {
		t.Run(c.Name, func(t *testing.T) {
			f := upgradeBuild(t, data, c)
			if err := f.d.Upgrade(context.Background(), f.in); err != nil {
				t.Fatalf("Upgrade failed: %v", err)
			}
			back := func(s string) string { return strings.ReplaceAll(s, f.root, upgradeRootMark) }
			if got := back(f.stdout.String()); got != c.Want.Stdout {
				t.Errorf("stdout:\n got %q\nwant %q", got, c.Want.Stdout)
			}
			if got := back(f.stderr.String()); got != c.Want.Stderr {
				t.Errorf("stderr:\n got %q\nwant %q", got, c.Want.Stderr)
			}
			upgradeCheckConfirm(t, f, c)
			if !slices.Equal(f.plugin.claude, c.Want.Claude) {
				t.Errorf("claude calls:\n got %q\nwant %q", f.plugin.claude, c.Want.Claude)
			}
			runs := make([][]string, len(f.plugin.runs))
			for i, r := range f.plugin.runs {
				runs[i] = []string{back(r[0]), back(r[1]), r[2], r[3]}
			}
			if !slices.EqualFunc(runs, c.Want.Upgrades, slices.Equal) {
				t.Errorf("upgrades:\n got %q\nwant %q", runs, c.Want.Upgrades)
			}
			want := time.Duration(120) * time.Second
			if c.StartWait != "" {
				want = time.Second
			}
			for _, b := range f.plugin.bounds {
				if b != want {
					t.Errorf("an upgrade got a bound of %s; want %s", b, want)
				}
			}
		})
	}
}

// upgradeCheckConfirm checks that Confirmed ran when the bash's release_confirmed did, and not
// otherwise: build.sh --list ran unless it is missing, and the first gh read is the tag of
// release_confirmed's repo and version.
func upgradeCheckConfirm(t *testing.T, f *upgradeFixture, c upgradeCase) {
	t.Helper()
	called := c.Want.Confirm != nil
	if ran := f.plugin.lists > 0 || len(f.run.calls) > 0; ran != (called && c.Build != "missing") {
		t.Errorf("confirmation ran %v (lists %d, gh reads %d); the bash's release_confirmed ran %v", ran, f.plugin.lists, len(f.run.calls), called)
	}
	if !called || len(f.run.calls) == 0 {
		return
	}
	if want := []string{"api", "repos/" + c.Want.Confirm[0] + "/git/ref/tags/v" + c.Want.Confirm[2]}; !slices.Equal(f.run.calls[0].Args, want) {
		t.Errorf("first gh read %q; want %q", f.run.calls[0].Args, want)
	}
}

// upgradeBase is the recorded case that moves this project's agents with --upgrade, for the stops.
func upgradeBase(t *testing.T, data upgradeData) upgradeCase {
	t.Helper()
	for _, c := range data.Cases {
		if c.Name == "the installed ID, --upgrade" {
			return c
		}
	}
	t.Fatalf("%s has no case %q", upgradeJSON, "the installed ID, --upgrade")
	return upgradeCase{}
}

// If a stop during the second claude update is read as a failed update, or does not end Upgrade, the
// entry exits 0 and may go on to move agents: this goes red.
func TestUpgradeStopDuringSecondClaude(t *testing.T) {
	data := upgradeRead(t)
	f := upgradeBuild(t, data, upgradeBase(t, data))
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	f.plugin.onClaude = func(n int, _ context.Context) {
		if n == 2 {
			cancel(errors.New("TERM"))
		}
	}
	err := f.d.Upgrade(ctx, f.in)
	if err == nil || err.Error() != "TERM" {
		t.Errorf("Upgrade returned %v; want the stop's cause, TERM", err)
	}
	if len(f.plugin.claude) != 2 || len(f.plugin.runs) != 0 || f.stdout.Len() != 0 {
		t.Errorf("claude calls %q, upgrades %q, stdout %q; want two calls, no upgrade and no line", f.plugin.claude, f.plugin.runs, f.stdout.String())
	}
}

// If a stop while Confirmed polls leaves it polling to the end of the release wait, a TERM goes
// unanswered for up to ten minutes: this goes red.
func TestUpgradeStopDuringConfirm(t *testing.T) {
	data := upgradeRead(t)
	c := upgradeBase(t, data)
	c.Gh = map[string]*string{"tag": nil}
	f := upgradeBuild(t, data, c)
	f.in.Wait = "600"
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	f.d.Host = upgradeCancelHost{CodeHost: f.run, t: t, cancel: func() { cancel(errors.New("INT")) }}
	err := f.d.Upgrade(ctx, f.in)
	if err == nil || err.Error() != "INT" {
		t.Errorf("Upgrade returned %v; want the stop's cause, INT", err)
	}
	if len(f.run.calls) != 1 || len(f.plugin.claude) != 0 || f.stdout.Len() != 0 {
		t.Errorf("gh reads %d, claude calls %q, stdout %q; want one read, no claude and no line", len(f.run.calls), f.plugin.claude, f.stdout.String())
	}
}

// upgradeCancelHost is a CodeHost that calls cancel before each read, and checks that the read's ctx
// has ended with it.
type upgradeCancelHost struct {
	iface.CodeHost
	t      *testing.T
	cancel func()
}

// upgradeHang is how long a stand-in waits for a stop to end what it runs before it fails the test.
const upgradeHang = 5 * time.Second

func (h upgradeCancelHost) Run(ctx context.Context, args ...string) iface.GhResult {
	h.cancel()
	select {
	case <-ctx.Done():
	case <-time.After(upgradeHang):
		h.t.Errorf("gh read %q still running %s after the stop", args, upgradeHang)
	}
	return h.CodeHost.Run(ctx, args...)
}

// If a stop while Move waits for the answer does not end Upgrade, the entry waits on the terminal
// for ever: this goes red, once the stand-in terminal ends its input upgradeHang later.
func TestUpgradeStopDuringAnswer(t *testing.T) {
	data := upgradeRead(t)
	c := upgradeBase(t, data)
	c.Upgrade, c.Terminal = false, true
	f := upgradeBuild(t, data, c)
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	r, w := io.Pipe()
	time.AfterFunc(upgradeHang, func() { _ = w.Close() }) // ends a read a stop left waiting
	defer func() { _ = w.Close() }()
	f.in.Stdin = upgradeCancelReader{r: r, cancel: func() { cancel(errors.New("HUP")) }}
	err := f.d.Upgrade(ctx, f.in)
	if err == nil || err.Error() != "HUP" {
		t.Errorf("Upgrade returned %v; want the stop's cause, HUP", err)
	}
	if len(f.plugin.runs) != 0 || f.stdout.Len() != 0 {
		t.Errorf("upgrades %q, stdout %q; want no upgrade and no line", f.plugin.runs, f.stdout.String())
	}
}

// upgradeCancelReader calls cancel, then reads r, which never answers.
type upgradeCancelReader struct {
	r      io.Reader
	cancel func()
}

func (c upgradeCancelReader) Read(p []byte) (int, error) {
	c.cancel()
	return c.r.Read(p)
}

// A wait Confirmed cannot read, where bash died, is printed on stderr and fails closed as no tag.
func TestUpgradeConfirmedRaw(t *testing.T) {
	data := upgradeRead(t)
	f := upgradeBuild(t, data, upgradeBase(t, data))
	f.in.Wait = "1.5"
	if err := f.d.Upgrade(context.Background(), f.in); err != nil {
		t.Fatalf("Upgrade failed: %v", err)
	}
	if want := "the release wait \"1.5\" is not a whole number of seconds\n"; f.stderr.String() != want {
		t.Errorf("stderr %q; want %q", f.stderr.String(), want)
	}
	if !strings.HasPrefix(f.stdout.String(), "warning: no tag v1.2.0 on the base at or after 1a2b3c4 ") || len(f.plugin.claude) != 0 {
		t.Errorf("stdout %q, claude calls %q; want the no-tag warning and no claude", f.stdout.String(), f.plugin.claude)
	}
}

// TestMove checks release_move's answers beyond the recorded ones: the case of each letter, what read
// -r keeps and drops, a line with no newline, and no newline after the answer when stderr is a
// terminal.
func TestMove(t *testing.T) {
	const ask = "Move the running agents onto v1.2.0 now? [y/N] "
	for _, tc := range []struct {
		name, answer string
		upgrade      bool
		terminal     bool
		errTerminal  bool
		yes          bool
		why, stderr  string
	}{
		{"--upgrade asks nothing", "", true, false, false, true, "", ""},
		{"no terminal", "y\n", false, false, false, false, "no terminal to confirm it", ""},
		{"y", "y\n", false, true, false, true, "", ask + "\n"},
		{"Y, stderr a terminal", "Y\n", false, true, true, true, "", ask},
		{"yEs", "yEs\n", false, true, false, true, "", ask + "\n"},
		{"a NUL dropped", "y\x00\n", false, true, false, true, "", ask + "\n"},
		{"a long s is no s", "yeſ\n", false, true, false, false, "the answer was 'yeſ', not y", ask + "\n"},
		{"inner space", "y es\n", false, true, false, false, "the answer was 'y es', not y", ask + "\n"},
		{"a backslash kept", "y\\\n", false, true, false, false, `the answer was 'y\', not y`, ask + "\n"},
		{"no newline", "y", false, true, false, false, "the answer was 'no answer', not y", ask + "\n"},
		{"only the first line", "n\ny\n", false, true, false, false, "the answer was 'n', not y", ask + "\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stderr bytes.Buffer
			in := UpgradeIn{Version: "1.2.0", Upgrade: tc.upgrade, Terminal: tc.terminal, ErrTerminal: tc.errTerminal,
				Stdin: strings.NewReader(tc.answer), Stderr: &stderr}
			yes, why, err := Move(context.Background(), in)
			if err != nil || yes != tc.yes || why != tc.why || stderr.String() != tc.stderr {
				t.Errorf("got %v, %q, %v, stderr %q; want %v, %q, nil, %q", yes, why, err, stderr.String(), tc.yes, tc.why, tc.stderr)
			}
		})
	}
}

// TestUpgradeWait checks the start wait as within reads it: a perl number at least a second, or an @
// deadline that starts nothing under a millisecond away.
func TestUpgradeWait(t *testing.T) {
	now := time.Unix(1_000, 0)
	u := &upgradeRun{d: Deps{Clock: func() time.Time { return now }}}
	for _, tc := range []struct {
		raw  string
		want time.Duration
		ok   bool
	}{
		{"120", 120 * time.Second, true},
		{"0.5", time.Second, true},
		{"2.5", 2500 * time.Millisecond, true},
		{"abc", time.Second, true},
		{" 3x", 3 * time.Second, true},
		{"1e1", 10 * time.Second, true},
		{"-5", time.Second, true},
		{"1e400", time.Duration(1<<63 - 1), true},
		{"@1010", 10 * time.Second, true},
		{"@1000.0005", 0, false},
		{"@900", 0, false},
	} {
		got, ok := u.wait(tc.raw)
		if got.Round(time.Millisecond) != tc.want.Round(time.Millisecond) && tc.ok || ok != tc.ok {
			t.Errorf("wait(%q) = %s, %v; want %s, %v", tc.raw, got, ok, tc.want, tc.ok)
		}
	}
}

// TestUpgradeQuote checks upgradeQuote against bash 5.2's printf %q, the recorded rows and the bytes
// JSON cannot hold, recorded the same way.
func TestUpgradeQuote(t *testing.T) {
	rows := upgradeRead(t).Quote
	rows = append(rows,
		upgradeQuoteRow{"\xff", `$'\377'`},
		upgradeQuoteRow{"a\xffb", `$'a\377b'`},
		upgradeQuoteRow{"\xc2\x85x", `$'\302\205x'`},
		upgradeQuoteRow{"\xe2\x82", `$'\342\202'`},
	)
	for _, r := range rows {
		if got := upgradeQuote(r.In); got != r.Want {
			t.Errorf("upgradeQuote(%q) = %s; want %s", r.In, got, r.Want)
		}
	}
}
