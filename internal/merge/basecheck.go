package merge

// NewHeadCheck, merge_base_update's checks on the head GitHub made by merging the base into a PR
// (bin/lib/merge.sh:832-861), and ShortSHAs, short_shas (merge.sh:1636). Nothing runs them yet: the
// base update's port calls NewHeadCheck, and port-merge's Go reuses ShortSHAs.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// NewHead is a PR's head that moved after merge asked GitHub to merge its base in: the PR's Repo
// (owner/repo) and URL, its Head before and New after, the Base merged in, and Wait, how long each
// read may take, as BASE_MOVED_WAIT bounds each of bash's.
type NewHead struct {
	Repo, URL, Head, New, Base string
	Wait                       time.Duration
}

// basecheckSHA is a full commit SHA, as bash's ^[0-9a-f]{40}$ matches it.
var basecheckSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)

// basecheckWebFlow is the committer of GitHub's own merges.
const basecheckWebFlow = "web-flow"

// basecheckNoLogin is the committer named for a commit whose committer has no login.
const basecheckNoLogin = "-"

// basecheckReview ends every refusal.
const basecheckReview = ": review the new head as for any new head"

// errBasecheckWait is the cause of the merged mode's context once Wait has passed, which tells its
// deadline from any other end, as bash's within tells it by exit 142.
var errBasecheckWait = errors.New("the base update's wait passed")

// NewHeadCheck is merge_base_update's checks on h.New, rule for rule. It gives h.New's second parent
// when the head is GitHub's merge of h.Base into h.Head and brings only the base, and otherwise
// refuses with bash's merge_fail text, word for word: a head that is no SHA; a commit gh cannot read;
// a committer not web-flow or a signature not verified; parents that are not h.Head then one SHA; a
// base tip gh cannot read; a second parent not the tip whose compare with it cannot be read or is
// neither ahead nor identical; then the merged mode, which lists a path, is cut at h.Wait or ends any
// other way. Every gh call runs under d.Context, cut at h.Wait.
func NewHeadCheck(d Deps, h NewHead) (string, error) {
	second, why := basecheckParents(d, h)
	if why == "" {
		why = basecheckOnBase(d, h, second)
	}
	if why == "" {
		why = basecheckMerged(d, h, second)
	}
	if why != "" {
		return "", fmt.Errorf("base merge unchecked: %s's head moved from %s to %s%s%s",
			h.URL, cutRunes(h.Head, shortSHA), cutRunes(h.New, shortSHA), why, basecheckReview)
	}
	return second, nil
}

// ShortSHAs is short_shas: each SHA cut to its first seven characters, a space between, or "none"
// when there are none.
func ShortSHAs(shas []string) string {
	if len(shas) == 0 {
		return "none"
	}
	short := make([]string, len(shas))
	for i, s := range shas {
		short[i] = cutRunes(s, shortSHA)
	}
	return strings.Join(short, " ")
}

// basecheckParents is the checks up to the parents: h.New's second parent, or the refusal's middle.
func basecheckParents(d Deps, h NewHead) (string, string) {
	if !basecheckSHA.MatchString(h.New) {
		return "", ", not a commit SHA"
	}
	v, ok := basecheckRead(d, h.Wait, "repos/"+h.Repo+"/commits/"+h.New)
	if !ok {
		return "", ", and gh cannot read its parents"
	}
	who, verified, parents, ok := basecheckCommit(v)
	if !ok {
		return "", ", and gh cannot read its parents"
	}
	if who != basecheckWebFlow || !verified {
		sig := "unverified"
		if verified {
			sig = "verified"
		}
		return "", fmt.Sprintf(", which GitHub did not make (committer %s, signature %s; GitHub's own merges are web-flow's, verified)", who, sig)
	}
	if len(parents) != 2 || parents[0] != h.Head || !basecheckSHA.MatchString(parents[1]) {
		return "", fmt.Sprintf(", whose parents (%s) are not %s then a commit on %s", ShortSHAs(parents), cutRunes(h.Head, shortSHA), h.Base)
	}
	return parents[1], ""
}

// basecheckOnBase is the check that second is on h.Base: the base's tip, or a commit the tip is ahead
// of or identical to. It gives the refusal's middle, or "".
func basecheckOnBase(d Deps, h NewHead, second string) string {
	p2 := cutRunes(second, shortSHA)
	v, ok := basecheckRead(d, h.Wait, "repos/"+h.Repo+"/branches/"+strings.ReplaceAll(h.Base, "/", "%2F"))
	if ok {
		v, ok = basecheckKeys(v, "commit", "sha")
	}
	if !ok {
		return fmt.Sprintf(", and gh cannot read %s's head to check its second parent %s", h.Base, p2)
	}
	tip := Str(v)
	if second == tip {
		return ""
	}
	v, ok = basecheckRead(d, h.Wait, "repos/"+h.Repo+"/compare/"+second+"..."+tip)
	if ok {
		v, ok = basecheckKeys(v, "status")
	}
	if !ok {
		return fmt.Sprintf(", and gh cannot tell whether its second parent %s is on %s", p2, h.Base)
	}
	if st := Str(v); st != "ahead" && st != "identical" {
		return fmt.Sprintf(", whose second parent %s is not on %s (compared with %s's head %s: %s)", p2, h.Base, h.Base, cutRunes(tip, shortSHA), st)
	}
	return ""
}

// basecheckMerged is the merged mode on h.Head, h.New and second, run in-process under d.Context cut
// at h.Wait: "" when it lists no path, else the refusal's middle.
func basecheckMerged(d Deps, h NewHead, second string) string {
	ctx, cancel := context.WithTimeoutCause(cigateContext(d), h.Wait, errBasecheckWait)
	defer cancel()
	var out bytes.Buffer
	md := d
	md.Context, md.Stdout = ctx, &out
	code, err := mergedMode(md, h.Repo, []string{h.Head, h.New, second})
	p2 := cutRunes(second, shortSHA)
	switch {
	case err == nil && code == 0:
		return ""
	case err == nil:
		return fmt.Sprintf(", which cannot be shown to bring only %s's %s: %s (a file the PR changes too, or not as %s has it)",
			h.Base, p2, strings.TrimRight(out.String(), "\n"), p2)
	case errors.Is(context.Cause(ctx), errBasecheckWait):
		return fmt.Sprintf(", and gh did not say within %ss what it changes", strconv.FormatFloat(h.Wait.Seconds(), 'f', -1, 64))
	}
	return fmt.Sprintf(", and what it changes cannot be read (%s)", err)
}

// basecheckRead is gh api path, cut at wait, read as json.load reads it. False when gh fails, is cut
// short, or writes what is not UTF-8 or not JSON, as bash's pipe into json fails on each.
func basecheckRead(d Deps, wait time.Duration, path string) (any, bool) {
	ctx, cancel := context.WithTimeout(cigateContext(d), wait)
	defer cancel()
	out, err := hostCalls{d.Host}.gh(ctx, "api", path)
	if err != nil {
		return nil, false
	}
	v, err := Loads(out)
	return v, err == nil
}

// basecheckCommit is bash's json line over the commit: the committer's login (basecheckNoLogin when
// it has none), whether the signature's verified is true, and each parent's sha. False where Python
// raises: an answer, committer, commit or verification that is set but no object, a login that is
// set but no string, no parents, or a parent that is no object with a string sha.
func basecheckCommit(v any) (string, bool, []string, bool) {
	d, ok := v.(*Object)
	if !ok {
		return "", false, nil, false
	}
	login, ok := basecheckOr(pyGet(d, "committer"), "login")
	who, isStr := login.(string)
	if !ok || (pyTruthy(login) && !isStr) {
		return "", false, nil, false
	}
	if !pyTruthy(login) {
		who = basecheckNoLogin
	}
	sig, ok1 := basecheckOr(pyGet(d, "commit"), "verification")
	sig, ok2 := basecheckOr(sig, "verified")
	verified, _ := sig.(bool)
	ps, ok3 := d.Get("parents")
	items, ok4 := behindItems(ps)
	if !ok1 || !ok2 || !ok3 || !ok4 {
		return "", false, nil, false
	}
	parents := make([]string, len(items))
	for i, p := range items {
		sha, ok := basecheckKeys(p, "sha")
		if parents[i], isStr = sha.(string); !ok || !isStr {
			return "", false, nil, false
		}
	}
	return who, verified, parents, true
}

// basecheckOr is Python's (v or {}).get(key): nil when v is falsy or has no key, and false when v is
// truthy and no object, which has no get.
func basecheckOr(v any, key string) (any, bool) {
	if !pyTruthy(v) {
		return nil, true
	}
	o, ok := v.(*Object)
	if !ok {
		return nil, false
	}
	return pyGet(o, key), true
}

// basecheckKeys is Python's v[key][...]: false when a value on the way is no object or lacks its key.
func basecheckKeys(v any, keys ...string) (any, bool) {
	for _, k := range keys {
		o, ok := v.(*Object)
		if !ok {
			return nil, false
		}
		if v, ok = o.Get(k); !ok {
			return nil, false
		}
	}
	return v, true
}
