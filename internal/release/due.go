package release

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const (
	// dueOriginHEAD is the local ref that names origin's default branch.
	dueOriginHEAD = "refs/remotes/origin/HEAD"
	// dueOrigin starts a remote-tracking branch's short name, and the base's ref.
	dueOrigin = "origin/"
	// duePluginJSON is plugin.json's path from the repo root, read on the base.
	duePluginJSON = ".claude-plugin/plugin.json"
	// dueRoot is the pathspec of the whole repo, ahead of the excludes.
	dueRoot = "."
)

// Due is ReleaseDue's answer. With a release due, Count is the commits since the tag that change a
// file outside the board, Tag is v<version> and origin's commit for it, and Base is origin/HEAD's
// branch. With none, all three are empty. Held is the release-held: line when origin's tags could not
// be read, and "" otherwise.
type Due struct {
	Count string
	Tag   OriginTag
	Base  string
	Held  string
}

// Line is the line bash's release_due printed, "<n> v<version> <base>", or "" for no release due.
func (d Due) Line() string {
	if d.Count == "" {
		return ""
	}
	return d.Count + " " + d.Tag.Name + " " + d.Base
}

// ReleaseDue is whether a release is due, which next's release arm reads before it asks ReleaseStage.
// One is due when all of these hold:
//   - the local origin/HEAD names origin/<base>;
//   - origin/<base> has .claude-plugin/plugin.json, and Reads.PluginVersion finds its version;
//   - origin has the tag v<version> (OriginTagRead, Deps.Tags or one over Deps' own fields), and its
//     commit is an ancestor of origin/<base>, as merge --release's gate reads that tag;
//   - n, the commits in <that commit>..origin/<base> that change a path past Deps.Excludes (a file
//     outside the board), is not 0.
//
// A tag only this clone has never counts, and the count walks from origin's commit, never a local
// ref. When origin's tags cannot be read, no release is due and Held names the read. Every other git
// call reads local refs, as reconcile has just pulled, through Deps.Git: a call that fails, or is cut
// at gitBound, gives no release due, as bash's `|| return 0` gave nothing.
func (d Deps) ReleaseDue() Due {
	ref, ok := d.dueGit("symbolic-ref", "--short", dueOriginHEAD)
	if !ok {
		return Due{}
	}
	base := strings.TrimPrefix(ref, dueOrigin)
	tip := dueOrigin + base
	plugin, ok := d.dueGit("show", tip+":"+duePluginJSON)
	if !ok {
		return Due{}
	}
	version, ok := d.Reads.PluginVersion([]byte(plugin))
	if !ok {
		return Due{}
	}
	tags, err := d.originTags().Tags(base)
	if err != nil {
		return Due{Held: OriginTagsHeld(err)}
	}
	tag := OriginTag{Name: stagePrefix + version}
	if tag.Commit, ok = OriginTagCommit(tags, tag.Name); !ok {
		return Due{}
	}
	if _, ok := d.dueGit("merge-base", "--is-ancestor", tag.Commit, tip); !ok {
		return Due{}
	}
	args := append([]string{"rev-list", "--count", tag.Commit + ".." + tip, "--", dueRoot}, d.Excludes...)
	count, ok := d.dueGit(args...)
	if !ok {
		return Due{}
	}
	if n, err := strconv.ParseInt(count, 10, 64); err != nil || n == 0 {
		return Due{}
	}
	return Due{Count: count, Tag: tag, Base: base}
}

// originTags is Deps.Tags, the run's one read of origin's tags, or one over d's own fields when it is
// nil: its git, store and clock, its project, and the report's deadline.
func (d Deps) originTags() *OriginTagRead {
	if d.Tags != nil {
		return d.Tags
	}
	return &OriginTagRead{Repo: d.Repo, Store: d.Store, Clock: d.Clock, ProjectDir: d.ProjectDir, End: d.ReportEnd}
}

// OriginTag is the tag name and its commit as origin has them, for a caller that names a tag: a
// _reader form handed v<version>. The error says why there is no commit to walk from: origin's tags
// could not be read, origin has no such tag, or its commit is not on origin/<base>.
func (d Deps) OriginTag(name, base string) (OriginTag, error) {
	tags, err := d.originTags().Tags(base)
	if err != nil {
		return OriginTag{}, fmt.Errorf("origin's tags could not be read: %w", err)
	}
	commit, ok := OriginTagCommit(tags, name)
	if !ok {
		return OriginTag{}, errors.New("origin has no tag " + name + " to read the changes since")
	}
	if _, ok := d.dueGit("merge-base", "--is-ancestor", commit, dueOrigin+base); !ok {
		return OriginTag{}, errors.New("origin's tag " + name + " is not on " + dueOrigin + base)
	}
	return OriginTag{Name: name, Commit: commit}, nil
}

// dueGit is a git call as a command substitution reads it: its stdout with the trailing newlines off,
// and ok only when git answered and exited 0.
func (d Deps) dueGit(args ...string) (string, bool) {
	r, ok := d.Git(args...)
	if !ok || r.Code != 0 {
		return "", false
	}
	return strings.TrimRight(r.Stdout, "\n"), true
}
