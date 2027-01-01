package boardpr

import (
	"io"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// linksGone is git diff --name-status's status for a deleted file.
const linksGone = "D"

// linksDocs and linksMap are the pathspecs of the files read for links: each .md file at any depth, and
// the llms.txt at the repo's root.
const (
	linksDocs = "*.md"
	linksMap  = "llms.txt"
)

// linksTargetPattern is where a Markdown link's target stands on a line: after an inline link's ]( or a
// reference's [name]:, in <> or bare, one pair of brackets inside it allowed. A code span is not told
// apart, as the docs check that fails on such a link in the merge queue reads one in a span too.
const linksTargetPattern = `(?:\]\(|^ {0,3}\[[^\]]+\]:)\s*(?:<([^>]*)>|((?:[^()\s]|\([^()\s]*\))+))`

// linksFencePattern is a line that opens a code fence, its blanks trimmed.
const linksFencePattern = "^(?:(`{3,})[^`]*|(~{3,}).*)$"

var (
	linksTarget = regexp.MustCompile(linksTargetPattern)
	linksFence  = regexp.MustCompile(linksFencePattern)
)

// linksWarn writes a line to Stderr for each relative link, in worktree wt's tracked .md files and
// llms.txt, to a file changes deletes (linksDeleted). A board-only PR skips the docs tests on its head,
// so such a link would first fail in the merge queue. With no deleted file it reads nothing. It only
// warns: a file it cannot read, or a list git does not give, is a line too, since the links there are
// then unknown. A symlink is skipped, as the file it points at is read under its own name.
func (d Deps) linksWarn(wt, changes string) {
	deleted := linksDeleted(changes)
	if len(deleted) == 0 {
		return
	}
	say := func(line string) { _, _ = io.WriteString(d.Stderr, line+"\n") }
	list := d.git(d.LocalBound, wt, "ls-files", "-z", "--", linksDocs, linksMap)
	if list.Code != 0 {
		_, _ = io.WriteString(d.Stderr, list.Stderr)
		say("warning: cannot list the .md files in " + wt + ", so whether one links to a file this PR deletes is unknown")
		return
	}
	for file := range strings.SplitSeq(strings.TrimRight(list.Stdout, "\x00"), "\x00") {
		if file == "" {
			continue
		}
		if info, err := d.Store.Lstat(wt + "/" + file); err == nil && !info.Mode().IsRegular() {
			continue
		}
		text, err := d.Store.ReadFile(wt + "/" + file)
		if err != nil {
			say("warning: cannot read " + file + ", so whether it links to a file this PR deletes is unknown")
			continue
		}
		for _, l := range linksIn(file, string(text)) {
			if deleted[l.target] {
				say("warning: " + file + ":" + strconv.Itoa(l.line) + " links to " + l.target +
					", exit: change that link in a PR that merges first")
			}
		}
	}
}

// linksDeleted is each path that is gone once changes, git diff -M --name-status's output, lands: a
// deleted file's, and a moved file's old one.
func linksDeleted(changes string) map[string]bool {
	gone := map[string]bool{}
	for line := range strings.SplitSeq(changes, "\n") {
		f := strings.Split(line, "\t")
		if f[0] == linksGone || strings.HasPrefix(f[0], checksRenamed) {
			gone[checksField(f, 1)] = true
		}
	}
	return gone
}

// linksLink is one link: its line, from 1, and the path it names from the repo's root.
type linksLink struct {
	line   int
	target string
}

// linksIn is each link in text, the file at path file, outside its code fences. A target loses its
// #heading and ?query, has its %xx read, and is taken from file's folder, or from the repo's root when
// it starts with a /, as GitHub takes it. A URL gives a path no file has.
func linksIn(file, text string) []linksLink {
	var out []linksLink
	fence := ""
	for i, line := range strings.Split(text, "\n") {
		bare := strings.TrimSpace(line)
		if fence != "" {
			if strings.HasPrefix(bare, fence) && strings.Trim(bare, fence[:1]) == "" {
				fence = ""
			}
			continue
		}
		if m := linksFence.FindStringSubmatch(bare); m != nil {
			fence = m[1] + m[2]
			continue
		}
		for _, m := range linksTarget.FindAllStringSubmatch(line, -1) {
			out = append(out, linksLink{line: i + 1, target: linksPath(file, m[1]+m[2])})
		}
	}
	return out
}

// linksPath is the path from the repo's root that target, a link's in file, names.
func linksPath(file, target string) string {
	if i := strings.IndexAny(target, "#?"); i >= 0 {
		target = target[:i]
	}
	if plain, err := url.PathUnescape(target); err == nil {
		target = plain
	}
	if rooted, ok := strings.CutPrefix(target, "/"); ok {
		return path.Clean(rooted)
	}
	return path.Join(path.Dir(file), target)
}
