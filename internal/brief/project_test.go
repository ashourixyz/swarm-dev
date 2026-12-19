package brief

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// projectMissing is the warning bash's project_rules gave for a <home> with no rules.md file.
const projectMissing = "swarm: <home>/rules.md is missing, so this brief carries none of swarm-dev's rules\n"

// projectCase is one recorded run of bash's project_rules: files under a temp root (home/ is the
// plugin's root, proj/ the project's, a path ending / a folder), and what it printed on stdout and
// stderr, <home> standing for the home folder's path.
type projectCase struct {
	name      string
	files     map[string]string
	out, warn string
}

// projectCases are bash's project_rules runs, recorded at 2b2251a4 by sourcing the function from
// bin/lib/build.sh and running it on each case's files, with the plugin root, PROJECT_DIR and
// PROJECT_BRIEF set as bin/swarm.sh sets them, its stdout and stderr printed with printf %q.
var projectCases = []projectCase{
	{name: "no rules.md: the brief alone, and the warning",
		files: map[string]string{"home/": "", "proj/.claude/swarm/brief.md": "B\n"},
		out:   "B\n\n", warn: projectMissing},
	{name: "rules.md a folder: the warning, as for none",
		files: map[string]string{"home/rules.md/": "", "proj/.claude/swarm/brief.md": "B\n"},
		out:   "B\n\n", warn: projectMissing},
	{name: "a brief with its final newline: a blank line after each file",
		files: map[string]string{"home/rules.md": "R1\n\nR2\n", "proj/.claude/swarm/brief.md": "B1\nB2\n"},
		out:   "R1\n\nR2\n\nB1\nB2\n\n"},
	{name: "a brief without its final newline: the newline after it",
		files: map[string]string{"home/rules.md": "R\n", "proj/.claude/swarm/brief.md": "B1\nB2"},
		out:   "R\n\nB1\nB2\n"},
	{name: "no brief: rules.md alone",
		files: map[string]string{"home/rules.md": "R\n", "proj/": ""},
		out:   "R\n\n"},
	{name: "a lesson line in AGENTS.md and CLAUDE.md, and twice in AGENTS.md: once, in the order first read",
		files: map[string]string{
			"home/rules.md":  "R\n",
			"proj/AGENTS.md": "# A\n- keep x <!-- lesson: k-1 -->\nplain\n- tabbed <!--\tlesson:\tk2\t-->\n- keep x <!-- lesson: k-1 -->\n",
			"proj/CLAUDE.md": "See AGENTS.md\n- keep x <!-- lesson: k-1 -->\n- claude only <!--lesson:c-->\n",
			// .claude/CLAUDE.md's last line has no newline: the line still ends with one.
			"proj/.claude/CLAUDE.md": "- nested <!-- lesson: n -->",
		},
		out: "R\n\n- keep x <!-- lesson: k-1 -->\n- tabbed <!--\tlesson:\tk2\t-->\n- claude only <!--lesson:c-->\n- nested <!-- lesson: n -->\n"},
	{name: "a CLAUDE.md with no lesson line: AGENTS.md's alone",
		files: map[string]string{
			"home/rules.md":  "R\n",
			"proj/AGENTS.md": "- a rule <!-- lesson: a -->\n",
			"proj/CLAUDE.md": "# C\nno tag here\n<!-- not a lesson -->\n",
		},
		out: "R\n\n- a rule <!-- lesson: a -->\n"},
	{name: "tags that are no lesson tag are left out; one mid-line, and a CRLF line's \\r, are kept",
		files: map[string]string{
			"home/rules.md": "R\n",
			"proj/AGENTS.md": "- upper <!-- lesson: Upper -->\n- empty <!-- lesson: -->\n- plural <!-- lessons: x -->\n" +
				"- short <!- lesson: x -->\n- under <!-- lesson: a_b -->\nbefore <!-- lesson: ok --> after\n- crlf <!-- lesson: cr -->\r\n",
		},
		out: "R\n\nbefore <!-- lesson: ok --> after\n- crlf <!-- lesson: cr -->\r\n"},
}

// If ProjectRules reads the brief before rules.md, drops the once-each filter, the newline after a
// file, a lesson file or the warning, or keeps a line that holds no lesson tag, a case goes red.
func TestProjectRulesAsBashPrintedThem(t *testing.T) {
	for _, c := range projectCases {
		root := t.TempDir()
		for rel, body := range c.files {
			path := filepath.Join(root, rel)
			if strings.HasSuffix(rel, "/") {
				projectMkdir(t, path)
				continue
			}
			projectMkdir(t, filepath.Dir(path))
			if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		home, proj := root+"/home", root+"/proj"
		out, warn := ProjectRules(store.Files{}, home, proj, proj+"/.claude/swarm/brief.md")
		if want := strings.ReplaceAll(c.warn, "<home>", home); out != c.out || warn != want {
			t.Errorf("%s:\n got out %q, warn %q\nwant out %q, warn %q", c.name, out, warn, c.out, want)
		}
	}
}

// _rule's table holds project-rules, taking the brief's path, and its Text is ProjectRules over the
// Input's home and project. If the name, the arity or the arguments' order changes, this goes red.
func TestProjectRulesIsInTheTable(t *testing.T) {
	r, ok := Lookup("project-rules")
	if !ok || r.Arity != 1 || r.Args != "<brief path>" {
		t.Fatalf("project-rules: %v %d %q; want in the table, taking <brief path>", ok, r.Arity, r.Args)
	}
	root := t.TempDir()
	projectMkdir(t, root+"/home")
	projectMkdir(t, root+"/proj")
	if err := os.WriteFile(root+"/brief.md", []byte("B"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, warn := r.Text(Input{Store: store.Files{}, Home: root + "/home", Project: root + "/proj"}, []string{root + "/brief.md"})
	if want := strings.ReplaceAll(projectMissing, "<home>", root+"/home"); out != "B\n" || warn != want {
		t.Errorf("got out %q, warn %q; want %q, %q", out, warn, "B\n", want)
	}
}

// projectMkdir makes path and the folders above it.
func projectMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}
