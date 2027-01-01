package main

// status_waits.go is three kinds of row under Waiting on you (waits.go) that next does not have: an agent stopped
// on an expired login (statusagents.Logins), a login that stopped a build from starting (.swarm/logins) and an
// open board or release PR (next.WaitBoardPRs). Only status
// and swarm.sh waits list them, so next's gate and the lead queue go by WaitingOnUser as before. No row here asks gh
// but a login's that stopped a build, whose own check runs again (loginFileAgain). Whether an HLD's
// grants cover a PR is what swarm.sh grants and merge --release decide, each run over this clone.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/hld"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/leadprompt"
	"github.com/redscaresu/swarm-dev/internal/logins"
	"github.com/redscaresu/swarm-dev/internal/next"
	"github.com/redscaresu/swarm-dev/internal/release"
	"github.com/redscaresu/swarm-dev/internal/statusagents"
	"github.com/redscaresu/swarm-dev/internal/storyprs"
)

const (
	statusWaitsLogin     = "  login: "
	statusWaitsUnchecked = statusWaitsLogin + "not checked: "
	statusWaitsRelease   = "release/v"
	statusWaitsGitBound  = 10 * time.Second
	// statusWaitsLoginRead names the logins' checks in the skipped line, when the deadline cut them.
	statusWaitsLoginRead = "the checks of the logins that stopped a build"
)

// The grants that make a PR the swarm's.
const (
	statusWaitsGrantMerge   = "merge"
	statusWaitsGrantRelease = "release"
)

// loginRows is a row for each agent the Agents section calls auth, in, read as that section read it, with
// the exit wait --lead's prompt: line gives for its provider; claudeErr is why claude agents failed, nil
// when it did not. A read that failed is one row that says the logins were not checked.
func (s *statusWire) loginRows(in statusagents.Input, claudeErr error) []waitsRow {
	if claudeErr != nil {
		return statusWaitsNotRead("claude agents failed: " + statusWaitsLine(claudeErr))
	}
	stopped, err := statusagents.Logins(statusagents.Deps{Store: s.c.store, Runner: herdr.Runner{Ctx: s.c.ctx}, Now: clock.Real}, in)
	if err != nil {
		return statusWaitsNotRead(statusWaitsLine(err))
	}
	if len(stopped) == 0 {
		return nil
	}
	token := promptLinesToken(os.Getenv)
	x := newPromptLinesWire(s.c, promptLinesQuery{}, 0, nil) // for its exits alone, which read no name length and no list
	defer x.flush()
	var rows []waitsRow
	for _, l := range stopped {
		stop := leadprompt.LoginStop{Name: l.Agent, Pane: l.Pane, Token: token}
		what := "its login expired"
		if token != "" {
			m := x.manualSlug(l.Agent)
			stop.Slug, stop.Builder = m.Slug, m.Builder
			what += " (the " + token + " token, which only a fresh session renews)"
		}
		rows = append(rows, waitsRow{Text: statusWaitsLogin + l.Agent + ", " + what + ", exit: " + leadprompt.LoginExit(stop, x.noAgentExit),
			Since: l.At, Link: "pane " + l.Pane})
	}
	return rows
}

// loginFileRows is a row for each login that stopped a build from starting and that its check does not find
// working now (loginFileAgain). A file that cannot be read is one row that says so.
func (s *statusWire) loginFileRows() []waitsRow {
	kept, err := s.loginFileAgain()
	if err != nil {
		return statusWaitsNotRead(statusWaitsLine(err) + ", exit: remove the file, and the next start writes it again")
	}
	var rows []waitsRow
	for _, l := range kept {
		rows = append(rows, waitsRow{Text: statusWaitsLogin + string(l.Login) + ", expired or missing, so no build starts, exit: " + l.Login.Exit(), Since: l.Since})
	}
	return rows
}

// loginFileAgain is .swarm/logins' rows once the login of each was checked again (storyLoginsAgain), which takes out
// those that work. With no row it checks nothing. A check the report's deadline cut keeps its row.
func (s *statusWire) loginFileAgain() ([]logins.Row, error) {
	rows, err := loginFileRead(s.c)
	if err != nil || len(rows) == 0 {
		return rows, err
	}
	left, ok := s.w.window.Left(clock.Real())
	if !ok {
		s.w.cut(statusWaitsLoginRead)
		return rows, nil
	}
	c := *s.c
	ctx, cancel := context.WithTimeout(s.c.readCtx(), left)
	defer cancel()
	c.ctx = ctx
	err = storyLoginsAgain(&c, rows)
	if ctx.Err() != nil {
		s.w.cut(statusWaitsLoginRead)
	}
	if err != nil {
		s.w.warn(fmt.Errorf(".swarm/logins could not be brought up to date (%w), so it may name a login that works", err))
	}
	return loginFileRead(s.c)
}

// loginFileRead is the rows of c's project's .swarm/logins, its error naming the file.
func loginFileRead(c *call) ([]logins.Row, error) {
	rows, err := logins.File{Store: c.store, Project: c.frame.project}.Rows()
	if err != nil {
		return nil, fmt.Errorf(".swarm/logins cannot be read: %w", err)
	}
	return rows, nil
}

// statusWaitsNotRead is the one row that says why the logins were not checked.
func statusWaitsNotRead(why string) []waitsRow {
	return []waitsRow{{Text: statusWaitsUnchecked + why, Said: true}}
}

// statusWaitsNoPanes is that row when herdr gave no list to find the agents in.
func statusWaitsNoPanes() []waitsRow { return statusWaitsNotRead("herdr gave no agent or pane list") }

// statusWaitsLine is err on one line.
func statusWaitsLine(err error) string { return strings.Join(strings.Fields(err.Error()), " ") }

// boardPRRows is next.WaitBoardPRs' rows, given listed, WaitingOnUser's, and whether every read worked.
func (s *statusWire) boardPRRows(listed []string) ([]string, bool) {
	d := next.WaitBoardPRs{
		Repo: s.waitsRepo(), Store: s.w.base, Project: s.c.frame.project, Base: s.boardPRBase(), Listed: listed,
		Human: s.c.frame.setting(mergeKey) == readerReleaseHuman, Granted: s.boardPRGranted,
	}
	if s.polled {
		d.History = func(r next.WaitBoardPRRef) bool { return s.boardPRRelease(r.Branch) }
	}
	rows, err := d.Rows()
	s.waitsWarn(err)
	return rows, err == nil
}

// boardPRBase is this clone's ref of the branch the lead's PRs go into: the first of base_branches, else
// origin's default. Where it is missing, each read of it fails, and a row it could end stays.
func (s *statusWire) boardPRBase() string {
	if b := strings.Fields(s.c.frame.setting(baseBranchesKey)); len(b) > 0 {
		return "origin/" + b[0]
	}
	return "origin/HEAD"
}

// boardPRGranted reports whether an HLD's grants let the swarm merge the PR on r under merge = human. A
// check that cannot tell says no, so the PR keeps its row. It reads no branch while no HLD on the board has
// the grant.
func (s *statusWire) boardPRGranted(r next.WaitBoardPRRef) bool {
	grant := statusWaitsGrantMerge
	if strings.HasPrefix(r.Branch, statusWaitsRelease) {
		grant = statusWaitsGrantRelease
	}
	if !s.boardPRHLD(grant) {
		return false
	}
	h := statusWaitsHost{repo: s.waitsRepo(), dir: s.c.frame.project, base: s.boardPRBase(), tip: r.Tip}
	if grant == statusWaitsGrantRelease {
		return s.releaseGranted(h)
	}
	origin, _ := h.git("remote", "get-url", "origin")
	if h.name = storyprs.OriginRepo(string(origin)); h.name == "" {
		return false
	}
	var out bytes.Buffer
	sub := *s.w.c
	sub.args, sub.stdout, sub.stderr, sub.kept = []string{"https://github.com/" + h.name + "/pull/0"}, &out, io.Discard, nil
	code := grantsRun(&sub, h, h.repo)
	lines := nextLines(out.String())
	return code == 0 && len(lines) > 1 && slices.Contains(lines[1:], statusWaitsGrantMerge)
}

// boardPRHLD reports whether an HLD on the board has grant.
func (s *statusWire) boardPRHLD(grant string) bool {
	reader := readerHLDReader(s.w.c)
	return slices.ContainsFunc(s.w.files(grantsHLDDir), func(f string) bool {
		g, _ := hld.Grants(reader, f) // one it cannot read grants nothing, as merge has it
		return slices.Contains(g, grant)
	})
}

// boardPRRelease reports whether branch is a release that an HLD's grant may make the swarm's to merge, which
// only releaseGranted's read of the stories merged since the last tag can say.
func (s *statusWire) boardPRRelease(branch string) bool {
	return strings.HasPrefix(branch, statusWaitsRelease) && s.boardPRHLD(statusWaitsGrantRelease)
}

// releaseGranted is merge --release's own test under merge = human, release.Deps.Grant, from this clone's
// copy of the base and of its last release tag. It gives Grant no gh, so a story only gh can date counts
// as in the release and has to be covered too.
func (s *statusWire) releaseGranted(h statusWaitsHost) bool {
	d := s.w.releaseDeps(nil)
	d.Host, d.Repo = statusWaitsNoHost{}, h.repo
	manifest, err := h.git("show", h.base+":"+readerPluginJSON)
	if err != nil {
		return false
	}
	version, ok := d.Reads.PluginVersion(manifest)
	if !ok {
		return false
	}
	tag, err := h.git("rev-parse", "--verify", "--quiet", "refs/tags/v"+version+"^{commit}")
	if err != nil {
		return false
	}
	checked, err := h.git("rev-parse", "--verify", "--quiet", h.base+"^{commit}")
	if err != nil {
		return false
	}
	c := *s.w.c
	c.stderr = io.Discard
	board := readerHLDReader(&c)
	return d.Grant(release.GrantIn{
		Base: h.base, Version: version, Tag: nextTrim(tag), Checked: nextTrim(checked),
		Status: func(view, file string) string { return readerReleaseStatus(&c, view, file) },
		ItemHLD: func(item, epicsDir, hldDir string) string {
			f, _ := hld.ItemHLD(board, item, epicsDir, hldDir) // a failed read is no HLD, which covers nothing
			return f
		},
		Grants: func(file string) ([]string, bool) { return readerReleaseGrants(&c, board, file) },
	}) == ""
}

// statusWaitsNoHost is a gh that never starts.
type statusWaitsNoHost struct{}

// Run starts nothing.
func (statusWaitsNoHost) Run(context.Context, ...string) iface.GhResult {
	return iface.GhResult{Exit: -1, NoStart: errors.New("status asks no gh who merges a PR")}
}

// statusWaitsHost answers the gh calls swarm.sh grants makes for a PR from the clone at dir: the PR of repo
// name whose head is tip and whose base is base. Any other call fails, which grants reads as no answer.
type statusWaitsHost struct {
	repo                 iface.Repo
	dir, name, base, tip string
}

// git is the stdout of one git run in the clone, or an error for one that failed.
func (h statusWaitsHost) git(args ...string) ([]byte, error) {
	got, err := h.repo.Run(iface.GitCall{Dir: h.dir, Bound: statusWaitsGitBound, Args: args})
	if err == nil && (got.TimedOut || got.Code != 0) {
		err = errors.New("git " + args[0] + " failed")
	}
	return []byte(got.Stdout), err
}

// statusWaitsFile is a changed file as GitHub's API gives one.
type statusWaitsFile struct {
	Name   string `json:"filename"`
	Status string `json:"status"`
}

// files is each file the PR changes. A rename is its two halves, which grants reads one path at a time.
func (h statusWaitsHost) files() ([]statusWaitsFile, error) {
	out, err := h.git("diff", "--no-renames", "--name-status", "-z", h.base+"..."+h.tip, "--")
	if err != nil {
		return nil, err
	}
	words := map[string]string{"A": "added", "D": "removed"}
	files := []statusWaitsFile{}
	f := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	for i := 0; i+1 < len(f); i += 2 {
		status := words[f[i]]
		if status == "" {
			status = "modified"
		}
		files = append(files, statusWaitsFile{Name: f[i+1], Status: status})
	}
	return files, nil
}

// Run answers `repo view`, `pr view`, `pr diff`, and `api` for the PR's files and for a file at a commit.
func (h statusWaitsHost) Run(_ context.Context, args ...string) iface.GhResult {
	call := strings.Join(args[:min(2, len(args))], " ")
	last := args[len(args)-1]
	var out []byte
	var err error
	switch {
	case call == "repo view":
		out, err = json.Marshal(map[string]string{"nameWithOwner": h.name})
	case call == "pr view":
		var files []statusWaitsFile
		if files, err = h.files(); err == nil {
			out, err = json.Marshal(map[string]any{"changedFiles": len(files), "baseRefName": h.base, "headRefOid": h.tip})
		}
	case call == "pr diff":
		out, err = h.git("diff", "--no-ext-diff", "--no-color", h.base+"..."+h.tip, "--")
	case args[0] == "api" && strings.Contains(last, "/pulls/0/files?"):
		var files []statusWaitsFile
		if files, err = h.files(); err == nil {
			out, err = json.Marshal(files)
		}
	case args[0] == "api" && strings.HasPrefix(last, "repos/"+h.name+"/contents/"):
		return h.contents(strings.TrimPrefix(last, "repos/"+h.name+"/contents/"))
	default:
		err = errors.New("no such read in a clone: gh " + strings.Join(args, " "))
	}
	if err != nil {
		return iface.GhResult{Exit: 1, Stderr: []byte(err.Error())}
	}
	return iface.GhResult{Stdout: out}
}

// contents is a contents read of query, `<path>?ref=<sha>` as merge.Contents quotes it: the file there, or
// GitHub's 404 for one the PR's head lacks.
func (h statusWaitsHost) contents(query string) iface.GhResult {
	quoted, _, _ := strings.Cut(query, "?")
	path, err := url.PathUnescape(quoted)
	if err != nil {
		return iface.GhResult{Exit: 1, Stderr: []byte(err.Error())}
	}
	listed, err := h.git("ls-tree", "--name-only", "-z", h.tip, "--", ":(literal)"+path)
	if err != nil {
		return iface.GhResult{Exit: 1, Stderr: []byte(err.Error())}
	}
	if len(listed) == 0 {
		return iface.GhResult{Exit: 1, Stderr: []byte("HTTP 404")}
	}
	out, err := h.git("show", h.tip+":"+path)
	if err != nil {
		return iface.GhResult{Exit: 1, Stderr: []byte(err.Error())}
	}
	return iface.GhResult{Stdout: out}
}
