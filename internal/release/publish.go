package release

// publish.go is scripts/publish-release.sh's plan in Go: which of draft, attach, publish and move
// release.yml must run for a push to main. cmd/releaseplan runs it. No workflow does yet: release.yml
// still runs the script, so a change to one belongs in the other too.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/merge"
)

const (
	// publishPrefix starts the one line a plan or a refusal prints.
	publishPrefix = "publish-release: "
	// publishNone is the steps of a plan with nothing to do.
	publishNone = "none"
	// The steps, in the order release.yml runs them.
	publishDraft, publishAttach, publishPublish, publishMove = "draft", "attach", "publish", "move"
	// publish404 is what gh prints on stderr, exiting 1, when what it asked for is not there.
	publish404 = "HTTP 404"
	// publishSpace is JSON's whitespace, which may stand between two pages of releases.
	publishSpace = " \t\r\n"
)

var (
	publishRepoRE = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	publishRefRE  = regexp.MustCompile(`^[A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+)*$`)
)

// PublishIn is the push PublishPlan plans for.
type PublishIn struct {
	// Repo is owner/name, SHA the pushed commit and Before the push's previous tip.
	Repo, SHA, Before string
	// Ref is the branch a release moves, confirmBranch when it is empty.
	Ref string
	// Build and List are the release contract, as Files takes them.
	Build string
	List  func() (stdout string, ok bool)
}

// PublishOut is a plan.
type PublishOut struct {
	// Steps is none, or the steps to run, in order, a space between each.
	Steps string
	// Tag is the release's v<version>, "" when Steps is none.
	Tag string
	// Line says the steps and why, on one line.
	Line string
}

// Outputs is the plan as the lines GITHUB_OUTPUT takes: steps=, then tag= unless the steps are none.
func (p PublishOut) Outputs() []string {
	lines := []string{"steps=" + p.Steps}
	if p.Tag != "" {
		lines = append(lines, "tag="+p.Tag)
	}
	return lines
}

// PublishPlan plans the release of in.SHA. The error is a refusal, its text the one line to print, and
// it comes with no steps. It only reads. It decides in this order:
//   - The version in checkPlugin at SHA is Before's: none, with no gh call, so a gh that is down never
//     turns main red on a push that releases nothing. A Before that git cannot read, such as a new
//     branch's zeros, makes the push a bump.
//   - A bump's version must be MAJOR.MINOR.PATCH, and above Before's when that is one too.
//   - Ref must exist and not have diverged from SHA (publishRef). It is read before the tag and the
//     releases, so a release that cannot move is never drafted.
//   - The tag and the releases of the version decide the rest (publishState).
//
// Only a token with write access sees drafts, so a plan made with a read-only one can say draft where
// a draft is there already. Two runs at once can both plan draft: the caller runs one at a time.
func (d Deps) PublishPlan(in PublishIn) (PublishOut, error) {
	if in.Ref == "" {
		in.Ref = confirmBranch
	}
	if err := publishCheck(in); err != nil {
		return PublishOut{}, err
	}
	version, why, err := d.publishBump(in)
	if err != nil {
		return PublishOut{}, err
	}
	if version == "" {
		return publishAnswer("", why), nil
	}
	tag := stagePrefix + version
	move, refWhy, err := d.publishRef(in)
	if err != nil {
		return PublishOut{}, err
	}
	tagged, err := d.publishTag(in, tag)
	if err != nil {
		return PublishOut{}, err
	}
	releases, err := d.publishReleases(in, tag)
	if err != nil {
		return PublishOut{}, err
	}
	steps, why, err := d.publishState(in, tag, tagged, releases)
	if err != nil {
		return PublishOut{}, err
	}
	if move {
		steps = append(steps, publishMove)
	}
	return publishAnswer(tag, why+"; "+refWhy, steps...), nil
}

// publishAnswer is the plan of steps for tag, none when there are no steps.
func publishAnswer(tag, why string, steps ...string) PublishOut {
	out := PublishOut{Steps: strings.Join(steps, " "), Tag: tag}
	if len(steps) == 0 {
		out = PublishOut{Steps: publishNone}
	}
	out.Line = publishPrefix + "steps=" + out.Steps + " (" + publishLine(why) + ")"
	return out
}

// publishRefuse is a refusal: why after publishPrefix, on one line.
func publishRefuse(format string, args ...any) error {
	return errors.New(publishPrefix + publishLine(fmt.Sprintf(format, args...)))
}

// publishLine is s on one line.
func publishLine(s string) string { return strings.ReplaceAll(s, "\n", " ") }

// publishCheck refuses a push whose fields could not go in a gh path or a git argument.
func publishCheck(in PublishIn) error {
	switch {
	case !confirmSHARE.MatchString(in.SHA):
		return publishRefuse("SHA '%s' is not a commit SHA", in.SHA)
	case !publishRepoRE.MatchString(in.Repo):
		return publishRefuse("REPO '%s' is not owner/name", in.Repo)
	case !publishRefRE.MatchString(in.Ref):
		return publishRefuse("REF '%s' is not a branch name", in.Ref)
	}
	return nil
}

// publishBump is the version in.SHA releases, or "" and why when the push bumps none.
func (d Deps) publishBump(in PublishIn) (version, why string, err error) {
	at := nonfixRulesCut(in.SHA)
	version, ok := d.publishVersion(in.SHA)
	if !ok {
		return "", "", publishRefuse("cannot read the version in %s at %s", checkPlugin, at)
	}
	old, read := "", false
	if confirmSHARE.MatchString(in.Before) {
		old, read = d.publishVersion(in.Before)
	}
	quoted := publishQuote(version)
	if read && version == old {
		return "", "the version " + quoted + " at " + at + " is BEFORE's: no bump", nil
	}
	if _, ok := TagVersion(stagePrefix + version); !ok {
		return "", "", publishRefuse("the version %s at %s is not MAJOR.MINOR.PATCH", quoted, at)
	}
	if _, ok := TagVersion(stagePrefix + old); ok && !publishAbove(version, old) {
		return "", "", publishRefuse("the version %s at %s is not greater than BEFORE's %s", version, at, old)
	}
	return version, "", nil
}

// publishVersion is the version in checkPlugin at commit; ok is false when git cannot read the file,
// it is not JSON or its version is not a string.
func (d Deps) publishVersion(commit string) (version string, ok bool) {
	r, answered := d.Git("show", commit+":"+checkPlugin)
	if !answered || r.Code != 0 {
		return "", false
	}
	v, err := publishAt(r.Stdout, checkVersion)
	version, ok = v.(string)
	return version, err == nil && ok
}

// publishAbove is true when the MAJOR.MINOR.PATCH a is above b, each field a number of any length. A
// field too long to read makes it false, so the bump refuses.
func publishAbove(a, b string) bool {
	v, errA := checkFields(a)
	w, errB := checkFields(b)
	return errA == nil && errB == nil && checkAbove(v, w)
}

// publishQuote is s as a JSON string, so a newline or a quote in it shows and the line stays one.
func publishQuote(s string) string {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(s) // a string always encodes, and a Buffer takes every write
	return strings.TrimSuffix(b.String(), "\n")
}

// errPublishPath is publishAt's error for a key of a value that is no object.
var errPublishPath = errors.New("a key of a value that is no JSON object")

// publishAt is jq's path read of the JSON text: the value under keys, one inside another, nil for a key
// that is not there or is under a null.
func publishAt(text string, keys ...string) (any, error) {
	v, err := merge.Loads(text)
	if err != nil {
		return nil, err
	}
	for _, k := range keys {
		if v == nil {
			return nil, nil
		}
		o, ok := v.(*merge.Object)
		if !ok {
			return nil, errPublishPath
		}
		v, _ = o.Get(k)
	}
	return v, nil
}

// publishGh is one gh api read of what. found is false only when on404 is set and gh says there is no
// such thing; any other failure refuses. It sets no timeout: the calling job's bounds it.
func (d Deps) publishGh(what string, on404 bool, args ...string) (body string, found bool, err error) {
	r := d.Host.Run(context.Background(), append([]string{"api"}, args...)...)
	exit, said := r.Exit, string(r.Stderr)
	switch {
	case r.NoStart != nil:
		exit, said = upgradeNoStart, r.NoStart.Error()
	case r.Signal != 0:
		exit = upgradeSignal + r.Signal
	}
	if exit == 0 && !r.CutShort {
		return string(r.Stdout), true, nil
	}
	if on404 && exit == 1 && strings.Contains(said, publish404) {
		return "", false, nil
	}
	first, _, _ := strings.Cut(said, "\n")
	if first = strings.ReplaceAll(first, "\r", ""); first != "" {
		first = ", " + first
	}
	return "", false, publishRefuse("gh cannot read %s: exit %d%s", what, exit, first)
}

// publishObject is what the git ref name points at, in gh's answer for it, each field as jq prints it.
// ok is false when the answer is for another ref or names no object.
func publishObject(body, name string) (kind, sha string, ok bool) {
	ref, err := publishAt(body, "ref")
	if err != nil || ref != name {
		return "", "", false
	}
	k, errKind := publishAt(body, "object", "type")
	s, errSHA := publishAt(body, "object", "sha")
	return publishText(k), publishText(s), errKind == nil && errSHA == nil
}

// publishText is v as jq prints it in a string: a string as it is, anything else as JSON.
func publishText(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return merge.Dumps(v)
}

// publishRef compares in.Ref's commit with in.SHA, by its SHA, so both reads see one commit. move is
// true when Ref is behind it, false when Ref is at it or past it, and why says which. A Ref that is
// missing or has diverged refuses.
func (d Deps) publishRef(in PublishIn) (move bool, why string, err error) {
	to := nonfixRulesCut(in.SHA)
	body, found, err := d.publishGh("the branch "+in.Ref, true, "repos/"+in.Repo+"/git/ref/heads/"+in.Ref)
	if err != nil {
		return false, "", err
	}
	if !found {
		return false, "", publishRefuse("the branch %s does not exist, and a release never creates it", in.Ref)
	}
	kind, sha, ok := publishObject(body, "refs/heads/"+in.Ref)
	if !ok || kind != "commit" || !confirmSHARE.MatchString(sha) {
		return false, "", publishRefuse("gh's answer for the branch %s names no commit", in.Ref)
	}
	body, _, err = d.publishGh(in.Ref+" compared with "+to, false, "repos/"+in.Repo+"/compare/"+sha+"..."+in.SHA)
	if err != nil {
		return false, "", err
	}
	v, _ := publishAt(body, "status") // no JSON has no status either
	status, _ := v.(string)
	from := in.Ref + " at " + nonfixRulesCut(sha)
	switch status {
	case "ahead":
		return true, from + " is behind it", nil
	case "identical":
		return false, in.Ref + " is at it already", nil
	case "behind":
		return false, from + " is past it", nil
	case "diverged":
		return false, "", publishRefuse("the branch %s has diverged from %s, and a release only moves it forward", from, to)
	}
	return false, "", publishRefuse("gh's compare of %s with %s has no status a release knows: '%s'", in.Ref, to, status)
}

// publishTag is true when tag is on in.SHA and false when there is no such tag. An annotated tag and a
// tag on another commit refuse.
func (d Deps) publishTag(in PublishIn, tag string) (tagged bool, err error) {
	body, found, err := d.publishGh("the tag "+tag, true, "repos/"+in.Repo+"/git/ref/tags/"+tag)
	if err != nil || !found {
		return false, err
	}
	kind, sha, ok := publishObject(body, "refs/tags/"+tag)
	switch {
	case !ok:
		return false, publishRefuse("gh's answer for the tag %s names no object", tag)
	case kind != "commit":
		return false, publishRefuse("the tag %s is an annotated tag (its object is a %s), and a release tags the commit itself", tag, kind)
	case sha != in.SHA:
		return false, publishRefuse("the tag %s is on %s, not %s: that version was released from another commit",
			tag, nonfixRulesCut(sha), nonfixRulesCut(in.SHA))
	}
	return true, nil
}

// publishRelease is one release of the version.
type publishRelease struct {
	draft bool
	json  *merge.Object
}

// String names r as a refusal does.
func (r publishRelease) String() string {
	if r.draft {
		return "a draft"
	}
	return "a published release"
}

// publishReleases is the releases, draft or published, whose tag_name is exactly tag, from every page.
func (d Deps) publishReleases(in PublishIn, tag string) ([]publishRelease, error) {
	body, _, err := d.publishGh("the releases", false, "--paginate", "repos/"+in.Repo+"/releases?per_page=100")
	if err != nil {
		return nil, err
	}
	found, ok := publishPages(body, tag)
	if !ok {
		return nil, publishRefuse("gh's answer for the releases is not a list of releases")
	}
	return found, nil
}

// publishPages is tag's releases in text, one JSON list or several one after another. ok is false for
// text that holds no list or anything else, and for a page publishPage cannot read.
func publishPages(text, tag string) (found []publishRelease, ok bool) {
	text = strings.TrimLeft(text, publishSpace)
	if text == "" {
		return nil, false
	}
	for text != "" {
		v, end, err := merge.RawDecode(text, 0)
		page, isList := v.([]any)
		if err != nil || !isList {
			return nil, false
		}
		releases, ok := publishPage(page, tag)
		if !ok {
			return nil, false
		}
		found = append(found, releases...)
		text = strings.TrimLeft(text[end:], publishSpace)
	}
	return found, true
}

// publishPage is tag's releases on one page. ok is false when one has no true or false draft.
func publishPage(page []any, tag string) (found []publishRelease, ok bool) {
	for _, item := range page {
		o, ok := item.(*merge.Object)
		if !ok {
			continue
		}
		if name, _ := o.Get("tag_name"); name != tag {
			continue
		}
		v, _ := o.Get("draft")
		draft, ok := v.(bool)
		if !ok {
			return nil, false
		}
		found = append(found, publishRelease{draft, o})
	}
	return found, true
}

// publishState is the steps, but for move, that the tag (on in.SHA, or none) and its releases leave to
// do, and why:
//   - no tag and no release: draft attach publish;
//   - no tag and one draft of in.SHA, which a run that stopped before publish left: attach publish,
//     whatever files it holds, as attach replaces them;
//   - the tag and one published release with every file, which a run that stopped before move left: no
//     step.
//
// Anything else refuses, naming the state.
func (d Deps) publishState(in PublishIn, tag string, tagged bool, releases []publishRelease) (steps []string, why string, err error) {
	at := nonfixRulesCut(in.SHA)
	switch {
	case len(releases) > 1:
		names := make([]string, len(releases))
		for i, r := range releases {
			names[i] = r.String()
		}
		return nil, "", publishRefuse("%s has two or more releases (%s), and plan cannot tell which to finish", tag, strings.Join(names, ", "))
	case !tagged && len(releases) == 0:
		return []string{publishDraft, publishAttach, publishPublish}, tag + " at " + at + " has no tag and no release", nil
	case !tagged && releases[0].draft:
		if err := publishDraftOf(in, tag, releases[0]); err != nil {
			return nil, "", err
		}
		return []string{publishAttach, publishPublish}, tag + " has a draft at " + at + " and no tag", nil
	case !tagged:
		return nil, "", publishRefuse("%s has a published release but no tag, and plan never writes to a published release", tag)
	case len(releases) == 1 && !releases[0].draft:
		if err := d.publishWhole(in, tag, releases[0]); err != nil {
			return nil, "", err
		}
		return nil, tag + " at " + at + " is published with every file", nil
	}
	found := "no release"
	if len(releases) == 1 {
		found = releases[0].String()
	}
	return nil, "", publishRefuse("the tag %s is at %s with no published release (%s), and plan publishes only a release whose tag does not exist yet", tag, at, found)
}

// publishDraftOf refuses a draft whose target is not in.SHA: another commit, or a branch's name.
func publishDraftOf(in PublishIn, tag string, r publishRelease) error {
	v, _ := r.json.Get("target_commitish")
	target, _ := v.(string)
	if target == in.SHA {
		return nil
	}
	if confirmSHARE.MatchString(target) {
		target = nonfixRulesCut(target)
	}
	return publishRefuse("%s has a draft at '%s', not %s, and plan finishes only a draft of the pushed commit", tag, target, nonfixRulesCut(in.SHA))
}

// publishWhole refuses a published release that lacks a file of the contract (Files), or has not
// uploaded it, naming each: plan never writes to a published release.
func (d Deps) publishWhole(in PublishIn, tag string, r publishRelease) error {
	files, err := d.Files(in.Build, in.List)
	if err != nil {
		return publishRefuse("%s", err)
	}
	uploaded, ok := confirmUploaded(r.json)
	if !ok {
		return publishRefuse("cannot read the files of %s's release", tag)
	}
	missing := slices.DeleteFunc(files, func(name string) bool { return uploaded[name] })
	if len(missing) > 0 {
		return publishRefuse("%s's published release lacks %s, and plan never writes to a published release", tag, strings.Join(missing, ", "))
	}
	return nil
}
