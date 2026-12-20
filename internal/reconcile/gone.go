package reconcile

// This file is what reconcile does with the state of an item a pull took off the board, rule for rule from
// bin/lib/board.sh: which state files go (drop_gone_state), whether such a story's PRs merged first
// (gone_merged), and a value of an item whose file is gone (fm_gone, gone_copy).
// cmd/swarm/reconcile.go runs it, and a close (cmd/swarm/close_build.go) reads a story's repo: with FMGone.
//
// Where it differs from the bash: each git run has a deadline, and one that gave no answer leaves the item
// and its state as they were, where bash, with no deadline, waited. A read GitHub's rate limit refused ends
// DropGone with a *RateLimitError, where bash took it for an unread PR.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/boarditem"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	goneStateDir = "/.swarm/board-state/" // BOARD_STATE_DIR, under PROJECT_DIR
	goneStories  = "stories"
	goneEpics    = "epics"
	goneReview   = "review"
	goneMerged   = "MERGED"
	goneFence    = "---\n"
)

// ErrGoneGit is wrapped by the error of a git run that gave no answer, as it could not start or was cut at
// its deadline: what git holds of the item is then unknown, so nothing of the item's may go.
var ErrGoneGit = errors.New("git gave no answer")

// GoneState is GoneMerged's answer, bash's merged, unread or no word at all.
type GoneState int

const (
	GoneStateOther  GoneState = iota // not in review, with no PR, or with one that has not merged
	GoneStateMerged                  // in review, and every PR on its prs: line merged
	GoneStateUnread                  // gh could not read one of its PRs
)

// GoneDeps is what this file's rules read and act through. FM's Store and ProjectDir are used for the
// state files too, and BoardInRepo is bash's BOARD_IN_REPO. PRState is pr_state, its error an unread PR
// unless it is a *RateLimitError. MergedBuild is merged_build: kept is CLOSE_PANE_KEPT, and the error its
// die. Event is record_event reconcile <slug> <outcome>. Out and Err are bash's stdout and stderr.
//
// FMGone and GoneCopy use only FM, BoardInRepo and Repo.
type GoneDeps struct {
	FM          frontmatter.Reader
	BoardInRepo bool
	Repo        iface.Repo
	PRState     func(url string) (string, error)
	MergedBuild func(slug string) (kept bool, err error)
	Event       func(slug, outcome string)
	Out, Err    io.Writer
}

// DropGone is drop_gone_state: it drops the state of each story and epic, by its board-state or escalated
// file, whose file a commit deleted, so a later item with the slug starts with none. The item is in neither
// HEAD nor the main checkout, and was in a commit before: one missing only from the checkout, or never
// committed, keeps its state. A story whose PRs merged while it was in review is finished first, as
// reconcile finishes one. One whose PR gh cannot read, whose builder's pane could not be closed, or that
// git gave no answer about keeps its state and escalated block for the next reconcile. The error is a die,
// or the *RateLimitError of a PR's read; the items after it are left as they were.
func (d GoneDeps) DropGone() error {
	for _, dir := range []struct{ path, folder string }{
		{d.FM.ProjectDir + goneStateDir + goneStories, goneStories},
		{d.FM.ProjectDir + goneStateDir + goneEpics, goneEpics},
		{path.Dir(d.FM.EscalatedFile("x")), goneStories},
	} {
		files, err := d.FM.Store.Glob(dir.path, "*")
		if err != nil {
			return err
		}
		for _, file := range files {
			err := d.goneFile(file, dir.folder)
			if errors.Is(err, ErrGoneGit) {
				d.warn("reconcile: " + path.Base(file) + " keeps its board state until the next reconcile: " + err.Error())
				continue
			}
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// goneFile is DropGone for one state or escalated file of an item in the board's folder.
func (d GoneDeps) goneFile(file, folder string) error {
	slug := path.Base(file)
	item := d.FM.Board + "/" + folder + "/" + slug + ".md"
	if !d.FM.Store.IsFile(file) || !boarditem.Slug.MatchString(slug) || d.goneThere(item) {
		return nil
	}
	if deleted, err := d.goneDeleted(item); err != nil || !deleted {
		return err
	}
	if folder == goneStories {
		// A story's escalated block goes with its state file, which is still here only when the story kept it.
		if file == d.FM.EscalatedFile(slug) && d.goneThere(d.FM.ProjectDir+goneStateDir+goneStories+"/"+slug) {
			return nil
		}
		if keep, err := d.goneFinish(item, slug); err != nil || keep {
			return err
		}
	}
	if err := (frontmatter.Writer{Reader: d.FM}).Drop(item); err != nil {
		return fmt.Errorf("_state-drop: %w", err) // the line bash's state_drop printed through that entry
	}
	return nil
}

// goneThere is [[ -e <path> ]]: something is at path, its symlinks followed.
func (d GoneDeps) goneThere(path string) bool {
	_, err := d.FM.Store.Stat(path)
	return err == nil
}

// goneDeleted reports whether a commit in HEAD's history had the item's file and HEAD does not.
func (d GoneDeps) goneDeleted(item string) (bool, error) {
	rel := d.goneRel(item)
	head, err := d.goneGit("cat-file", "-e", "HEAD:"+rel)
	if err != nil || head.Code == 0 {
		return false, err
	}
	log, err := d.goneGit("log", "-1", "--format=%h", "HEAD", "--", rel)
	if err != nil {
		return false, err
	}
	_, _ = io.WriteString(d.Err, log.Stderr)
	return log.Stdout != "", nil
}

// goneFinish finishes a story that is off the board and whose PRs merged: its build cleared, its event and
// its line. keep is that its state must stay, for the next reconcile.
func (d GoneDeps) goneFinish(item, slug string) (keep bool, err error) {
	state, err := d.GoneMerged(item)
	var limit *RateLimitError
	switch {
	case errors.As(err, &limit) || errors.Is(err, ErrGoneGit):
		return true, err
	case err != nil:
		d.warn(buildDie + err.Error())
		return true, fmt.Errorf("reconcile: %s, pulled off the board, has a board state that cannot be read, so it is left as it was; make %s readable, or remove it, then run reconcile again",
			slug, d.FM.ProjectDir+goneStateDir+goneStories+"/"+slug)
	case state != GoneStateMerged:
		return state == GoneStateUnread, nil
	}
	kept, err := d.MergedBuild(slug)
	if err != nil {
		return true, err
	}
	if kept {
		d.say("build kept: " + slug + "'s builder pane is still open, so its worktree and " + buildBranch + slug +
			" stay, and so does its state; the next reconcile clears them once that pane closes")
		return true, nil
	}
	d.Event(slug, "ok (finished)")
	d.say("merged: " + slug + ", its file already pulled off the board")
	return false, nil
}

// GoneMerged is gone_merged <story-file>, for a story a pulled commit took off the board: whether it is in
// review with every PR on its prs: line merged. A PR gh cannot read is said on Err. The error is FMGone's,
// or PRState's *RateLimitError.
func (d GoneDeps) GoneMerged(item string) (GoneState, error) {
	status, err := d.FMGone(item, "status")
	if err != nil || status != goneReview {
		return GoneStateOther, err
	}
	prs, err := d.FMGone(item, "prs")
	if err != nil {
		return GoneStateOther, err
	}
	urls, out := strings.Fields(prs), GoneStateMerged
	if len(urls) == 0 {
		return GoneStateOther, nil
	}
	for _, url := range urls {
		state, err := d.PRState(url)
		var limit *RateLimitError
		if errors.As(err, &limit) {
			return GoneStateOther, err
		}
		if err != nil {
			slug := buildSlug(item)
			d.warn("cannot read " + url + "; " + slug + ", pulled off the board, keeps its state until reconcile can read it; if gh never can (its repo deleted or renamed, a bad URL), remove " +
				d.FM.ProjectDir + goneStateDir + goneStories + "/" + slug + ", and " + d.FM.EscalatedFile(slug) + " if it is there, by hand")
			return GoneStateUnread, nil
		}
		if state != goneMerged {
			out = GoneStateOther
		}
	}
	return out, nil
}

// FMGone is $(fm_gone <item-file> <key>): FM's value for an item that is there. For one a pulled commit
// took off the board it is the item's board state's, read against the copy git last had (GoneCopy), so a
// later commit's value in that copy wins, else that copy's front matter's, or "". A state file that is
// there but cannot be read fails, as the copy's value could be stale (a story in review read as ready).
// The other errors are the read's, for an item that is there, and GoneCopy's.
func (d GoneDeps) FMGone(item, key string) (string, error) {
	if d.FM.Store.IsFile(item) {
		v, _, err := d.FM.FM(item, key)
		return strings.TrimRight(string(v), "\n"), err
	}
	var state []byte
	if file := d.goneStatePath(item, key); file != "" && d.FM.Store.IsFile(file) {
		var err error
		if state, err = d.FM.Store.ReadFile(file); errors.Is(err, fs.ErrPermission) {
			return "", fmt.Errorf("board state: cannot read %s; make it readable, or remove it to read %s as its last commit had it", file, item)
		}
	}
	text, err := d.GoneCopy(item)
	if err != nil {
		return "", err
	}
	committed, _ := d.goneValue(text, key)
	// A state file is front matter's lines with no fence round them.
	state = append([]byte(goneFence), state...)
	value, found := d.goneValue(state, key)
	base, hasBase := d.goneValue(state, key+"@base")
	if found && (!hasBase || base == committed) {
		return value, nil
	}
	return committed, nil
}

// goneValue is the key's value in text's front matter, and whether it has a line for the key.
func (d GoneDeps) goneValue(text []byte, key string) (string, bool) {
	v, found, _ := d.FM.GetFMText(text, key) // its error is always nil
	return string(bytes.TrimSuffix(v, []byte("\n"))), found
}

// goneStatePath is state_name <item-file> <key>: the item's state file, whether or not the item is there,
// or "" for a key swarm.sh does not write there or an item not right under the board's stories/ or epics/.
func (d GoneDeps) goneStatePath(item, key string) string {
	rel, ok := strings.CutPrefix(item, d.FM.Board+"/")
	folder, name, _ := strings.Cut(rel, "/")
	slug, isItem := strings.CutSuffix(name, ".md")
	if !ok || !isItem || strings.Contains(slug, "/") || folder != goneStories && folder != goneEpics ||
		!slices.Contains(frontmatter.SetFMKeys(), key) {
		return ""
	}
	return d.FM.ProjectDir + goneStateDir + folder + "/" + slug
}

// GoneCopy is gone_copy <item-file>: a file missing from the main checkout as git last had it, which is
// HEAD's copy, else the one in the parent of the commit that deleted it, the newest in HEAD's history that
// touched it. It is empty when the board is not in the repo or git never had the file. The error wraps
// ErrGoneGit.
func (d GoneDeps) GoneCopy(item string) ([]byte, error) {
	if !d.BoardInRepo {
		return nil, nil
	}
	rel := d.goneRel(item)
	head, err := d.goneGit("show", "HEAD:"+rel)
	if err != nil || head.Code == 0 {
		return []byte(head.Stdout), err
	}
	log, err := d.goneGit("log", "-1", "--format=%H", "HEAD", "--", rel)
	sha := strings.TrimSpace(log.Stdout)
	if err != nil || log.Code != 0 || sha == "" {
		return nil, err
	}
	last, err := d.goneGit("show", sha+"^:"+rel)
	if err != nil || last.Code != 0 {
		return nil, err
	}
	return []byte(last.Stdout), nil
}

// goneRel is the item's path from the project's root: board_rel, then the item's path in the board.
func (d GoneDeps) goneRel(item string) string {
	return strings.TrimPrefix(item, d.FM.ProjectDir+"/")
}

// goneGit runs git in the main checkout. The error wraps ErrGoneGit; a git that ran and failed is a Code.
func (d GoneDeps) goneGit(args ...string) (iface.GitResult, error) {
	res, err := d.Repo.Run(iface.GitCall{Dir: d.FM.ProjectDir, Bound: buildGitWait, Args: args})
	if err != nil {
		return iface.GitResult{}, fmt.Errorf("git %s: %w: %w", args[0], ErrGoneGit, err)
	}
	if res.TimedOut {
		return iface.GitResult{}, fmt.Errorf("git %s: %w within %s", args[0], ErrGoneGit, buildGitWait)
	}
	return res, nil
}

// say and warn write one line to Out and Err. A write that fails is dropped: no line fails a merge.
func (d GoneDeps) say(line string)  { _, _ = fmt.Fprintln(d.Out, line) }
func (d GoneDeps) warn(line string) { _, _ = fmt.Fprintln(d.Err, line) }
