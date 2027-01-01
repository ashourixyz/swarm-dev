package brief

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/config"
	"github.com/redscaresu/swarm-dev/internal/logins"
	"github.com/redscaresu/swarm-dev/internal/redscan"
)

// conductCase is one recorded run of bash's conduct_brief: the epic (or backlog), the config lines
// over the defaults, and whether the plugin root has a rules.md and the project a brief and a lesson
// line (bare: neither). The recorded text is testdata/conduct/<name>.txt.
type conductCase struct {
	name, epic string
	settings   map[string]string
	bare       bool
}

// conductCases are bash's conduct_brief runs, recorded at a0060f02 by sourcing bin/swarm.sh (its main
// call cut) in a project whose config held the case's lines, with CLAUDE_PROJECTS_DIR /claude/projects,
// a rules.md of conductRulesMD and, but for e-bare, the project's conductBriefMD and conductAgentsMD,
// conductor_name giving conduct-<epic> and conduct-backlog-fixed; its stdout went to the case's file,
// with the plugin's root written <home> and the project's <project>. They take each branch the brief
// has of its own: an epic and the backlog, merge = human and agent, max_load off and set, the ladder
// off and on (with step_up_findings 5), goal, sign_commits, escalate_after 0 and stack_on_clash on, and
// a rules block and none.
var conductCases = []conductCase{
	{name: "e-human", epic: "e"},
	{name: "e-agent", epic: "e", settings: map[string]string{"merge": "agent"}},
	{name: "backlog-human", epic: "backlog"},
	{name: "backlog-agent", epic: "backlog", settings: map[string]string{"merge": "agent"}},
	{name: "e-max-load", epic: "e", settings: map[string]string{"max_load": "1.5"}},
	{name: "e-ladder", epic: "e", settings: map[string]string{"escalate_ladder": "sonnet,opus", "step_up_findings": "5"}},
	{name: "e-goal-sign", epic: "e", settings: map[string]string{"goal": "3", "sign_commits": "true", "escalate_after": "0", "stack_on_clash": "on"}},
	{name: "e-bare", epic: "e", bare: true},
}

// The files the recorded runs read: the plugin's rules.md, the project's brief and its AGENTS.md.
const (
	conductRulesMD  = "R1\n\nR2\n"
	conductBriefMD  = "B\n"
	conductAgentsMD = "# A\n- keep it <!-- lesson: k -->\n"
)

// conductInput is the input of case c under a temp root: its home and project, and their files.
func conductInput(t *testing.T, c conductCase) Input {
	t.Helper()
	root := t.TempDir()
	home, proj := root+"/home", root+"/proj"
	files := map[string]string{}
	if !c.bare {
		files = map[string]string{home + "/rules.md": conductRulesMD, proj + "/.claude/swarm/brief.md": conductBriefMD, proj + "/AGENTS.md": conductAgentsMD}
	}
	for _, dir := range []string{home, proj + "/.claude/swarm"} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for path, text := range files {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	defaults := config.Defaults()
	return Input{Store: store.Files{}, Home: home, Project: proj, Board: proj + "/docs", CapRound: 2,
		Projects: "/claude/projects", ProjectBrief: proj + "/.claude/swarm/brief.md",
		Setting: func(k string) string {
			if v, ok := c.settings[k]; ok {
				return v
			}
			s, _ := defaults.Get(k)
			return s.Value
		}}
}

// conductInbox is the inbox start_conductor passes for epic: conductor_inbox of its agent name.
func conductInbox(in Input, epic string) string {
	name := "conduct-" + epic
	if epic == conductMergeBacklogArg {
		name = "conduct-backlog-fixed"
	}
	return in.Project + "/.swarm/inbox/" + name
}

// conductRecorded is case name's recorded brief, with in's home and project in place of <home> and <project>.
func conductRecorded(t *testing.T, in Input, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "conduct", name+".txt"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.NewReplacer("<home>", in.Home, "<project>", in.Project).Replace(string(data))
}

// TestConductBriefRecorded wants the brief to be bash's bytes for each recorded case, through _rule's
// table as conduct_brief runs it, and ProjectRules' warning alone on stderr.
func TestConductBriefRecorded(t *testing.T) {
	r, ok := Lookup(conductName)
	if !ok || !r.Frame || r.Arity != 2 {
		t.Fatalf("%s: held %v, frame %v, arity %d; want a frame rule of two arguments", conductName, ok, r.Frame, r.Arity)
	}
	for _, c := range conductCases {
		t.Run(c.name, func(t *testing.T) {
			in := conductInput(t, c)
			// The frame's fields reach the rule through WithFrame alone, as _rule hands them over.
			bare := in
			bare.CapRound, bare.Projects, bare.ProjectBrief = 0, "", ""
			out, warn := r.WithFrame(in).Text(bare, []string{c.epic, conductInbox(in, c.epic)})
			if want := conductRecorded(t, in, c.name); out != want {
				t.Errorf("%s: the brief is not bash's:\ngot  %q\nwant %q", c.name, out, want)
			}
			wantWarn := ""
			if c.bare {
				wantWarn = strings.ReplaceAll(projectMissing, "<home>", in.Home)
			}
			if warn != wantWarn {
				t.Errorf("%s: warn %q; want %q", c.name, warn, wantWarn)
			}
		})
	}
}

// conductBoardPR is the board-pr sentence, before who lands that PR.
const conductBoardPR = "When the board is in the project's repo, make a scope or body edit to a story in a board PR\n" +
	"(`swarm.sh board-pr`), as the lead does, never in the main checkout. "

// TestConductBriefBoardPR holds the brief's board-pr sentence: a story-scope edit goes
// in a board PR, never the main checkout, which the conductor lands with merge --board under merge =
// agent and lists for the user under merge = human, with no codex-review under either.
func TestConductBriefBoardPR(t *testing.T) {
	for _, c := range []struct {
		merge, land string
	}{
		{"human", "Run no `swarm.sh codex-review` on it. With merge = human you cannot land that PR: list it in your report for the user."},
		{"agent", "Run no `swarm.sh codex-review` on it: land it with `swarm.sh merge --board <url>` once its checks are green."},
	} {
		for _, epic := range []string{"e", conductMergeBacklogArg} {
			in := conductInput(t, conductCase{epic: epic, settings: map[string]string{"merge": c.merge}})
			out, _ := ConductBrief(in, epic, conductInbox(in, epic))
			if want := conductBoardPR + c.land + " A builder\n"; !strings.Contains(out, want) {
				t.Errorf("merge = %s, %s: the brief lacks %q", c.merge, epic, want)
			}
		}
	}
}

// TestConductBriefParts wants the max_load sentence only with max_load set, the to-lead paragraph to
// name the epic (backlog for the backlog conductor) and the inbox it is given, and the ladder
// paragraph's red heads to be redscan's count, with the findings round step_up_findings.
func TestConductBriefParts(t *testing.T) {
	maxLoad := " On one that names `over max_load`, run `swarm.sh hold <slug> '<the load it names>'` once"
	for _, c := range []struct {
		epic, load string
		held       bool
	}{
		{"e", "off", false}, {"e", "1.5", true}, {conductMergeBacklogArg, "off", false}, {conductMergeBacklogArg, "2", true},
	} {
		in := conductInput(t, conductCase{epic: c.epic, settings: map[string]string{"max_load": c.load}})
		inbox := conductInbox(in, c.epic)
		out, _ := ConductBrief(in, c.epic, inbox)
		if strings.Contains(out, maxLoad) != c.held {
			t.Errorf("max_load = %s, %s: the max_load sentence is there: %v; want %v", c.load, c.epic, !c.held, c.held)
		}
		for _, want := range []string{
			"\nTo reach the lead between reports, write " + in.Project + "/.swarm/inbox/to-lead-" + c.epic + "-<topic>.md with\n",
			"in " + inbox + ".md. After each\n",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("%s: the brief lacks %q", c.epic, want)
			}
		}
		if strings.Contains(out, "escalation ladder") {
			t.Errorf("%s: with the ladder off, the brief names the escalation ladder", c.epic)
		}
	}
	in := conductInput(t, conductCase{epic: "e", settings: map[string]string{"escalate_ladder": "sonnet,opus", "step_up_findings": "4"}})
	out, _ := ConductBrief(in, "e", conductInbox(in, "e"))
	if want := "\nswarm.sh steps a build up the escalation ladder (sonnet,opus) itself when its builder\n" +
		"stops with no PR (close), stalls (`wait --stall`), is sent findings round 4 of its build\n" +
		"(tell), or its PR's checks go red on " + strconv.Itoa(redscan.RedHeads) + " heads of its build (`watch --epic` or\n"; !strings.Contains(out, want) {
		t.Errorf("the ladder paragraph lacks %q:\n%s", want, out)
	}
}

// If a conductor's brief lost the login rule, for an epic or the backlog, it would try each of its stories
// against a login only the user can renew, or stop for good where waiting would have gone on: this goes red.
func TestConductBriefLogin(t *testing.T) {
	const want = "On one that says a login `has expired or is missing`, start no other story: wait 5 minutes (`sleep 300`, in the background) " +
		"and try the same story again, for as long as it takes"
	for _, epic := range []string{"e", conductMergeBacklogArg} {
		in := conductInput(t, conductCase{epic: epic})
		if out, _ := ConductBrief(in, epic, conductInbox(in, epic)); !strings.Contains(out, want) {
			t.Errorf("%s: the brief lacks %q", epic, want)
		}
	}
	if !strings.Contains(logins.Refusal("s", []logins.Checked{{Login: logins.Gh, State: logins.Bad}}), "has expired or is missing") {
		t.Error("story's refusal no longer says what the brief's rule looks for")
	}
}
