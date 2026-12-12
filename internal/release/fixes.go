package release

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/merge"
)

// fixes.go ports release_fixes and its parts from bin/lib/board.sh: origin_nwo (the project's origin
// as gh names it, cached in .swarm/origin-repo), release_memo (next's short-lived copy of the patch
// gate's answer, in .swarm/release-memo), release_fixes and release_changes. cmd/swarm's _reader forms
// release-fixes and non-fix-change run it, and bash's release_fixes and release_changes run those. Both
// files keep the bash's format byte for byte, so an old session's bash and the Go read each other's.

// FixesGate is the patch gate, non_fix_change, as release_fixes calls it: its lines for the changes
// from..ref in repo, one line per change that is no fix, none when every change is a fix. A failure
// is a non-nil error whose text is the gate's why; the lines it printed before it failed come with it.
type FixesGate func(repo, from, ref string) (lines []string, err error)

const (
	// fixesRetry is NON_FIX_RETRY: how long a memo is read after it was written.
	fixesRetry = 300 * time.Second
	// fixesWaitDefault is the gh wait, in seconds, when the gate's gh wait setting (NonFixWait) is
	// unset or not a whole number above 0.
	fixesWaitDefault = 60
	// fixesWaitMax is the longest gh wait a time.Duration holds, in seconds. A larger setting is read
	// as this, where the bash's perl alarm takes it as it is.
	fixesWaitMax = int64(1<<63-1) / int64(time.Second)
	// fixesMinLeft is within's floor: a deadline less than this ahead cuts the call at once, and no gh
	// starts.
	fixesMinLeft = time.Millisecond
	// fixesSwarmDir is the project's .swarm folder, which both files sit in. Neither is written when it
	// is missing.
	fixesSwarmDir = ".swarm"
	// fixesMemoName is release_memo's file.
	fixesMemoName = "release-memo"
	// fixesOriginName is origin_nwo's file.
	fixesOriginName = "origin-repo"
	// fixesFailed starts the last line of a failed answer.
	fixesFailed = "failed: "
	// fixesOriginRef starts the base's ref on origin, which release_fixes walks to.
	fixesOriginRef = "origin/"
	// fixesNameField is the field gh repo view --json gives the repo's name in.
	fixesNameField = "nameWithOwner"
	// fixesDottedI is the one letter Go and Python lower differently where the answer could still
	// read as owner/name: Python gives an i and a combining dot, which the name check refuses, and Go
	// a bare i, which it would pass.
	fixesDottedI      = "İ"
	fixesDottedILower = "i̇"
	// fixesBlanks are the bytes [[:space:]] matches in the C locale. An origin holding one is not
	// cached: read's split would cut it in two.
	fixesBlanks = " \t\n\v\f\r"
	// fixesIFS is read's default field split: blanks and tabs (a line holds no newline).
	fixesIFS = " \t"
	// fixesNoOrigin is origin_nwo's why when git names no origin.
	fixesNoOrigin = "the project has no origin remote"
	// fixesNoRepo is origin_nwo's why when gh names no repo; %s is the origin.
	fixesNoRepo = "gh repo view named no GitHub repo for %s (or gave no answer in time)"
)

var (
	// fixesNWO is an owner/name origin_nwo gives and caches: lower-case ASCII, one slash.
	fixesNWO = regexp.MustCompile(`^[a-z0-9._-]+/[a-z0-9._-]+$`)
	// fixesWait is a NonFixWait the bash takes: a whole number above 0.
	fixesWait = regexp.MustCompile(`^[1-9][0-9]*$`)
	// fixesKey is a memo key release_memo uses: the rule, a repo with no blank, both SHAs, then the
	// board's path after a blank. A key with an empty part (no repo, a ref that does not resolve)
	// fails it, so no memo is read or written for it.
	fixesKey = regexp.MustCompile(`^rule[0-9]+ [^ ]+ [0-9a-f]{40,} [0-9a-f]{40,} `)
	// fixesEpoch is a memo's first line: the epoch second it was written.
	fixesEpoch = regexp.MustCompile(`^[0-9]+$`)
)

// ReleaseFixes is release_fixes <tag> <base>: gate's lines for <tag's commit>..origin/<base> in the
// repo OriginNWO names, for release_bare and release_stage. The walk starts at tag.Commit, origin's
// commit for the tag as ReleaseDue read it, never a local tag ref. ok is true and lines empty when every
// change is a fix; ok is true with one line per change that is no fix. When either read fails (a board
// outside the repo among them) ok is false and the last line is `failed: <why>`. On a board outside the
// repo there is no origin read: the repo is "", and the gate refuses it. An answer is kept in the memo
// for fixesRetry (ReleaseMemo), so status, which runs next on every call, asks gh at most that often.
// A failure is not kept, so offline, or with gh logged out, every call asks gh again.
//
// The memo's key is worked out once, where the bash resolved both refs again for its put: a ref that
// moves while the gate runs is then memoed under the SHAs the get read.
func (d Deps) ReleaseFixes(gate FixesGate, tag OriginTag, base string) (lines []string, ok bool) {
	repo := ""
	if d.BoardInRepo {
		own, err := d.OriginNWO()
		if err != nil {
			return []string{fixesFailed + err.Error()}, false
		}
		repo = own
	}
	from, ref := tag.Commit, fixesOriginRef+base
	key, keyed := d.fixesMemoKey(repo, from, ref)
	if keyed {
		if lines, ok := d.fixesMemoGet(key); ok {
			return lines, true
		}
	}
	lines, ok = ReleaseChanges(gate, repo, from, ref)
	if ok && keyed {
		d.fixesMemoPut(key, lines)
	}
	return lines, ok
}

// ReleaseChanges is release_changes <owner/repo> <from> <ref>: gate's lines, and when it fails, a last
// line `failed: <the last line of its why>`, with ok false. An answer's blank lines at its end are
// dropped, as a command substitution drops its trailing newlines; a failed answer's lines are kept as
// they are, ahead of the failed line.
func ReleaseChanges(gate FixesGate, repo, from, ref string) (lines []string, ok bool) {
	lines, err := gate(repo, from, ref)
	if err != nil {
		why := strings.TrimRight(err.Error(), "\n")
		if i := strings.LastIndexByte(why, '\n'); i >= 0 {
			why = why[i+1:]
		}
		return append(append([]string(nil), lines...), fixesFailed+why), false
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return nil, true
	}
	return lines, true
}

// OriginNWO is origin_nwo: the project's origin as gh names it, owner/name in lower case, as
// origin_repo (merge.sh) reads it. The answer is kept in .swarm/origin-repo as "<origin URL>
// <owner/name>" and read from there while the URL is unchanged, so only the first read asks gh. It is
// written only when .swarm/ is there and the URL holds no blank. gh's read is bounded as the patch
// gate bounds its own (fixesOriginAsk). A call cut there fails, as gh failing does. The error's text is
// the why.
func (d Deps) OriginNWO() (string, error) {
	r, answered := d.Git("remote", "get-url", "origin")
	if !answered || r.Code != 0 {
		return "", errors.New(fixesNoOrigin)
	}
	origin := strings.TrimRight(r.Stdout, "\n")
	dir := filepath.Join(d.ProjectDir, fixesSwarmDir)
	cache := filepath.Join(dir, fixesOriginName)
	if own, ok := d.fixesOriginCached(cache, origin); ok {
		return own, nil
	}
	own, ok := d.fixesOriginAsk(origin)
	if !ok {
		return "", fmt.Errorf(fixesNoRepo, origin)
	}
	if d.fixesIsDir(dir) && !strings.ContainsAny(origin, fixesBlanks) {
		_ = d.Store.WriteFile(cache, []byte(origin+" "+own+"\n")) // a failed write is no error, as 2>/dev/null || true
	}
	return own, nil
}

// fixesOriginCached is the cache's answer for origin: `read -r url own`, so the file's first line,
// split at its first run of blanks or tabs with those at either end dropped, its URL equal to origin and
// its name an owner/name. read fails on a file with no newline, so such a file is not read.
func (d Deps) fixesOriginCached(cache, origin string) (string, bool) {
	b, err := d.Store.ReadFile(cache)
	if err != nil {
		return "", false
	}
	line, _, ok := strings.Cut(string(b), "\n")
	if !ok {
		return "", false
	}
	line = strings.Trim(line, fixesIFS)
	url, own := line, ""
	if i := strings.IndexAny(line, fixesIFS); i >= 0 {
		url, own = line[:i], strings.TrimLeft(line[i:], fixesIFS)
	}
	if url != origin || !fixesNWO.MatchString(own) {
		return "", false
	}
	return own, true
}

// fixesOriginAsk is `gh repo view <origin> --json nameWithOwner`, bounded as within bounds it, its
// nameWithOwner lowered as Python's str.lower() lowers it, its trailing newlines off, and checked as an
// owner/name. The bound is the report's deadline (ReportEnd) under a report (next, status), and a
// deadline less than fixesMinLeft ahead cuts at once, starting no gh; with no report, as under
// `swarm.sh _step`, which the lead's Stop hook runs, it is fixesWaitFor. Any failure, cut or answer
// Python's json could not read or print gives false.
func (d Deps) fixesOriginAsk(origin string) (string, bool) {
	var ctx context.Context
	var cancel context.CancelFunc
	if !d.ReportEnd.IsZero() {
		if d.ReportEnd.Sub(d.Clock()) < fixesMinLeft {
			return "", false
		}
		ctx, cancel = context.WithDeadline(context.Background(), d.ReportEnd)
	} else {
		ctx, cancel = context.WithTimeout(context.Background(), d.fixesWaitFor())
	}
	defer cancel()
	run := d.Host.Run(ctx, "repo", "view", origin, "--json", fixesNameField)
	if run.NoStart != nil || run.CutShort || run.Signal != 0 || run.Exit != 0 || !utf8.Valid(run.Stdout) {
		return "", false
	}
	v, err := merge.Loads(string(run.Stdout))
	if err != nil {
		return "", false
	}
	o, ok := v.(*merge.Object)
	if !ok {
		return "", false
	}
	field, _ := o.Get(fixesNameField)
	name, ok := field.(string)
	if !ok {
		return "", false
	}
	name = strings.ToLower(strings.ReplaceAll(name, fixesDottedI, fixesDottedILower))
	if !utf8.ValidString(name) {
		return "", false // a lone surrogate, which print cannot write
	}
	name = strings.TrimRight(name, "\n")
	return name, fixesNWO.MatchString(name)
}

// fixesWaitFor is the gh wait with no report: the gate's gh wait setting (NonFixWait) in seconds, 60
// when it is unset or not a whole number above 0.
func (d Deps) fixesWaitFor() time.Duration {
	if !fixesWait.MatchString(d.NonFixWait) {
		return fixesWaitDefault * time.Second
	}
	n, err := strconv.ParseInt(d.NonFixWait, 10, 64)
	if err != nil || n > fixesWaitMax {
		n = fixesWaitMax
	}
	return time.Duration(n) * time.Second
}

// fixesMemoKey is release_memo's key for from..ref in repo: the rule's version (so a memo written
// under an older rule is never read), the repo, both refs resolved to SHAs (a moved base is a new key)
// and the board's path, which the gate reads. ok is false for a key fixesKey refuses or that holds a
// newline: no memo is read or written for it.
func (d Deps) fixesMemoKey(repo, from, ref string) (string, bool) {
	key := "rule" + NonFixRule + " " + repo + " " + d.fixesSHA(from) + " " + d.fixesSHA(ref) + " " + d.BoardRel
	return key, fixesKey.MatchString(key) && !strings.Contains(key, "\n")
}

// fixesSHA is `git rev-parse -q --verify <ref>^{commit}`'s output, its trailing newlines off: "" when
// the ref does not resolve, or git gave no answer.
func (d Deps) fixesSHA(ref string) string {
	r, answered := d.Git("rev-parse", "-q", "--verify", ref+"^{commit}")
	if !answered {
		return ""
	}
	return strings.TrimRight(r.Stdout, "\n")
}

// fixesMemoGet is release_memo get: the memo's answer while its key is key and it is under fixesRetry
// old, its lines as the bash prints them (the file's trailing newlines off, and its NUL bytes, which a
// command substitution drops). A memo dated ahead of the clock is read, as the bash's subtraction
// reads it. A first line with a leading 0 is never read: bash reads it as octal, a time long gone, or
// as no number.
func (d Deps) fixesMemoGet(key string) ([]string, bool) {
	b, err := d.Store.ReadFile(filepath.Join(d.ProjectDir, fixesSwarmDir, fixesMemoName))
	if err != nil {
		return nil, false
	}
	text := strings.TrimRight(strings.ReplaceAll(string(b), "\x00", ""), "\n")
	at, rest, ok := strings.Cut(text, "\n")
	if !ok || !fixesEpoch.MatchString(at) || at[0] == '0' {
		return nil, false
	}
	line, answer, more := strings.Cut(rest, "\n")
	if line != key {
		return nil, false
	}
	written, err := strconv.ParseInt(at, 10, 64)
	if err != nil || d.Clock().Unix()-written >= int64(fixesRetry/time.Second) {
		return nil, false
	}
	if !more {
		return nil, true
	}
	return strings.Split(answer, "\n"), true
}

// fixesMemoPut is release_memo put: the time, key and lines written to a temp file in .swarm/ and
// renamed over the memo, so a reader never sees half of one. With no .swarm/ nothing is written, and a
// write that fails is no error. An answer the gate caches for good is kept here too, harmlessly.
func (d Deps) fixesMemoPut(key string, lines []string) {
	dir := filepath.Join(d.ProjectDir, fixesSwarmDir)
	if !d.fixesIsDir(dir) {
		return
	}
	text := strconv.FormatInt(d.Clock().Unix(), 10) + "\n" + key + "\n" + strings.Join(lines, "\n") + "\n"
	_ = d.Store.WriteAtomic(filepath.Join(dir, fixesMemoName), []byte(text))
}

// fixesIsDir is [[ -d <path> ]]: path, its symlinks followed, is a folder.
func (d Deps) fixesIsDir(path string) bool {
	info, err := d.Store.Stat(path)
	return err == nil && info.IsDir()
}
