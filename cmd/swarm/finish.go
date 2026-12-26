package main

// finish.go is swarm.sh finish, which takes a merged story or epic, or a finished HLD, off the board:
// its entry, and finishBoard, the one place internal/boarditem's Board is built, which drop (drop.go)
// runs on too. On a board outside the repo the file goes through _state-drop --item's
// DeleteItem; on one in it, through the board PR board-pr's Go starts and opens.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/boarditem"
	"github.com/redscaresu/swarm-dev/internal/boardpr"
	"github.com/redscaresu/swarm-dev/internal/finish"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// finishUsage is the line a call with no slug, or more than one, dies with.
const finishUsage = "finish: takes one slug: swarm.sh finish <slug | hld>"

// finishFailed is the exit of a finish that refuses or fails, as bash's die exited.
const finishFailed = 1

// finishWaitVar sets the bound, in seconds, of each git call finish and drop make to delete an item's
// file or to clear away a board PR that failed; finishWait is the bound with none set.
const (
	finishWaitVar = "SWARM_REMOVE_WAIT"
	finishWait    = 60 * time.Second
)

// finishDieMark is what a die line starts with, and what bash's ${why#swarm: } cut from the first one.
const finishDieMark = "swarm: "

// The front-matter keys finish_open_prs reads, and the stories folder's README, which is no story.
const (
	finishKeyEpic  = "epic"
	finishKeyKind  = "kind"
	finishKeyAfter = "after"
	finishKeyRepo  = "repo"
	finishKeyPRs   = "prs"
	finishReadme   = "README.md"
	finishItemExt  = ".md"
	finishOwnRepo  = "." // the seen key of a story with no repo:, the project's own
)

func init() {
	register("finish", entry{needsFrame: true, run: runFinish})
}

// runFinish is `finish <slug | hld>`: boarditem's Finish over the frame, which prints the moved: or
// deleted: line, and for a board PR the merge --board that lands it. A refusal or a failure dies with
// its line and exits finishFailed, and so does a superseded lead's (finishSuperseded); a TERM, HUP or INT
// kills the git or gh call under way and every later one, and exits 128 plus its number (refsStopped).
func runFinish(c *call) int {
	if len(c.args) != 1 || c.args[0] == "" {
		return c.die(finishFailed, finishUsage)
	}
	if line := finishSuperseded(c); line != "" {
		return c.die(finishFailed, line)
	}
	return refsStopped(func(stop context.Context) int {
		if err := finishBoard(c, stop).Finish(c.args[0]); err != nil {
			return c.die(finishFailed, err.Error())
		}
		return 0
	})
}

// finishSuperseded is boardPRSuperseded for finish and drop on a board in the repo, where they work
// through a board PR; on a board outside it, "". Both ask it before anything else, not as the board PR
// starts: a run that finds an earlier run's worktree starts none, and may remove that worktree and its
// branch on origin.
func finishSuperseded(c *call) string {
	if !c.frame.boardInRepo {
		return ""
	}
	return boardPRSuperseded(c)
}

// finishBoard is the board finish and drop act on: the frame's store, board, project and TMPDIR, and
// the steps boarditem takes from its caller, wired by finishWire. Each git call boarditem makes is
// bounded by SWARM_REMOVE_WAIT. Drop's FixUnbuilt is left out: drop sets it (dropFixUnbuilt).
func finishBoard(c *call, stop context.Context) boarditem.Board {
	w := finishWire{c: c, stop: stop, repo: git.Repo{Group: true, Stop: stop}, host: watchHost{host: gh.Host{Group: true}, ctx: stop}}
	// The gh reads redScanRepoSlug makes run under the call's context, so they end at stop's end too.
	c.ctx = stop
	return boarditem.Board{
		Reader:     frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project},
		InRepo:     c.frame.boardInRepo,
		Repo:       w.repo,
		Bound:      pullBoardBound(finishWaitVar, finishWait),
		TmpDir:     os.Getenv("TMPDIR"),
		Out:        c.stdout,
		Err:        c.stderr,
		DeleteItem: w.deleteItem,
		Start: func(name string) (string, error) {
			return w.boardPR(func(d boardpr.Deps) (string, error) { return d.Start(name) })
		},
		Open: func(name, title, body string) (string, error) {
			return w.boardPR(func(d boardpr.Deps) (string, error) { return d.Open(name, title, body) })
		},
		Base: func() (string, error) {
			return base.Pick(base.Input{Repo: w.repo, Dir: c.frame.project, Branches: c.frame.setting(baseBranchesKey),
				Stdout: io.Discard, Stderr: c.stderr})
		},
		OpenPRs: w.openPRs,
	}
}

// finishWire is what finish's steps run on: the call, the stop a TERM, HUP or INT ends, and git and gh,
// each call in a process group of its own that stop's end kills whole, so no call of any step outlives
// the binary.
type finishWire struct {
	c    *call
	stop context.Context
	repo iface.Repo
	host iface.CodeHost
}

// deleteItem is delete_item <file>: _state-drop --item's DeleteItem, which moves the file into done/
// on a board outside the repo and deletes it on one in it. Its line is printed here when the delete
// then fails, as bash printed it before the die, and given back for boarditem to print otherwise.
func (w finishWire) deleteItem(file string) (string, error) {
	c := w.c
	fw := frontmatter.Writer{Reader: frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}}
	line, err := fw.DeleteItem(file, c.stateDropMove(w.repo))
	if err == nil {
		return line, nil
	}
	if line != "" {
		_, _ = fmt.Fprintln(c.stdout, line)
	}
	return "", errors.New(stateDropName + ": " + err.Error())
}

// boardPR runs one step of board-pr, as bash's board_pr ran `swarm.sh board-pr`, and prints on stderr
// what board-pr prints there when the step fails: the failing call's stderr, then a refusal's die
// line. A step that stopped as set -e stops bash (a Bare) has no die line, so its error has no text,
// which boarditem prints nothing for.
func (w finishWire) boardPR(step func(boardpr.Deps) (string, error)) (string, error) {
	d, err := boardPRDeps(w.c, w.stop)
	if err != nil {
		return "", errors.New("board-pr: " + err.Error())
	}
	out, err := step(d)
	var refusal boardpr.Refusal
	var bare boardpr.Bare
	switch {
	case err == nil:
		return strings.TrimRight(out, "\n"), nil
	case errors.As(err, &refusal):
		_, _ = io.WriteString(w.c.stderr, refusal.Stderr)
		return "", errors.New(refusal.Text)
	case errors.As(err, &bare):
		_, _ = io.WriteString(w.c.stderr, bare.Stderr)
		return "", errors.New("")
	}
	return "", errors.New("board-pr: " + err.Error())
}

// openPRs is finish_open_prs <epic> [<stories dir>]: an error while a story that counts in epic
// has an open PR. The stories are each one the board's EpicStories names, and each story file in
// stories (the board PR's worktree, which holds origin's base as just fetched) whose epic: names epic
// and that does not wait on it (graph.WaitsOnEpic), unless the board's own file of that name is listed
// already. finish.Open reads each one's story/<slug> PR in its repo (repo:, else the project's, each
// resolved once, as redScanRepoSlug resolves it) and each PR its prs: names. A repo it cannot resolve,
// or a read that fails, is an error too, since whether a PR is open is then not known. As bash caught
// the function's stderr with its why, a read that failed on the way is said in the error's text, and
// dropped when nothing is open.
func (w finishWire) openPRs(epic, stories string) error {
	c := w.c
	r := frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}
	var said strings.Builder
	files, err := graph.Graph{Reader: r, Repo: w.repo}.EpicStories(epic)
	finishSay(&said, err)
	files = append(files, finishBaseStories(c, files, epic, stories)...)
	refuse := func(msg string) error {
		return errors.New(strings.TrimPrefix(said.String()+finishDieMark+msg, finishDieMark))
	}
	seen := map[string]string{}
	var list []finish.Story
	for _, f := range files {
		slug := strings.TrimSuffix(f[strings.LastIndexByte(f, '/')+1:], finishItemExt)
		name := strings.NewReplacer(`"`, "", `'`, "").Replace(finishFM(r, f, finishKeyRepo))
		key := name
		if key == "" {
			key = finishOwnRepo
		}
		nwo, ok := seen[key]
		if !ok {
			if nwo, ok = redScanRepoSlug(c, w.host, w.repo, name); !ok {
				return refuse("finish: cannot tell the repo of story " + slug + ", so whether its PR is open is not known: " + nwo)
			}
			seen[key] = nwo
		}
		if !mergeWaiterRepo.MatchString(nwo) {
			return refuse("finish: cannot tell the repo of story " + slug + ", so whether its PR is open is not known: '" + nwo + "' is no owner/repo")
		}
		s := finish.Story{Slug: slug, Repo: nwo}
		if prs := finishFM(r, f, finishKeyPRs); prs != "" {
			s.PRs = frontmatter.PRWords(prs)
		}
		list = append(list, s)
	}
	if len(list) == 0 {
		return nil
	}
	open, err := finish.Open(w.stop, w.host, list)
	if err != nil {
		return refuse("finish: " + err.Error())
	}
	if len(open) > 0 {
		return refuse(finish.Refusal(epic, open))
	}
	return nil
}

// finishBaseStories is the story files in stories that count in epic, as origin's base has them, and
// that the board's list (files) does not hold by name: each regular *.md file but the README and a dot
// name (which bash's glob skips), in name order, whose epic: is epic and that does not wait on it. Each is read as bash's get_fm - <key> <
// <file> read it, from the file alone. With stories "" there are none.
func finishBaseStories(c *call, files []string, epic, stories string) []string {
	if stories == "" {
		return nil
	}
	entries, _ := c.store.ReadDir(stories)
	var got []string
	for _, e := range entries {
		f := stories + "/" + e.Name()
		if !strings.HasSuffix(e.Name(), finishItemExt) || e.Name() == finishReadme || strings.HasPrefix(e.Name(), ".") || !c.store.IsFile(f) {
			continue
		}
		text, err := c.store.ReadFile(f)
		if err != nil || finishFMText(text, finishKeyEpic) != epic {
			continue
		}
		if graph.WaitsOnEpic(finishFMText(text, finishKeyKind), finishFMText(text, finishKeyAfter), epic) {
			continue
		}
		own := c.frame.board + "/stories/" + e.Name()
		listed := false
		for _, l := range files {
			listed = listed || l == own
		}
		if !listed {
			got = append(got, f)
		}
	}
	return got
}

// finishFM is `$(get_fm <file> <key>)`: the item's value, its board state first, trailing newlines off.
// A read that fails is "".
func finishFM(r frontmatter.Reader, file, key string) string {
	out, _, err := r.GetFM(file, key)
	if err != nil {
		return ""
	}
	return strings.TrimRight(string(out), "\n")
}

// finishFMText is `$(get_fm - <key> < <file>)`, with text the file's bytes.
func finishFMText(text []byte, key string) string {
	out, _, _ := frontmatter.Reader{}.GetFMText(text, key)
	return strings.TrimRight(string(out), "\n")
}

// finishSay adds err to said, each line after "swarm: ", as a read that failed printed it; nil adds
// nothing.
func finishSay(said *strings.Builder, err error) {
	if err == nil {
		return
	}
	for _, l := range strings.Split(err.Error(), "\n") {
		said.WriteString(finishDieMark + l + "\n")
	}
}
