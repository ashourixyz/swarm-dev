package release

// This file is what bash's release_confirmed and its helpers (release_files, release_left,
// release_on_base and release_compare, bin/lib/merge.sh) were, rule for rule: whether a release is
// done, its tag, its GitHub release, the release's files and confirmBranch all in place. cmd/swarm's
// _reader release-confirmed runs it, for bash's release_confirmed, which is now that one call.

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

const (
	// confirmBranch is RELEASE_BRANCH: the branch release.yml moves to a release's tagged commit last.
	// stable is never checked, as no workflow moves it.
	confirmBranch = "prerelease"
	// confirmWait was RELEASE_WAIT: how long Confirmed waits for the tag, the GitHub release, its
	// files and confirmBranch, when ConfirmIn.Wait is empty.
	confirmWait = 600 * time.Second
	// confirmReadFloor was RELEASE_READ_FLOOR: the least time one read gets, even past the wait.
	confirmReadFloor = 15 * time.Second
	// confirmBinaryName is bin/lib/binary.sh's BINARY_NAME_RE, which binary_download keeps until
	// bash-retired: a second copy for that long, which files_bash_test.go holds to the bash's.
	confirmBinaryName = `^[A-Za-z0-9][A-Za-z0-9._-]*$`
	// confirmSums is the kind of checksums line that names the release's checksum file.
	confirmSums = "sha256"
	// confirmShort is how many characters of a commit an unmet branch names, as ${x:0:7}.
	confirmShort = 7
)

// The kinds of Unmet, each RELEASE_UNMET's first word.
const (
	UnmetList   = "list"   // Files failed, so Confirmed failed at once, with no gh read
	UnmetFiles  = "files"  // the release lacks these files, or has not uploaded them
	UnmetBranch = "branch" // confirmBranch is not at the tag
	UnmetTag    = "tag"    // no tag on the base, or a release that is a draft or cannot be read
	UnmetOther  = "other"  // with ConfirmIn.Exact set, the tag is on another commit: it fails at once
)

// BranchUnread is Unmet.Branch when confirmBranch's read failed or gave no commit.
const BranchUnread = "a commit gh cannot read"

var (
	confirmNameRE = regexp.MustCompile(confirmBinaryName)
	confirmSHARE  = regexp.MustCompile(`^[0-9a-f]{40}$`)
	// confirmWaitRE is a wait in whole seconds as bash's $(( )) reads it alike in every base: no
	// leading 0, which it reads as octal, and no sign or expression.
	confirmWaitRE = regexp.MustCompile(`^(0|[1-9][0-9]*)$`)
	// confirmPollRE is a poll as sleep(1) reads it on every platform: a plain decimal of seconds.
	confirmPollRE = regexp.MustCompile(`^([0-9]+\.?[0-9]*|\.[0-9]+)$`)
)

// ConfirmIn is what Confirmed checks: release v<Version> of Repo (owner/repo), merged as Merge on
// Base.
type ConfirmIn struct {
	Repo, Merge, Version, Base string
	// Exact is RELEASE_EXACT, set on a release through a merge queue: the tag must be on this commit.
	// The caller sets it; it is never read from the environment.
	Exact string
	// Wait is the release wait setting's raw value: whole seconds, confirmWait when it is empty.
	Wait string
	// Poll is the raw seconds between polls, as the caller gives ci_gate its poll (merge.sh's ci_gate
	// call in merge_pr): the merge poll setting, else MERGE_POLL scaled. It is already scaled.
	Poll string
	// Sleep sleeps between polls. The poll is already scaled, so the wiring gives internal/clock's
	// Sleep, not Nap, which would scale it again; a test gives a fake.
	Sleep func(time.Duration)
	// Build is scripts/build.sh's path under the plugin's home, and List runs `bash <Build> --list`:
	// its stdout, and false when it did not exit 0.
	Build string
	List  func() (stdout string, ok bool)
	// Stop, when set, is a stop: each gh read is cut once it ends, and the poll it ends in is the last,
	// so Confirmed returns not ok with no sleep. nil reads to the end of the wait.
	Stop context.Context
}

// Unmet is what the last poll found unmet, as RELEASE_UNMET says it: Kind is one of the Unmet kinds,
// and the fields that kind names are set.
type Unmet struct {
	Kind string
	// Why is Files' why, for UnmetList.
	Why string
	// Files are the files the release lacks or has not uploaded, for UnmetFiles.
	Files []string
	// Branch is confirmBranch's commit, its first 7 characters, or BranchUnread, for UnmetBranch.
	Branch string
	// Tag is the tag's commit: its first 7 characters for UnmetBranch, all of it for UnmetOther.
	Tag string
}

// String is RELEASE_UNMET as bash sets it.
func (u Unmet) String() string {
	switch u.Kind {
	case UnmetList:
		return UnmetList + " " + u.Why
	case UnmetFiles:
		return UnmetFiles + " " + strings.Join(u.Files, ", ")
	case UnmetBranch:
		return UnmetBranch + " " + u.Branch + " " + u.Tag
	case UnmetOther:
		return UnmetOther + " " + u.Tag
	}
	return u.Kind
}

// Confirmed is release_confirmed's answer: ok when release v<Version> is done. Its tag is on Merge, or on a
// later commit of Base (a later push's release run can tag first: release.yml runs one at a time);
// through a merge queue (Exact set) on Exact alone. Its GitHub release is published and lists each
// file Files names, by exact name, in state uploaded. confirmBranch is at the tag's commit: equal,
// not ahead, as a later release run that moved it on means an update would install that later
// version.
//
// It polls for up to Wait, as a green main need not have waited for the release workflow, which
// moves confirmBranch last. Each gh read gets the time left, at least confirmReadFloor; a tag's
// commit is judged once (confirmOnBase), until the tag moves; a poll reads on only while what it has
// read holds. When it is not ok, unmet says what the last poll found unmet. err is a Wait or Poll
// that is not a number of seconds, which bash's $(( )) or sleep could not read either: no gh read
// follows the first, and the second ends the polls.
func (d Deps) Confirmed(in ConfirmIn) (unmet Unmet, ok bool, err error) {
	files, err := d.Files(in.Build, in.List)
	if err != nil {
		return Unmet{Kind: UnmetList, Why: err.Error()}, false, nil
	}
	wait, err := confirmWaitOf(in.Wait)
	if err != nil {
		return Unmet{Kind: UnmetTag}, false, err
	}
	end := d.Clock().Add(wait)
	if in.Stop != nil {
		d.Host = confirmStopHost{CodeHost: d.Host, stop: in.Stop}
	}
	var seen string
	var good bool
	for {
		unmet = Unmet{Kind: UnmetTag}
		tag := d.confirmSHA(in.Repo, "git/ref/tags/v"+in.Version, end)
		// Through a merge queue the tag must be on the release's own merge commit: on a later one, a
		// PR queued with it landed in the same push, and the release holds that PR's code too.
		if in.Exact != "" && confirmSHARE.MatchString(tag) && tag != in.Exact {
			return Unmet{Kind: UnmetOther, Tag: tag}, false, nil
		}
		if confirmSHARE.MatchString(tag) && tag != seen {
			if yes, known := d.confirmOnBase(in, tag, end); known {
				seen, good = tag, yes
			}
		}
		if tag != "" && tag == seen && good {
			if unmet, ok = d.confirmRelease(in, files, tag, end); ok {
				return unmet, true, nil
			}
		}
		if !d.Clock().Before(end) || in.Stop != nil && in.Stop.Err() != nil {
			return unmet, false, nil
		}
		gap, err := confirmPollOf(in.Poll)
		if err != nil {
			return unmet, false, err
		}
		in.Sleep(gap)
	}
}

// confirmRelease reads the GitHub release of a tag on tag's commit, then confirmBranch: ok when the
// release is published with every file of files uploaded and confirmBranch is at tag. Else unmet says
// what is not: the files, the branch, or the tag for a draft or a release that cannot be read.
func (d Deps) confirmRelease(in ConfirmIn, files []string, tag string, end time.Time) (unmet Unmet, ok bool) {
	unmet = Unmet{Kind: UnmetTag}
	r := d.confirmRead(in.Repo, "releases/tags/v"+in.Version, end)
	rel, read := "", false
	if r.Exit == 0 && r.NoStart == nil && !r.CutShort && r.Signal == 0 {
		rel, read = confirmMissing(r.Stdout, files)
	}
	switch {
	case !read:
	case rel == "False":
		ref := d.confirmSHA(in.Repo, "git/ref/heads/"+confirmBranch, end)
		if confirmSHARE.MatchString(ref) && ref == tag {
			return unmet, true
		}
		if confirmSHARE.MatchString(ref) {
			ref = ref[:confirmShort]
		} else {
			ref = BranchUnread
		}
		unmet = Unmet{Kind: UnmetBranch, Branch: ref, Tag: tag[:confirmShort]}
	case strings.HasPrefix(rel, "False "):
		unmet = Unmet{Kind: UnmetFiles, Files: strings.Split(strings.TrimPrefix(rel, "False "), " ")}
	}
	return unmet, false
}

// confirmMissing is the json helper's
//
//	' '.join([str(d['draft'])] + [n for n in files if n not in [a.get('name') for a in d.get('assets')
//	or [] if a.get('state') == 'uploaded']])
//
// over a release's JSON, its trailing newlines off as a command substitution drops them: the draft
// flag, then each file with no asset of exactly its name in state uploaded. ok is false where the
// Python fails: text it cannot read, a release with no draft key, assets that are not a list, an asset
// that is not an object, or text print cannot write.
func confirmMissing(stdout []byte, files []string) (string, bool) {
	o, ok := confirmObject(stdout)
	if !ok {
		return "", false
	}
	draft, ok := o.Get("draft")
	if !ok {
		return "", false
	}
	uploaded, ok := confirmUploaded(o)
	if !ok {
		return "", false // Files names at least two files, so the Python reads the assets
	}
	words := []string{merge.Str(draft)}
	for _, n := range files {
		if !uploaded[n] {
			words = append(words, n)
		}
	}
	text := strings.Join(words, " ")
	if !utf8.ValidString(text) {
		return "", false // a lone surrogate, which print cannot write
	}
	return strings.TrimRight(text, "\n"), true
}

// confirmUploaded is the names of a release's assets in state uploaded, each a string that a file's
// name can equal. ok is false where the Python's list fails: assets that are truthy and not a list,
// or an asset that is not an object.
func confirmUploaded(o *merge.Object) (map[string]bool, bool) {
	names := map[string]bool{}
	v, _ := o.Get("assets")
	list, ok := confirmAssets(v)
	if !ok {
		return nil, false
	}
	for _, a := range list {
		asset, ok := a.(*merge.Object)
		if !ok {
			return nil, false
		}
		state, _ := asset.Get("state")
		if s, ok := state.(string); !ok || s != "uploaded" {
			continue
		}
		name, _ := asset.Get("name")
		if s, ok := name.(string); ok {
			names[s] = true
		}
	}
	return names, true
}

// confirmAssets is `d.get('assets') or []` as a list the Python can walk: a falsy value (None, False,
// a zero, "", [] or {}) is no assets, and a list is its items. ok is false for any other value, which
// the walk fails on: a truthy object, whose keys have no .get, and a truthy string or number.
func confirmAssets(v any) ([]any, bool) {
	switch v := v.(type) {
	case nil:
		return nil, true
	case []any:
		return v, true
	case bool:
		return nil, !v
	case merge.Int:
		return nil, v == "0"
	case float64:
		return nil, v == 0
	case string:
		return nil, v == ""
	case *merge.Object:
		return nil, merge.Dumps(v) == "{}"
	}
	return nil, false
}

// confirmOnBase was release_on_base: yes when tag is in.Merge, or comes after it (compare: ahead) and
// is on in.Base (compare: behind or identical); no when not. known is false when gh cannot tell.
func (d Deps) confirmOnBase(in ConfirmIn, tag string, end time.Time) (yes, known bool) {
	if tag == in.Merge {
		return true, true
	}
	a := d.confirmCompare(in.Repo, in.Merge, tag, end)
	if a == "" {
		return false, false
	}
	if a != "ahead" {
		return false, true
	}
	a = d.confirmCompare(in.Repo, in.Base, tag, end)
	if a == "" {
		return false, false
	}
	return a == "behind" || a == "identical", true
}

// confirmCompare was release_compare: GitHub's compare status of to against from, "" when it cannot be
// read. As bash's `|| true` keeps what json printed, gh's exit is not checked: a failed read whose
// body has a status, as GitHub's error bodies do, gives that status.
func (d Deps) confirmCompare(repo, from, to string, end time.Time) string {
	r := d.confirmRead(repo, "compare/"+from+"..."+to, end)
	o, ok := confirmObject(r.Stdout)
	if !ok {
		return ""
	}
	v, ok := o.Get("status")
	if !ok {
		return ""
	}
	return confirmPrint(v)
}

// confirmSHA is `gh api repos/<repo>/<path> | json "d['object']['sha']"` with `|| x=""`: the sha as
// print writes it, "" when gh fails or the json helper does.
func (d Deps) confirmSHA(repo, path string, end time.Time) string {
	r := d.confirmRead(repo, path, end)
	if r.Exit != 0 || r.NoStart != nil || r.CutShort || r.Signal != 0 {
		return ""
	}
	o, ok := confirmObject(r.Stdout)
	if !ok {
		return ""
	}
	obj, ok := o.Get("object")
	if !ok {
		return ""
	}
	inner, ok := obj.(*merge.Object)
	if !ok {
		return ""
	}
	sha, ok := inner.Get("sha")
	if !ok {
		return ""
	}
	return confirmPrint(sha)
}

// confirmRead was `within "$(release_left <end>)" gh api repos/<repo>/<path>`: one gh read bounded by
// the time left before end, at least confirmReadFloor.
func (d Deps) confirmRead(repo, path string, end time.Time) iface.GhResult {
	left := max(end.Sub(d.Clock()), confirmReadFloor)
	ctx, cancel := context.WithTimeout(context.Background(), left)
	defer cancel()
	return d.Host.Run(ctx, "api", "repos/"+repo+"/"+path)
}

// confirmStopHost is a CodeHost whose every read is also cut once stop ends.
type confirmStopHost struct {
	iface.CodeHost
	stop context.Context
}

func (h confirmStopHost) Run(ctx context.Context, args ...string) iface.GhResult {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if h.stop.Err() != nil {
		cancel() // at once, where AfterFunc's own goroutine could let gh start first
	}
	defer context.AfterFunc(h.stop, cancel)()
	return h.CodeHost.Run(ctx, args...)
}

// confirmObject is json.load(sys.stdin) on gh's stdout, as the json helper reads it, when it gives an
// object; ok is false for text that is not UTF-8 or not JSON, and for any other value, which a
// d['key'] read fails on.
func confirmObject(stdout []byte) (*merge.Object, bool) {
	if !utf8.Valid(stdout) {
		return nil, false
	}
	v, err := merge.Loads(string(stdout))
	if err != nil {
		return nil, false
	}
	o, ok := v.(*merge.Object)
	return o, ok
}

// confirmPrint is print(v) read back by a command substitution: str(v), its trailing newlines off, or
// "" when print cannot write it.
func confirmPrint(v any) string {
	s := merge.Str(v)
	if !utf8.ValidString(s) {
		return ""
	}
	return strings.TrimRight(s, "\n")
}

// Files was release_files: the names of the files each release of this copy holds, from build's
// `--list` (list), the release contract: each asset line's name (its third field) and the sha256
// checksums line's (its second), in --list's order. These are binary_download's rules
// (bin/lib/binary.sh), kept apart from its download: build is a file, --list runs, it has exactly one
// sha256 checksums line and at least one asset line, and every name matches confirmBinaryName. Else
// the error says why, naming build. It reads no network.
func (d Deps) Files(build string, list func() (string, bool)) ([]string, error) {
	if info, err := d.Store.Stat(build); err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is missing", build)
	}
	out, ok := list()
	if !ok {
		return nil, fmt.Errorf("%s --list failed", build)
	}
	var names []string
	nAsset, nSums, bad := 0, 0, ""
	for _, line := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
		// read -r kind f2 f3 _ with IFS=$'\t': a tab is IFS white space, so a run of them is one
		// break, and those at either end are dropped.
		f := strings.FieldsFunc(line, func(r rune) bool { return r == '\t' })
		f = append(f, "", "", "")
		name := ""
		switch {
		case f[0] == "asset":
			nAsset++
			name = f[2]
		case f[0] == "checksums" && f[2] == confirmSums:
			nSums++
			name = f[1]
		default:
			continue
		}
		names = append(names, name)
		if !confirmNameRE.MatchString(name) {
			bad = "'" + name + "'"
		}
	}
	switch {
	case nSums != 1:
		return nil, fmt.Errorf("%s --list has no one sha256 checksums line", build)
	case nAsset == 0:
		return nil, fmt.Errorf("%s --list has no asset line", build)
	case bad != "":
		return nil, fmt.Errorf("%s --list names %s, which is not a plain file name", build, bad)
	}
	return names, nil
}

// confirmWaitOf is the wait Wait gives: confirmWait when it is empty, else its whole seconds.
func confirmWaitOf(raw string) (time.Duration, error) {
	if raw == "" {
		return confirmWait, nil
	}
	if !confirmWaitRE.MatchString(raw) {
		return 0, fmt.Errorf("the release wait %q is not a whole number of seconds", raw)
	}
	return confirmSeconds(raw)
}

// confirmPollOf is the gap Poll gives between polls.
func confirmPollOf(raw string) (time.Duration, error) {
	if !confirmPollRE.MatchString(raw) {
		return 0, fmt.Errorf("the release poll %q is not a number of seconds", raw)
	}
	return confirmSeconds(raw)
}

// confirmSeconds is raw, a plain decimal, as seconds; an error when it is too long for a Duration.
func confirmSeconds(raw string) (time.Duration, error) {
	t, err := time.ParseDuration(raw + "s")
	if err != nil {
		return 0, errors.New(raw + " seconds is too long")
	}
	return t, nil
}
