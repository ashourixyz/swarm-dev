package brief

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// storyRepo is a Repo double for story_path's git ls-files: it exits 0 (the story is tracked) when
// tracked is set, else 1, and logs each call's folder and arguments.
type storyRepo struct {
	iface.Repo
	tracked bool
	calls   []string
}

func (r *storyRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	r.calls = append(r.calls, call.Dir+": "+strings.Join(call.Args, " "))
	if r.tracked {
		return iface.GitResult{}, nil
	}
	return iface.GitResult{Code: 1}, nil
}

// storyWrite writes each file of files under root, making its folders.
func storyWrite(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// storyText is a story's file with the front matter lines given.
func storyText(lines ...string) string {
	return "---\nstatus: ready\nkind: code\n" + strings.Join(lines, "\n") + "\n---\n\n# s\n\n**Done when:**\n- it holds\n"
}

// storyFixture is a project at root/proj with its board at docs/, a tracked story s1 in it, a plugin
// home with a rules.md, and a Story over them with each setting at a value the brief shows.
func storyFixture(t *testing.T) (root string, s Story, repo *storyRepo) {
	t.Helper()
	root = t.TempDir()
	storyWrite(t, root, map[string]string{
		"proj/docs/stories/s1.md": storyText("touches: [x.sh]"),
		"plugin/rules.md":         "# rules\n\n- a rule\n",
	})
	repo = &storyRepo{tracked: true}
	proj := filepath.Join(root, "proj")
	s = Story{
		Rules: Rules{Store: store.Files{}, Home: filepath.Join(root, "plugin"), Project: proj, Board: filepath.Join(proj, "docs"),
			Merge: "agent", CodexMinutes: "7", StallMinutes: "90"},
		Repo: repo, BoardRel: "docs/", BoardInRepo: true, ProjectBrief: filepath.Join(proj, ".claude/swarm/brief.md"),
		Siblings: func(string) (string, bool) { return "", true },
	}
	return root, s, repo
}

// storyBrief is s's brief of s1 from the project on main, failing the test on a warning.
func storyBrief(t *testing.T, s Story) string {
	t.Helper()
	text, warn := s.StoryBrief("s1", s.Project, "main")
	if warn != "" {
		t.Errorf("StoryBrief warned %q", warn)
	}
	return text
}

// The cleanup line: an epic's last story deletes the epic too; one with another story in it, an epic
// whose file is gone and no epic delete the story alone. If the last-story test is dropped, or reads
// the story itself as another, a case goes red.
func TestStoryBriefCleanup(t *testing.T) {
	alone := "Delete docs/stories/s1.md in your PR, and nothing else under docs/stories/."
	last := "Delete docs/stories/s1.md and docs/epics/e.md (its epic's last story) in your PR, and nothing else under docs/stories/ or docs/epics/."
	for _, c := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"no epic", nil, alone},
		{"the epic's last story", map[string]string{"docs/stories/s1.md": storyText("epic: e"), "docs/epics/e.md": "---\nstatus: active\n---\n"}, last},
		{"another story in the epic", map[string]string{"docs/stories/s1.md": storyText("epic: e"), "docs/stories/s2.md": storyText("epic: e"),
			"docs/epics/e.md": "---\nstatus: active\n---\n"}, alone},
		{"an epic with no file", map[string]string{"docs/stories/s1.md": storyText("epic: e")}, alone},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, s, _ := storyFixture(t)
			storyWrite(t, filepath.Join(root, "proj"), c.files)
			want := "Rules: read AGENTS.md first. " + c.want + " Never merge, by any route"
			if got := storyBrief(t, s); !strings.Contains(got, want) {
				t.Errorf("the brief lacks %q:\n%s", want, got)
			}
		})
	}
}

// A builder reads the mutation rule only in its story's brief. If the brief drops the rule or cuts it,
// this goes red; TestRules holds what the rule says.
func TestStoryBriefMutationRule(t *testing.T) {
	_, s, _ := storyFixture(t)
	if got := storyBrief(t, s); !strings.Contains(got, " "+s.MutationRule()+" ") {
		t.Errorf("the brief lacks the mutation rule %q:\n%s", s.MutationRule(), got)
	}
}

// The story as the brief names it: relative to the worktree when the board is in the repo, src is
// the project and git tracks the story; else its full path, the worktree's folder named, and a cleanup
// line that leaves it to the lead. If story_path's test loses a leg, a case goes red.
func TestStoryBriefPath(t *testing.T) {
	root, s, _ := storyFixture(t)
	full := filepath.Join(root, "proj/docs/stories/s1.md")
	lead := "Do not touch the story file; the lead takes it off the board after your PR merges."
	for _, c := range []struct {
		name    string
		tracked bool
		inRepo  bool
		src     string
		ref     string
	}{
		{"tracked", true, true, s.Project, "docs/stories/s1.md"},
		{"untracked", false, true, s.Project, full + " (this worktree is proj)"},
		{"board outside the repo", true, false, s.Project, full + " (this worktree is proj)"},
		{"another repo", true, true, filepath.Join(root, "other"), full + " (this worktree is other)"},
	} {
		t.Run(c.name, func(t *testing.T) {
			repo := &storyRepo{tracked: c.tracked}
			s := s
			s.Repo, s.BoardInRepo = repo, c.inRepo
			got, _ := s.StoryBrief("s1", c.src, "main")
			if want := "Implement " + c.ref + ". Its **Done when** is the acceptance.\n"; !strings.HasPrefix(got, want) {
				t.Errorf("the brief starts %q, want %q", strings.SplitN(got, "\n", 2)[0], want)
			}
			if gotLead := strings.Contains(got, lead); gotLead != strings.HasPrefix(c.ref, "/") {
				t.Errorf("the brief has the lead's cleanup line: %v, want %v", gotLead, !gotLead)
			}
		})
	}
	repo := &storyRepo{tracked: true}
	s.Repo = repo
	storyBrief(t, s)
	if want := []string{s.Project + ": ls-files --error-unmatch -- " + full}; strings.Join(repo.calls, "\n") != strings.Join(want, "\n") {
		t.Errorf("git calls %q, want %q", repo.calls, want)
	}
}

// The worktree the test and stop rules read: the story's own beside src when it is there, else src. If
// the brief reads src alone, the case with select-tests.sh in the worktree only goes red.
func TestStoryBriefWorktree(t *testing.T) {
	root, s, _ := storyFixture(t)
	mapped := "After the push, start the tests mapped to the change (`scripts/select-tests.sh --run`) in the background (Bash run_in_background)."
	if got := storyBrief(t, s); strings.Contains(got, mapped) {
		t.Errorf("with no worktree and no runner in src, the brief names the mapped tests:\n%s", got)
	}
	storyWrite(t, root, map[string]string{"proj-wt/s1/scripts/select-tests.sh": ""})
	if got := storyBrief(t, s); !strings.Contains(got, mapped) {
		t.Errorf("with the runner in the worktree, the brief lacks %q:\n%s", mapped, got)
	}
}

// What follows the brief's paragraph, in order: the Go sibling lines for a story whose touches name a
// .go file, the epic's check, the trailers, the sign rule and the project's rules. If one is dropped,
// moved or read from the wrong setting, this goes red.
func TestStoryBriefTail(t *testing.T) {
	root, s, _ := storyFixture(t)
	storyWrite(t, filepath.Join(root, "proj"), map[string]string{
		"docs/stories/s1.md":      storyText("epic: e", "touches: [a/b.go]"),
		"docs/stories/s2.md":      storyText("epic: e"),
		"docs/epics/e.md":         "---\nstatus: active\ncheck: make lint\n---\n",
		".claude/swarm/brief.md":  "- the brief",
		"AGENTS.md":               "- tagged <!-- lesson: k -->\n",
		"docs/stories/README.md":  "",
		"docs/epics/README.md":    "",
		"docs/stories/notes.text": "",
	})
	s.Trailers, s.SignCommits = " A-By: a <a@x> ;B-By: b <b@x>", "true"
	s.Siblings = func(slug string) (string, bool) { return "sibling " + slug + "-x internal/a\n", true }
	tail := "These stories build beside you and name a .go file in a Go package where your touches name one, so a name you both declare breaks only once both merge:\n" +
		"sibling s1-x internal/a\n" +
		"Name every Go helper after its file, so a story building beside you in the same package never declares the same name. After you push, build your branch merged with each ref `swarm.sh _go-siblings s1 --refs` prints then (each sibling's branch on origin, then origin/main), in the background (Bash run_in_background). If a build fails, fix it (rename a name you both declare), commit and push again. Where `scripts/select-tests.sh --run` has the siblings check (go-siblings-check), it builds your last commit that way, so the run you start after the push does it for you.\n" +
		"Before you open the PR, also run the epic's check from the worktree root, and make it pass: `make lint`\n" +
		"End every commit message with these trailers, one per line:\nA-By: a <a@x>\nB-By: b <b@x>\n" +
		"Sign every commit and merge with -S. If signing fails, stop and report that you are blocked; never commit unsigned.\n" +
		"\n# rules\n\n- a rule\n\n- the brief\n- tagged <!-- lesson: k -->\n"
	got := storyBrief(t, s)
	if !strings.HasSuffix(got, ReplySentence()+"\n"+tail) {
		t.Errorf("the brief does not end with the reply sentence and\n%s\ngot:\n%s", tail, got)
	}
}

// The sibling lines: none listed still gives the rule, and a list that failed gives its first line and
// the command to run. If either form drops a line, this goes red.
func TestStoryBriefSiblings(t *testing.T) {
	root, s, _ := storyFixture(t)
	storyWrite(t, filepath.Join(root, "proj"), map[string]string{"docs/stories/s1.md": storyText("touches: [main.go]")})
	rule := "Name every Go helper after its file"
	s.Siblings = func(string) (string, bool) { return "", true }
	if got := storyBrief(t, s); !strings.Contains(got, "\n"+rule) || strings.Contains(got, "These stories build beside you") {
		t.Errorf("with no siblings, the brief lacks the rule or lists siblings:\n%s", got)
	}
	s.Siblings = func(string) (string, bool) { return "swarm: _go-siblings: no story s1\nmore\n", false }
	want := "\nswarm.sh could not list the stories building beside you in the same Go package (swarm: _go-siblings: no story s1): after you push, run `swarm.sh _go-siblings s1 --refs` and build your branch merged with each ref it prints, in the background (Bash run_in_background). If a build fails, fix it, commit and push again.\n"
	if got := storyBrief(t, s); !strings.Contains(got, want) || strings.Contains(got, rule) {
		t.Errorf("a failed list: the brief lacks %q or has the rule:\n%s", want, got)
	}
	called := false
	s.Siblings = func(string) (string, bool) { called = true; return "", true }
	storyWrite(t, filepath.Join(root, "proj"), map[string]string{"docs/stories/s1.md": storyText("touches: [x.sh]")})
	if got := storyBrief(t, s); called || strings.Contains(got, rule) {
		t.Errorf("a story with no .go file: Siblings called %v, brief has the rule %v", called, strings.Contains(got, rule))
	}
}

// The push order: with codex on, a clean round, the commit and the push come first, then the mapped tests
// and the sibling build in the background. If a sentence puts a build or a test run back between a clean
// round and the push, the builder sits on clean work again (the unpushed: line), and this goes red.
func TestStoryBriefPushesFirst(t *testing.T) {
	root, s, _ := storyFixture(t)
	storyWrite(t, filepath.Join(root, "proj"), map[string]string{"docs/stories/s1.md": storyText("touches: [main.go]"), "scripts/select-tests.sh": ""})
	got := storyBrief(t, s)
	at := 0
	for _, want := range []string{
		"until a round is clean",
		"commit, then push and open the PR at once: run no test, build or check between that round and the push.",
		"After the push, start the tests mapped to the change (`scripts/select-tests.sh --run`) in the background",
		"After you push, build your branch merged with each ref",
	} {
		i := strings.Index(got[at:], want)
		if i < 0 {
			t.Fatalf("the brief lacks %q, or has it out of order:\n%s", want, got)
		}
		at += i + len(want)
	}
	s.Siblings = func(string) (string, bool) { return "no list\n", false }
	for _, text := range []string{got, storyBrief(t, s)} {
		for _, old := range []string{"in the background before you run codex-review", "Before you push, build your branch", "before you push, run `swarm.sh _go-siblings"} {
			if strings.Contains(text, old) {
				t.Errorf("the brief still says %q:\n%s", old, text)
			}
		}
	}
}

// What the brief says on stderr: rules.md missing, as ProjectRules says it. If the warning is dropped,
// this goes red.
func TestStoryBriefWarns(t *testing.T) {
	root, s, _ := storyFixture(t)
	if err := os.Remove(filepath.Join(root, "plugin/rules.md")); err != nil {
		t.Fatal(err)
	}
	_, warn := s.StoryBrief("s1", s.Project, "main")
	if want := "swarm: " + s.Home + "/rules.md is missing, so this brief carries none of swarm-dev's rules\n"; warn != want {
		t.Errorf("warn %q, want %q", warn, want)
	}
}

// draft_rule: a draft with codex on for builders, a ready PR naming the setting with either off. If
// a setting is read wrong, a case goes red.
func TestDraftRule(t *testing.T) {
	draft := "Open the PR against `dev` as a draft (`gh pr create --draft`): its review's pass marks it ready for review, so nobody merges it before the review ends. If gh says the repo does not support draft PRs, open it without `--draft`."
	for _, c := range []struct{ codex, builder, want string }{
		{"on", "", draft},
		{"on", "on", draft},
		{"off", "on", "Open the PR against `dev`, not as a draft: with `codex = off` the repo's review bot reviews it, and a bot may skip a draft."},
		{"on", "off", "Open the PR against `dev`, not as a draft: with `builder_codex = off` the repo's review bot reviews it, and a bot may skip a draft."},
	} {
		if got := (Rules{Codex: c.codex, BuilderCodex: c.builder}).DraftRule("dev"); got != c.want {
			t.Errorf("codex %q, builder_codex %q: %q, want %q", c.codex, c.builder, got, c.want)
		}
	}
}

// config_trailers: each ';' part trimmed of [[:space:]] on a line of its own, a blank part kept as an
// empty line, nothing for no setting. If the trim or the split changes, a case goes red.
func TestConfigTrailers(t *testing.T) {
	for in, want := range map[string]string{
		"":                       "",
		"A-By: a <a@x>":          "A-By: a <a@x>\n",
		" A-By: a ;\tB-By: b\r ": "A-By: a\nB-By: b\n",
		"a;;b":                   "a\n\nb\n",
		"a;":                     "a\n\n",
		" ":                      "\n",
	} {
		if got := ConfigTrailers(in); got != want {
			t.Errorf("ConfigTrailers(%q) = %q, want %q", in, got, want)
		}
	}
}
