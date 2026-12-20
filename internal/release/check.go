package release

// check.go is what bash's release_check, release_retro and release_moved (bin/lib/merge.sh) were,
// rule for rule: merge --release's checks of the version bump, past its file list. The binary's
// _reader release-check and release-moved (cmd/swarm/reader_release.go) run it, for bash's two
// wrappers.

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/merge"
)

const (
	// checkPlugin is the file a release PR changes, read at the base and the head.
	checkPlugin = ".claude-plugin/plugin.json"
	// checkRefused starts every refusal, as merge_fail is given it.
	checkRefused = "--release: "
	// checkBodyWait bounds the gh pr view of the PR's body, which bash ran with no bound
	// (contradictions): a hung gh then reads as gh unable to read the body.
	checkBodyWait = 30 * time.Second
	// checkVersion is plugin.json's key the bump changes, and the one the compare leaves out.
	checkVersion = "version"
	// checkHand is what a retro gate refusal adds when the board is outside the project's repo, where
	// neither of its reads can pass.
	checkHand = "; merge it yourself if it may ship without a retro"
	// checkNotJSON is the compare's line for any text Python's json.loads, .pop or int raises on.
	checkNotJSON = "cannot read " + checkPlugin + " as JSON"
	// checkRetroDir is where a minor's retro file sits under the board, as the pass line names it.
	checkRetroDir = "retros/v"
)

// checkSemver is the compare's re.fullmatch(r"\d+\.\d+\.\d+", x): Python's \d on a str is any
// Unicode decimal digit (category Nd), so ١.٣.٠ passes it and int reads each field.
var checkSemver = regexp.MustCompile(`^\p{Nd}+\.\p{Nd}+\.\p{Nd}+$`)

// errCheckNoVersion is Check's error where plugin_version cannot read a version the compare read,
// such as one written with a \u escape above U+007F. bash's set -e ends the merge there with no line,
// which this names in its place (contradictions).
var errCheckNoVersion = errors.New(checkRefused + "the shell cannot read the version of " + checkPlugin +
	" (a \\u escape above U+007F in it)")

// CheckIn is what Check and Moved read beside Deps: release_check's arguments and the reads it makes
// through code internal/release may not import.
type CheckIn struct {
	// Repo is owner/name, Base the PR's base branch, Head its head commit and PR its number, as
	// release_check's four arguments are.
	Repo, Base, Head, PR string
	// Target is MERGE_TARGET, the PR as the user gave it, which the refusals name.
	Target string
	// Human is CFG_merge == human: the grant is then read too.
	Human bool
	// BaseFor is base_for for the project: its base branch, and false when it cannot tell.
	BaseFor func() (string, bool)
	// Fetch is fetch_branch for the project, as Base takes it.
	Fetch func(branch string) bool
	// Grant gives Grant's three board reads (Status, ItemHLD, Grants); Check fills in the rest.
	Grant GrantIn
	// BoardPaths are board_paths' lines, which the docs gate takes.
	BoardPaths []string
}

// CheckOut is what Check leaves for the merge: RELEASE_BASE, RELEASE_VERSION and RELEASE_TAG, and
// the lines it printed. With an error, Lines are those printed before the refusal, and the rest is
// what was read by then.
type CheckOut struct {
	// Base is origin/<Base>'s commit, fetched at the start (RELEASE_BASE), which every check reads.
	Base string
	// Version is the head's version (RELEASE_VERSION).
	Version string
	// Tag is origin's tag v<the base's version> for a patch (RELEASE_TAG), "" for a minor.
	Tag string
	// Lines are the retro gate's pass line, with Moved's line and a patch's accepted: lines before it.
	Lines []string
}

// Check is release_check: nil when the release PR may merge, else the refusal as merge_fail is given
// it. The PR goes into the project's base (BaseFor), whose origin commit Base fetches once, first;
// plugin.json at that commit and at the head (merge.Contents, unbounded as pr_contents was) differs
// only in a greater MAJOR.MINOR.PATCH version (checkCompare); the retro gate passes (checkRetro);
// gh gives the PR's body; under merge = human, Grant finds agreed HLDs over the stories merged since
// origin's tag; and Docs passes.
func (d Deps) Check(in CheckIn) (CheckOut, error) {
	var out CheckOut
	want, ok := in.BaseFor()
	if !ok {
		return out, errors.New(checkRefused + "cannot tell the project's base branch")
	}
	if in.Base != want {
		return out, errors.New(checkRefused + in.Target + " goes into " + in.Base + ", not " + want + ", the project's base")
	}
	if out.Base, ok = d.Base(in.Base, in.Fetch); !ok {
		return out, errors.New(checkRefused + "cannot fetch origin/" + in.Base + " to check the release against")
	}
	was, version, err := d.checkVersions(in, out.Base)
	if err != nil {
		return out, err
	}
	out.Version = version
	line, err := d.checkRetro(in, &out, was)
	if err != nil {
		return out, err
	}
	out.Lines = append(out.Lines, line)
	return out, d.checkGates(in, out, was)
}

// Moved is release_moved: origin/<Base> fetched again, just before the merge. When it is still
// was.Base, the check that gave was stands, and out is was with no lines. Otherwise out's first line
// says it moved, and Check runs again on the new base, its out and error after that line.
func (d Deps) Moved(in CheckIn, was CheckOut) (CheckOut, error) {
	kept := CheckOut{Base: was.Base, Version: was.Version, Tag: was.Tag}
	now, ok := d.Base(in.Base, in.Fetch)
	if !ok {
		return kept, errors.New(checkRefused + "cannot fetch origin/" + in.Base + " to see whether it moved since the release check")
	}
	if now == was.Base {
		return kept, nil
	}
	line := "origin/" + in.Base + " moved from " + nonfixRulesCut(was.Base) + " to " + nonfixRulesCut(now) +
		" since the release check, so it runs again"
	out, err := d.Check(in)
	out.Lines = append([]string{line}, out.Lines...)
	return out, err
}

// checkVersions reads plugin.json at base and at the head, compares them (checkCompare), and gives
// the base's version and the head's, each as plugin_version reads it from the text.
func (d Deps) checkVersions(in CheckIn, base string) (was, version string, err error) {
	old, err := d.checkRead(in.Repo, base, "on "+in.Base+" at "+nonfixRulesCut(base))
	if err != nil {
		return "", "", err
	}
	head, err := d.checkRead(in.Repo, in.Head, "at "+nonfixRulesCut(in.Head))
	if err != nil {
		return "", "", err
	}
	if why := checkCompare(old, head, in.Base); why != "" {
		return "", "", errors.New(checkRefused + in.Target + ": " + why)
	}
	// plugin_version <<< "$text": the here-string ends the text with a newline.
	version, okNew := d.Reads.PluginVersion([]byte(head + "\n"))
	was, okOld := d.Reads.PluginVersion([]byte(old + "\n"))
	if !okNew || !okOld {
		return "", "", errCheckNoVersion
	}
	return was, version, nil
}

// checkRead is pr_contents <repo> <ref> plugin.json as a command substitution holds it, its NUL bytes
// and trailing newlines off. where names the ref in the refusal: a file not there, or a read that
// failed any other way.
func (d Deps) checkRead(repo, ref, where string) (string, error) {
	b, err := merge.Contents(context.Background(), d.Host, repo, checkPlugin, ref)
	if errors.Is(err, merge.ErrContentsAbsent) {
		return "", errors.New(checkRefused + "there is no " + checkPlugin + " " + where)
	}
	if err != nil {
		return "", errors.New(checkRefused + "gh cannot read " + checkPlugin + " " + where)
	}
	return nonfixRulesSubst(string(b)), nil
}

// checkCompare is release_check's Python over plugin.json at the base (old) and the head: why the
// bump is refused, or "" when it passes. Both are json.loads' objects; anything that raises (text
// that is not JSON, JSON that is not an object) is checkNotJSON. Then, with "version" popped from
// both (None when absent): the head's must be MAJOR.MINOR.PATCH as a str (checkFields), above the
// base's as Python compares the tuples, and the rest the same as json.dumps(sort_keys=True) writes
// it, so true and 1 differ and key order does not count.
func checkCompare(old, head, base string) string {
	o, okOld := checkObject(old)
	n, okNew := checkObject(head)
	if !okOld || !okNew {
		return checkNotJSON
	}
	v, _ := n.Get(checkVersion)
	w, _ := o.Get(checkVersion)
	fv, err := checkFields(v)
	if err != nil {
		return checkNotJSON
	}
	if fv == nil {
		return "its version " + merge.Repr(v) + " is not MAJOR.MINOR.PATCH"
	}
	fw, err := checkFields(w)
	if err != nil {
		return checkNotJSON
	}
	if fw == nil || !checkAbove(fv, fw) {
		return "its version " + merge.Str(v) + " is not greater than " + merge.Repr(w) + " on " + base
	}
	// Python pops "version" from both. Object has no delete, so both get None in its place: the
	// sorted texts then differ exactly where the popped ones would.
	o.Set(checkVersion, nil)
	n.Set(checkVersion, nil)
	if merge.SortedDumps(o) != merge.SortedDumps(n) {
		return "it changes more of " + checkPlugin + " than its version; if " + base +
			" changed plugin.json after the release branch was cut, merge origin/" + base + " into it and retry"
	}
	return ""
}

// checkObject is json.loads(text) when it is an object, the one value .pop takes.
func checkObject(text string) (*merge.Object, bool) {
	v, err := merge.Loads(text)
	o, ok := v.(*merge.Object)
	return o, err == nil && ok
}

// checkFields is the compare's semver(x): x's three fields as int reads each (merge.PyInt), any
// length, when x is a str that checkSemver matches, else nil. The error is int's ValueError, which
// the compare reads as checkNotJSON; PyInt gives none for a field of Nd digits.
func checkFields(x any) ([]string, error) {
	s, ok := x.(string)
	if !ok || !checkSemver.MatchString(s) {
		return nil, nil
	}
	parts := strings.Split(s, versionSep)
	for i, p := range parts {
		n, err := merge.PyInt(p)
		if err != nil {
			return nil, err
		}
		parts[i] = n
	}
	return parts, nil
}

// checkAbove is semver(v) > semver(w) as Python compares two tuples of ints: the first field that
// differs decides. Each field is PyInt's decimal digits of a value from 0 up, so the longer is the
// larger, and digits of one length compare as text.
func checkAbove(v, w []string) bool {
	for i := range v {
		a, b := v[i], w[i]
		if len(a) != len(b) {
			return len(a) > len(b)
		}
		if a != b {
			return a > b
		}
	}
	return false
}

// checkRetro is release_retro <repo> <base> <was> <version>, version being out.Version: the retro
// gate, under either merge setting, reading git at out.Base alone. Both versions must be ASCII
// digits x.y.z (retroXYZ, as bash's [0-9] test has it). A minor (major.minor above was's, as 10#
// reads them) passes when RetroDone finds its done retro file at out.Base, and reads no tag. A patch
// passes when origin's tag v<was> is on out.Base (Tag), which out.Tag then holds, and the patch gate
// finds every change from it to out.Base a fix (ReleaseChanges), read fresh (checkFresh); out.Lines then
// gains an accepted: line for each Patch-touches trailer the gate used (nonfixGate). line is the
// pass line; every refusal on a board outside the repo adds checkHand.
func (d Deps) checkRetro(in CheckIn, out *CheckOut, was string) (line string, err error) {
	version, hand := out.Version, ""
	if !d.BoardInRepo {
		hand = checkHand
	}
	if !retroXYZ.MatchString(was) || !retroXYZ.MatchString(version) {
		return "", errors.New(checkRefused + "cannot tell whether v" + version + " is a minor or a patch of v" + was +
			", as they are not both digits x.y.z")
	}
	if checkMinor(was, version) {
		why, done := d.RetroDone(out.Base, version, was)
		if !done {
			return "", errors.New(checkRefused + "v" + version + " is a minor, and " + why +
				": run its retro first (swarm.sh next prints retro v" + version + ")" + hand)
		}
		return "retro gate: v" + version + " is a minor; " + d.BoardRel + checkRetroDir + version + retroExt + " " + why, nil
	}
	patch := checkRefused + "v" + version + " is a patch, but "
	tag, err := d.Tag(in.Base, out.Base, was, "")
	if err != nil {
		return "", errors.New(patch + err.Error() + hand)
	}
	out.Tag = tag
	var used []string
	gate := func(repo, from, ref string) (lines []string, err error) {
		lines, used, err = d.checkFresh().nonfixGate(repo, from, ref)
		return lines, err
	}
	lines, ok := ReleaseChanges(gate, in.Repo, tag, out.Base)
	if !ok {
		why := strings.TrimPrefix(lines[len(lines)-1], fixesFailed)
		return "", errors.New(patch + "the fixes since v" + was + " cannot be read (" + why + ")" + hand)
	}
	if len(lines) > 0 {
		return "", errors.New(patch + lines[0] + ": cut a minor after its retro" + hand)
	}
	out.Lines = append(out.Lines, used...)
	if d.Own(in.Repo) {
		return "retro gate: v" + version + " is a patch; every change since v" + was + " is from a fix: true or port: true story, a fix-main build, a dependency bot's version bump or a change only under tests/", nil
	}
	return "retro gate: v" + version + " is a patch; every change since v" + was + " is from a fix: true story, a fix-main build or a dependency bot's version bump", nil
}

// checkMinor is release_retro's split of two ASCII x.y.z versions: true when version's major or
// minor differs from was's, as $((10#...)) reads each (VersionField).
func checkMinor(was, version string) bool {
	a, b := versionFields(was), versionFields(version)
	for i := range 2 {
		x, _ := VersionField(a[i])
		y, _ := VersionField(b[i])
		if x != y {
			return true
		}
	}
	return false
}

// checkFreshReads is Reads with the patch gate's cache read off, as release_retro's fresh run of
// release_changes has it: NonFixGet finds nothing, and NonFixPut still keeps the answer.
type checkFreshReads struct{ Reads }

func (checkFreshReads) NonFixGet(NonFixKey) (string, bool) { return "", false }

// checkFresh is d with checkFreshReads over its Reads.
func (d Deps) checkFresh() Deps {
	d.Reads = checkFreshReads{d.Reads}
	return d
}

// checkGates is release_check's reads past the retro gate, with out as checkRetro left it: the PR's
// body (checkBody), then under merge = human the grant over origin's tag v<was> (out.Tag, else Tag
// read now), then Docs.
func (d Deps) checkGates(in CheckIn, out CheckOut, was string) error {
	body, ok := d.checkBody(in)
	if !ok {
		return errors.New(checkRefused + "gh cannot read the body of " + in.Target)
	}
	tag := out.Tag
	if in.Human {
		if tag == "" {
			t, err := d.Tag(in.Base, out.Base, was, "")
			if err != nil {
				return errors.New(checkRefused + err.Error())
			}
			tag = t
		}
		g := in.Grant
		g.Repo, g.Base, g.Version, g.Tag, g.Checked = in.Repo, in.Base, was, tag, out.Base
		if why := d.Grant(g); why != "" {
			return errors.New(checkRefused + in.Target + " waits on the user's merge (merge = human, and " + why + ")")
		}
	}
	return d.Docs(DocsInput{Repo: in.Repo, Body: body, Base: in.Base, Commit: out.Base, Version: was, Tag: tag, BoardPaths: in.BoardPaths})
}

// checkBody is `gh pr view <pr> --repo <repo> --json body` piped to the json helper's
// d.get('body') or an empty str, within checkBodyWait: the body as print and a command substitution
// leave it, a falsy body being "". ok is false when gh fails or is cut, or its answer is no JSON
// object.
func (d Deps) checkBody(in CheckIn) (body string, ok bool) {
	ctx, cancel := context.WithTimeout(context.Background(), checkBodyWait)
	defer cancel()
	r := d.Host.Run(ctx, "pr", "view", in.PR, "--repo", in.Repo, "--json", "body")
	if r.NoStart != nil || r.CutShort || r.Signal != 0 || r.Exit != 0 {
		return "", false
	}
	o, ok := checkObject(string(r.Stdout))
	if !ok {
		return "", false
	}
	b, _ := o.Get("body")
	if !agentsTruthy(b) {
		return "", true
	}
	return nonfixRulesSubst(merge.Str(b)), true
}
