package main

// drive_review.go is the drive's held-review input: for each record in .swarm/review-held/ that
// swarm.sh review left when a parent story held its pass, whether the parents are done on the board
// and, once they are, the PR's head and mergeable now and whether the swarm merges it. drive.Plan then
// names the review that records the pass on the recorded head, and the merge that follows it.

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/drive"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/review"
)

// driveReviewJq prints a PR's state, head and mergeable on one line, as driveReviewHeadRE reads them.
const driveReviewJq = `.state + " " + .headRefOid + " " + .mergeable`

// driveReviewFields are the PR fields driveReviewJq reads.
const driveReviewFields = "state,headRefOid,mergeable"

// driveReviewGhBound is how long one gh read of a held PR's head may take.
const driveReviewGhBound = 30 * time.Second

// driveReviewTempExt ends the temp file _review-held writes a record through, which is no record.
const driveReviewTempExt = ".tmp"

// driveReviewDone is the status of a story that is done on the board.
const driveReviewDone = "done"

// driveReviewHeadRE is the one answer of gh's read that counts: the PR's state, its full head SHA,
// then its mergeable.
var driveReviewHeadRE = regexp.MustCompile(`^([A-Z]+) ([0-9a-f]{40}) ([A-Z]+)$`)

// The merge setting's value under which the swarm merges every story PR, the form that names the
// grants of the HLD over a story, and the grant that lets the swarm merge under merge = human.
const (
	driveMergeAgent = "agent"
	driveGrantsForm = "grants"
	driveGrantMerge = "merge"
	driveGrantsNone = "none"
)

// driveReviewOpen is the state of a PR that is still open. A held pass of a PR that is closed or
// merged is never recorded: review would move its story back to review.
const driveReviewOpen = "OPEN"

// held is the held review passes drive.Plan takes, from each record in .swarm/review-held/, and the
// need lines of the records it cannot use. A record that does not parse (review.ParseHeld), or whose
// slug is not its file's name, is named in a need line, and so is one whose own story is no longer on
// the board. A record with a parent still open is passed as not cleared, with no gh read. For one
// whose parents are all done it reads the PR's state and head; a read that fails skips the PR for this
// tick, with a warning and no need line, and a PR that is no longer open is named in a need line. For
// an open PR still on the recorded head it reads whether the swarm merges it (merges). A folder that
// is missing gives nothing.
func (d driveTick) held(host iface.CodeHost) ([]drive.HeldPass, []string) {
	dir := filepath.Join(d.c.frame.project, reviewHeldDir)
	files, err := d.c.store.Glob(dir, "*")
	if err != nil {
		d.warn("the held review records in " + dir + " could not be listed, so no held pass is recorded: " + err.Error())
		return nil, nil
	}
	var out []drive.HeldPass
	var needs []string
	for _, path := range files {
		if strings.HasSuffix(path, driveReviewTempExt) {
			continue // a record being written
		}
		rec, why := d.heldRecord(path)
		if why != "" {
			needs = append(needs, "review: the held record "+path+" "+why+", so no pass is recorded from it: remove it")
			continue
		}
		cleared, why := d.heldCleared(rec)
		if why != "" {
			d.warn(why + ", so " + rec.Slug + "'s held pass waits for the next tick")
			continue
		}
		pass := drive.HeldPass{Slug: rec.Slug, URL: rec.URL, Recorded: rec.Head, Cleared: cleared}
		if cleared {
			state, head, mergeable, ok := driveReviewHead(host, rec.URL)
			if !ok {
				d.warn("the head of " + rec.URL + " could not be read, so " + rec.Slug + "'s held pass waits for the next tick")
				continue
			}
			if state != driveReviewOpen {
				needs = append(needs, "review: "+rec.Slug+"'s held PR "+rec.URL+" is "+strings.ToLower(state)+
					", so no pass is recorded from "+path+": remove it")
				continue
			}
			pass.Current, pass.Mergeable = head, mergeable
			if head == rec.Head {
				if pass.Merges, why = d.merges(rec.Slug); why != "" {
					d.warn(why + ", so " + rec.Slug + "'s held pass waits for the next tick")
					continue
				}
			}
		}
		out = append(out, pass)
	}
	return out, needs
}

// merges reports whether the swarm merges story slug's PR: merge = agent, or swarm.sh grants <slug>
// names merge among the grants of the agreed HLD over the story. swarm.sh merge reads the PR's own
// files and the costs: and protected-path holds too, and refuses or holds what this does not see. It
// says why when the grants could not be read, or "".
func (d driveTick) merges(slug string) (bool, string) {
	if d.c.frame.setting(mergeSetting) == driveMergeAgent {
		return true, ""
	}
	var out bytes.Buffer
	if code := d.quiet().swarm(&out, driveGrantsForm, slug); code != 0 {
		return false, "swarm.sh grants " + slug + " failed (exit " + strconv.Itoa(code) + ")"
	}
	// Its first line is the HLD, or none; each line after it is one grant.
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	return lines[0] != driveGrantsNone && slices.Contains(lines[1:], driveGrantMerge), ""
}

// heldRecord reads and parses the record at path, and says why it cannot be used, or "".
func (d driveTick) heldRecord(path string) (review.HeldRecord, string) {
	data, err := d.c.store.ReadFile(path)
	if err != nil {
		return review.HeldRecord{}, "could not be read (" + err.Error() + ")"
	}
	rec, err := review.ParseHeld(string(data))
	if err != nil {
		return review.HeldRecord{}, "does not parse (" + err.Error() + ")"
	}
	if rec.Slug != filepath.Base(path) {
		return review.HeldRecord{}, "names story " + rec.Slug + ", not the story of its file's name"
	}
	if gone, _, err := d.heldStatus(rec.Slug); err == nil && gone {
		return review.HeldRecord{}, "names story " + rec.Slug + ", which is no longer on the board"
	}
	return rec, ""
}

// heldCleared reports whether every parent rec waits for is done on the board: its story file gone,
// or its status done. It says why when a parent's status could not be read, or "".
func (d driveTick) heldCleared(rec review.HeldRecord) (bool, string) {
	for _, p := range strings.Fields(rec.Parents) {
		gone, status, err := d.heldStatus(p)
		if err != nil {
			return false, "the status of " + rec.Slug + "'s parent " + p + " could not be read (" + err.Error() + ")"
		}
		if !gone && status != driveReviewDone {
			return false, ""
		}
	}
	return true, ""
}

// heldStatus is story slug's status on the board, and whether its story file is gone.
func (d driveTick) heldStatus(slug string) (gone bool, status string, err error) {
	f := d.c.frame
	r := frontmatter.Reader{Store: d.c.store, Board: f.board, ProjectDir: f.project}
	out, _, err := r.GetFMOrGone(filepath.Join(f.board, "stories", slug+boardFileExt), "status")
	if errors.Is(err, frontmatter.ErrGone) {
		return true, "", nil
	}
	return false, strings.TrimSpace(string(out)), err
}

// driveReviewHead is the state, head and mergeable of the PR at url, read through host under
// driveReviewGhBound, and false when gh fails, is cut short or gives no state, full SHA and mergeable.
func driveReviewHead(host iface.CodeHost, url string) (state, head, mergeable string, ok bool) {
	ctx, cancel := context.WithTimeout(context.Background(), driveReviewGhBound)
	defer cancel()
	got := host.Run(ctx, "pr", "view", url, "--json", driveReviewFields, "--jq", driveReviewJq)
	if got.NoStart != nil || got.CutShort || got.Exit != 0 {
		return "", "", "", false
	}
	m := driveReviewHeadRE.FindStringSubmatch(strings.TrimSpace(string(got.Stdout)))
	if m == nil {
		return "", "", "", false
	}
	return m[1], m[2], m[3], true
}
