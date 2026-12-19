package waitagent

import (
	"context"
	"errors"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The wanted values in this file are what bin/lib/agents.sh's nudge_reason, login_incident, usage_event
// and model_stuck printed over the same input, run under macOS's bash 3.2 with gh a stub that ran its -q
// filter through jq.

const (
	rulesOrigin  = "git@github.com:o/p.git"
	rulesBacklog = "conduct-backlog-proj-abc123"
	rulesGhBound = 30 * time.Second
)

// rulesRepo is git with origin, "" for a repo with none, logging each call.
type rulesRepo struct {
	iface.Repo
	origin string
	calls  []iface.GitCall
}

func (r *rulesRepo) Run(c iface.GitCall) (iface.GitResult, error) {
	r.calls = append(r.calls, c)
	if r.origin == "" {
		return iface.GitResult{Code: 2}, nil
	}
	return iface.GitResult{Stdout: r.origin + "\n"}, nil
}

// rulesHost is gh over a branch with PRs in states: it counts them as its -q filter does, leaving the
// closed ones out only when the filter says so. exit is its exit code, and it logs each call's args and
// its bound.
type rulesHost struct {
	states []string
	exit   int
	calls  [][]string
	bound  time.Duration
}

func (h *rulesHost) Run(ctx context.Context, args ...string) iface.GhResult {
	h.calls = append(h.calls, args)
	dl, _ := ctx.Deadline()
	h.bound = time.Until(dl).Round(time.Second)
	n := 0
	for _, s := range h.states {
		if s != "CLOSED" || !strings.Contains(args[len(args)-1], `select(.state != "CLOSED")`) {
			n++
		}
	}
	return iface.GhResult{Stdout: []byte(string(rune('0'+n)) + "\n"), Exit: h.exit}
}

// rulesNudgeDeps is a board with one story per front matter NudgeReason tells apart, each built by an
// agent of its own name.
func rulesNudgeDeps(r *rulesRepo, h *rulesHost) RulesNudgeDeps {
	fm := map[string]map[string]string{
		"s-code":   {"status": "ready", "kind": "code"},
		"s-docs":   {"status": "ready", "kind": "docs"},
		"s-chore":  {"status": "ready", "kind": "chore"},
		"s-none":   {"status": "ready"},
		"s-lead":   {"status": "ready", "kind": "lead"},
		"s-review": {"status": "review", "kind": "code"},
		"s-norepo": {"status": "ready", "kind": "code", "repo": "nosuch"},
	}
	var stories [][]string
	for _, slug := range slices.Sorted(maps.Keys(fm)) {
		stories = append(stories, []string{slug, slug, fm[slug]["status"], "-"})
	}
	return RulesNudgeDeps{
		Stories: stories,
		Board:   "/p/docs",
		FM: func(file, key string) string {
			return fm[strings.TrimSuffix(strings.TrimPrefix(file, "/p/docs/stories/"), ".md")][key]
		},
		RepoDir: func(name string) (string, error) {
			if name != "" {
				return "", errors.New("no repo at /r/" + name)
			}
			return "/p", nil
		},
		Repo:     r,
		GitBound: pastBound,
		Host:     h,
		GhBound:  rulesGhBound,
	}
}

// If NudgeReason counts a closed PR, nudges past an open or merged one, a failed gh, a story in review or
// of kind lead, or a name with no story, or changes its line, this goes red.
func TestNudgeReason(t *testing.T) {
	for _, c := range []struct {
		name   string
		states []string
		exit   int
		slug   string // the story its line names, "" for no nudge
	}{
		{"s-code", nil, 0, "s-code"},
		{"s-code", []string{"CLOSED"}, 0, "s-code"},
		{"s-code", []string{"OPEN"}, 0, ""},
		{"s-code", []string{"MERGED"}, 0, ""},
		{"s-code", []string{"CLOSED", "OPEN"}, 0, ""},
		{"s-code", nil, 1, ""},
		{"s-code", nil, -1, ""},
		{"s-docs", nil, 0, "s-docs"},
		{"s-chore", nil, 0, "s-chore"},
		{"s-none", nil, 0, "s-none"},
		{"s-lead", nil, 0, ""},
		{"s-review", nil, 0, ""},
		{"s-norepo", nil, 0, ""},
		{"s-code-done2", nil, 0, "s-code"},
		{"conduct-e", nil, 0, ""},
	} {
		want := ""
		if c.slug != "" {
			want = "you are idle and story/" + c.slug + " has no PR"
		}
		h := &rulesHost{states: c.states, exit: c.exit}
		got, ok := NudgeReason(c.name, rulesNudgeDeps(&rulesRepo{origin: rulesOrigin}, h))
		if got != want || ok != (want != "") {
			t.Errorf("NudgeReason(%s) with PRs %v, gh exit %d = %q, %v; want %q", c.name, c.states, c.exit, got, ok, want)
		}
	}
}

// If NudgeReason asks gh another question, leaves a call without its bound, or asks gh with no origin,
// this goes red.
func TestNudgeReasonCalls(t *testing.T) {
	r, h := &rulesRepo{origin: rulesOrigin}, &rulesHost{}
	NudgeReason("s-code", rulesNudgeDeps(r, h))
	gitWant := []iface.GitCall{{Dir: "/p", Bound: pastBound, Args: []string{"remote", "get-url", "origin"}}}
	if !slices.EqualFunc(r.calls, gitWant, pastSameCall) {
		t.Errorf("git calls = %+v, want %+v", r.calls, gitWant)
	}
	want := []string{"pr", "list", "-R", rulesOrigin, "--head", "story/s-code", "--state", "all", "--json", "state",
		"-q", `[.[] | select(.state != "CLOSED")] | length`}
	if len(h.calls) != 1 || !slices.Equal(h.calls[0], want) || h.bound != rulesGhBound {
		t.Errorf("gh calls = %q within %v, want one of %q within %v", h.calls, h.bound, want, rulesGhBound)
	}
	h = &rulesHost{}
	if got, ok := NudgeReason("s-code", rulesNudgeDeps(&rulesRepo{}, h)); ok || len(h.calls) != 0 {
		t.Errorf("NudgeReason with no origin = %q, %v after gh calls %q; want none", got, ok, h.calls)
	}
}

// rulesLoginOpen are the targets in rulesLoginRows whose login incident is still open, so bash's
// login_incident logged nothing for them; it logged one for every other target.
var rulesLoginOpen = []string{
	"conduct---backlog", "conduct-zzep2", "review-zzself", "zzlogin-again", "zzlogin-auto-denied", "zzlogin-kept",
	"zzlogin-model-error", "zzlogin-noted", "zzlogin-open", "zzlogin-other", "zzlogin-refused", "zzlogin-sign-blocked",
	"zzlogin-sign-clear", "zzlogin-stalled",
}

// rulesLoginRows is the events.tsv sample tests/events_tail_agents_test.sh reads, then login_rows.tsv's
// rows for what it lacks: one target per way a login episode ends or stays open. tail goes on every row.
func rulesLoginRows(t *testing.T, tail string) string {
	t.Helper()
	var b strings.Builder
	for _, f := range []string{"../../tests/fixtures/events/v0.29.1-sample.tsv", "testdata/rules/login_rows.tsv"} {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for line := range strings.Lines(string(data)) {
			b.WriteString(strings.TrimSuffix(line, "\n") + tail + "\n")
		}
	}
	return b.String()
}

// rulesLogged is what LoginIncident logs for name: each call's name and line.
func rulesLogged(events, name string) []string {
	var got []string
	LoginIncident(events, name, rulesBacklog, func(name, line string) { got = append(got, name+" "+line) })
	return got
}

// If a tell:note, a refused tell or another incident kind ends an episode, an ok tell or start does not,
// a name is matched uncut, the backlog's conductor is read as conduct-<epic>, or a key=value tail changes
// any answer, this goes red.
func TestLoginIncident(t *testing.T) {
	for _, tail := range []string{"", " ~~ k=v"} {
		events := rulesLoginRows(t, tail)
		seen := map[string]bool{}
		for line := range strings.Lines(events) {
			seen[strings.Split(line, "\t")[2]] = true
		}
		for _, name := range rulesLoginOpen {
			if !seen[name] {
				t.Errorf("no row of target %s", name)
			}
		}
		for name := range seen {
			want := []string{name + " login: Login expired"}
			if slices.Contains(rulesLoginOpen, name) {
				want = nil
			}
			if got := rulesLogged(events, name); !slices.Equal(got, want) {
				t.Errorf("tail %q: LoginIncident(%s) logged %q, want %q", tail, name, got, want)
			}
		}
	}
	if got := rulesLogged("", "s1"); len(got) != 1 {
		t.Errorf("LoginIncident with no events logged %q, want one line", got)
	}
}

// If UsageEvent logs a second event while name's newest row is one, or misses the next after another
// event of name's, this goes red.
func TestUsageEvent(t *testing.T) {
	events := "t\tusage-limit\tother\t-\tok\n"
	log := func(kind, name string) { events += "t\t" + kind + "\t" + name + "\t-\tok\n" }
	for i, want := range []int{1, 1, 2} {
		if i == 2 {
			log("tell:note", "uu")
		}
		log("usage-limit", "other")
		UsageEvent(events, "uu", log)
		if got := strings.Count(events, "usage-limit\tuu\t"); got != want {
			t.Errorf("after call %d: %d usage-limit events for uu, want %d", i+1, got, want)
		}
	}
}

// If ModelStuck keeps more or less than 200 bytes of the line, or cuts a short one, this goes red.
func TestModelStuck(t *testing.T) {
	ten := "abcdefghij"
	for line, want := range map[string]string{
		strings.Repeat(ten, 30): "stuck: model error (" + strings.Repeat(ten, 20) + ")",
		"x y":                   "stuck: model error (x y)",
		"":                      "stuck: model error ()",
	} {
		if got := ModelStuck(line); got != want {
			t.Errorf("ModelStuck(%q) = %q, want %q", line, got, want)
		}
	}
}
