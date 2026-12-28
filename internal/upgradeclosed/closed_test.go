package upgradeclosed

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// backlogName stands for conductor_name backlog's hashed name.
const backlogName = "conduct-backlog-proj-abc123"

// scene is a run's files under one temp folder, as bash leaves them for the check.
type scene struct {
	t   *testing.T
	dir string
	in  Input
}

// newScene writes agents.tsv, the run's list, herdr's list and Claude Code's, each given as text;
// claude "" leaves Claude Code's unread.
func newScene(t *testing.T, agents, list, herdr, claude string) *scene {
	t.Helper()
	d := t.TempDir()
	s := &scene{t: t, dir: d, in: Input{
		AgentsLog: filepath.Join(d, "agents.tsv"), ResumeDir: filepath.Join(d, "resume"),
		StateDir: filepath.Join(d, "state"), List: filepath.Join(d, "list"), Herdr: filepath.Join(d, "herdr.json"),
		LeadPane: "w:lead", Backlog: backlogName,
	}}
	s.write("agents.tsv", agents)
	s.write("list", list)
	s.write("herdr.json", herdr)
	if claude != "" {
		s.in.Claude = filepath.Join(d, "claude.json")
		s.write("claude.json", claude)
	}
	if err := os.MkdirAll(s.in.StateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	return s
}

func (s *scene) write(rel, text string) {
	s.t.Helper()
	p := filepath.Join(s.dir, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		s.t.Fatal(err)
	}
}

func (s *scene) check() ([]Closed, error) { return Check(store.Files{}, s.in) }

// agentsTSV is agents.tsv's lines for each "<role> <name> <kind> <session>".
func agentsTSV(rows ...string) string {
	var b strings.Builder
	for _, r := range rows {
		f := strings.Fields(r)
		b.WriteString("2026-12-09\t" + f[0] + "\t" + f[1] + "\t" + f[2] + "\tsonnet\thigh\t" + f[3] + "\n")
	}
	return b.String()
}

// herdrList is herdr's agent list for each "<name> <pane> <session>", - for none.
func herdrList(rows ...string) string {
	var parts []string
	for _, r := range rows {
		f := strings.Fields(r)
		a := `{"name":"` + f[0] + `","pane_id":"` + f[1] + `"`
		if f[2] != "-" {
			a += `,"agent_session":{"value":"` + f[2] + `"}`
		}
		parts = append(parts, a+"}")
	}
	return `{"result":{"agents":[` + strings.Join(parts, ",") + `]}}`
}

// If the check read a session herdr lists in the pane as alive when Claude Code does not list it, or
// skipped a busy agent, or missed agents.tsv's session followed through a /clear, or read an agent
// with no session anywhere as gone, a case here would go red.
func TestGoneSessions(t *testing.T) {
	s := newScene(t,
		agentsTSV("code a claude sa", "code b claude sb", "code c claude sc0", "code d claude sd", "code e claude -", "code f claude sf0"),
		"a\tw:a\tcode\told\nb\tw:b\tcode\told\nc\tw:c\tcode\told\nd\tw:d\tcode\told\ne\tw:e\tcode\told\nf\tw:f\tcode\told\n",
		herdrList("a w:a sa", "b w:b sb", "c w:c -", "d w:d -", "e w:e -", "f w:f -"),
		`[{"sessionId":"sa","status":"busy"},{"sessionId":"sc1","status":"idle"},{"sessionId":"sd"},{"sessionId":"sf0","status":"idle"}]`)
	// c's /clear moved it to sc1, which Claude Code lists; f's resume file names sf1, which it does not.
	s.write("resume/sc0.argv", "python3\n-I\n"+filepath.Join(s.in.ResumeDir, "sc0.py")+"\nclaude\n--resume\nsc1\n")
	s.write("resume/sf0.argv", "python3\n-I\n"+filepath.Join(s.in.ResumeDir, "sf0.py")+"\nclaude\n--resume\nsf1\n")
	got, err := s.check()
	if err != nil {
		t.Fatal(err)
	}
	want := []Closed{{"b", "code", "w:b", "sb"}, {"d", "code", "w:d", "sd"}, {"f", "code", "w:f", "sf1"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Check = %v, want %v", got, want)
	}
}

// If the resume file's script path were cleaned before it is compared, a ResumeDir that ends in a
// slash, whose // resume_file writes too, would lose the session a /clear moved to, and the live agent
// would read as gone.
func TestResumeDirSpelling(t *testing.T) {
	s := newScene(t, agentsTSV("code a claude s0"), "a\tw:a\tcode\told\n", herdrList("a w:a -"),
		`[{"sessionId":"s1","status":"idle"}]`)
	s.in.ResumeDir += "/"
	s.write("resume/s0.argv", "python3\n-I\n"+s.in.ResumeDir+"/s0.py\nclaude\n--resume\ns1\n")
	if got, err := s.check(); err != nil || len(got) != 0 {
		t.Errorf("Check = %v, %v, want none", got, err)
	}
}

// If the check stopped following a /clear through a resume command in either of its forms, python3's or
// the binary's, a case here would go red: agents.tsv's session, which Claude Code no longer lists, would
// stand, and the live agent would read as gone.
func TestResumeForms(t *testing.T) {
	for name, start := range map[string]string{
		"python3's":    "python3\n-I\n{dir}/s0.py\n",
		"the binary's": "env\n/plug/swarm\n_restore\n{dir}/s0.restore\n",
	} {
		t.Run(name, func(t *testing.T) {
			s := newScene(t, agentsTSV("code a claude s0"), "a\tw:a\tcode\told\n", herdrList("a w:a -"),
				`[{"sessionId":"s1","status":"idle"}]`)
			s.write("resume/s0.argv", strings.ReplaceAll(start, "{dir}", s.in.ResumeDir)+"claude\n--resume\ns1\n--model\nsonnet\n")
			if got, err := s.check(); err != nil || len(got) != 0 {
				t.Errorf("Check = %v, %v, want none", got, err)
			}
		})
	}
}

// If a resume file in neither of the resume command's forms, or one whose last line has no newline, still moved the
// session the check reads, a case here would go red: agents.tsv's own session, which Claude Code
// lists, would be swapped for one it does not.
func TestResumeShape(t *testing.T) {
	for name, argv := range map[string]string{
		"another script": "python3\n-I\n/elsewhere/s0.py\nclaude\n--resume\ns1\n",
		"no newline":     "python3\n-I\n{dir}/s0.py\nclaude\n--resume\ns1",
		"a bad session":  "python3\n-I\n{dir}/s0.py\nclaude\n--resume\ns 1\n",
		"too short":      "python3\n-I\n{dir}/s0.py\nclaude\n--resume\n",

		"the binary's form, a data file elsewhere": "env\n/plug/swarm\n_restore\n/elsewhere/s0.restore\nclaude\n--resume\ns1\n",
		"the binary's form, a slash in the id":     "env\n/plug/swarm\n_restore\n{dir}/s0.restore\nclaude\n--resume\ns/1\n",
	} {
		t.Run(name, func(t *testing.T) {
			s := newScene(t, agentsTSV("code a claude s0"), "a\tw:a\tcode\told\n", herdrList("a w:a -"),
				`[{"sessionId":"s0","status":"idle"}]`)
			s.write("resume/s0.argv", strings.ReplaceAll(argv, "{dir}", s.in.ResumeDir))
			if got, err := s.check(); err != nil || len(got) != 0 {
				t.Errorf("Check = %v, %v, want none", got, err)
			}
		})
	}
}

// If an unread Claude Code list read every session as gone, or a list that is no list did, or either
// dropped the agents missing from herdr, a case here would go red.
func TestNoClaudeList(t *testing.T) {
	for name, claude := range map[string]string{"unread": "", "no list": `{"sessions":[]}`} {
		t.Run(name, func(t *testing.T) {
			s := newScene(t, agentsTSV("code a claude sa", "code m claude sm"), "a\tw:a\tcode\told\n", herdrList("a w:a sa"), claude)
			s.write("state/e", "w:a a\nw:m m\n")
			got, err := s.check()
			want := []Closed{{"m", "code", "w:m", "sm"}}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("Check = %v, want %v", got, want)
			}
			if wantErr := claude != ""; errors.Is(err, ErrNoList) != wantErr {
				t.Errorf("Check's error = %v, want ErrNoList %v", err, wantErr)
			}
		})
	}
}

// If a missing record were kept for the lead's own pane, for a codex agent, for one outside want, for
// one herdr still lists, for a line of three words or for a last line with no newline, or if a name
// were given twice, a case here would go red.
func TestMissingRecords(t *testing.T) {
	s := newScene(t,
		agentsTSV("code m1 claude s1", "code m2 claude s2", "code lead claude sl", "code cx claude sx", "code cx codex -",
			"code out claude so", "code kept claude sk", "code three claude s3", "code last claude s4"),
		"kept\tw:k\tcode\told\n", herdrList("kept w:k sk"), `[{"sessionId":"sk","status":"idle"}]`)
	s.in.Want = " m1 m2 lead cx kept three last "
	s.write("state/a", "w:m1 m1\nw:lead lead\nw:cx cx\nw:o out\nw:k kept\nw:t three x\nw:m1b m1\nbad m2\n")
	s.write("state/b", "w:m2 M2\nw:l last")
	got, err := s.check()
	if err != nil {
		t.Fatal(err)
	}
	want := []Closed{{"m1", "code", "w:m1", "s1"}, {"m2", "code", "w:m2", "s2"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Check = %v, want %v", got, want)
	}
}

// If a conductor record's name were not read from its tab's label, the overflow tab e-2 not read
// against agents.tsv, or the backlog's tab not given the backlog conductor's name, a case here would
// go red.
func TestConductorRecords(t *testing.T) {
	for _, c := range []struct {
		name, tab, agents, want string
	}{
		{"an epic's tab", "e", "conduct conduct-e claude sc", "conduct-e"},
		{"a full tab's next, with no record of its own", "e-2", "conduct conduct-e claude sc", "conduct-e"},
		{"a tab named -2 that has its record", "e-2", "conduct conduct-e-2 claude sc", "conduct-e-2"},
		{"the backlog's tab", backlogName, "conduct " + backlogName + " claude sc", backlogName},
		{"the backlog's full tab's next", backlogName + "-2", "conduct " + backlogName + " claude sc", backlogName},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := newScene(t, agentsTSV(c.agents), "", herdrList(), "[]")
			s.write("state/"+c.tab, "w:c conductor\n")
			got, err := s.check()
			want := []Closed{{c.want, "conduct", "w:c", "sc"}}
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("Check = %v, %v, want %v", got, err, want)
			}
		})
	}
}
