package next

// release.go is next_step's release arm (bin/lib/board.sh), with release_bare and retro_step, rule
// for rule. Nothing runs it yet: next's step moves onto it when next is switched to the binary.
//
// Every gate rule stays in internal/release, called in-process with the caller's release.Deps (and so
// the report's Reads): ReleaseDue, ReleaseStage, ReleaseFixes over NonFixChange, RetroDone, TagVersion,
// VersionGT and VersionField. What is here is the arm's own text and choices: the step and why lines,
// the patch and minor split, the lowest done retro file above the tag's minor, and retro_step's
// --since tag.

import (
	"errors"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/release"
)

const (
	// releaseTagPrefix starts a tag that names a version, and a version as a step names it.
	releaseTagPrefix = "v"
	// releaseOrigin starts the base's remote-tracking ref.
	releaseOrigin = "origin/"
	// releaseTagRef starts a tag's full ref name.
	releaseTagRef = "refs/tags/"
	// releaseRetroDir is the retro files' folder under the board; releaseRetroExt ends each file's name.
	releaseRetroDir = "retros/"
	releaseRetroExt = ".md"
	// releaseFailed starts the last line of ReleaseFixes' failed answer.
	releaseFailed = "failed: "
	// The first words of ReleaseStage's first line that name a step.
	releaseStageRelease = "release "
	releaseStagePatch   = "patch "
	// releaseStageHeld is the first line the binary's _reader release-stage printed when a board read
	// failed (cmd/swarm/reader_stage.go's readerStageHeld), and releaseStageUnread its release-held:
	// line, the read's error after it (readerStageUnread). next_step read them from that reader.
	releaseStageHeld   = "held"
	releaseStageUnread = "release-held: the board's epics or stories could not be read, so no release is named: "
)

// ReleaseStep is what next_step's release arm gives. Lines are the step and its why, or none when the
// arm names no step and next_step goes on to its next arm. Held is RELEASE_HELD, the release-held: lines
// that next prints after the step's lines, one a line, or "": the stage's line first, then a held
// patch's (PatchHold).
type ReleaseStep struct {
	Lines []string
	Held  string
}

// Release is next_step's release arm. It names no step when ReleaseDue gives nothing, and keeps
// ReleaseDue's release-held: line when origin's tags could not be read. Otherwise it asks ReleaseStage,
// whose fixes function is ReleaseFixes over NonFixChange, as the binary's _reader release-stage asked
// it, each walking from origin's commit for the tag, and:
//   - with no stage line, it is release_bare (releaseBare): a patch unless PatchHold holds it, a minor
//     with a done retro, or a retro step;
//   - with `release <S>`, it is `release v<S>` once RetroDone passes for S on origin/<base>, its why
//     quoting the retro's covers line, else retro_step for S;
//   - with `patch <V>`, it is `release v<V> (patch)`, unless PatchHold holds the patch: then it names
//     no step, and Held is the stage's line with PatchHold's after it;
//   - with held, it names no step, and Held keeps the release-held: line.
//
// batch is the patch_batch setting, which PatchHold reads at both patch places.
//
// A board read that fails in ReleaseStage gives held and a release-held: line naming the error, as the
// reader printed them, so a stage that could not be read never names a release.
func Release(d release.Deps, batch int) ReleaseStep {
	due := d.ReleaseDue()
	if due.Count == "" {
		return ReleaseStep{Held: due.Held}
	}
	n, tag, base := due.Count, due.Tag, due.Base
	stage, err := d.ReleaseStage(tag, base, releaseStageFixes(d, tag, base))
	if err != nil {
		stage = []string{releaseStageHeld, releaseStageUnread + err.Error()}
	}
	first, held := "", ""
	if len(stage) > 0 {
		first = stage[0]
	}
	if len(stage) > 1 {
		held = stage[1]
	}
	since := releaseOrigin + base + " has " + n + " commit(s) since " + tag.Name + " that change files outside the board"
	switch {
	case first == "":
		lines, wait := releaseBare(d, since, tag, base, batch)
		return ReleaseStep{Lines: lines, Held: patchHoldJoin(held, wait)}
	case strings.HasPrefix(first, releaseStageRelease):
		s := strings.TrimPrefix(first, releaseStageRelease)
		since += ", and no epic of stage " + releaseTagPrefix + s + " is left on the board"
		line, done := d.RetroDone(releaseOrigin+base, s, strings.TrimPrefix(tag.Name, releaseTagPrefix))
		if !done {
			return ReleaseStep{Lines: releaseRetroStep(d, since, s, line, tag), Held: held}
		}
		return ReleaseStep{Lines: []string{
			"release " + releaseTagPrefix + s,
			since + ": cut " + releaseTagPrefix + s + ", the stage's release (" + d.BoardRel + releaseRetroDir + releaseTagPrefix + s + releaseRetroExt + " " + line + ")",
		}, Held: held}
	case strings.HasPrefix(first, releaseStagePatch):
		v := strings.TrimPrefix(first, releaseStagePatch)
		if wait := PatchHold(d, tag, base, batch); len(wait) > 0 {
			return ReleaseStep{Held: patchHoldJoin(held, wait)}
		}
		return ReleaseStep{Lines: []string{
			"release " + releaseTagPrefix + v + " (patch)",
			since + ", and no story of a staged epic has merged since it and every change is a fix, while the next stage is held: cut " + releaseTagPrefix + v + ", a patch",
		}, Held: held}
	}
	return ReleaseStep{Held: held}
}

// releaseStageFixes is release_fixes <tag> <base> as ReleaseStage's fixes function, as the binary's
// _reader release-stage made it (cmd/swarm/reader_stage.go's readerStageFixes): ReleaseFixes over
// NonFixChange. On a failure, its lines but the last are the changes, and the last, past "failed: ",
// is the error's text.
func releaseStageFixes(d release.Deps, tag release.OriginTag, base string) release.StageFixes {
	return func() ([]string, error) {
		lines, ok := d.ReleaseFixes(d.NonFixChange, tag, base)
		if ok {
			return lines, nil
		}
		last := ""
		if len(lines) > 0 {
			last, lines = lines[len(lines)-1], lines[:len(lines)-1]
		}
		return lines, errors.New(strings.TrimPrefix(last, releaseFailed))
	}
}

// releaseBare is release_bare <since> <tag> <base>: the arm when no epic carries a stage. A tag that is
// not v<x.y.z> gives a bare `release`, and runs no gate. Else the patch gate (ReleaseFixes over
// NonFixChange) from the tag's commit to origin/<base> tells a patch from a minor: with every change a fix it is
// a bare `release`, a patch, unless PatchHold (over batch) holds it: then there are no lines, and held is
// PatchHold's release-held: lines. A change that is no fix, or a failed read, makes a minor. Then the lowest
// v<V> whose <BoardRel>retros/v<V>.md on origin/<base> is above the tag's major.minor and passes
// RetroDone gives `release v<V>`, its why quoting the covers line: a patch-version retro file never
// selects a release. With none, it is retro_step for v<x.(y+1).0>.
func releaseBare(d release.Deps, since string, tag release.OriginTag, base string, batch int) (lines, held []string) {
	ver := strings.TrimPrefix(tag.Name, releaseTagPrefix)
	if _, ok := release.TagVersion(releaseTagPrefix + ver); !ok {
		return []string{"release", since + ": cut a release (" + tag.Name + " is not v<x.y.z>, so next cannot tell a patch from a minor)"}, nil
	}
	lines, ok := d.ReleaseFixes(d.NonFixChange, tag, base)
	minor, patch := releaseCutLast(ver)
	if ok && len(lines) == 0 {
		if wait := PatchHold(d, tag, base, batch); len(wait) > 0 {
			return nil, wait
		}
		z, _ := release.VersionField(patch)
		return []string{"release", since + ", and every one is a fix: cut " + releaseTagPrefix + minor + "." + strconv.FormatInt(z+1, 10) + ", a patch"}, nil
	}
	last := ""
	if len(lines) > 0 {
		last = lines[len(lines)-1]
	}
	why := "non_fix_change cannot tell the fixes (" + strings.TrimPrefix(last, releaseFailed) + ")"
	if ok {
		why = lines[0] + " is no fix"
	}
	ref := releaseOrigin + base
	got, cov := "", ""
	for _, f := range releaseRetroFiles(d, ref) {
		name := f[strings.LastIndexByte(f, '/')+1:]
		v, isRetro := release.TagVersion(strings.TrimSuffix(name, releaseRetroExt))
		if !isRetro || !strings.HasSuffix(name, releaseRetroExt) {
			continue
		}
		vMinor, _ := releaseCutLast(v)
		if !release.VersionGT(vMinor+".0", minor+".0") { // a patch of the tag's minor needs no retro
			continue
		}
		if got != "" && !release.VersionGT(got, v) {
			continue
		}
		line, done := d.RetroDone(ref, v, ver)
		if !done {
			continue
		}
		got, cov = v, line
	}
	since += ", and " + why + ", so the release is a minor"
	if got != "" {
		return []string{"release " + releaseTagPrefix + got, since + ": " + d.BoardRel + releaseRetroDir + releaseTagPrefix + got + releaseRetroExt + " " + cov + ": cut " + releaseTagPrefix + got}, nil
	}
	f := strings.SplitN(ver, ".", 3)
	x, _ := release.VersionField(f[0])
	y, _ := release.VersionField(f[1])
	next := strconv.FormatInt(x, 10) + "." + strconv.FormatInt(y+1, 10) + ".0"
	line, _ := d.RetroDone(ref, next, ver)
	return releaseRetroStep(d, since, next, line, tag), nil
}

// releaseRetroFiles is the lines of `git ls-tree --full-tree --name-only <ref> -- <BoardRel>retros/`,
// as bash's while read loop took them: each line that ends in a newline, whatever git's exit, and none
// when git gave no answer.
func releaseRetroFiles(d release.Deps, ref string) []string {
	r, answered := d.Git("ls-tree", "--full-tree", "--name-only", ref, "--", d.BoardRel+releaseRetroDir)
	if !answered {
		return nil
	}
	lines := strings.Split(r.Stdout, "\n")
	return lines[:len(lines)-1]
}

// releaseRetroStep is retro_step <since> <x.y.z> <RetroDone's why> <tag>: `retro v<x.y.z>` and its
// why, to open the kind: lead story retro-v<x-y-z>, then swarm.sh retro --since <w>, with <w> the
// tag's v<a.b.0> when that tag is here, else the tag. swarm.sh retro reads this clone's tags, so when
// <w> is the tag and this clone's copy is missing or not at origin's commit (tag.Commit), the why adds
// the fetch that brings origin's here first. On a board outside the repo the why adds that merge
// --release cannot read a retro file there, so the user merges the release PR by hand.
func releaseRetroStep(d release.Deps, since, v, why string, tag release.OriginTag) []string {
	w, _ := releaseCutLast(releaseTagPrefix + strings.TrimPrefix(tag.Name, releaseTagPrefix))
	w += ".0"
	local := releaseLocalCommit(d, w)
	if local == "" && w != tag.Name {
		w, local = tag.Name, releaseLocalCommit(d, tag.Name)
	}
	out := since + ", and " + releaseTagPrefix + v + " has no done retro file (" + why + "): open retro-" +
		releaseTagPrefix + strings.ReplaceAll(v, ".", "-") + " (kind: lead), then swarm.sh retro --since " + w
	if w == tag.Name && local != tag.Commit {
		out += "; swarm.sh retro reads this clone's tags, and its " + w + " is missing or not origin's: run git fetch --force origin tag " + w + " first"
	}
	if !d.BoardInRepo {
		out += "; the board is outside the repo, so merge --release cannot read a retro file there: merge the release PR yourself"
	}
	return []string{"retro " + releaseTagPrefix + v, out}
}

// releaseLocalCommit is the commit this clone's tag name names (git rev-parse), "" when it has no such
// tag or git gave no answer.
func releaseLocalCommit(d release.Deps, name string) string {
	r, answered := d.Git("rev-parse", "-q", "--verify", releaseTagRef+name+"^{commit}")
	if !answered || r.Code != 0 {
		return ""
	}
	return strings.TrimRight(r.Stdout, "\n")
}

// releaseCutLast is bash's ${s%.*} and ${s##*.}: s up to its last dot, and what follows it; s and s
// when it has no dot.
func releaseCutLast(s string) (head, tail string) {
	i := strings.LastIndexByte(s, '.')
	if i < 0 {
		return s, s
	}
	return s[:i], s[i+1:]
}
