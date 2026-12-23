// Package stepup holds the rules of swarm.sh step-up, which hands a struggling build to the next model
// on escalate_ladder.
package stepup

// This file is step_up_story (bin/lib/lifecycle.sh:176-195 at a0060f02e): whether a story's build can
// be stepped up, its refusals in the bash's order, word for word. cmd/swarm/step_up_story.go runs it as
// _step-up-story, which bash's step_up_story wraps.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/closebuild"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/hold"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// StoryGhSeconds bounds Story's one gh read. bash gave it no bound; a read cut at it reads as gh
// failing, with the same line.
const StoryGhSeconds = 60

// storyGitBound bounds the read of the repo's origin URL, which bash gave no bound either.
const storyGitBound = 30 * time.Second

// The story's front-matter keys Story reads, the values it tests, and the paths and words it names.
const (
	storyKeyStatus = "status"
	storyKeyKind   = "kind"
	storyKeyHeldBy = "held_by"
	storyKeyRepo   = "repo"
	storyReady     = "ready"
	storyKeyState  = "state"
	storyKeyURL    = "url"
	storyOpen      = "OPEN"
	storyStories   = "/stories/"
	storyMD        = ".md"
	storyBranch    = "story/"
	storyPRFields  = "state,url,autoMergeRequest"
	storyLine      = "swarm: "
	storyDie       = "step-up: "
)

// storySlug is the slug Story takes: ^[a-z0-9-]+$.
var storySlug = regexp.MustCompile(`^[a-z0-9-]+$`)

// StoryDeps is what Story reads. FM reads the board (its Board and ProjectDir are bash's BOARD and
// PROJECT_DIR), and its Store reads events.tsv for the lead's holds. ReposDir is the repos_dir setting,
// Kinds the frame's AGENT_KINDS, EventsLog EVENTS_LOG as the hold's die names it, and HoldExit the exit
// `_hold --why` gives for a log it cannot read, which that die names too. Stderr takes what bash's
// nested reads said on stderr.
type StoryDeps struct {
	FM        frontmatter.Reader
	ReposDir  string
	Kinds     string
	EventsLog string
	HoldExit  int
	Repo      iface.Repo
	Host      iface.CodeHost
	Stderr    io.Writer
}

// StoryBuild is what step_up_story left in its caller's shell: STEP_SRC, the story's repo dir; STEP_PR,
// its open PR's URL, "" for none; STEP_PRS, gh's list of the PRs on story/<slug>, trailing newlines cut.
type StoryBuild struct {
	Src, PR, PRs string
}

// Story is step_up_story <slug>: the build of slug's story, or the refusal saying why it cannot be
// stepped up, its error the die line without "swarm: ". It refuses, in this order, a story not on the
// board, not ready, of a kind no agent builds, held until its parents merge (held_by:), held by the
// lead (or whose holds cannot be read), whose repo is not found, with no worktree, whose PRs git or gh
// cannot list, or with a PR merged or set to auto-merge.
func Story(d StoryDeps, slug string) (StoryBuild, error) {
	f := d.FM.Board + storyStories + slug + storyMD
	if !storySlug.MatchString(slug) || !d.FM.Store.IsFile(f) {
		return StoryBuild{}, errors.New(storyDie + "no story " + f)
	}
	if d.fm(f, storyKeyStatus) != storyReady {
		return StoryBuild{}, errors.New(storyDie + slug + " is not status: ready; nothing was closed")
	}
	if !closebuild.AgentKind(d.Kinds, d.fm(f, storyKeyKind)) {
		// bash read kind again for its die's text.
		return StoryBuild{}, errors.New(storyDie + slug + " is kind: " + d.fm(f, storyKeyKind) + ", which no agent builds; nothing was closed")
	}
	if d.value(d.FM.GetFM(f, storyKeyHeldBy)) != "" {
		return StoryBuild{}, errors.New(storyDie + slug + " is held until its parents merge (held_by:), and is reviewed again, never built again; nothing was closed")
	}
	if err := d.leadHold(slug); err != nil {
		return StoryBuild{}, err
	}
	src, err := base.RepoDir(d.FM.Store, d.FM.ProjectDir, d.ReposDir, d.fm(f, storyKeyRepo))
	if err != nil {
		return StoryBuild{}, errors.New(storyDie + slug + ": " + err.Error())
	}
	wt := boardstate.WorktreeFor(src, slug)
	if info, err := d.FM.Store.Stat(wt); err != nil || !info.IsDir() {
		return StoryBuild{}, errors.New(storyDie + slug + " has no worktree at " + wt + ", so there is no build to hand on; nothing was closed")
	}
	b, ok := d.list(src, slug)
	if !ok {
		return StoryBuild{}, errors.New(storyDie + "could not list the PRs on story/" + slug + " (git or gh), so nothing was closed")
	}
	if merging, err := closebuild.Merging([]byte(b.PRs)); merging || err != nil {
		return StoryBuild{}, errors.New(storyDie + "a PR on story/" + slug + " has merged or is set to auto-merge, so its build is done, not stuck; nothing was closed")
	}
	return b, nil
}

// leadHold is `under_lead_hold <slug> step-up`'s refusal: the lead's hold on slug, or a log that cannot
// be read (a missing one holds none, as _hold --why reads it).
func (d StoryDeps) leadHold(slug string) error {
	data, err := d.FM.Store.ReadFile(d.FM.ProjectDir + "/" + events.LogFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return errors.New(storyDie + "the lead's holds in " + d.EventsLog + " could not be read (exit " + strconv.Itoa(d.HoldExit) +
			"), so whether " + slug + " is held is not known; nothing was done")
	}
	if why, held := hold.Why(data, slug); held {
		return errors.New(storyDie + slug + " is held by the lead (" + why + "), so no step-up runs until swarm.sh hold --release " +
			slug + "; nothing was closed")
	}
	return nil
}

// list is step_up_story's read of the PRs: origin's URL in src, then
// `gh pr list -R <url> --head story/<slug> --state all --json state,url,autoMergeRequest` within
// StoryGhSeconds, and its first open PR's URL. git's and gh's stderr are dropped, as bash's 2>/dev/null
// dropped them. ok is false when git, gh or the URL's read failed.
func (d StoryDeps) list(src, slug string) (StoryBuild, bool) {
	git, err := d.Repo.Run(iface.GitCall{Dir: src, Bound: storyGitBound, Args: []string{"remote", "get-url", "origin"}})
	if err != nil || git.TimedOut || git.Code != 0 {
		return StoryBuild{}, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), StoryGhSeconds*time.Second)
	defer cancel()
	gh := d.Host.Run(ctx, "pr", "list", "-R", strings.TrimRight(git.Stdout, "\n"), "--head", storyBranch+slug, "--state", "all",
		"--json", storyPRFields)
	if gh.NoStart != nil || gh.CutShort || gh.Signal != 0 || gh.Exit != 0 {
		return StoryBuild{}, false
	}
	prs := string(bytes.TrimRight(gh.Stdout, "\n"))
	url, err := storyOpenURL([]byte(prs))
	if err != nil {
		return StoryBuild{}, false
	}
	return StoryBuild{Src: src, PR: url, PRs: prs}, true
}

// storyOpenURL is next((p['url'] for p in d if p['state'] == 'OPEN'), <empty string>): the first open
// PR's URL, "" for none. It stops at that PR, as next() does, so an entry past it is never read; an entry it reads
// that is no object or has no state, or an open one with no string url, fails, as Python raised (or, for
// a url that is no string, printed what no caller reads as a URL).
func storyOpenURL(text []byte) (string, error) {
	v, err := pyjson.Decode(text)
	if err != nil {
		return "", err
	}
	items, err := closebuild.Items(v)
	if err != nil {
		return "", err
	}
	for _, p := range items {
		obj, ok := p.(pyjson.Object)
		if !ok {
			return "", errors.New("a PR in gh's list is no object")
		}
		s, ok := obj.Get(storyKeyState)
		if !ok {
			return "", errors.New("a PR in gh's list has no state")
		}
		if state, _ := s.(string); state != storyOpen {
			continue
		}
		u, _ := obj.Get(storyKeyURL)
		url, ok := u.(string)
		if !ok {
			return "", errors.New("an open PR in gh's list has no url")
		}
		return url, nil
	}
	return "", nil
}

// fm is `fm <file> <key>`: the value, its newline cut as $( ) cuts it.
func (d StoryDeps) fm(f, key string) string { return d.value(d.FM.FM(f, key)) }

// value is a front-matter read's value as $( ) gives it, or "" with the read's error on Stderr, as a
// die inside bash's $( ) said it there and left the value empty.
func (d StoryDeps) value(out []byte, _ bool, err error) string {
	if err != nil {
		_, _ = io.WriteString(d.Stderr, storyLine+err.Error()+"\n")
		return ""
	}
	return string(bytes.TrimRight(out, "\n"))
}
