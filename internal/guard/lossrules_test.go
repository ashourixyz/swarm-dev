package guard

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// lossrulesRecord is testdata/lossrules.json, recorded from the hook's Python by the script the
// pg-loss-rules-go PR carries: each case's call of guard(), the git calls and _stack-allow checks it
// made with what each gave, and its verdict, over the tree under /rec that the scenes of
// the hook's old shell tests left. The tree's fields are
// checkoutRecord's; Cases shadows checkoutRecord's own.
type lossrulesRecord struct {
	checkoutRecord
	Env         map[string]string `json:"env"`          // the environment the Python's at() read
	StopNumbers []int             `json:"stop_numbers"` // the recording system's STOP, TSTP, TTIN and TTOU
	Cases       []lossrulesCase   `json:"cases"`
}

// lossrulesCase is one call of guard(code, cwd, stories_only), in an agent's session or the lead's,
// with the board that started the agent ("" for none).
type lossrulesCase struct {
	Name        string               `json:"name"`
	Code        string               `json:"code"`
	Cwd         string               `json:"cwd"`
	Agent       bool                 `json:"agent"`
	Board       string               `json:"board"`
	StoriesOnly bool                 `json:"stories_only"`
	Git         []checkoutCall       `json:"git"`
	Stack       []lossrulesStackCall `json:"stack"`
	Message     string               `json:"message"` // the Unsafe's message, "" for a pass
	Error       string               `json:"error"`   // the class of what guard raised, "" for none
}

// lossrulesStackCall is one `_stack-allow check <project> <branch> <words>` the Python ran, and what the
// binary gave: its exit and output, or nostart for a binary that could not run.
type lossrulesStackCall struct {
	Project string   `json:"project"`
	Branch  string   `json:"branch"`
	Words   []string `json:"words"`
	NoStart bool     `json:"nostart"`
	Code    int      `json:"code"`
	Stdout  string   `json:"stdout"`
}

// lossrulesStackRefused is _stack-allow check's exit for a refused merge (cmd/swarm's stackAllowRefused).
const lossrulesStackRefused = 3

// lossrulesRequired are the cases the story names, which a corpus recorded again must still hold.
var lossrulesRequired = []string{
	"the lead's kill -STOP 1234", "an agent's kill -STOP 1234",
	`the lead's env -S 'kill\_-STOP\_1234'`, `an agent's env -S 'kill\_-STOP\_1234'`,
	"the lead's kill -CONT 1234", "an agent's kill -CONT 1234",
	"an agent's pkill -f x", "an agent's kill -9 -1", "the lead's pkill -f x",
	"an agent's timeout 1200 gh pr checks 271 --watch", "an agent's until timeout 60 gh pr checks 271; do sleep 30; done",
	"an agent's git merge origin/story/p on story/x with no record",
	"an agent's git merge origin/story/p on story/x with an empty record",
	"an agent's git merge origin/story/p on story/x with a record naming story/p",
	"an agent's git merge origin/story/p on story/x with an empty record through git -C <worktree>",
	"an agent's git merge origin/story/p on story/x with an empty record through --git-dir and --work-tree",
	"the lead's git merge origin/story/p",
	"an agent outside every swarm project, its board P, git merge origin/story/p",
	"an agent outside every swarm project, its board P, cd x; ls",
	"an agent outside every swarm project, its board P, kill -STOP 1234",
	"git clean -fdx with only an ignored .swarm/ file", "git reset --hard story/n with an untracked story file",
	"git restore -s story/n board/stories/new.md over the untracked file",
	"git restore --pathspec-from-file=/rec/paths with an unstaged change",
	"git reset --hard in a worktree with the same changes", "git reset --hard in a project with no .claude/swarm/config",
	"git clean -fd with more untracked files than a refusal names",
}

func lossrulesLoad(t *testing.T) lossrulesRecord {
	t.Helper()
	raw, err := os.ReadFile("testdata/lossrules.json")
	if err != nil {
		t.Fatal(err)
	}
	var rec lossrulesRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatal(err)
	}
	return rec
}

// lossrulesStore is checkoutStore with IsFile, which main_drops asks.
type lossrulesStore struct{ *checkoutStore }

func (s lossrulesStore) IsFile(p string) bool {
	info, err := s.Stat(p)
	return err == nil && info.Mode().IsRegular()
}

// lossrulesStack gives the Python's _stack-allow checks back in their order as StackRefusal, failing a
// check that is not the next one the Python ran: the binary's output on a refusal, nothing on a pass, and
// an error where the binary could not run or exited otherwise, which the Python let through.
type lossrulesStack struct {
	t     *testing.T
	calls []lossrulesStackCall
	ran   int
}

func (s *lossrulesStack) refusal(project, branch string, words []string) (string, error) {
	s.t.Helper()
	s.ran++
	if s.ran > len(s.calls) {
		s.t.Errorf("check %d, %s %s %q, is past the %d the Python ran", s.ran, project, branch, words, len(s.calls))
		return "", errors.New("no such check")
	}
	want := s.calls[s.ran-1]
	if project != want.Project || branch != want.Branch || !slices.Equal(words, want.Words) {
		s.t.Errorf("check %d is %s %q %q, the Python's was %s %q %q", s.ran, project, branch, words, want.Project, want.Branch, want.Words)
	}
	switch {
	case want.NoStart:
		return "", errors.New("the binary could not run")
	case want.Code == lossrulesStackRefused:
		return PyStrip(want.Stdout), nil
	case want.Code != 0:
		return "", fmt.Errorf("the check exited %d", want.Code)
	}
	return "", nil
}

// lossrulesRun is the record's lookups, which every case's call reads.
type lossrulesRun struct {
	rec   lossrulesRecord
	store iface.Store
}

// call is c's Call, with git from repo and the stack checks from stack.
func (r lossrulesRun) call(c lossrulesCase, repo iface.Repo, stack *lossrulesStack) Call {
	return Call{
		Code: c.Code, Cwd: c.Cwd, Agent: c.Agent, Board: c.Board, StoriesOnly: c.StoriesOnly,
		StopNumbers: r.rec.StopNumbers, StackRefusal: stack.refusal, Repo: repo, Store: r.store,
		Env:      func(name string) (string, bool) { v, ok := r.rec.Env[name]; return v, ok },
		UserHome: func(string) (string, bool) { return "", false },
	}
}

func lossrulesRunner(t *testing.T) lossrulesRun {
	rec := lossrulesLoad(t)
	return lossrulesRun{rec: rec, store: lossrulesStore{newCheckoutStore(rec.checkoutRecord)}}
}

// lossrulesVerdict fails t unless err is c's verdict: the Python's Unsafe message, its error's class, or
// a pass.
func lossrulesVerdict(t *testing.T, c lossrulesCase, err error) {
	t.Helper()
	u, refused := errors.AsType[*Unsafe](err)
	switch {
	case c.Error != "":
		if refused || checkoutClass(err) != c.Error {
			t.Errorf("got %v, the Python raised %s", err, c.Error)
		}
	case c.Message != "":
		if !refused || u.Error() != c.Message {
			t.Errorf("got %v\nthe Python refused it: %s", err, c.Message)
		}
	case err != nil:
		t.Errorf("got %v, the Python passed it", err)
	}
}

// TestLossrulesRecorded: the rule gives each recorded case the Python's verdict, with the same git calls
// and stack checks in the same order, and the corpus holds every case the story names.
func TestLossrulesRecorded(t *testing.T) {
	run := lossrulesRunner(t)
	names := map[string]bool{}
	for _, c := range run.rec.Cases {
		names[c.Name] = true
		t.Run(c.Name, func(t *testing.T) {
			repo := &checkoutRepo{t: t, calls: c.Git}
			stack := &lossrulesStack{t: t, calls: c.Stack}
			err := lossrulesCheck(run.call(c, repo, stack))
			if repo.ran != len(c.Git) || stack.ran != len(c.Stack) {
				t.Errorf("Go made %d git calls and %d stack checks, the Python %d and %d", repo.ran, stack.ran, len(c.Git), len(c.Stack))
			}
			lossrulesVerdict(t, c, err)
		})
	}
	for _, name := range lossrulesRequired {
		if !names[name] {
			t.Errorf("testdata/lossrules.json holds no case %q", name)
		}
	}
}

// TestLossrulesBoundCut: a git the bound cuts, at any call of any case, the story-branch rule's
// included, gives ErrGitBound out of the rule and runs no git after it.
func TestLossrulesBoundCut(t *testing.T) {
	run := lossrulesRunner(t)
	story := 0
	for _, c := range run.rec.Cases {
		if len(c.Stack) > 0 {
			story += len(c.Git)
		}
		t.Run(c.Name, func(t *testing.T) {
			for k := 1; k <= len(c.Git); k++ {
				repo := &checkoutRepo{t: t, calls: c.Git, cut: k}
				err := lossrulesCheck(run.call(c, repo, &lossrulesStack{t: t, calls: c.Stack}))
				if !errors.Is(err, ErrGitBound) || repo.ran != k {
					t.Errorf("git call %d cut: error %v after %d git calls, want ErrGitBound after %d", k, err, repo.ran, k)
				}
			}
		})
	}
	if story == 0 {
		t.Error("no story-branch case had a git call to cut")
	}
}

// TestLossrulesRegistered: lose-work is registered failing open, so Rules puts it after the merge rule
// whatever the order of the files' inits, and its Check is this file's rule.
func TestLossrulesRegistered(t *testing.T) {
	i := slices.IndexFunc(rulesRegistered, func(r Rule) bool { return r.Name == RulesLoseWork })
	if i < 0 {
		t.Fatal("no lose-work rule is registered")
	}
	loss := rulesRegistered[i]
	rulesSwap(t)
	register(loss)
	register(Rule{Name: RulesMerge, FailClosed: true})
	if got, want := rulesNames(Rules()), []string{RulesMerge, RulesLoseWork}; !slices.Equal(got, want) {
		t.Errorf("Rules() gave %v, want %v", got, want)
	}
	if u, ok := errors.AsType[*Unsafe](loss.Check(Call{Code: "cd x; ls", Cwd: "/w"})); !ok || u.Form() != "cd before ;" {
		t.Errorf("the registered rule gave %v on cd x; ls, want cd before ;", u)
	}
}

// TestLossrulesStopNumbers: the kill rule hands StopKill the Call's stop signal numbers, in the lead's
// session and an agent's.
func TestLossrulesStopNumbers(t *testing.T) {
	for _, c := range []struct {
		numbers []int
		agent   bool
		want    string
	}{{nil, false, ""}, {[]int{99}, false, StopFormSignal}, {[]int{99}, true, StopFormSignal}, {[]int{98}, true, ""}} {
		err := lossrulesCheck(Call{Code: "kill -99 1234", Cwd: "/w", Agent: c.agent, StopNumbers: c.numbers, Repo: &checkoutRepo{t: t}})
		form := ""
		if u, ok := errors.AsType[*Unsafe](err); ok {
			form = u.Form()
		}
		if form != c.want || (form == "" && err != nil) {
			t.Errorf("kill -99 1234 with stop numbers %v, agent %t: got %v, want %q", c.numbers, c.agent, err, c.want)
		}
	}
}

// TestLossrulesStoriesOnly: under StoriesOnly the story-branch rule alone runs, so an agent's kill, cd
// before ; and gh pr checks loop pass there, and a merge of another story's branch does not.
func TestLossrulesStoriesOnly(t *testing.T) {
	store := lossrulesStore{newCheckoutStore(checkoutRecord{Dirs: []string{"/w", "/b"}})}
	none := func(string) (string, bool) { return "", false }
	for code, form := range map[string]string{
		"kill -STOP 1234": StopFormSignal, "cd x; ls": "cd before ;", "gh pr checks 271 --watch": "gh pr checks loop",
	} {
		for _, only := range []bool{false, true} {
			err := lossrulesCheck(Call{Code: code, Cwd: "/w", Agent: true, StoriesOnly: only, Repo: &checkoutRepo{t: t}, Store: store, Env: none, UserHome: none})
			u, ok := errors.AsType[*Unsafe](err)
			if only && err != nil || !only && (!ok || u.Form() != form) {
				t.Errorf("an agent's %s, stories only %t: got %v", code, only, err)
			}
		}
	}
	var asked [][]string
	branch := checkoutCall{Dir: "/w", Args: []string{"symbolic-ref", "--quiet", "--short", "HEAD"}, Stdout: "story/x\n"}
	err := lossrulesCheck(Call{
		Code: "git merge origin/story/p", Cwd: "/w", Agent: true, StoriesOnly: true, Board: "/b", Store: store, Env: none, UserHome: none,
		Repo: &checkoutRepo{t: t, calls: []checkoutCall{branch}},
		StackRefusal: func(project, branch string, words []string) (string, error) {
			asked = append(asked, append([]string{project, branch}, words...))
			return "refused", nil
		},
	})
	if u, ok := errors.AsType[*Unsafe](err); !ok || u.Form() != "merge of another story's branch" {
		t.Errorf("an agent's git merge origin/story/p, stories only: got %v, want it refused", err)
	}
	if want := [][]string{{"/b", "story/x", "merge", "origin/story/p"}}; !slices.EqualFunc(asked, want, slices.Equal) {
		t.Errorf("StackRefusal was asked %q, want %q", asked, want)
	}
}

// lossrulesEveryFile is a store where every path is a file, so a checkout there has whatever script a rule
// could look for, the deleted test selector's too.
type lossrulesEveryFile struct{ iface.Store }

func (lossrulesEveryFile) IsFile(string) bool { return true }

// TestLossrulesMakeTestPasses: an agent's bare make test passes, whatever scripts its checkout has. If the
// guard refuses one again for a file it finds there, as it did where the test selector was, this goes red.
func TestLossrulesMakeTestPasses(t *testing.T) {
	none := func(string) (string, bool) { return "", false }
	for _, code := range []string{"make test", "make -C /w test", "timeout 600 make test"} {
		err := lossrulesCheck(Call{Code: code, Cwd: "/w", Agent: true, Repo: &checkoutRepo{t: t}, Store: lossrulesEveryFile{}, Env: none, UserHome: none})
		if err != nil {
			t.Errorf("an agent's %s: got %v, want it passed", code, err)
		}
	}
}

// lossrulesProject makes a swarm project under a new temp folder, as init leaves one: a main checkout
// main with .claude/swarm/config and a tracked f changed since its commit, a worktree wt whose f has
// the same change, and a folder out in no project and no git. It gives the temp folder.
func lossrulesProject(t *testing.T) string {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull) // no signing, hooks or other settings of the user's
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := t.TempDir()
	for _, d := range []string{"main/.claude/swarm", "out"} {
		if err := os.MkdirAll(root+"/"+d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	lossrulesWrite(t, root+"/main/.claude/swarm/config", "merge = human\n")
	lossrulesWrite(t, root+"/main/f", "a\n")
	for _, args := range [][]string{
		{"-C", root + "/main", "init", "-q"}, {"-C", root + "/main", "add", "."},
		{"-C", root + "/main", "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "init"},
		{"-C", root + "/main", "worktree", "add", "-q", root + "/wt", "-b", "story/w"},
	} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %q: %v\n%s", args, err, out)
		}
	}
	lossrulesWrite(t, root+"/main/f", "edit\n")
	lossrulesWrite(t, root+"/wt/f", "edit\n")
	lossrulesWrite(t, root+"/main/new", "untracked\n")
	return root
}

func lossrulesWrite(t *testing.T, p, text string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// From a cwd in no project, a cd into a swarm project's main checkout counts as being there: the
// call's git that drops work there is refused, through the hook's Run with the real rules, real git
// and the real files. If Run read the project from the call's cwd alone, the refusals go red; if it
// read one where no cd goes, the passes do.
func TestLossrulesCdFromOutside(t *testing.T) {
	root := lossrulesProject(t)
	main, wt := root+"/main", root+"/wt"
	none := func(string) (string, bool) { return "", false }
	for _, c := range []struct {
		name, agent, code, want string
	}{
		{"the lead's git reset --hard", "", "cd " + main + " || exit 1 && git reset --hard", "git reset --hard would drop work in the main checkout"},
		{"the lead's git checkout -- f", "", "cd " + main + " || exit 1 && git checkout -- f", "git checkout over uncommitted changes"},
		{"the lead's git clean -fd", "", "cd " + main + " || exit 1 && git clean -fd", "git clean would drop work in the main checkout"},
		{"a cd through a folder outside first", "", "cd " + root + "/out || exit 1 && cd ../main || exit 1 && git reset --hard", "git reset --hard would drop work in the main checkout"},
		{"an agent's git stash", "pg-x", "cd " + main + " || exit 1 && git stash", "git stash in the main checkout"},
		{"the lead's git reset --hard in a worktree", "", "cd " + wt + " && git reset --hard", ""},
		{"the lead's git reset --hard with no cd", "", "git reset --hard", ""},
		{"the lead's git -C main reset --hard with no cd", "", "git -C " + main + " reset --hard", ""},
		{"a cd in $( ) only", "", "x=$(cd " + main + " && pwd) && git reset --hard", ""},
		{"a cd - back out", "", "cd - && git reset --hard", ""},
	} {
		deps := RunDeps{Repo: git.Repo{}, Store: store.Files{}, Env: none, UserHome: none, Agent: c.agent}
		got := Run(CallRead{Code: c.code, IsCode: true, Cwd: root + "/out"}, nil, false, Rules(), deps)
		want := RunVerdict{}
		if c.want != "" {
			want = RunVerdict{Code: RunRefused, Outcome: "guard-blocked: " + c.want}
		}
		if got.Code != want.Code || got.Outcome != want.Outcome {
			t.Errorf("%s: %s from %s/out gave exit %d, %q (%s); want %d, %q", c.name, c.code, root, got.Code, got.Outcome, got.Message, want.Code, want.Outcome)
		}
	}
}
