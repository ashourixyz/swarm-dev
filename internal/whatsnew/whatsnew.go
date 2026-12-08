// Package whatsnew decides what swarm.sh upgrade prints about the releases between the version a
// machine ran and the one it moved to. Each release PR's body says what every project gets under one
// heading (Heading); this package picks the tags in range, finds each tag's release PR among the PRs
// GitHub ties to its commit, cuts that section out of the PR's body and writes the block. It reads no
// file and starts no process: the wiring (cmd/swarm/whats_new.go) runs gh and hands over its output.
package whatsnew

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

// Heading is the line of a release PR's body that opens the section upgrade prints.
const Heading = "## What every project gets on upgrade"

// tagPrefix is what every release tag starts with: v<x.y.z>.
const tagPrefix = "v"

// Version is a release version, x.y.z, each part a whole number.
type Version [3]int

// ParseVersion reads x.y.z, with or without a leading v, each part written as strconv writes it (no
// sign, no leading zero). Anything else, a pre-release suffix included, is not a release version.
func ParseVersion(s string) (Version, bool) {
	var v Version
	bare := strings.TrimPrefix(s, tagPrefix)
	parts := strings.Split(bare, ".")
	if len(parts) != len(v) {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		v[i] = n
	}
	return v, v.String() == bare
}

// String gives x.y.z.
func (v Version) String() string {
	return strconv.Itoa(v[0]) + "." + strconv.Itoa(v[1]) + "." + strconv.Itoa(v[2])
}

// Tag is one release tag: its version and the commit it points at.
type Tag struct {
	Version Version
	SHA     string
}

// Name gives the tag's name, v<x.y.z>.
func (t Tag) Name() string { return tagPrefix + t.Version.String() }

// ghTag is one entry of gh api repos/<o>/<r>/tags.
type ghTag struct {
	Name   string `json:"name"`
	Commit struct {
		SHA string `json:"sha"`
	} `json:"commit"`
}

// ParseTags reads gh api repos/<o>/<r>/tags --paginate output: one JSON array per page, back to back.
// A tag that is not v<x.y.z>, or names no commit, is left out.
func ParseTags(out []byte) ([]Tag, error) {
	var tags []Tag
	dec := json.NewDecoder(strings.NewReader(string(out)))
	for {
		var page []ghTag
		err := dec.Decode(&page)
		if errors.Is(err, io.EOF) {
			return tags, nil
		}
		if err != nil {
			return nil, fmt.Errorf("the tag list is not a JSON array of tags: %w", err)
		}
		for _, t := range page {
			v, ok := ParseVersion(t.Name)
			if ok && strings.HasPrefix(t.Name, tagPrefix) && t.Commit.SHA != "" {
				tags = append(tags, Tag{Version: v, SHA: t.Commit.SHA})
			}
		}
	}
}

// Between gives the tags after old up to and including upTo, newest first.
func Between(tags []Tag, old, upTo Version) []Tag {
	var in []Tag
	for _, t := range tags {
		if compare(t.Version, old) > 0 && compare(t.Version, upTo) <= 0 {
			in = append(in, t)
		}
	}
	slices.SortFunc(in, func(a, b Tag) int { return compare(b.Version, a.Version) })
	return slices.CompactFunc(in, func(a, b Tag) bool { return a.Version == b.Version })
}

// compare orders two versions: below 0 when a is older, 0 when equal, above 0 when newer.
func compare(a, b Version) int {
	for i := range a {
		if a[i] != b[i] {
			return a[i] - b[i]
		}
	}
	return 0
}

// PR is a release PR: its page and body.
type PR struct {
	URL, Body string
}

// ghPull is one entry of gh api repos/<o>/<r>/commits/<sha>/pulls.
type ghPull struct {
	URL         string `json:"html_url"`
	Body        string `json:"body"`
	MergeCommit string `json:"merge_commit_sha"`
}

// ReleasePR picks, from gh api repos/<o>/<r>/commits/<sha>/pulls output, the PR whose merge commit is
// sha, the one the tag points at. found is false when no PR's merge commit is sha: a PR that only
// holds the commit is not the release PR.
func ReleasePR(out []byte, sha string) (pr PR, found bool, err error) {
	var pulls []ghPull
	if err := json.Unmarshal(out, &pulls); err != nil {
		return PR{}, false, fmt.Errorf("the commit's PR list is not a JSON array of PRs: %w", err)
	}
	for _, p := range pulls {
		if p.MergeCommit == sha {
			return PR{URL: p.URL, Body: p.Body}, true, nil
		}
	}
	return PR{}, false, nil
}

// Section cuts the Heading section out of a PR body: the lines after the first Heading outside a code
// fence (nextFence) up to the next heading of level one or two outside one, blank lines trimmed from
// both ends. ok is false when the body has no
// such heading, or only an empty section under it.
func Section(body string) (string, bool) {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	start, end, fence := -1, len(lines), ""
	for i, l := range lines {
		switch {
		case fence != "":
		case start < 0 && strings.TrimRight(l, " \t") == Heading:
			start = i
		case start >= 0 && isTopHeading(l):
			end = i
		}
		if end < len(lines) {
			break
		}
		fence = nextFence(fence, l)
	}
	if start < 0 {
		return "", false
	}
	rest := lines[start+1 : end]
	s := strings.Trim(strings.Join(rest, "\n"), "\n \t")
	return s, s != ""
}

// nextFence gives the code fence open after line l, given fence, the one open before it ("" for
// none): a line of three or more backticks or tildes opens one, and a line of at least as many of the
// same closes it, as CommonMark has it. A heading inside a fence is code, not a heading.
func nextFence(fence, l string) string {
	t := strings.TrimLeft(l, " ")
	if len(l)-len(t) > 3 {
		return fence // indented code, not a fence
	}
	if fence != "" {
		if strings.HasPrefix(t, fence) && strings.Trim(t, fence[:1]+" \t") == "" {
			return ""
		}
		return fence
	}
	for _, c := range []string{"`", "~"} {
		if n := len(t) - len(strings.TrimLeft(t, c)); n >= 3 {
			return strings.Repeat(c, n)
		}
	}
	return ""
}

// isTopHeading tells a heading of level one or two, the levels that end the section.
func isTopHeading(l string) bool { return strings.HasPrefix(l, "# ") || strings.HasPrefix(l, "## ") }

// Release is what was read for one tag. Err is why it was not read; otherwise Found says a release PR
// was found, and PR is it.
type Release struct {
	Tag   Tag
	PR    PR
	Found bool
	Err   error
}

// Page gives the GitHub release page of tag in repo (owner/name).
func Page(repo string, tag Tag) string {
	return "https://github.com/" + repo + "/releases/tag/" + tag.Name()
}

// ReleasesPage gives repo's list of releases.
func ReleasesPage(repo string) string { return "https://github.com/" + repo + "/releases" }

// Write writes the block upgrade prints. Its first line starts `What changed from ` and its last
// `Release pages: `: upgrade_detach_whats_new (bin/lib/lifecycle.sh) finds the block in a log by them.
// The block is for an upgrade from old to upTo: a header line, then each
// release newest first, headed by its version, with its section, or why there is none and its page;
// last one line naming the release pages. Each line of a section is indented (indent). With listErr set, the tags could not be read, so it names
// upTo's page and the list of releases alone.
func Write(w io.Writer, repo string, old, upTo Version, releases []Release, listErr error) error {
	var b strings.Builder
	fmt.Fprintf(&b, "What changed from %s to %s:\n", old, upTo)
	if listErr != nil {
		fmt.Fprintf(&b, "  not read: %s\n", oneLine(listErr))
		fmt.Fprintf(&b, "Release pages: %s, and the rest at %s\n", Page(repo, Tag{Version: upTo}), ReleasesPage(repo))
		_, err := io.WriteString(w, b.String())
		return err
	}
	if len(releases) == 0 {
		fmt.Fprintf(&b, "  no release tag after %s up to %s\n", old, upTo)
	}
	pages := make([]string, 0, len(releases))
	for _, r := range releases {
		page := Page(repo, r.Tag)
		pages = append(pages, page)
		fmt.Fprintf(&b, "\n## %s\n\n", r.Tag.Name())
		section, ok := Section(r.PR.Body)
		switch {
		case r.Err != nil:
			fmt.Fprintf(&b, "Not read (%s): see %s\n", oneLine(r.Err), page)
		case !r.Found:
			fmt.Fprintf(&b, "No release PR found for its commit: see %s\n", page)
		case !ok:
			fmt.Fprintf(&b, "Its release PR %s has no %q section: see %s\n", r.PR.URL, strings.TrimPrefix(Heading, "## "), page)
		default:
			b.WriteString(indent(section) + "\n")
		}
	}
	if len(pages) > 0 {
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "Release pages: %s\n", strings.Join(append(pages, ReleasesPage(repo)), " "))
	_, err := io.WriteString(w, b.String())
	return err
}

// sectionIndent goes before each line of a copied section, so no line a release PR's body holds
// starts as the block's own lines and upgrade's do (`Release pages: `, `will move:`).
const sectionIndent = "  "

// indent puts sectionIndent before each line of s that is not empty.
func indent(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = sectionIndent + l
		}
	}
	return strings.Join(lines, "\n")
}

// oneLine keeps an error's text on one line, so it reads as one line of the block.
func oneLine(err error) string { return strings.Join(strings.Fields(err.Error()), " ") }
