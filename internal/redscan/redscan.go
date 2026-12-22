// Package redscan is the ladder's red scan, rule for rule from bash's ci_red_scan and review_red_scan
// (bin/lib/merge.sh), whose bash is gone: a story whose PR goes red on enough heads of its build is
// stepped up. cmd/swarm/red_scan.go fills its Deps and runs it as _ci-red-scan and _review-red-scan.
package redscan

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The ladder's numbers, as bin/lib/lifecycle.sh sets them: the distinct red heads of one build that
// step it up (STEP_UP_RED_HEADS), and ladder_step's exits when it failed after closing the builder
// (STEP_UP_PARTWAY) and when another step-up or a restart holds the story's lock (STEP_UP_BUSY).
const (
	redscanRedHeads = 2
	redscanPartway  = 4
	redscanBusy     = 5
)

// RedHeads is STEP_UP_RED_HEADS, which a ci-red-<n> trigger names: the handover brief's (internal/rung) reason reads it.
const RedHeads = redscanRedHeads

// redscanTimeForm is bash's `date -u +%Y-%m-%dT%H:%M:%SZ`.
const redscanTimeForm = "2006-01-02T15:04:05Z"

// redscanCommitTime is the form a head's commit time must have, else the scan's own time stands in.
var redscanCommitTime = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$`)

// redscanFailed is ci_gate's sign of a check that failed or timed out: only that makes a head red.
var redscanFailed = regexp.MustCompile(`\((failure|timed_out)\)`)

// Deps is what a scan reads and runs. The functions are the rules this package does not own; the
// wiring (cmd/swarm/red_scan.go's redScanDeps) fills them.
type Deps struct {
	Host  iface.CodeHost // gh: a head's commit time, and the PR's head read again
	Store iface.Store    // RedHeads, and the story file's presence
	// Now is the scan's time, which the wiring takes from clock.Real: bash's `date -u` reads no pin.
	Now func() time.Time
	// RedHeads is .swarm/red-heads.tsv: `<slug> <sha> <time> seen|red|green|cancelled|refused` lines,
	// each appended whole, since watches and review panes append at once.
	RedHeads string
	Board    string    // the board folder, whose stories/<slug>.md is the story
	Ladder   bool      // escalate_ladder is set
	PaneID   string    // HERDR_PANE_ID: the pane this runs in
	Stderr   io.Writer // review_red_scan's one line

	// CIGate is `ci_gate head <repo> <head>` under ctx: its stdout and exit.
	CIGate func(ctx context.Context, repo, head string) (string, int)
	// BuildStarted is build_started: the time the story's build started, empty with none.
	BuildStarted func(slug string) string
	// BaseMerged is base_merged: the head is a merge of the base into the story's branch.
	BaseMerged func(slug, sha string) bool
	// BuilderPane is the story's builder's pane_id (agent_field of agent_name), empty when closed.
	BuilderPane func(slug string) string
	// ReadState is read_state of the story's builder.
	ReadState func(slug string) string
	// ReviewPane is review_pane over herdr's agent list: the slug this pane reviews, else empty.
	ReviewPane func() string
	// StoryEnv is story_env on the story file: false when an env: name is not set here.
	StoryEnv func(file string) bool
	// LadderStep is ladder_step <slug> <trigger>: its exit.
	LadderStep func(slug, trigger string) int
	// RepoSlug is repo_slug: GitHub's owner/name for a story's repo, or with ok false what it printed.
	RepoSlug func(repo string) (out string, ok bool)
	// Field is fm: a front matter key's value in a board file.
	Field func(file, key string) string
}

// redscanLine is one RED_HEADS line, split on blanks as awk splits it.
type redscanLine struct{ slug, sha, at, note string }

// redscanRead reads RED_HEADS again, as each of bash's awk runs does. A missing file has no lines.
func redscanRead(d Deps) []redscanLine {
	data, err := d.Store.ReadFile(d.RedHeads)
	if err != nil {
		return nil
	}
	var lines []redscanLine
	for l := range strings.SplitSeq(string(data), "\n") {
		f := append(strings.Fields(l), "", "", "", "")
		lines = append(lines, redscanLine{f[0], f[1], f[2], f[3]})
	}
	return lines
}

// redscanNote appends one line whole.
func redscanNote(d Deps, slug, sha, at, note string) {
	_ = d.Store.AppendLine(d.RedHeads, fmt.Sprintf("%s %s %s %s", slug, sha, at, note))
}

// redscanHas says whether a line of this build (at or after since) notes sha with note.
func redscanHas(lines []redscanLine, slug, sha, since, note string) bool {
	for _, l := range lines {
		if l.slug == slug && l.sha == sha && l.at >= since && l.note == note {
			return true
		}
	}
	return false
}

// Scan is ci_red_scan <repo> <head> <slug>, with escalate_ladder set. It notes head as seen the
// first time any scan sees it, at its commit time (the scan's time on a failed read or a malformed
// date), so a head committed before the build is never this build's. It then judges, through
// CIGate, each head seen this build and not judged: green, red (a check failed or timed out) or
// cancelled is final, and pending or a failed read is judged next scan. With redscanRedHeads distinct
// red heads or more, head not green, the builder open and idle, and no step-up refused on head, it
// steps the story up and is true unless that closed nothing, which is noted refused.
func Scan(ctx context.Context, d Deps, repo, head, slug string) bool {
	since := d.BuildStarted(slug)
	now := d.Now().UTC().Format(redscanTimeForm)
	if !redscanSeen(redscanRead(d), slug, head) {
		r := d.Host.Run(ctx, "api", "repos/"+repo+"/commits/"+head, "--jq", ".commit.committer.date")
		at := redscanTrim(r.Stdout)
		if r.Exit != 0 || !redscanCommitTime.MatchString(at) {
			at = now
		}
		redscanNote(d, slug, head, at, "seen")
	}
	for _, h := range redscanUnjudged(redscanRead(d), slug, since) {
		out, rc := d.CIGate(ctx, repo, h)
		var v string
		switch {
		case rc == 0:
			v = "green"
		case rc == 1 && redscanFailed.MatchString(out):
			v = "red"
		case rc == 1:
			v = "cancelled"
		default:
			continue
		}
		redscanNote(d, slug, h, now, v)
	}
	lines := redscanRead(d)
	if redscanReds(lines, slug, since) < redscanRedHeads || d.BuilderPane(slug) == "" {
		return false
	}
	// Not while the PR's head is green, nor on a head a step-up was refused on.
	if redscanHas(lines, slug, head, since, "green") || redscanHas(lines, slug, head, since, "refused") {
		return false
	}
	// Only an idle builder: one mid-turn is tried again on a later scan.
	switch d.ReadState(slug) {
	case "idle", "herdr:idle", "herdr:done":
	default:
		return false
	}
	switch d.LadderStep(slug, fmt.Sprintf("ci-red-%d", redscanRedHeads)) {
	case 0, redscanPartway:
		return true
	case redscanBusy:
		return false // another step-up is running: not a refusal of this head
	}
	redscanNote(d, slug, head, now, "refused")
	return false
}

// redscanSeen says whether any line, of any build, names head for slug.
func redscanSeen(lines []redscanLine, slug, head string) bool {
	for _, l := range lines {
		if l.slug == slug && l.sha == head {
			return true
		}
	}
	return false
}

// redscanUnjudged is the heads seen this build with no verdict yet, in the order first seen.
func redscanUnjudged(lines []redscanLine, slug, since string) []string {
	var mine []string
	judged := map[string]bool{}
	for _, l := range lines {
		if l.slug != slug || l.at < since {
			continue
		}
		switch l.note {
		case "seen":
			mine = append(mine, l.sha)
		case "red", "green", "cancelled":
			judged[l.sha] = true
		}
	}
	var out []string
	seen := map[string]bool{}
	for _, h := range mine {
		if !judged[h] && !seen[h] {
			seen[h] = true
			out = append(out, h)
		}
	}
	return out
}

// redscanReds counts the distinct red heads of this build: two watches can both judge one head.
func redscanReds(lines []redscanLine, slug, since string) int {
	red := map[string]bool{}
	for _, l := range lines {
		if l.slug == slug && l.at >= since && l.note == "red" {
			red[l.sha] = true
		}
	}
	return len(red)
}

// redscanTrim is $( )'s cut of every trailing newline.
func redscanTrim(b []byte) string { return string(bytes.TrimRight(b, "\n")) }
