package closebuild

import (
	"bytes"
	"context"
	"errors"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// What FailedBuild gives, as failed_build's exit status: Failed when the close ends a failed build,
// NotFailed when it does not or a read failed, and BuildMerging (bash's BUILD_MERGING) when a PR on
// story/<slug> merged or is open with auto-merge set.
const (
	Failed       = 0
	NotFailed    = 1
	BuildMerging = 3
)

// FailedBuildGhSeconds bounds failed_build's one gh read (bash's would-be FAILED_BUILD_GH_SECONDS).
// bash gave it no bound; a read cut at it reads as gh failing, with the same line and status.
const FailedBuildGhSeconds = 60

// decideGitBound bounds the read of the repo's origin URL, which bash gave no bound either.
const decideGitBound = 30 * time.Second

// The story's front-matter keys these rules read, and the values they test.
const (
	decideKeyStatus  = "status"
	decideKeyKind    = "kind"
	decideKeyHeldBy  = "held_by"
	decideKeyRepo    = "repo"
	decideReady      = "ready"
	decideReview     = "review"
	decideBlocked    = "blocked"
	decideStateKey   = "state"
	decideAutoKey    = "autoMergeRequest"
	decideMerged     = "MERGED"
	decideOpen       = "OPEN"
	decideStoriesDir = "/stories/"
	decideItemSuffix = ".md"
	decideBranch     = "story/"
	decideLinePrefix = "swarm: "
	decidePRFields   = "number,state,url,autoMergeRequest,headRefOid"
)

// decideSlug is the slug both rules take: ^[a-z0-9-]+$.
var decideSlug = regexp.MustCompile(`^[a-z0-9-]+$`)

// Deps is what FailedBuild and ImpossibleRefused read. FM reads the board (its Board and ProjectDir
// are bash's BOARD and PROJECT_DIR). ReposDir is REPOS_DIR, State is STATE_DIR, NameMax is
// AGENT_NAME_MAX and Kinds is the frame's AGENT_KINDS, space-separated. List gives what
// `herdr agent list` printed, whatever its exit. Stderr takes every line bash wrote to stderr.
type Deps struct {
	FM       frontmatter.Reader
	ReposDir string
	State    string
	NameMax  int
	Kinds    string
	List     func() []byte
	Repo     iface.Repo
	Host     iface.CodeHost
	Stderr   io.Writer
}

// FailedBuild is failed_build, once bash's: whether closing slug's builder ends a failed
// build, and gh's list of the PRs on story/<slug>, its trailing newlines cut, for the caller to print
// with one. drop is CLOSE_DROP.
// It is Failed when slug is a story on the board, still ready, of a kind an agent builds (an empty
// kind is code), whose builder herdr lists in one of this project's panes, and none of its PRs merged
// or is open with auto-merge set (else BuildMerging). With drop, a story in review, or blocked with
// held_by:, or one with no builder listed, will do while a PR on story/<slug> is open (need_open).
// When the repo, its origin, gh or gh's JSON cannot be read it is NotFailed, and Stderr says so.
func (d Deps) FailedBuild(slug string, drop bool) (string, int) {
	f := d.FM.Board + decideStoriesDir + slug + decideItemSuffix
	if !decideSlug.MatchString(slug) || !d.FM.Store.IsFile(f) {
		return "", NotFailed
	}
	st := d.fm(f, decideKeyStatus)
	held := st == decideBlocked && d.getFM(f, decideKeyHeldBy) != ""
	if st != decideReady && !(drop && (st == decideReview || held)) {
		return "", NotFailed
	}
	needOpen := st != decideReady
	if !d.agentKind(d.fm(f, decideKeyKind)) {
		return "", NotFailed
	}
	if d.pane(slug) == "" {
		if !drop {
			return "", NotFailed
		}
		needOpen = true
	}
	src, err := base.RepoDir(d.FM.Store, d.FM.ProjectDir, d.ReposDir, d.fm(f, decideKeyRepo))
	if err != nil {
		d.line(slug + ": " + err.Error() + ", so this close counts no failed build and clears nothing")
		return "", NotFailed
	}
	prs, merging, open, ok := d.list(src, slug)
	if !ok {
		d.line(slug + ": could not list the PRs on story/" + slug + ", so this close counts no failed build and clears nothing")
		return "", NotFailed
	}
	if merging {
		return "", BuildMerging
	}
	if needOpen && !open {
		return "", NotFailed
	}
	return prs, Failed
}

// ImpossibleRefused is impossible_refused, once bash's: why `close <name> impossible`
// cannot hand name's story on, and true; or "" and false when it can: a story on the board, still
// ready, of a kind an agent builds. Whether its build can be cleared does not matter.
func (d Deps) ImpossibleRefused(name string) (string, bool) {
	f := d.FM.Board + decideStoriesDir + name + decideItemSuffix
	if !decideSlug.MatchString(name) || !d.FM.Store.IsFile(f) {
		return "there is no story file " + f, true
	}
	if st := d.fm(f, decideKeyStatus); st != decideReady {
		if st == "" {
			st = "without a status"
		}
		return "its story is " + st + ", not ready", true
	}
	if kind := d.fm(f, decideKeyKind); !d.agentKind(kind) {
		return "its story is kind: " + kind + ", which no agent builds", true
	}
	return "", false
}

// agentKind is AgentKind over Kinds.
func (d Deps) agentKind(kind string) bool { return AgentKind(d.Kinds, kind) }

// AgentKind is agent_kind (bin/lib/build.sh) over kinds, the frame's AGENT_KINDS, space-separated: true
// for an empty kind, which means code, or one of kinds' words. internal/stepup's Story reads it too.
func AgentKind(kinds, kind string) bool {
	return kind == "" || slices.Contains(strings.Fields(kinds), kind)
}

// Merging is decideStates' first read alone, over gh's list of the PRs on story/<slug>:
// any(p['state'] == 'MERGED' or (p['state'] == 'OPEN' and p.get('autoMergeRequest')) for p in d), with
// an error where Python raised. internal/stepup's Story reads it, as step_up_story ran the same Python.
func Merging(prs []byte) (bool, error) {
	merging, _, err := decideStates(prs)
	return merging, err
}

// Items is what Python's `for p in d` walks over a decoded gh list (decideItems).
func Items(v any) ([]any, error) { return decideItems(v) }

// pane is `agent_field "$(agent_name <slug>)" pane_id`: the pane herdr lists slug's builder in, among
// this project's panes, or "" when there is none or the list cannot be read.
func (d Deps) pane(slug string) string {
	q := agentnames.Query{Name: agentnames.Cut(slug, d.NameMax), Field: agentnames.FieldPane}
	v, err := agentnames.Field(d.List(), agentnames.OwnPanes(d.FM.Store, d.State), q)
	if err != nil {
		return ""
	}
	return v
}

// list is failed_build's one read of the PRs: origin's URL in src, then
// `gh pr list -R <url> --head story/<slug> --state all --json ...` within FailedBuildGhSeconds, and
// whether any merged or is open with auto-merge set, and whether any is open. git's and gh's stderr
// pass to Stderr. ok is false when git, gh or the JSON failed.
func (d Deps) list(src, slug string) (prs string, merging, open, ok bool) {
	git, err := d.Repo.Run(iface.GitCall{Dir: src, Bound: decideGitBound, Args: []string{"remote", "get-url", "origin"}})
	d.pass([]byte(git.Stderr))
	if err != nil || git.TimedOut || git.Code != 0 {
		return "", false, false, false
	}
	url := strings.TrimRight(git.Stdout, "\n")
	ctx, cancel := context.WithTimeout(context.Background(), FailedBuildGhSeconds*time.Second)
	defer cancel()
	gh := d.Host.Run(ctx, "pr", "list", "-R", url, "--head", decideBranch+slug, "--state", "all", "--json", decidePRFields)
	d.pass(gh.Stderr)
	if gh.NoStart != nil || gh.CutShort || gh.Signal != 0 || gh.Exit != 0 {
		return "", false, false, false
	}
	prs = string(bytes.TrimRight(gh.Stdout, "\n"))
	merging, open, err = decideStates([]byte(prs))
	return prs, merging, open, err == nil
}

// decideStates is failed_build's two Python reads of gh's list:
// any(p['state'] == 'MERGED' or (p['state'] == 'OPEN' and p.get('autoMergeRequest')) for p in d),
// then any(p['state'] == 'OPEN' for p in d). The first stops at its first hit, as any() does, so an
// entry past it is never read; an entry it reads that is no object or has no state fails, as Python
// raised. The second reads only once the first found none, so every entry has a state by then.
func decideStates(text []byte) (merging, open bool, err error) {
	v, err := pyjson.Decode(text)
	if err != nil {
		return false, false, err
	}
	items, err := decideItems(v)
	if err != nil {
		return false, false, err
	}
	for _, p := range items {
		obj, ok := p.(pyjson.Object)
		if !ok {
			return false, false, errors.New("a PR in gh's list is no object")
		}
		s, ok := obj.Get(decideStateKey)
		if !ok {
			return false, false, errors.New("a PR in gh's list has no state")
		}
		state, _ := s.(string)
		auto, _ := obj.Get(decideAutoKey)
		if state == decideMerged || state == decideOpen && panes.Truthy(auto) {
			return true, false, nil
		}
		open = open || state == decideOpen
	}
	return false, open, nil
}

// decideItems is what Python's `for p in d` walks: a list's entries. An empty object or string walks
// none; a non-empty one walks keys or characters, which p['state'] then refuses, and anything else is
// not iterable.
func decideItems(v any) ([]any, error) {
	switch x := v.(type) {
	case []any:
		return x, nil
	case pyjson.Object:
		if len(x) == 0 {
			return nil, nil
		}
	case string:
		if x == "" {
			return nil, nil
		}
	}
	return nil, errors.New("gh's list is no list of PRs")
}

// fm is `fm <file> <key>`: the value, its newline cut as $( ) cuts it. A read that fails is said on
// Stderr and gives "", as bash's failed sed or state die left the value empty.
func (d Deps) fm(f, key string) string {
	out, _, err := d.FM.FM(f, key)
	return d.value(out, err)
}

// getFM is `get_fm <file> <key>`, as fm is `fm`.
func (d Deps) getFM(f, key string) string {
	out, _, err := d.FM.GetFM(f, key)
	return d.value(out, err)
}

// value is a front-matter read's value as $( ) gives it, or "" with the read's error on Stderr.
func (d Deps) value(out []byte, err error) string {
	if err != nil {
		d.line(err.Error())
		return ""
	}
	return string(bytes.TrimRight(out, "\n"))
}

// line writes "swarm: <text>" and a newline to Stderr.
func (d Deps) line(text string) { d.pass([]byte(decideLinePrefix + text + "\n")) }

// pass writes b to Stderr. A write that fails is dropped, as bash's echo to a closed stderr was.
func (d Deps) pass(b []byte) {
	if len(b) > 0 {
		_, _ = d.Stderr.Write(b)
	}
}
