package agentenv

import (
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/release"
)

// restoreCase is one wrapper bash's resume_file wrote, recorded in testdata/restore.json with the
// values it was given.
type restoreCase struct {
	Case    string `json:"case"`
	Names   string `json:"names"`
	Project string `json:"project"`
	Resume  string `json:"resume"`
	Shell   string `json:"shell"`
	Zdotdir string `json:"zdotdir"`
	Name    string `json:"name"`
	GhLog   string `json:"gh_log"`
	GhShim  string `json:"gh_shim"`
	Want    string `json:"want"`
}

// TestRestoreTextIsResumeFiles: testdata/restore.json holds the .py bash's resume_file wrote (its
// Python's f-string, before the port), with lists.txt's lines as they were then, for a plain case; a
// path with both quote kinds, a backslash, a space and a non-ASCII letter, a name with a dot and no
// story names; and a path with an apostrophe alone (repr's other quote), control characters, and
// printable and unprintable non-ASCII. RestoreText gives each byte for byte.
func TestRestoreTextIsResumeFiles(t *testing.T) {
	raw, err := os.ReadFile("testdata/restore.json")
	if err != nil {
		t.Fatal(err)
	}
	var rec struct {
		Lists string        `json:"lists"`
		Cases []restoreCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatal(err)
	}
	l, err := agentenvParse(rec.Lists)
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.Cases) != 3 {
		t.Fatalf("testdata/restore.json holds %d cases, want 3", len(rec.Cases))
	}
	for _, c := range rec.Cases {
		got := l.RestoreText(Restore{Names: c.Names, Project: c.Project, Resume: c.Resume, Shell: c.Shell,
			Zdotdir: c.Zdotdir, Name: c.Name, GhLog: c.GhLog, GhShim: c.GhShim})
		if got == c.Want {
			continue
		}
		g, w := strings.Split(got, "\n"), strings.Split(c.Want, "\n")
		for i := range max(len(g), len(w)) {
			if i >= len(g) || i >= len(w) || g[i] != w[i] {
				t.Errorf("%s: line %d is\n%q\nwant\n%q", c.Case, i+1, restoreLine(g, i), restoreLine(w, i))
				break
			}
		}
	}
}

// restoreLine is lines[i], or a note that there is none.
func restoreLine(lines []string, i int) string {
	if i < len(lines) {
		return lines[i]
	}
	return "(no such line)"
}

// restoreStore is a store of files held in memory, for release.AgentProjects' reads.
type restoreStore struct {
	iface.Store
	files map[string]string
}

func (s restoreStore) ReadFile(path string) ([]byte, error) {
	if b, ok := s.files[path]; ok {
		return []byte(b), nil
	}
	return nil, fs.ErrNotExist
}

func (s restoreStore) IsFile(path string) bool { _, ok := s.files[path]; return ok }

// restoreHerdr is a herdr whose agent list is list.
type restoreHerdr struct {
	iface.AgentRunner
	list string
}

func (h restoreHerdr) Agents(time.Duration) ([]byte, error) { return []byte(h.list), nil }

// TestRestoreTextProjectReadsBack: release.AgentProjects, agent_projects' Go, finds each agent's project
// from its restore wrapper's SwarmProject with a regex and a Python literal's decode. It reads each
// project RestoreText wrote back as it was: both quote kinds, an apostrophe alone (repr's double
// quotes), a backslash at the end, a space, a carriage return, a DEL and other control characters,
// and printable and unprintable non-ASCII. herdr's list names one session per project, and no agent
// has a cwd to fall back on.
func TestRestoreTextProjectReadsBack(t *testing.T) {
	l, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	projects := []string{`/home/it's "q" back\slash é/proj`, `/p/it's`, `/p/"dq"`, `/p/ends\`, "/p/cr\rdel\x7fbell\a\x1b",
		"/p/\u0085\u00a0\u200b\U000e0001 日本🙂", "/p/plain"}
	store := restoreStore{files: map[string]string{}}
	var agents []string
	for i, p := range projects {
		session := "s-" + string(rune('a'+i))
		store.files["/r/"+session+".py"] = l.RestoreText(Restore{Project: p, Resume: "/r/" + session + ".argv",
			Shell: "/bin/zsh -f", Zdotdir: "/r/" + session + ".zdotdir", Name: "a1", GhShim: "/plug/bin/gh-shim"})
		store.files[p+"/.claude/swarm/config"] = ""
		agents = append(agents, `{"name":"a`+session+`","agent_session":{"value":"`+session+`"}}`)
	}
	herdr := restoreHerdr{list: `{"result":{"agents":[` + strings.Join(agents, ",") + `]}}`}
	got := release.AgentProjects(release.Deps{Store: store, ProjectDir: "/lead"}, release.AgentsIn{Herdr: herdr, ResumeDir: "/r",
		Find: func(string) (string, bool) { return "", false }, Stderr: io.Discard})
	if strings.Join(got, "\n") != strings.Join(projects, "\n") {
		t.Errorf("AgentProjects read %q back, want %q", got, projects)
	}
}

// TestKeep: the names a wrapper keeps are HERDR_ENV, the pane's, AGENT_ENV's and the story's, sorted,
// each once, and its prefixes AGENT_PREFIXES'.
func TestKeep(t *testing.T) {
	l := Lists{AgentEnv: []string{"PATH", "HOME"}, AgentPrefixes: []string{"LC_", "SWARM_"}, HerdrPaneEnv: []string{"HERDR_PANE_ID"}}
	keep, prefixes := l.Keep(" FX_TOKEN  PATH A_B ")
	if want := "A_B FX_TOKEN HERDR_ENV HERDR_PANE_ID HOME PATH"; strings.Join(keep, " ") != want {
		t.Errorf("Keep = %q, want %q", keep, want)
	}
	if strings.Join(prefixes, " ") != "LC_ SWARM_" {
		t.Errorf("Keep's prefixes = %q, want LC_ SWARM_", prefixes)
	}
}

// TestRestoreTuple: a tuple of none, one and two items, as Python's repr writes each.
func TestRestoreTuple(t *testing.T) {
	for _, c := range []struct {
		items []string
		want  string
	}{{nil, "()"}, {[]string{"LC_"}, "('LC_',)"}, {[]string{"LC_", "it's"}, `('LC_', "it's")`}} {
		if got := restoreTuple(c.items); got != c.want {
			t.Errorf("restoreTuple(%q) = %s, want %s", c.items, got, c.want)
		}
	}
}

// TestResumeRefusal: herdr's limits, each at its edge, and the argument each refusal names, as bash's
// resume_refusal named it: the last --option at or before the argument, else the first argument.
func TestResumeRefusal(t *testing.T) {
	many := func(n int) []string { return strings.Fields(strings.Repeat("x ", n)) }
	// joined is a command of n bytes joined: python3 and a second argument of n - 8 bytes.
	joined := func(n int) []string { return []string{"python3", strings.Repeat("b", n-len("python3 "))} }
	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"64 arguments", many(64), ""},
		{"65 arguments", many(65), "65 arguments, more than 64"},
		{"8192 bytes joined", joined(8192), ""},
		{"8193 bytes joined", joined(8193), "8193 bytes, more than 8 KiB"},
		{"an apostrophe before any option", []string{"python3", "-I", "/r/it's/s.py", "claude"}, "python3 /r/it's/s.py has an apostrophe"},
		{"an apostrophe in an option's value", []string{"python3", "--settings", "{'a'}"}, "--settings {'a'} has an apostrophe"},
		{"an apostrophe in the option itself", []string{"python3", "--it's"}, "--it's --it's has an apostrophe"},
		{"a carriage return", []string{"python3", "/r/c\rr/s.py"}, "python3 has a control character"},
		{"a DEL after an option", []string{"python3", "--model", "a\x7f"}, "--model has a control character"},
		{"a C1 control", []string{"python3", "--x", "a\u0085"}, "--x has a control character"},
		{"the first rule broken wins", []string{"python3", "--a", "b\x01", "c'"}, "--a has a control character"},
		{"printable non-ASCII is taken", []string{"python3", "/r/é 日本/s.py", "--model", "opus"}, ""},
	} {
		if got := ResumeRefusal(c.args); got != c.want {
			t.Errorf("%s: ResumeRefusal = %q, want %q", c.name, got, c.want)
		}
	}
}
