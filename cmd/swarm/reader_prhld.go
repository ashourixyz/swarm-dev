package main

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/hld"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/plugin"
	"github.com/redscaresu/swarm-dev/internal/storyprs"
)

// readerPRHLD is the form's name: bash's merge_grant (bin/lib/merge.sh) runs it for the pinned HLD over
// a PR. The grants entry (grants.go) reads a PR's HLD through readerPRHLDFind too.
const readerPRHLD = "pr-hld"

// readerPRHLDArgs is the form's argument count: <pr-url> <sha> <base>.
const readerPRHLDArgs = 3

// readerPRHLDBound bounds each read of the board repo's name: git remote get-url origin, then gh repo
// view. pr_hld set no bound on either, so a hung one hung grants and merge.
const readerPRHLDBound = 60 * time.Second

// The gh repo view field that names the board repo, and the merge_protected setting's key.
const (
	readerPRHLDNameField  = "nameWithOwner"
	readerPRHLDProtectKey = "merge_protected"
)

// The parts of a path in the PR head's view: its root, the epics folder under it, and an epic's or
// story's suffix. /dev/null is no folder, so no file on disk is under the root: a read the view does
// not answer can never reach a real file.
const (
	readerPRHLDView      = "/dev/null/pr-head"
	readerPRHLDViewEpics = readerPRHLDView + "/epics"
	readerPRHLDExt       = ".md"
)

// readerPRHLDDottedI (capital I with a dot above) is the one letter Python's str.lower() lowers to two
// (i and a combining dot), where Go's strings.ToLower gives a plain i.
const (
	readerPRHLDDottedI      = "\u0130"
	readerPRHLDDottedILower = "i\u0307"
)

// readerPRHLDURL is merge.PRHLD.Find's own pattern for a PR URL in lower case. pr_hld read the board
// repo's name only for a URL it matched, so the wiring asks gh for it under the same test.
var readerPRHLDURL = regexp.MustCompile(`^https://github\.com/([a-z0-9._-]+/[a-z0-9._-]+)/pull/0*([0-9]+)$`)

func init() {
	registerReader(readerPRHLD, readerForm{run: func(c *call) int { return readerPRHLDRun(c, gh.Host{}, git.Repo{}) }})
}

// readerPRHLDRun is `_reader pr-hld <pr-url> <sha> <base>`, which merge_grant runs: the one agreed HLD
// over the PR with its head pinned at <sha> and its base at <base> (readerPRHLDFind). It prints that
// HLD's file and a LF, or nothing for none, and exits 0: it drops the reason Find gives for none, as
// merge_grant reads any stdout as the HLD. A PR whose head or base is not the pin's prints "<head>
// <base>", the PR's now, and a LF, and exits merge.PRHLDMovedExit (pr_hld's PR_MOVED), so
// merge_grant can say which moved. Any other failure dies with exit 1 and pr_hld's die line. Any other
// number of arguments, or a frame with no board or home, exits exitUsage with one line.
func readerPRHLDRun(c *call, host iface.CodeHost, repo iface.Repo) int {
	if len(c.args) != readerPRHLDArgs {
		return c.die(exitUsage, "_reader pr-hld takes <pr-url> <sha> <base>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	if msg := readerPRHLDFrame(c, "_reader "+readerPRHLD); msg != "" {
		return c.die(exitUsage, msg)
	}
	h, _, _, err := readerPRHLDFind(c, host, repo, c.args[0], c.args[1], c.args[2])
	var moved *merge.PRHLDMoved
	switch {
	case errors.As(err, &moved):
		if _, werr := io.WriteString(c.stdout, moved.Error()+"\n"); werr != nil {
			return c.die(1, "_reader pr-hld: cannot print: "+werr.Error())
		}
		return merge.PRHLDMovedExit
	case err != nil:
		return c.die(1, err.Error())
	case h == "":
		return 0
	}
	if _, err := io.WriteString(c.stdout, h+"\n"); err != nil {
		return c.die(1, "_reader pr-hld: cannot print: "+err.Error())
	}
	return 0
}

// readerPRHLDFrame is why a frame cannot run the PR's HLD read, for the form or entry named, or "": it
// needs the board, whose stories and HLDs it reads, and the plugin's home, whose plugin.json names the
// plugin's own repo.
func readerPRHLDFrame(c *call, name string) string {
	switch {
	case c.frame.board == "":
		return name + " needs the frame's board (SWARMDEV_BOARD), the board it reads"
	case c.frame.home == "":
		return name + " needs the frame's home (SWARMDEV_HOME), the plugin root plugin.json is under"
	}
	return ""
}

// readerPRHLDFind is `pr_hld <url> [<pin> <base>]`: merge.PRHLD.Find over the frame's board, with the
// values the package takes from the wiring. The URL goes in lower case, less trailing LFs, to
// storyprs.Stories, as pr_hld passed it to pr_stories; a story that cannot be read says why on stderr
// and gives pr_hld's die line. For a board in the repo and a URL Find reads, the board repo's name
// comes from git and gh (readerPRHLDBoardRepo). The plugin's repo is plugin.json's under the frame's
// home, or "" when it cannot answer. The Held is Find's reason for none. The slugs are the stories
// whose prs: lists the PR, as Find read them, so grants walks their costs: with no second read. The
// error is Find's: a *merge.PRHLDMoved, or a die line.
func readerPRHLDFind(c *call, host iface.CodeHost, repo iface.Repo, url, pin, base string) (string, merge.Held, []string, error) {
	low := strings.TrimRight(readerPRHLDLower(url), "\n")
	stories, err := storyprs.Stories(readerHLDReader(c), low, storyprsRepo(c, host, repo))
	if err != nil {
		readerStoryPRsSay(c, err)
		return "", merge.Held{}, nil, errors.New("grants: a story on the board cannot be read")
	}
	p := merge.PRHLD{
		Host:           host,
		Board:          merge.PlanBoard{Files: c.store, Look: readerPRHLDLook{c: c}, Board: c.frame.board, Prefix: c.frame.boardRel},
		Items:          readerPRHLDItems{c: c},
		Stories:        stories,
		InRepo:         c.frame.boardInRepo,
		PluginRepo:     readerPRHLDPlugin(c),
		MergeProtected: c.frame.setting(readerPRHLDProtectKey),
	}
	if p.InRepo && readerPRHLDURL.MatchString(low) {
		p.BoardRepo = readerPRHLDBoardRepo(c, host, repo)
	}
	h, held, err := p.Find(context.Background(), url, pin, base)
	return h, held, stories, err
}

// readerPRHLDBoardRepo is the board repo's owner/name in lower case, as pr_hld read it: git remote
// get-url origin in the project, its trailing LFs gone, then `gh repo view <origin> --json
// nameWithOwner`, its nameWithOwner lowered as Python's str.lower() lowers it, each read bounded by
// readerPRHLDBound. Any read that fails, or an answer Python's json could not read or print, gives "":
// Find then puts every PR under none, as its files could not be checked.
func readerPRHLDBoardRepo(c *call, host iface.CodeHost, repo iface.Repo) string {
	got, err := repo.Run(iface.GitCall{Dir: c.frame.project, Bound: readerPRHLDBound, Args: []string{"remote", "get-url", "origin"}})
	if err != nil || got.Code != 0 || got.TimedOut {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), readerPRHLDBound)
	defer cancel()
	run := host.Run(ctx, "repo", "view", strings.TrimRight(got.Stdout, "\n"), "--json", readerPRHLDNameField)
	if run.NoStart != nil || run.CutShort || run.Signal != 0 || run.Exit != 0 || !utf8.Valid(run.Stdout) {
		return ""
	}
	v, err := merge.Loads(string(run.Stdout))
	if err != nil {
		return ""
	}
	o, ok := v.(*merge.Object)
	if !ok {
		return ""
	}
	field, _ := o.Get(readerPRHLDNameField)
	name, ok := field.(string)
	if !ok {
		return ""
	}
	name = strings.ToLower(strings.ReplaceAll(name, readerPRHLDDottedI, readerPRHLDDottedILower))
	if !utf8.ValidString(name) {
		return "" // a lone surrogate, which print cannot write
	}
	return strings.TrimRight(name, "\n")
}

// readerPRHLDPlugin is plugin_repo's answer: plugin.Repo over plugin.json under the frame's home, or ""
// when the file cannot be read or names no GitHub repo.
func readerPRHLDPlugin(c *call) string {
	data, err := c.store.ReadFile(filepath.Join(c.frame.home, readerPluginJSON))
	if err != nil {
		return ""
	}
	own, ok := plugin.Repo(data)
	if !ok {
		return ""
	}
	return own
}

// readerPRHLDLower is `tr '[:upper:]' '[:lower:]'` on ASCII letters alone, as Find lowers the URL.
func readerPRHLDLower(s string) string {
	b := []byte(s)
	for i, ch := range b {
		if 'A' <= ch && ch <= 'Z' {
			b[i] = ch + 'a' - 'A'
		}
	}
	return string(b)
}

// readerPRHLDLook is merge.HLDLookups over the frame's board, each method the bash function it names
// through internal/hld and internal/frontmatter. Each error is the read's, which Find dies on.
type readerPRHLDLook struct{ c *call }

func (l readerPRHLDLook) Grants(file string) ([]string, error) {
	return hld.Grants(readerHLDReader(l.c), file)
}

func (l readerPRHLDLook) HLDDue(file string) (string, error) { return readerHLDPlan(l.c).Due(file) }

func (l readerPRHLDLook) HLDTop(text []byte) []string { return hld.PlanTop(text) }

func (l readerPRHLDLook) HLDLines(text []byte) []string { return hld.PlanLines(text) }

// EpicLinks is epic_links over lines, with epic in place of the test that <slug>.md is a file in the
// epics folder: hld.PlanEpicLinks asks readerPRHLDEpics, whose IsFile asks epic.
func (l readerPRHLDLook) EpicLinks(lines []string, epic func(slug string) bool) bool {
	return hld.PlanEpicLinks(readerPRHLDEpics{epic: epic}, "", lines)
}

func (l readerPRHLDLook) EpicsLast(file string) (bool, error) {
	return readerHLDPlan(l.c).EpicsLast(file)
}

// FrontMatter is `$(get_fm - <key>)` over text: the key's value, its LF gone.
func (l readerPRHLDLook) FrontMatter(text []byte, key string) string {
	out, _, _ := readerHLDReader(l.c).GetFMText(text, key)
	return strings.TrimRight(string(out), "\n")
}

// readerPRHLDEpics is the store hld.PlanEpicLinks reads with the folder "": IsFile of /<slug>.md is
// epic(slug). PlanEpicLinks calls IsFile alone, so the embedded store is nil, and any other call is a
// bug that panics.
type readerPRHLDEpics struct {
	iface.Store
	epic func(slug string) bool
}

func (s readerPRHLDEpics) IsFile(path string) bool {
	slug, ok := strings.CutSuffix(strings.TrimPrefix(path, "/"), readerPRHLDExt)
	return ok && s.epic(slug)
}

// readerPRHLDItems is merge.PRHLDItems: item_hld over the board, or over the PR head's view.
type readerPRHLDItems struct{ c *call }

// ItemHLD is `item_hld <item>`: hld.ItemHLD over the board's epics and HLDs.
func (i readerPRHLDItems) ItemHLD(item string) (string, error) {
	return hld.ItemHLD(readerHLDReader(i.c), item, "", "")
}

// ViewHLD is `item_hld <view>/<rel> <view>/epics`: hld.ItemHLD over the view, its epics the view's and
// its HLDs the board's. pr_hld copied the view to a temp folder; here readerPRHLDViewStore serves it
// under readerPRHLDView, and any other path from the board.
func (i readerPRHLDItems) ViewHLD(view merge.PlanView, rel string) (string, error) {
	r := readerHLDReader(i.c)
	r.Store = readerPRHLDViewStore{Store: i.c.store, view: view}
	return hld.ItemHLD(r, readerPRHLDView+"/"+rel, readerPRHLDViewEpics, "")
}

// readerPRHLDViewStore is the store's reads with the PR head's view under readerPRHLDView: a path
// there is the view's file, or no file when the view lacks it. Every other path, and every write, goes
// to the store it wraps.
type readerPRHLDViewStore struct {
	iface.Store
	view merge.PlanView
}

// file is the view's text for path and whether path is under the view, and found whether the view
// has it.
func (s readerPRHLDViewStore) file(path string) (text []byte, under, found bool) {
	rel, under := strings.CutPrefix(path, readerPRHLDView+"/")
	if !under {
		return nil, false, false
	}
	text, found = s.view.File(rel)
	return text, true, found
}

func (s readerPRHLDViewStore) ReadFile(path string) ([]byte, error) {
	text, under, found := s.file(path)
	switch {
	case !under:
		return s.Store.ReadFile(path)
	case !found:
		return nil, &fs.PathError{Op: "open", Path: path, Err: fs.ErrNotExist}
	}
	return text, nil
}

func (s readerPRHLDViewStore) IsFile(path string) bool {
	if _, under, found := s.file(path); under {
		return found
	}
	return s.Store.IsFile(path)
}

func (s readerPRHLDViewStore) Stat(path string) (fs.FileInfo, error) {
	return s.stat(path, s.Store.Stat)
}

func (s readerPRHLDViewStore) Lstat(path string) (fs.FileInfo, error) {
	return s.stat(path, s.Store.Lstat)
}

// stat is a view file's readerPRHLDInfo, a not-exist error for a path under the view it lacks, and
// outside it the wrapped store's answer through read.
func (s readerPRHLDViewStore) stat(path string, read func(string) (fs.FileInfo, error)) (fs.FileInfo, error) {
	text, under, found := s.file(path)
	switch {
	case !under:
		return read(path)
	case !found:
		return nil, &fs.PathError{Op: "stat", Path: path, Err: fs.ErrNotExist}
	}
	return readerPRHLDInfo{name: path[strings.LastIndexByte(path, '/')+1:], size: int64(len(text))}, nil
}

// readerPRHLDInfo is a view file's fs.FileInfo: a regular file, readable, of its text's size.
type readerPRHLDInfo struct {
	name string
	size int64
}

// readerPRHLDMode is a view file's mode: a regular file anyone may read.
const readerPRHLDMode fs.FileMode = 0o444

func (i readerPRHLDInfo) Name() string       { return i.name }
func (i readerPRHLDInfo) Size() int64        { return i.size }
func (i readerPRHLDInfo) Mode() fs.FileMode  { return readerPRHLDMode }
func (i readerPRHLDInfo) ModTime() time.Time { return time.Time{} }
func (i readerPRHLDInfo) IsDir() bool        { return false }
func (i readerPRHLDInfo) Sys() any           { return nil }
