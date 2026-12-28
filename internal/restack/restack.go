// Package restack is what a parent story's merge sends the stories stacked on it, from bash's
// restack_children (bin/lib/lifecycle.sh): each one's builder is told, once per merge, to merge the base
// in, and one no builder was told of gets the line wait --lead prints as restack:.
// cmd/swarm/reconcile_arms.go wires it into reconcile.
//
// Where it differs from the bash: each child's gh read ends at ReadWait, where bash's had no bound, and a
// folder or file that cannot be written says why on Err in the store's words, not mkdir's or bash's.
package restack

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/stackparents"
	"github.com/redscaresu/swarm-dev/internal/stacktext"
)

const (
	stories     = "stories"
	storySuffix = ".md"
	storyBranch = "story/"

	// recordDir, under the project, holds one file per child a parent's merge reached, a line per merge:
	// `<parent> <parent PR URL> <child PR URL> <child's head> <told|lead|pushed> <epoch written>`. A merge
	// already in the file is not handled again. internal/leadagents' restack.go reads the lead lines and
	// adds the pushed ones.
	recordDir   = "/.swarm/restack"
	nudgeSuffix = ".nudge.md"
	howTold     = "told"
	howLead     = "lead"

	// originBound is how long git remote get-url may run, a read of the clone's own config.
	originBound = 30 * time.Second
)

// childSlug is a story's slug, the only name a record is written under.
var childSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// openStatus is each status a child still has work to do in.
var openStatus = []string{"ready", "blocked", "review"}

// sentPrefixes start the last line of a tell that went or was queued. A tell also ends 0 on
// `replaced: ...; not sent`, and that one never went.
var sentPrefixes = []string{"told ", "queued: "}

// Deps is what Children reads and acts through. FM reads the board and holds the store. ReposDir is
// repos_dir and Branches base_branches. ReadWait bounds each gh read.
//
// BuilderState is agentnames.BuilderState for a story's builder. Allow adds branch to the child's
// .swarm/stack record, when it has one, which the guard reads: false when it could not. Tell sends the
// child's builder file as a nudge, and gives all it printed and its exit code: a refusal is that code,
// and ends nothing here. Out and Err are the command's stdout and stderr.
type Deps struct {
	FM       frontmatter.Reader
	ReposDir string
	Branches string
	Repo     iface.Repo
	Host     iface.CodeHost
	ReadWait time.Duration

	BuilderState func(child string) string
	Allow        func(child, branch string) bool
	Tell         func(child, file string) (printed string, code int)
	Now          func() time.Time

	Out, Err io.Writer
}

// openPR is a child's open PR, and the parent's PR its body says it merges after.
type openPR struct{ url, head, parent string }

// Children tells each story stacked on parent, whose PRs urls have all merged, to restack. Such a story
// is ready, blocked or in review, waits on parent (graph.StoryDeps), and has an open PR that says
// `Merge after` one of urls. Each is handled once per merge, in the board's order, and gets one line on
// Out that says what was done, or why its PR could not be read. Nothing that fails for one child stops
// the next.
func Children(d Deps, parent string, urls []string) {
	if len(urls) == 0 {
		return
	}
	files, err := graph.BoardFiles(d.FM.Store, d.FM.Board, stories)
	d.warn(err)
	files = slices.DeleteFunc(files, func(f string) bool { return !d.waitsOn(f, parent) })
	for _, f := range files {
		d.restack(f, parent, urls)
	}
}

// waitsOn is whether the story in file is open and waits on parent.
func (d Deps) waitsOn(file, parent string) bool {
	child := slug(file)
	if child == parent || !childSlug.MatchString(child) || !slices.Contains(openStatus, d.value(file, "status")) {
		return false
	}
	deps, err := graph.StoryDeps(d.FM, file)
	d.warn(err)
	return slices.Contains(strings.Fields(deps), parent)
}

// restack handles the merge for the child in file, unless its open PR is not stacked on one of urls or
// its record holds the merge already.
func (d Deps) restack(file, parent string, urls []string) {
	child := slug(file)
	src, err := base.RepoDir(d.FM.Store, d.FM.ProjectDir, d.ReposDir, d.value(file, "repo"))
	if err != nil {
		return
	}
	pr, found, err := d.stackedPR(child, src, urls)
	if err != nil {
		d.say("restack: could not read " + child + "'s open PR, so it was not told that " + parent +
			" merged; its Stacked line in swarm.sh status says what to do")
		return
	}
	dir := d.FM.ProjectDir + recordDir
	record := dir + "/" + child
	if !found || d.handled(record, pr.parent) {
		return
	}
	if err := d.FM.Store.MkdirAll(dir); err != nil {
		d.warn(err)
		d.say("restack: cannot create " + dir + ", so " + child + " was not restacked")
		return
	}
	who := child + " " + pr.url + " (parent " + parent + " merged)"
	how := howLead
	sent, why := d.tell(child, parent, src, record+nudgeSuffix, pr)
	if why == "" {
		how = howTold
		d.say("restacked: " + who + ": " + sent)
	}
	line := strings.Join([]string{parent, pr.parent, pr.url, pr.head, how, strconv.FormatInt(d.Now().Unix(), 10)}, " ")
	if err := d.FM.Store.AppendLine(record, line); err != nil {
		d.warn(err)
		d.say("restack: cannot write " + record + ", so " + child + " may be restacked again")
	}
	if why != "" {
		d.say("restack: " + who + " " + why + ", so wait --lead lists it")
	}
}

// tell has the child's builder told stacktext's nudge, written to nudge first. It gives the line the tell
// ended on once it went or was queued, else why the builder was not told.
func (d Deps) tell(child, parent, src, nudge string, pr openPR) (sent, why string) {
	if d.BuilderState(child) != agentnames.BuilderOpen {
		return "", "has no builder to tell"
	}
	onto, err := base.Pick(base.Input{Repo: d.Repo, Dir: src, Branches: d.Branches, Stdout: io.Discard, Stderr: io.Discard})
	if err != nil {
		return "", "has a builder, but its base could not be read, so it was not told"
	}
	text := stacktext.Restack(stacktext.Nudge{Child: child, Parent: parent, ParentPR: pr.parent, ChildPR: pr.url, Base: onto})
	if err := d.FM.Store.WriteFile(nudge, []byte(text)); err != nil {
		d.warn(err)
		return "", "has a builder, but " + nudge + " could not be written, so it was not told"
	}
	// Before the tell: the guard lets the builder merge the parent's branch once the nudge names its parent.
	if branch := storyBranch + parent; !d.Allow(child, branch) {
		d.say("restack: could not record " + branch + " in .swarm/stack/" + child + ", so the guard refuses " + child +
			"'s builder a merge of it")
	}
	printed, code := d.Tell(child, nudge)
	last := lastLine(printed)
	if code == 0 && slices.ContainsFunc(sentPrefixes, func(p string) bool { return strings.HasPrefix(last, p) }) {
		return last, ""
	}
	if last == "" {
		last = "exit " + strconv.Itoa(code)
	}
	return "", "has a builder, but it was not told (" + last + ")"
}

// stackedPR is the child's open PR on its story branch, from the repo itself and never a fork's, whose
// body says `Merge after` one of urls, matched as a whole word (stackparents.Words); found is false when
// no PR says so. The error is for a repo with no origin, or a gh that cannot list the PRs.
func (d Deps) stackedPR(child, src string, urls []string) (pr openPR, found bool, err error) {
	origin, err := d.Repo.Run(iface.GitCall{Dir: src, Bound: originBound, Args: []string{"remote", "get-url", "origin"}})
	if err != nil {
		return openPR{}, false, err
	}
	if origin.TimedOut || origin.Code != 0 {
		return openPR{}, false, fmt.Errorf("git remote get-url origin in %s exited %d", src, origin.Code)
	}
	ctx, cancel := context.WithTimeout(context.Background(), d.ReadWait)
	defer cancel()
	got := d.Host.Run(ctx, "pr", "list", "-R", strings.TrimRight(origin.Stdout, "\n"), "--head", storyBranch+child,
		"--state", "open", "--json", "url,body,headRefOid,isCrossRepository")
	if got.Exit != 0 {
		return openPR{}, false, fmt.Errorf("gh pr list exited %d", got.Exit)
	}
	var prs []struct {
		URL  string `json:"url"`
		Body string `json:"body"`
		Head string `json:"headRefOid"`
		Fork bool   `json:"isCrossRepository"`
	}
	if err := json.Unmarshal(got.Stdout, &prs); err != nil {
		return openPR{}, false, err
	}
	for _, p := range prs {
		if p.Fork { // its branch only has the story's name
			continue
		}
		for _, w := range stackparents.Words(p.Body) {
			if slices.Contains(urls, w) {
				return openPR{url: p.URL, head: p.Head, parent: w}, true, nil
			}
		}
	}
	return openPR{}, false, nil
}

// handled is whether a line of the record names the parent's PR. A record that cannot be read names none.
func (d Deps) handled(record, parentPR string) bool {
	data, err := d.FM.Store.ReadFile(record)
	if err != nil {
		return false
	}
	for _, l := range strings.Split(string(data), "\n") {
		if w := strings.Fields(l); len(w) > 1 && w[1] == parentPR {
			return true
		}
	}
	return false
}

// lastLine is the last line of text that holds more than blanks, "" for none.
func lastLine(text string) string {
	lines := strings.Split(text, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.TrimSpace(lines[i]) != "" {
			return lines[i]
		}
	}
	return ""
}

// slug is the story's slug, its file's name.
func slug(file string) string { return strings.TrimSuffix(path.Base(file), storySuffix) }

// value is the story's key as $(fm <file> <key>) gave it: a read that fails is said on Err, and has none.
func (d Deps) value(file, key string) string {
	v, _, err := d.FM.FM(file, key)
	d.warn(err)
	return strings.TrimRight(string(v), "\n")
}

// say writes one line to Out, and warn an error to Err, a line for each it joins and nothing for none. A
// write that fails is dropped: no line fails a merge.
func (d Deps) say(line string) { _, _ = fmt.Fprintln(d.Out, line) }
func (d Deps) warn(err error) {
	if err == nil {
		return
	}
	for _, l := range strings.Split(err.Error(), "\n") {
		_, _ = fmt.Fprintln(d.Err, "swarm: "+l)
	}
}
