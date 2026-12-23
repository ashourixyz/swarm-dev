// Package leadblock is bash's lead_block, once in bin/lib/lifecycle.sh, which escalate, impossible and
// held run in process: no agent builds a story now, as it is the lead's to decide, from the block
// written for it.
package leadblock

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/reset"
)

// The story's keys Block writes, the kind it sets, and the block's parts.
const (
	keyKind          = "kind"
	keyEscalatedFrom = "escalated_from"
	kindLead         = "lead"
	storiesDir       = "/stories/"
	itemSuffix       = ".md"
	prsHead          = "The attempts' PRs:"
	prURLKey         = "url"
	// noPRs is <prs> when the caller gave none, as lead_block's ${3:-[]} read it.
	noPRs = "[]"
	// tempOpenOp is the os error's Op when the temp file beside the block could not be made, as
	// lead_block's mktemp failed, where a later write or rename failed as its printf or mv did.
	tempOpenOp = "open"
)

// Input is lead_block's arguments: the story's slug, the block's text, gh's PR list as JSON (each
// with a url) and the line written in place of the list when it has none ("" for the default).
type Input struct {
	Slug, Text, PRs, None string
}

// Block is lead_block <slug> <text> <prs> [none]. It writes the story's block first, whole, to
// EscalatedFile: <text>, a blank line, then `The attempts' PRs:`, a blank line and a `- <url>` line
// for each PR, or the none line (by default `No PR was found on story/<slug>.`) when there are none.
// Only then does it set kind: lead, then escalated_from: the kind the story had (reset.NoKindLine for
// no kind: line), each in its own Set, in set_fm's order. It gives how many PRs it named. A failure
// before the block is in place writes nothing to the story. Each error is bash's die text, without
// "swarm: "; a read or Set error is the one frontmatter gives.
func Block(w frontmatter.Writer, in Input) (int, error) {
	item := w.Board + storiesDir + in.Slug + itemSuffix
	e := w.EscalatedFile(in.Slug)
	dir := path.Dir(e)
	out, _, err := w.GetFM(item, keyKind)
	if err != nil {
		return 0, err
	}
	from := strings.TrimRight(string(out), "\n")
	urls, err := blockURLs(in.PRs)
	if err != nil {
		return 0, fmt.Errorf("%s: could not read its PRs (%v), so the story is left as it was", in.Slug, err)
	}
	if err := w.Store.MkdirAll(dir); err != nil {
		return 0, fmt.Errorf("%s: could not create %s for its block, so the story is left as it was", in.Slug, dir)
	}
	if err := w.Store.WriteAtomic(e, blockText(in, urls)); err != nil {
		var pe *fs.PathError
		if errors.As(err, &pe) && pe.Op == tempOpenOp {
			return 0, fmt.Errorf("%s: could not write its block in %s, so the story is left as it was", in.Slug, dir)
		}
		return 0, fmt.Errorf("%s: could not write its block to %s, so the story is left as it was", in.Slug, e)
	}
	if from == "" {
		from = reset.NoKindLine
	}
	for _, p := range []frontmatter.Pair{{Key: keyKind, Value: kindLead}, {Key: keyEscalatedFrom, Value: from}} {
		if err := w.Set(item, []frontmatter.Pair{p}); err != nil {
			return 0, err
		}
	}
	return len(urls), nil
}

// blockURLs is each PR's url from gh's JSON list, as lead_block's json read p['url'] of each: an empty
// <prs> is no PRs, and a list that is not one of objects each with a string url is an error.
func blockURLs(prs string) ([]string, error) {
	if prs == "" {
		prs = noPRs
	}
	var list []map[string]json.RawMessage
	if err := json.Unmarshal([]byte(prs), &list); err != nil {
		return nil, err
	}
	urls := make([]string, 0, len(list))
	for _, p := range list {
		var u string
		if err := json.Unmarshal(p[prURLKey], &u); err != nil {
			return nil, fmt.Errorf("a PR with no url: %w", err)
		}
		urls = append(urls, u)
	}
	return urls, nil
}

// blockText is the block lead_block's printf wrote: the text and a blank line, then the PR list or the
// none line.
func blockText(in Input, urls []string) []byte {
	var b strings.Builder
	b.WriteString(in.Text + "\n\n")
	if len(urls) == 0 {
		none := in.None
		if none == "" {
			none = "No PR was found on story/" + in.Slug + "."
		}
		b.WriteString(none + "\n")
		return []byte(b.String())
	}
	b.WriteString(prsHead + "\n\n")
	for _, u := range urls {
		b.WriteString("- " + u + "\n")
	}
	return []byte(b.String())
}
