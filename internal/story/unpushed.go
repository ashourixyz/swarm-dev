package story

import (
	"bytes"
	"errors"
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// The folder Unpushed writes its three copies in: a new one per run, under Board's Tmp (else
// <ProjectDir>/.swarm/), named for the slug, and removed before it returns.
const (
	unpushedParent = "/.swarm"
	unpushedPrefix = "unpushed-"
	unpushedSuffix = ".*"
)

// The three copies' names in that folder.
const (
	unpushedHere   = "/here"
	unpushedBase   = "/base"
	unpushedOrigin = "/origin"
)

// unpushedFence is the line a front matter starts and ends at.
const unpushedFence = "---"

// Unpushed is story_unpushed <slug> <src> <base>: it refuses a story whose file in the main checkout
// has an edit origin/<base> lacks, uncommitted (staged or not) or in a local commit, since its builder
// reads the worktree's copy, made from origin/<base>, and would miss it. Only a story Path names
// relative to the worktree is checked: a sibling repo's story and an untracked one are read from the
// board itself, so they pass. The check is git merge-file -p of the main checkout's copy into
// origin's, from their merge base (git merge-base HEAD origin/<base>, or origin/<base> itself with no
// shared history), each read through boardText, so an edit to the SET_FM_KEYS lines alone passes. It
// refuses on a conflict, a merge-file that fails, or a merge that changes origin's copy. So a main
// checkout only behind origin passes, and so does an edit origin already has (a squash-merged board
// PR, even with later origin changes to the file). A copy missing from a side reads as empty, so a
// story committed only here is refused. The refusal's error is story_unpushed's die text; any other
// error says what failed, and that nothing was started.
func Unpushed(b Board, slug, src, base string) error {
	rel := Path(b, slug, src)
	if strings.HasPrefix(rel, "/") {
		return nil
	}
	here, err := b.Store.ReadFile(b.ProjectDir + "/" + rel)
	if err != nil {
		return errors.New(slug + ": cannot read " + b.ProjectDir + "/" + rel + ": " + err.Error() + "; nothing was started")
	}
	origin := "origin/" + base
	mb, ok := pathGit(b, "merge-base", "HEAD", origin)
	if mb = strings.TrimRight(mb, "\n"); !ok {
		mb = origin
	}
	// git show's failure, a copy that is not on that side, reads as empty, as its 2>/dev/null || true did.
	baseText, _ := pathGit(b, "show", mb+":"+rel)
	originText, _ := pathGit(b, "show", origin+":"+rel)
	merged, err := unpushedMerge(b, slug, boardText(here), boardText([]byte(baseText)), boardText([]byte(originText)))
	if err != nil {
		return err
	}
	if merged {
		return nil
	}
	return errors.New(slug + ": " + b.Board + "/stories/" + slug + ".md in the main checkout has an edit " + origin +
		" lacks (uncommitted or in a local commit), and its builder reads the copy on " + origin +
		", so it would miss it; nothing was started: land the edit with swarm.sh board-pr (or push it), then start " + slug + " again")
}

// unpushedMerge writes the three copies into a new folder under .swarm/, runs git merge-file -p over
// them, and removes the folder. It says whether the merge was clean and gave origin's copy unchanged.
func unpushedMerge(b Board, slug string, here, base, origin []byte) (bool, error) {
	parent := b.ProjectDir + unpushedParent
	if b.Tmp != "" {
		parent = b.Tmp
	}
	if err := b.Store.MkdirAll(parent); err != nil {
		return false, errors.New(slug + ": mktemp failed; nothing was started")
	}
	dir, err := b.Store.MkdirTemp(parent, unpushedPrefix+slug+unpushedSuffix)
	if err != nil {
		return false, errors.New(slug + ": mktemp failed; nothing was started")
	}
	defer func() { _ = b.Store.RemoveAll(dir) }()
	for name, data := range map[string][]byte{unpushedHere: here, unpushedBase: base, unpushedOrigin: origin} {
		if err := b.Store.WriteFile(dir+name, data); err != nil {
			return false, errors.New(slug + ": cannot write " + dir + name + ": " + err.Error() + "; nothing was started")
		}
	}
	out, ok := pathGit(b, "merge-file", "-p", dir+unpushedHere, dir+unpushedBase, dir+unpushedOrigin)
	return ok && out == string(origin), nil
}

// boardText is board_text: b without the SET_FM_KEYS lines of its front matter (frontmatter.SetFMKeys),
// as awk printed it, each line with a newline. A line inside the first --- pair that starts with a
// key of [a-z_] and a colon, the key in SET_FM_KEYS, is dropped; every other line, the --- lines too, is kept.
func boardText(b []byte) []byte {
	keys := frontmatter.SetFMKeys()
	var out bytes.Buffer
	fences := 0
	for _, line := range unpushedLines(b) {
		if line == unpushedFence {
			fences++
		}
		if fences == 1 && boardTextKeyed(line, keys) {
			continue
		}
		out.WriteString(line)
		out.WriteByte('\n')
	}
	return out.Bytes()
}

// boardTextKeyed says whether line starts with one of keys, made of a-z and _ alone, then a colon.
func boardTextKeyed(line string, keys []string) bool {
	key, _, ok := strings.Cut(line, ":")
	if !ok || key == "" || strings.IndexFunc(key, func(r rune) bool { return (r < 'a' || r > 'z') && r != '_' }) >= 0 {
		return false
	}
	return slices.Contains(keys, key)
}

// unpushedLines splits b as awk reads records: at each newline, a last line without one kept.
func unpushedLines(b []byte) []string {
	if len(b) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}
