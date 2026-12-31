package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The dropped-lines command, in-process over real repos: a project that is a clone of a bare origin
// <owner>/<name>.git, whose refs/pull/<n>/head is the PR, and gh as answers by its arguments
// (droppedCmdTestHost). TestDroppedCmdEntry* (dropped_cmd_test.go) and internal/merge's TestDroppedCmd*
// hold each rule; these hold the command over the merges a stacked build makes, what events.tsv and
// .swarm/repo-names tell it, and that it leaves the clone as it found it.

// movedMergeBasePRs is the command's filter over the PRs that hold a commit: the merged ones' commits.
const movedMergeBasePRs = " --jq .[] | select(.merged_at != null) | .merge_commit_sha"

// movedMergeBaseProject is a project that is a clone of a bare origin, and gh's answers for it.
type movedMergeBaseProject struct {
	t        *testing.T
	dir      string
	boardRel string
	repo     string // the PR's repo, as the command is given it
	host     *droppedCmdTestHost
}

// movedMergeBaseProjectOf clones origin, <owner>/<name>.git, into a folder named <name>, its board at boardRel.
func movedMergeBaseProjectOf(t *testing.T, origin, boardRel string) movedMergeBaseProject {
	t.Helper()
	name := strings.TrimSuffix(filepath.Base(origin), ".git")
	p := movedMergeBaseProject{t: t, dir: filepath.Join(t.TempDir(), name), boardRel: boardRel,
		repo: filepath.Base(filepath.Dir(origin)) + "/" + name, host: &droppedCmdTestHost{answers: map[string]iface.GhResult{}}}
	refsGit(t, filepath.Dir(p.dir), "clone", "-q", "--shared", "--no-checkout", origin, p.dir)
	droppedCmdTestWrite(t, p.dir, ".swarm/events.tsv", "")
	return p
}

// gh is gh's answer to the call args, exit 0.
func (p movedMergeBaseProject) gh(args, out string) {
	p.host.answers[args] = iface.GhResult{Stdout: []byte(out)}
}

// lists is gh's list of PR n's commits, as the command reads it.
func (p movedMergeBaseProject) lists(n string, shas ...string) {
	p.gh("api --paginate repos/"+p.repo+"/pulls/"+n+"/commits?per_page=100 --jq .[].sha", movedMergeBaseText(shas...))
}

// run is dropped-lines args: what it prints on stdout and stderr, then `exit <code>`. A run that moves or
// leaves a ref in the clone, leaves a FETCH_HEAD or writes to events.tsv fails the test.
func (p movedMergeBaseProject) run(args ...string) string {
	p.t.Helper()
	left := func() string {
		events, err := os.ReadFile(filepath.Join(p.dir, ".swarm/events.tsv"))
		if err != nil {
			p.t.Fatal(err)
		}
		_, err = os.Stat(filepath.Join(p.dir, ".git/FETCH_HEAD"))
		return fmt.Sprintf("%s\nFETCH_HEAD %v\n%s", refsGit(p.t, p.dir, "for-each-ref"), err == nil, events)
	}
	was := left()
	var out bytes.Buffer
	code := droppedCmdEntry(&call{args: args, stdout: &out, stderr: &out, store: store.Files{},
		frame: frame{project: p.dir, board: filepath.Join(p.dir, p.boardRel), boardRel: p.boardRel, boardInRepo: true,
			eventsLog: filepath.Join(p.dir, ".swarm/events.tsv"),
			settings:  []setting{{key: reposDirKey, value: filepath.Dir(p.dir)}}}}, prFetchRepo, p.host)
	if now := left(); now != was {
		p.t.Errorf("the run changed the clone's refs, its FETCH_HEAD or events.tsv from\n%s\nto\n%s", was, now)
	}
	return out.String() + "exit " + strconv.Itoa(code)
}

// movedMergeBaseCmd is one run of the command on PR 7: its base branch, its head's commit, and what
// differs from a plain run on it.
type movedMergeBaseCmd struct {
	name, base, head string
	ref, repo        string // refs/pull/7/head and the repo named, where they are not head and acme/widget
	story            string
	events           string            // events.tsv
	behind           string            // where the clone's own copy of base is, when it is not at origin's
	gh               map[string]string // gh's answers, by its arguments
	want             string
}

// movedMergeBaseCmdHistory writes the commands' histories, all on one main, and gives their cases:
// a PR whose merge of main drops a line; a build stacked on par, whose PR then squash-merges; one that
// merged main before it merged par2, by hand; and a story that deletes its own board file.
func movedMergeBaseCmdHistory(g *movedMergeBaseGraph) []movedMergeBaseCmd {
	const (
		pr6    = "https://github.com/acme/widget/pull/6"
		pr7    = "https://github.com/acme/widget/pull/7"
		body   = "pr view " + pr7 + " --json body"
		state  = "pr view " + pr6 + " --json state,mergeCommit"
		noBody = "gh cannot read the body of " + pr7 + ": gh: Not Found (HTTP 404)\nexit 2"
	)
	g.dir = "w"
	g.start()
	g.cut("plain", "main")
	g.commit("main", "f", movedMergeBaseThree("three-main", "main-added"))
	g.commit("pr", "f", movedMergeBaseThree("three-pr"))
	drop := g.merge("pr", "main", "f", movedMergeBaseThree("three-pr", "three-main"))
	plain := g.commit("plain", "p", "p\n")
	g.cut("base1", "main")
	event := func(what, sha string) string { return "2026-12-05T00:00:00Z\tmerge\ts\t-\t" + what + " " + sha }
	merged := event("base-merged", drop) + " from " + plain + "\n"
	cases := []movedMergeBaseCmd{
		{name: "a builder's merge that dropped a base line prints it, the clone's own main behind", base: "base1", head: drop,
			behind: g.up("main", 1), want: drop + ":7 f: main-added\nexit 1"},
		{name: "a PR URL under the repo's old name, which GitHub redirects to origin's", base: "base1", head: plain, repo: "old/widget",
			gh: map[string]string{"api repos/old/widget --jq .full_name": "acme/widget\n"}, want: "exit 0"},
		{name: "a PR URL of another repo, which GitHub names as itself", base: "base1", head: plain, repo: "other/widget",
			gh:   map[string]string{"api repos/other/widget --jq .full_name": "other/widget\n"},
			want: "swarm: dropped-lines: <dir>'s origin is <origin> (acme/widget), not other/widget\nexit 2"},
		{name: "a merge events.tsv has as GitHub's own of the base is skipped", base: "base1", head: drop, events: merged, want: "exit 0"},
		{name: "a merge of the base merge resolved itself is scanned", base: "base1", head: drop,
			events: event("base-resolved", drop) + "\n" + merged, want: drop + ":7 f: main-added\nexit 1"},
		{name: "GitHub's own merge of the base, the PR's ref at another commit", base: "base1", head: drop, ref: plain, events: merged,
			want: "swarm: dropped-lines: " + pr7 + "'s head on <origin> (refs/pull/7/head) is " + plain + ", not " + drop +
				": the PR moved, or GitHub has not updated the ref yet; run it on the head the PR has\nexit 2"},
	}

	// pulls is gh's list of the PRs that hold sha, #6 alone, merged as at or, with "", not merged; listed is
	// the list with none.
	pulls := func(sha, at string) map[string]string {
		path := "api repos/acme/widget/commits/" + sha + "/pulls?per_page=100"
		if at == "" {
			return map[string]string{path: `[{"number": 6,"merged_at":null,"merge_commit_sha":"` + sha + `"}]`, path + movedMergeBasePRs: ""}
		}
		return map[string]string{path: `[{"number": 6,"merged_at":"2026-11-16T00:00:00Z","merge_commit_sha":"` + at + `"}]`,
			path + movedMergeBasePRs: at + "\n"}
	}
	none := func(sha string) map[string]string {
		path := "api repos/acme/widget/commits/" + sha + "/pulls?per_page=100"
		return map[string]string{path: "[]", path + movedMergeBasePRs: ""}
	}
	// with is answers and PR 7's body, stacked on #6, whose state is as gh gives it.
	with := func(answers map[string]string, six string) map[string]string {
		answers[body], answers[state] = `{"body":"Merge after `+pr6+`"}`, six
		return answers
	}
	unchecked := func(at, on, listed, second string) string {
		return "merge " + at + ":7 is unchecked: neither parent is on " + on + ", and gh lists " + listed + " for its second parent " + second + ":7; "
	}
	stacked := "of the PRs it is stacked on, " + pr6

	s := func(three, five string) string { return movedMergeBaseText("s1", "s2", three, "s4", five, "s6") }
	g.commit("main", "s", s("s3", "s5"))
	g.cut("par", "main")
	g.commit("par", "s", s("s3-par", "s5"))
	g.cut("kid", "par")
	g.commit("kid", "k", "k1\n")
	par := g.commit("par", "s", s("s3-par", "s5-par"))
	pm := g.merge("kid", "par", "s", s("s3-par", "s5-par"))
	sq := g.squash("par")
	kid := g.merge("kid", "main")
	g.cut("base2", "main")
	cases = append(cases,
		movedMergeBaseCmd{name: "a merge of a parent's branch whose PR merged, its squash on main", base: "base2", head: kid, gh: pulls(par, sq), want: "exit 0"},
		movedMergeBaseCmd{name: "a merge of a parent's branch whose PR has not merged", base: "base2", head: kid, gh: pulls(par, ""),
			want: unchecked(pm, sq, pr6+" (not merged)", par) + noBody},
		movedMergeBaseCmd{name: "a merge of a parent's branch whose PR merged off this main", base: "base2", head: kid, gh: pulls(par, par),
			want: unchecked(pm, sq, pr6+" (merged as "+par+":7)", par) + noBody},
		movedMergeBaseCmd{name: "a merge of a parent's branch gh lists no PR for", base: "base2", head: kid, gh: none(par),
			want: unchecked(pm, sq, "no PR", par) + noBody},
		movedMergeBaseCmd{name: "the same, stacked on #6, whose squash holds what the merge brought in", base: "base2", head: kid,
			gh: with(none(par), `{"state":"MERGED","mergeCommit":{"oid":"`+sq+`"}}`), want: "exit 0"},
		movedMergeBaseCmd{name: "the same, stacked on #6, still open", base: "base2", head: kid,
			gh:   with(none(par), `{"state":"OPEN","mergeCommit":null}`),
			want: "stacked parent open: " + unchecked(pm, sq, "no PR", par) + stacked + " has not merged (gh says open)\nexit 2"},
		movedMergeBaseCmd{name: "a merge of a parent's branch, gh failing on its PRs", base: "base2", head: kid,
			want: "swarm: dropped-lines: gh cannot list the PRs that hold " + par + ":7, merge " + pm + ":7's second parent: gh: Not Found (HTTP 404)\nexit 2"})

	// kid2 has merged main, and with it t-main, which par2 lacks, before it merges par2 by hand.
	tf := func(two string, more ...string) string {
		return movedMergeBaseText(append([]string{"t1", two, "t3"}, more...)...)
	}
	g.commit("main", "t", tf("t2"))
	g.cut("par2", "main")
	g.commit("par2", "t", tf("t2-par"))
	g.cut("kid2", "par2")
	g.commit("kid2", "k2", "k2\n")
	g.commit("main", "t", tf("t2", "t-main"))
	g.merge("kid2", "main", "t", tf("t2-par", "t-main"))
	par2 := g.commit("par2", "t", tf("t2-par", "t-par"))
	g.cut("kid2-drop", "kid2")
	keeps := g.merge("kid2", "par2", "t", tf("t2-par", "t-main", "t-par"))
	drops := g.merge("kid2-drop", "par2", "t", tf("t2-par", "t-par"))
	g.merge("par2", "main", "t", tf("t2-par", "t-main", "t-par"))
	sq2 := g.squash("par2")
	g.cut("base3", "main")
	open := unchecked(drops, sq2, pr6+" (not merged)", par2)
	cases = append(cases,
		movedMergeBaseCmd{name: "a build ahead on main that merges its parent by hand and keeps main's line", base: "base3", head: keeps, gh: pulls(par2, sq2), want: "exit 0"},
		movedMergeBaseCmd{name: "a build ahead on main that merges its parent by hand and drops main's line", base: "base3", head: drops, gh: pulls(par2, sq2),
			want: drops + ":7 t: t-main\nexit 1"},
		movedMergeBaseCmd{name: "the same drop, the parent's PR still open", base: "base3", head: drops, gh: pulls(par2, ""), want: open + noBody},
		movedMergeBaseCmd{name: "the same drop, stacked on #6, whose squash holds main's line", base: "base3", head: drops,
			gh:   with(pulls(par2, ""), `{"state":"MERGED","mergeCommit":{"oid":"`+sq2+`"}}`),
			want: open + stacked + "'s squash " + sq2 + ":7 does not hold t as the merge brought it in\nexit 2"})

	const file = "docs/stories/s.md"
	g.commit("main", file, "status: ready\nx\n")
	g.cut("own", "main")
	g.commit("own", "ownwork", "w\n")
	g.commit("main", file, "status: ready\nfix: true\nx\n")
	own := g.merge("own", "main", file, "")
	g.cut("base4", "main")
	return append(cases, movedMergeBaseCmd{name: "another story's file the head deletes, a line of it new on main", base: "base4", head: own, story: "t",
		gh: map[string]string{movedMergeBaseRepoView: `{"nameWithOwner":"Acme/Widget"}`}, want: own + ":7 " + file + ": fix: true\nexit 1"},
		movedMergeBaseCmd{name: "the story's own file the head deletes", base: "base4", head: own, story: "s",
			gh: map[string]string{movedMergeBaseRepoView: `{"nameWithOwner":"Acme/Widget"}`}, want: "exit 0"})
}

// movedMergeBaseRepoView is gh's read of the board's repo, <origin> standing for its origin's path.
const movedMergeBaseRepoView = "repo view <origin> --json nameWithOwner"

// TestMovedMergeBaseDroppedCmd runs the command on each case, twice: the second run reads what the first
// kept (the board's repo's name in .swarm/repo-names), says the same, and asks gh for no name again. A
// command that reads events.tsv, gh's PRs or the kept name another way prints or exits otherwise.
func TestMovedMergeBaseDroppedCmd(t *testing.T) {
	movedMergeBaseGitEnv(t)
	g := newMovedMergeBaseGraph()
	cases := movedMergeBaseCmdHistory(g)
	source := g.load(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			origin := filepath.Join(t.TempDir(), "acme", "widget.git")
			refsGit(t, source, "clone", "-q", "--shared", "--bare", source, origin)
			ref := tc.ref
			if ref == "" {
				ref = tc.head
			}
			refsGit(t, origin, "update-ref", "refs/pull/7/head", g.fill(ref))
			p := movedMergeBaseProjectOf(t, origin, "docs/")
			if tc.repo != "" {
				p.repo = tc.repo
			}
			if tc.behind != "" {
				refsGit(t, p.dir, "update-ref", "refs/remotes/origin/"+g.ref(tc.base), g.fill(tc.behind))
			}
			droppedCmdTestWrite(t, p.dir, ".swarm/events.tsv", g.fill(tc.events))
			p.lists("7", strings.Fields(refsGit(t, origin, "rev-list", "--reverse", g.ref(tc.base)+".."+g.fill(tc.head)))...)
			for args, out := range tc.gh {
				p.gh(strings.ReplaceAll(g.fill(args), "<origin>", origin), g.fill(out))
			}
			args := []string{p.repo, "7", g.fill(tc.head), g.ref(tc.base)}
			if tc.story != "" {
				args = append([]string{"--story", tc.story}, args...)
			}
			want := strings.NewReplacer("<dir>", p.dir, "<origin>", origin).Replace(g.fill(tc.want))
			for range 2 {
				if got := p.run(args...); got != want {
					t.Errorf("got\n%s\nwant\n%s", got, want)
				}
			}
			views := 0
			for _, c := range p.host.calls {
				if strings.HasPrefix(c, "repo view") {
					views++
				}
			}
			if want := min(len(tc.story), 1); views != want {
				t.Errorf("%d repo view calls over two runs, want %d: %q", views, want, p.host.calls)
			}
		})
	}
}

// movedMergeBaseCases is the folder of the holds that ended in the window its README.md names: one real
// PR's commits in each .case file, cut down, with what the check must say of it.
const movedMergeBaseCases = "../../tests/dropped_holds_cases"

// movedMergeBaseCase is one case file: its fields, its repo and its commits' SHAs by their labels.
type movedMergeBaseCase struct {
	fields map[string][]string
	origin string
	sha    map[string]string
}

func (c movedMergeBaseCase) field(name string) string { return strings.Join(c.fields[name], "\n") }

// movedMergeBaseCaseOf reads the case file and writes its commits into a bare origin
// ashourixyz/swarm-dev.git, main at its tip and the PR's ref at its head. back is lines by file, added at
// the end of the head's copy of each: a drop put back.
func movedMergeBaseCaseOf(t *testing.T, file string, back map[string]string) movedMergeBaseCase {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	c := movedMergeBaseCase{fields: map[string][]string{}, sha: map[string]string{}}
	type commit struct {
		label string
		up    []string
		files [][2]string // blob, path
	}
	var commits []commit
	blobs := map[string]string{}
	for lines := strings.SplitAfter(string(data), "\n"); len(lines) > 0; {
		key, value, _ := strings.Cut(strings.TrimSuffix(lines[0], "\n"), ": ")
		lines = lines[1:]
		switch words := strings.Fields(value); {
		case key == "commit":
			commits = append(commits, commit{label: words[0], up: words[1:]})
		case key == "file":
			blob, path, _ := strings.Cut(value, " ")
			at := &commits[len(commits)-1]
			at.files = append(at.files, [2]string{blob, path})
		case key == "blob":
			n, err := strconv.Atoi(words[1])
			if err != nil {
				t.Fatal(err)
			}
			blobs[words[0]] = strings.Join(lines[:n], "")
			lines = lines[n:]
		case len(commits) == 0:
			c.fields[key] = append(c.fields[key], value)
		}
	}
	mark := map[string]int{}
	var stream bytes.Buffer
	for i, at := range commits {
		mark[at.label] = i + 1
		_, _ = fmt.Fprintf(&stream, "commit refs/heads/work\nmark :%d\ncommitter t <t@t> %d +0000\ndata 1\nm\n", i+1, 1700000000+i)
		for j, up := range at.up {
			_, _ = fmt.Fprintf(&stream, "%s :%d\n", []string{"from", "merge"}[min(j, 1)], mark[up])
		}
		stream.WriteString("deleteall\n")
		for _, f := range at.files {
			body := blobs[f[0]]
			if at.label == c.field("head") {
				body += back[f[1]]
			}
			_, _ = fmt.Fprintf(&stream, "M 100644 inline %s\ndata %d\n%s\n", strconv.Quote(f[1]), len(body), body)
		}
		if len(at.up) == 0 {
			// The next root commit starts from nothing, not from this branch's tip.
			stream.WriteString("reset refs/heads/work\n\n")
		}
	}
	c.origin = filepath.Join(t.TempDir(), "ashourixyz", "swarm-dev.git")
	refsGit(t, t.TempDir(), "init", "-q", "--bare", "-b", "main", c.origin)
	marks := filepath.Join(c.origin, "marks")
	cmd := exec.Command("git", "fast-import", "--quiet", "--force", "--export-marks="+marks)
	cmd.Dir, cmd.Stdin = c.origin, &stream
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git fast-import: %v\n%s", err, out)
	}
	if data, err = os.ReadFile(marks); err != nil {
		t.Fatal(err)
	}
	for l := range strings.Lines(string(data)) {
		n, sha, _ := strings.Cut(strings.TrimSpace(l), " ")
		for label, m := range mark {
			if n == ":"+strconv.Itoa(m) {
				c.sha[label] = sha
			}
		}
	}
	refsGit(t, c.origin, "update-ref", "refs/heads/main", c.sha[c.field("tip")])
	refsGit(t, c.origin, "update-ref", "refs/pull/"+c.pr()+"/head", c.sha[c.field("head")])
	return c
}

// pr is the PR's number.
func (c movedMergeBaseCase) pr() string { return filepath.Base(c.field("pr")) }

// run is dropped-lines --story on the case, in a project whose board is board/.
func (c movedMergeBaseCase) run(t *testing.T) string {
	t.Helper()
	p := movedMergeBaseProjectOf(t, c.origin, "board/")
	head := c.sha[c.field("head")]
	p.gh("repo view "+c.origin+" --json nameWithOwner", `{"nameWithOwner":"ashourixyz/swarm-dev"}`)
	p.lists(c.pr(), strings.Fields(refsGit(t, c.origin, "rev-list", "--reverse", "main.."+head))...)
	squashes := map[string]string{}
	for _, m := range c.fields["merged"] {
		second, squash, _ := strings.Cut(m, " ")
		squashes[c.sha[second]] += c.sha[squash] + "\n"
	}
	for _, sha := range c.sha {
		path := "api repos/" + p.repo + "/commits/" + sha + "/pulls?per_page=100"
		p.gh(path, "[]")
		p.gh(path+movedMergeBasePRs, squashes[sha])
	}
	return p.run("--story", c.field("story"), p.repo, c.pr(), head, "main")
}

// movedMergeBaseControl is the control characters the check takes out of a line it prints.
var movedMergeBaseControl = regexp.MustCompile(`[\x00-\x09\x0b-\x1f\x7f]`)

// removes says whether a merge on the head's first-parent line takes out a line that starts with text.
func (c movedMergeBaseCase) removes(t *testing.T, text string) bool {
	t.Helper()
	diff := refsGit(t, c.origin, "log", "--first-parent", "--merges", "--remerge-diff", "--format=", "main.."+c.sha[c.field("head")])
	return slices.ContainsFunc(strings.Split(diff, "\n"), func(l string) bool {
		return !strings.HasPrefix(l, "--- a/") && l != "--- /dev/null" &&
			strings.HasPrefix(movedMergeBaseControl.ReplaceAllString(l, ""), "-"+text)
	})
}

// TestMovedMergeBaseDroppedHolds replays every case file. A check whose verdict on a real PR changes, whose
// first line does, or that still holds a PR once the lines it dropped are back, turns that PR's case red.
func TestMovedMergeBaseDroppedHolds(t *testing.T) {
	movedMergeBaseGitEnv(t)
	files, err := filepath.Glob(movedMergeBaseCases + "/*.case")
	if err != nil || len(files) == 0 {
		t.Fatalf("no case file in %s: %v", movedMergeBaseCases, err)
	}
	for _, file := range files {
		t.Run(strings.TrimSuffix(filepath.Base(file), ".case"), func(t *testing.T) {
			t.Parallel()
			movedMergeBaseReplay(t, file)
		})
	}
}

func movedMergeBaseReplay(t *testing.T, file string) {
	c := movedMergeBaseCaseOf(t, file, nil)
	got, expect := c.run(t), c.field("expect")
	switch expect {
	case "hold":
		first, _, _ := strings.Cut(got, "\n")
		if _, text, _ := strings.Cut(first, " "); !strings.HasSuffix(got, "\nexit 1") || text != c.field("first") {
			t.Fatalf("got\n%s\nwant exit 1, its first line %q", got, c.field("first"))
		}
	case "pass":
		if got != "exit 0" {
			t.Fatalf("got\n%s\nwant exit 0 and nothing printed", got)
		}
	default:
		t.Fatalf("expect: is %q, not hold or pass", expect)
	}
	// held: <when> <version> <count> <file>: <text>
	if _, text, _ := strings.Cut(strings.SplitN(c.field("held"), " ", 4)[3], ": "); !c.removes(t, text) {
		t.Errorf("no merge of the case removes the held line %q", text)
	}
	if e := c.field("events"); e != "none" {
		t.Errorf("events: is %q, not none: this test writes no events", e)
	}
	dropped := c.fields["dropped"]
	if len(dropped) == 1 && (strings.HasPrefix(dropped[0], "nothing: ") || strings.HasPrefix(dropped[0], "unverified (")) {
		return
	}
	back := map[string]string{}
	for _, d := range dropped {
		path, text, ok := strings.Cut(d, ": ")
		if !ok {
			t.Fatalf("dropped: %q is not <file>: <text>", d)
		}
		back[path] += text + "\n"
	}
	if expect != "hold" || len(back) == 0 {
		t.Fatalf("dropped: %q on an expect: %s case", dropped, expect)
	}
	if got := movedMergeBaseCaseOf(t, file, back).run(t); got != "exit 0" {
		t.Errorf("with its dropped lines back in its head: got\n%s\nwant exit 0", got)
	}
}
