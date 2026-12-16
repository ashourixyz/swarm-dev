package waitpr

import (
	"testing"
)

// Each want below is the line bash's wait_pr printed for the same arguments and settings, recorded
// with the commands in the PR that added this file (swarm.sh wait-pr under a gh stub).

const argsTestURL = "https://github.com/o/r/pull/7"

// argsTestEnv is a getenv over env.
func argsTestEnv(env map[string]string) func(string) string {
	return func(k string) string { return env[k] }
}

// argsTestLine is the line wait_pr_fail prints for err.
func argsTestLine(err error) string {
	if err == nil {
		return "<no error>"
	}
	return "swarm: wait-pr: " + err.Error()
}

func TestParseArgsUsageErrors(t *testing.T) {
	usage := "swarm: wait-pr: usage: swarm.sh wait-pr [--timeout <seconds>] [--head <sha>] <pr-url>"
	notSHA := func(v string) string {
		return "swarm: wait-pr: --head '" + v + "' is not a commit SHA (7 to 40 hex digits); usage: swarm.sh wait-pr [--timeout <seconds>] [--head <sha>] <pr-url>"
	}
	sha := "1111111111111111111111111111111111111111"
	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"no args", nil, usage},
		{"bad url", []string{"https://github.com/o/r/issues/7"}, usage},
		{"two urls", []string{argsTestURL, argsTestURL}, usage},
		{"timeout not digits", []string{"--timeout", "1m", argsTestURL}, usage},
		{"timeout last", []string{"--timeout"}, usage},
		{"head upper", []string{"--head", "ABCDEF1", argsTestURL}, notSHA("ABCDEF1")},
		{"head 6, after a good one", []string{"--head", "abcdef1", "--head", "abcdef", argsTestURL}, notSHA("abcdef")},
		{"head 41", []string{"--head", sha + "1", argsTestURL}, notSHA(sha + "1")},
		{"head last", []string{"--timeout", "5", "--head"}, notSHA("")},
		{"head checked before timeout", []string{"--timeout", "x", "--head", "zz", argsTestURL}, notSHA("zz")},
	} {
		_, err := ParseArgs(c.args, argsTestEnv(nil))
		if got := argsTestLine(err); got != c.want {
			t.Errorf("%s: ParseArgs(%q):\n got %q\nwant %q", c.name, c.args, got, c.want)
		}
	}
}

func TestParseArgsBadSettings(t *testing.T) {
	for _, name := range []string{"SWARM_MERGE_CI_SECONDS", "SWARM_WAIT_PR_GRACE", "SWARM_MERGE_POLL", "SWARM_WAIT_PR_RETRY", "SWARM_WAIT_PR_POLL_MAX"} {
		// A bad setting is checked before the arguments: --head zz would fail too.
		_, err := ParseArgs([]string{"--head", "zz", argsTestURL}, argsTestEnv(map[string]string{name: "20s"}))
		want := "swarm: wait-pr: " + name + " is '20s', not whole seconds"
		if got := argsTestLine(err); got != want {
			t.Errorf("%s=20s: got %q, want %q", name, got, want)
		}
	}
	// The first bad one in wait_pr's order is named.
	_, err := ParseArgs([]string{argsTestURL}, argsTestEnv(map[string]string{"SWARM_WAIT_PR_POLL_MAX": "-1", "SWARM_WAIT_PR_GRACE": "1.5"}))
	if got, want := argsTestLine(err), "swarm: wait-pr: SWARM_WAIT_PR_GRACE is '1.5', not whole seconds"; got != want {
		t.Errorf("two bad settings: got %q, want %q", got, want)
	}
}

func TestParseArgsBase10(t *testing.T) {
	// bash ran --timeout 09 to green, and SWARM_WAIT_PR_GRACE=09 held a behind head 9s and more: $((09))
	// would have failed as octal. 99999999999999999999 is bash's $((10#...)) wrapped past 64 bits.
	env := map[string]string{"SWARM_WAIT_PR_GRACE": "09", "SWARM_MERGE_POLL": "010", "SWARM_WAIT_PR_RETRY": "0", "SWARM_WAIT_PR_POLL_MAX": "99999999999999999999"}
	a, err := ParseArgs([]string{"--timeout", "09", argsTestURL}, argsTestEnv(env))
	if err != nil {
		t.Fatalf("--timeout 09: %v", err)
	}
	want := Args{URL: argsTestURL, Repo: "o/r", N: "7", Limit: 9, Bounded: true, Grace: 9, Poll: 10, Retry: 0, Cap: 7766279631452241919}
	if a != want {
		t.Errorf("--timeout 09:\n got %+v\nwant %+v", a, want)
	}
	a, err = ParseArgs([]string{argsTestURL}, argsTestEnv(map[string]string{"SWARM_MERGE_CI_SECONDS": "08"}))
	if err != nil || a.Limit != 8 || a.Bounded {
		t.Errorf("SWARM_MERGE_CI_SECONDS=08: got %+v, %v; want Limit 8, not bounded", a, err)
	}
}

func TestParseArgsDefaultsAndRepeats(t *testing.T) {
	a, err := ParseArgs([]string{argsTestURL}, argsTestEnv(nil))
	want := Args{URL: argsTestURL, Repo: "o/r", N: "7", Limit: 1800, Grace: 300, Poll: 20, Retry: 60, Cap: 120}
	if err != nil || a != want {
		t.Errorf("defaults: got %+v, %v; want %+v", a, err, want)
	}
	// The empty setting is unset, as ${SWARM_MERGE_POLL:-20} reads it.
	a, err = ParseArgs([]string{"--timeout", "5", "--head", "abcdef1", "--timeout", "7", "--head", "2222222", "https://github.com/a.b/c_d-e/pull/42"},
		argsTestEnv(map[string]string{"SWARM_MERGE_POLL": "", "SWARM_MERGE_CI_SECONDS": "60"}))
	want = Args{URL: "https://github.com/a.b/c_d-e/pull/42", Repo: "a.b/c_d-e", N: "42", Want: "2222222", Limit: 7, Bounded: true, Grace: 300, Poll: 20, Retry: 60, Cap: 120}
	if err != nil || a != want {
		t.Errorf("repeats: got %+v, %v; want %+v", a, err, want)
	}
}
