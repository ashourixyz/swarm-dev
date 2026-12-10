package mergeins

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// gitFile holds the cases, each with what flow_merge_ins.py's origin, base_merge, missing and cause,
// and its main loop's fetched line, gave on each step, every git call quiet_git made and what git
// answered, recorded once by python3 and git (the versions it names) over temp repos. The temp root
// is /tmp/mergeins in the file; nothing here reads it.
const gitFile = "testdata/git.json"

// gitSSH is the GIT_SSH_COMMAND the recording ran under, so BatchSSH reads no core.sshCommand.
const gitSSH = "ssh"

// gitData is the recording.
type gitData struct {
	Python string        `json:"python"`
	Git    string        `json:"git"`
	Cases  []gitRecorded `json:"cases"`
}

// gitRecorded is one case: its steps, what each gave, the git calls in order and the notes left.
type gitRecorded struct {
	Name    string            `json:"name"`
	Steps   []gitStep         `json:"steps"`
	Results []json.RawMessage `json:"results"`
	Calls   []gitCall         `json:"calls"`
	Notes   []string          `json:"notes"`
}

// gitStep is one step: Do names it (origin, base_merge, pr for the main loop's fetched line, missing
// for the last pr's PR, or cause), and the rest are its arguments.
type gitStep struct {
	Do       string `json:"do"`
	Root     string `json:"root"`
	Repo     string `json:"repo"`
	N        string `json:"n"`
	Oid      string `json:"oid"`
	Headline string `json:"headline"`
	Base     string `json:"base"`
}

// gitCall is one git run quiet_git made: where, its arguments and bound, the two variables that keep
// it from prompting, whether its stdin was /dev/null, and what git gave.
type gitCall struct {
	Dir          string            `json:"dir"`
	Args         []string          `json:"args"`
	Seconds      int               `json:"seconds"`
	Env          map[string]string `json:"env"`
	StdinDevnull bool              `json:"stdin_devnull"`
	Code         int               `json:"code"`
	Stdout       string            `json:"stdout"`
	Stderr       string            `json:"stderr"`
	TimedOut     bool              `json:"timed_out"`
}

// errGitReplay is the double's answer to a call the recording does not have next.
var errGitReplay = errors.New("not the call the recording has next")

// gitReplay is an iface.Repo that answers each Run with the recording's next call, once it is the
// same call: the same folder and arguments, the recorded bound, no stdin and the no-prompt
// variables. It starts no git.
type gitReplay struct {
	t     *testing.T
	calls []gitCall
	next  int
}

func (r *gitReplay) Run(call iface.GitCall) (iface.GitResult, error) {
	r.t.Helper()
	if call.Bound <= 0 {
		r.t.Errorf("git %v went out with Bound %v", call.Args, call.Bound)
		return iface.GitResult{}, errGitReplay
	}
	if r.next >= len(r.calls) {
		r.t.Errorf("git -C %s %q: the recording has no more calls", call.Dir, call.Args)
		return iface.GitResult{}, errGitReplay
	}
	want := r.calls[r.next]
	r.next++
	if call.Dir != want.Dir || !slices.Equal(call.Args, want.Args) {
		r.t.Errorf("git -C %s %q, want git -C %s %q", call.Dir, call.Args, want.Dir, want.Args)
		return iface.GitResult{}, errGitReplay
	}
	if bound := time.Duration(want.Seconds) * time.Second; call.Bound != bound {
		r.t.Errorf("git %q: Bound %v, want %v", call.Args, call.Bound, bound)
	}
	if call.Stdin != "" || !want.StdinDevnull {
		r.t.Errorf("git %q: stdin %q (recorded from /dev/null: %v), want none", call.Args, call.Stdin, want.StdinDevnull)
	}
	for k, v := range want.Env {
		if !slices.Contains(call.Env, k+"="+v) {
			r.t.Errorf("git %q: Env %q has no %s=%s", call.Args, call.Env, k, v)
		}
	}
	return iface.GitResult{Code: want.Code, Stdout: want.Stdout, Stderr: want.Stderr, TimedOut: want.TimedOut}, nil
}

func (r *gitReplay) RunSigner(call iface.SignerCall) (iface.SignerResult, error) {
	r.t.Errorf("merge_ins ran a signer: %q", call.Argv)
	return iface.SignerResult{}, errGitReplay
}

func (r *gitReplay) LookPath(name string) (string, error) {
	r.t.Errorf("merge_ins looked up %s", name)
	return "", errGitReplay
}

func (r *gitReplay) Probe(probe iface.Probe, _ time.Duration) (bool, error) {
	r.t.Errorf("merge_ins ran probe %d", probe)
	return false, errGitReplay
}

// If merge_ins' git reads drift from flow_merge_ins.py's, a step's result, the calls git sees or the
// notes stop matching what python3 recorded, and this goes red. Among them, it goes red when:
//   - merge-tree's exit 1 reads as a clean merge, or its files are not sorted once each;
//   - a hand fix off the PR's paths (another strategy's clean merge) counts as a conflict, or one on
//     them does not;
//   - a diff that fails does not leave the merge-in unread, or the second diff runs after it;
//   - a PR's head is fetched twice, or from an origin that is not the PR's repo, or a fetch that
//     worked leaves no note;
//   - a call goes out with no bound, another bound than quiet_git's, a stdin or a prompt;
//   - an origin, a parent count, or a headline reads otherwise than Python reads it.
func TestGitAsPythonRecorded(t *testing.T) {
	raw, err := os.ReadFile(gitFile)
	if err != nil {
		t.Fatal(err)
	}
	var data gitData
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatalf("%s: %v", gitFile, err)
	}
	if len(data.Cases) == 0 {
		t.Fatalf("%s has no cases", gitFile)
	}
	t.Logf("recorded with python3 %s and %s", data.Python, data.Git)
	t.Setenv("GIT_SSH_COMMAND", gitSSH)
	for _, c := range data.Cases {
		t.Run(c.Name, func(t *testing.T) {
			if len(c.Results) != len(c.Steps) {
				t.Fatalf("%d results for %d steps", len(c.Results), len(c.Steps))
			}
			replay := &gitReplay{t: t, calls: c.Calls}
			g := NewGit(replay)
			var pr *GitPR
			for i, s := range c.Steps {
				gitRunStep(t, g, &pr, s, c.Results[i])
			}
			if replay.next != len(c.Calls) {
				t.Errorf("made %d of the %d git calls recorded; the first missed is %q",
					replay.next, len(c.Calls), c.Calls[replay.next].Args)
			}
			if !slices.Equal(g.Notes, c.Notes) {
				t.Errorf("notes %q, want %q", g.Notes, c.Notes)
			}
		})
	}
}

// gitRunStep runs step s through g, with *pr the PR the last pr step made, and checks what it gave
// against what Python gave.
func gitRunStep(t *testing.T, g *Git, pr **GitPR, s gitStep, want json.RawMessage) {
	t.Helper()
	var got any
	var err error
	switch s.Do {
	case "origin":
		got, err = g.Origin(s.Root)
	case "base_merge":
		got = BaseMerge(s.Headline, s.Base)
	case "pr":
		*pr, err = g.PR(s.Root, s.Repo, s.N)
	case "missing":
		var why string
		why, err = g.Missing(*pr, s.Oid)
		if why != "" {
			got = why // Python's None once the sha is there
		}
	case "cause":
		var c GitCause
		c, err = g.Cause(s.Root, s.Oid)
		got = []any{c.Cause, gitOrEmpty(c.Files), c.Why}
	default:
		t.Fatalf("a step %q", s.Do)
	}
	if err != nil {
		t.Errorf("%s %+v: %v", s.Do, s, err)
		return
	}
	gotJSON, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var a, b any
	if err := json.Unmarshal(gotJSON, &a); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(want, &b); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Errorf("%s %+v gave %s, want %s", s.Do, s, gotJSON, want)
	}
}

// gitOrEmpty is files, or an empty list for none, as Python's [] dumps.
func gitOrEmpty(files []string) []string {
	if files == nil {
		return []string{}
	}
	return files
}
