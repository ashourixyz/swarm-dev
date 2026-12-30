package brief

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/conductor"
	"github.com/redscaresu/swarm-dev/internal/guard"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/notes"
	"github.com/redscaresu/swarm-dev/internal/pathhash"
)

// guardFormsUntried is the exit a form has that is no guard matter: whether Claude Code prompts on a
// delete by variable is its own to say.
const guardFormsUntried = -1

// guardForm is one backquoted form of the guard rule, with a bare swarm.sh for the path and project a
// brief writes, and the guard's exit on it.
type guardForm struct {
	text string
	exit int
}

var (
	// guardFormsRule is GuardRule's text in a brief, from its first sentence to its last.
	guardFormsRule = regexp.MustCompile(`The plugin's guard hook checks each Bash call.*stopped one on a prompt\.`)
	// guardFormsQuoted is one backquoted form.
	guardFormsQuoted = regexp.MustCompile("`([^`]*)`")
	// guardFormsSwarm is swarm.sh as a brief writes it: its path, and the project before it.
	guardFormsSwarm = regexp.MustCompile(`^(SWARM_PROJECT=\S+ )?\S*swarm\.sh\b`)
)

// guardFormsProject is a git repo with a swarm config and a folder sub, where the guard judges a call. No
// path in it may say merge, or every call would, so no test here has the word in its name.
func guardFormsProject(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "proj")
	storyWrite(t, root, map[string]string{".claude/swarm/config": "", "sub/f": ""})
	if got, err := (git.Repo{}).Run(iface.GitCall{Dir: root, Bound: time.Minute, Args: []string{"init", "-q"}}); err != nil || got.Code != 0 {
		t.Fatalf("git init: %v, exit %d: %s", err, got.Code, got.Stderr)
	}
	return root
}

// guardFormsExit is the guard's exit on code as agent s1's Bash call from project, with every rule it has.
func guardFormsExit(project, code string) int {
	none := func(string) (string, bool) { return "", false }
	return guard.Run(guard.CallRead{Code: code, IsCode: true, Cwd: project}, nil, strings.Contains(code, "merge"), guard.Rules(),
		guard.RunDeps{Repo: git.Repo{}, Store: store.Files{}, Env: none, UserHome: none, Agent: "s1"}).Code
}

// guardFormsFilled is form as an agent would run it: its placeholders filled, and the heredoc a PR body
// that mentions a merge.
func guardFormsFilled(project, form string) string {
	form = strings.NewReplacer("<dir>", project+"/sub", "<command>", "make check", "<PR URL>", "https://github.com/o/r/pull/7",
		"<slug>", "s1", "<sha>", "abc1234", "<absolute path>", project+"/scratch").Replace(form)
	if strings.HasPrefix(form, "--body") {
		form = "gh pr create --title t " + strings.NewReplacer(" ... ", "\nit names gh pr merge\n", "EOF)", "EOF\n)").Replace(form)
	}
	return form
}

// guardFormsBrief is a brief that holds the guard rule: its text, whitespace flattened, and its own waits.
type guardFormsBrief struct {
	name, text string
	waits      []string
}

// guardFormsBriefs is every brief that holds the guard rule: the builder's under each merge setting, the
// review agent's and both conductors'.
func guardFormsBriefs(t *testing.T) (briefs []guardFormsBrief) {
	t.Helper()
	add := func(name, text string, waits ...string) {
		briefs = append(briefs, guardFormsBrief{name, storyRulesFlat(text), waits})
	}
	_, s, _ := storyFixture(t)
	for _, merge := range []string{"human", "agent"} {
		s.Merge = merge
		add("the builder's, merge = "+merge, storyBrief(t, s), "swarm.sh wait-pr --head <sha> <PR URL>")
	}
	review, _ := ReviewBrief(reviewTestIn(t, "", nil))
	add("the review agent's", review, "swarm.sh wait --stall <slug>", "swarm.sh wait --stall --past <sha> <slug>",
		"swarm.sh wait-pr <PR URL>", "swarm.sh wait-pr --head <sha> <PR URL>")
	for epic, watch := range map[string]string{"e": "--epic e", conductMergeBacklogArg: "--backlog"} {
		in := conductInput(t, conductCase{epic: epic, settings: map[string]string{"merge": "agent"}})
		text, _ := ConductBrief(in, epic, conductInbox(in, epic))
		add("the conductor's, "+watch, text, "swarm.sh watch "+watch, "swarm.sh wait <slug>")
	}
	return briefs
}

// Each brief that tells an agent which commands the guard passes is right about it: the rule's backquoted
// forms are the ones listed here, in order, and the guard's own rules pass or refuse each as the brief
// says. If a brief loses the rule, shows a form the guard refuses, says never to write one it passes, or
// drops the guidance that is no command, this goes red.
func TestGuardFormsInEachBrief(t *testing.T) {
	project := guardFormsProject(t)
	for _, brief := range guardFormsBriefs(t) {
		rule := guardFormsRule.FindString(brief.text)
		if rule == "" {
			t.Errorf("%s brief has no guard rule", brief.name)
			continue
		}
		want := []guardForm{
			{"cd <dir> || exit 1 && <command>", guard.RunPass},
			{"cd <dir>; <command>", guard.RunRefused},
			{`--body "$(cat <<'EOF' ... EOF)"`, guard.RunPass},
		}
		for _, w := range brief.waits {
			want = append(want, guardForm{w, guard.RunPass})
		}
		want = append(want, guardForm{"rm -rf <absolute path>", guard.RunPass}, guardForm{`rm -rf "$SP/$m"`, guardFormsUntried})
		var got []guardForm
		for i, m := range guardFormsQuoted.FindAllStringSubmatch(rule, -1) {
			f := guardForm{guardFormsSwarm.ReplaceAllLiteralString(m[1], "swarm.sh"), guardFormsUntried}
			if i >= len(want) || want[i].exit != guardFormsUntried {
				f.exit = guardFormsExit(project, guardFormsFilled(project, m[1]))
			}
			got = append(got, f)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s brief shows these forms, each with the guard's exit:\n %+v\nwant\n %+v", brief.name, got, want)
		}
		for _, says := range []string{
			"Text that mentions a merge (a PR body, a comment) goes in a file through the Write tool, passed with --body-file, or into a gh pr create, edit or comment as a quoted heredoc",
			"A gh api call that carries it is refused as a raw merge, and so is Bash that writes it to a file, through a redirect or tee",
			"The agent that merges runs the merge command its brief gives alone in its Bash call, joined to nothing",
			"Delete a scratch path you made with the path spelled out in full, `rm -rf <absolute path>`: auto mode ran that for a builder with no permission prompt",
		} {
			if !strings.Contains(rule, says) {
				t.Errorf("%s brief's guard rule lacks %q", brief.name, says)
			}
		}
	}
}

// The backlog conductor's brief names the inbox its notes come in, whose name ends in the hash of the
// project's path. If the name or the brief's line changes, a note lies unread, and this goes red.
func TestGuardFormsBacklogInbox(t *testing.T) {
	in := conductInput(t, conductCase{epic: conductMergeBacklogArg})
	text, _ := ConductBrief(in, conductMergeBacklogArg, notes.Deps{Project: in.Project}.Inbox(conductor.Name(in.Project, conductMergeBacklogArg)))
	want := "notes while you work, in " + in.Project + "/.swarm/inbox/conduct-backlog-proj-" + pathhash.PathHash(in.Project) + ".md. After each"
	if !strings.Contains(storyRulesFlat(text), want) {
		t.Errorf("the backlog conductor's brief lacks %q", want)
	}
}

// The review brief's own waits for a fix, each as it writes them, name the project and pass the guard, or
// a review agent could not wait for a push. So do the two merge mentions the rule says are refused:
// TestMergeRules has a lone merge and a joined one, and neither of these.
func TestGuardFormsReviewWaits(t *testing.T) {
	project := guardFormsProject(t)
	in := reviewTestIn(t, "", nil)
	text, _ := ReviewBrief(in)
	var waits []string
	for _, m := range regexp.MustCompile("`([^`]* wait --stall --past <[^>]*> s1)`").FindAllStringSubmatch(storyRulesFlat(text), -1) {
		waits = append(waits, m[1])
	}
	slices.Sort(waits)
	waits = slices.Compact(waits)
	if len(waits) != 3 {
		t.Errorf("the review brief has %d wait --stall --past commands, want 3: %q", len(waits), waits)
	}
	for _, w := range waits {
		if start := "SWARM_PROJECT=" + in.Frame.Project + " " + in.Frame.Home + "/bin/swarm.sh wait --stall --past <"; !strings.HasPrefix(w, start) {
			t.Errorf("the review brief's %q does not start %q", w, start)
		}
		code := regexp.MustCompile(`<[^>]*>`).ReplaceAllLiteralString(w, reviewTestHead)
		if got := guardFormsExit(project, code); got != guard.RunPass {
			t.Errorf("the guard's exit on %q is %d, want a pass", code, got)
		}
	}
	for name, code := range map[string]string{
		"merge text in a gh api comment": "gh api repos/o/r/pulls/7/comments/1/replies -f body=\"$(cat <<'EOF'\nit names gh pr merge\nEOF\n)\"",
		"merge text written to a file":   "cat > " + project + "/body.md <<'EOF'\nit names gh pr merge\nEOF",
	} {
		if got := guardFormsExit(project, code); got != guard.RunRefused {
			t.Errorf("%s: the guard's exit on %q is %d, want a refusal", name, code, got)
		}
	}
}
