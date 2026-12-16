package release

// tag.go is release_tag (bin/lib/merge.sh): the commit of origin's tag v<version>, read from origin by
// its peeled commit, when the base the release check fetched holds it. The retro gate, the grant and
// the docs gate all compare against that commit.

import (
	"errors"
	"regexp"
)

// tagSHA is the answer release_tag takes from ls-remote: SHA-1's 40 hex digits, as its =~ test has
// it. ReadOriginTags also takes SHA-256's 64, which release_tag reads as no answer.
var tagSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)

// Tag is release_tag <base> <version> <hint>: the commit of origin's tag v<version> when commit, the
// commit of origin/<base> the release check fetched (RELEASE_BASE), holds it. Origin is read on each
// call, never from the kept answer (ReadOriginTags, within gitBound), and an annotated tag counts at
// its peeled commit, never its tag object, which may never have been fetched. Otherwise the error is
// why not, each as bash prints it: no v<version> on origin; origin's tags unreadable, or the tag no
// 40-digit SHA; or the tag not an ancestor of commit, a merge-base check that git fails or that is cut
// at gitBound included. hint follows the user's own way past the first and the last.
func (d Deps) Tag(base, commit, version, hint string) (string, error) {
	unread := errors.New("cannot read origin's tag v" + version + " to read what changed since it")
	tags, err := ReadOriginTags(d.Repo, d.ProjectDir, gitBound)
	if err != nil {
		return "", unread
	}
	sha, ok := OriginTagCommit(tags, "v"+version)
	if !ok {
		return "", errors.New("no v" + version + " tag on origin to compare against: tag " + base + "'s last release v" + version + hint)
	}
	if !tagSHA.MatchString(sha) {
		return "", unread
	}
	if r, answered := d.Git("merge-base", "--is-ancestor", sha, commit); !answered || r.Code != 0 {
		return "", errors.New("the tag v" + version + " is not on origin/" + base + ", so the changes since it are unknown: retag v" + version + " on " + base + hint)
	}
	return sha, nil
}
