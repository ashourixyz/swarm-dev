package merge

// PRHLD, the Go copy of bin/lib/board.sh's pr_hld: the one agreed HLD over a PR, whose grants say what
// the swarm may do with it unasked. A PR touching a protected path is under none, so this is a rule
// of merge and sits in this protected package. It takes as values what the package may not import:
// the PR's stories, the board's repo and whether the board is in it, the plugin's repo and the
// merge_protected setting. It reads item_hld through PRHLDItems. Nothing calls it yet: grants-port
// wires it.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// PRHLDMovedExit is pr_hld's PR_MOVED: the exit for a pinned PR whose head or base moved off the pin.
const PRHLDMovedExit = 3

// PRHLDMoved is Find's error for a pinned PR whose head or base is not the pin's. Head and Base are the
// PR's now. Its text is "<head> <base>", which pr_hld prints before it exits PRHLDMovedExit.
type PRHLDMoved struct{ Head, Base string }

func (e *PRHLDMoved) Error() string { return e.Head + " " + e.Base }

// PRHLDItems is item_hld, which PRHLD reads through internal/hld, a package this one may not import.
// Each answer is the agreed HLD file over an item, a path under the board's hld/ as item_hld prints
// it, or "" for none. Its error is a read that failed, which PRHLD dies on. grants-port wires it.
type PRHLDItems interface {
	// ItemHLD is `item_hld <item>`: the HLD over the board's story or epic file item, its epic: and
	// parent: read in the board's epics/.
	ItemHLD(item string) (string, error)
	// ViewHLD is `item_hld <view>/<rel> <view>/epics`: the HLD over the story or epic view holds at rel
	// (stories/<slug>.md or epics/<slug>.md), its epic: and parent: read in view's epics/ and each HLD
	// in the board's hld/.
	ViewHLD(view PlanView, rel string) (string, error)
}

// PRHLD is what pr_hld reads besides the PR. Board is the board, with its files, its HLD lookups, its
// folder and its prefix in its repo (board_rel). The rest are the values the wiring reads.
type PRHLD struct {
	Host  iface.CodeHost
	Board PlanBoard
	Items PRHLDItems
	// Stories is pr_stories' answer for the PR: the slug of each story whose prs: lists it.
	Stories []string
	// InRepo is BOARD_IN_REPO = 1: the board is in its project's repo.
	InRepo bool
	// BoardRepo, with InRepo, is the board repo's owner/name in lower case, as gh repo view names it.
	// Empty is a name the wiring could not read: every PR is then under none, as its files could not
	// be checked.
	BoardRepo string
	// PluginRepo is plugin_repo's answer, which OwnRepo reads, or "" when it could not answer.
	PluginRepo string
	// MergeProtected is the merge_protected setting, which lifts protected paths (prHLDUnlifted).
	MergeProtected string
}

// prHLDReadSeconds bounds each gh read Find makes itself: the PR's view, and each board file at its
// head. pr_hld set no bound, so a hung gh hung grants; now the read fails and Find dies.
const prHLDReadSeconds = 60

// errPRHLDTookOver is the cause of a head read the bound cuts short, as pr_contents words its <wait>'s.
var errPRHLDTookOver = fmt.Errorf("gh api took over %ds", prHLDReadSeconds)

// prHLDView is gh pr view's --json fields pr_hld reads, and prHLDFilesMode the ci_gate mode that lists
// the PR's files with their status.
const (
	prHLDView      = "headRefOid,changedFiles,baseRefName"
	prHLDFilesMode = "files-status"
)

// The merge_protected values that lift a protected path: on lifts every one, code those under
// CodeDir.
const (
	prHLDLiftAll  = "on"
	prHLDLiftCode = "code"
)

// prHLDNoBase is what pr_hld's Python gives for a base branch gh leaves out or empty.
const prHLDNoBase = "-"

// prHLDBlank is the whitespace `read -r` splits a line on, IFS's default less the newline.
const prHLDBlank = " \t"

var (
	// prHLDURL is a PR URL pr_hld reads, in lower case: its owner/repo, and its number less leading
	// zeros.
	prHLDURL = regexp.MustCompile(`^https://github\.com/([a-z0-9._-]+/[a-z0-9._-]+)/pull/0*([0-9]+)$`)
	// prHLDSHA is a head SHA as gh gives one.
	prHLDSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)
	// prHLDItemPath is a board path whose item answers for itself: a story or an epic.
	prHLDItemPath = regexp.MustCompile(`^(epics|stories)/[^/]+\.md$`)
)

// Find is `pr_hld <url> [<pin> <base>]`: the one agreed HLD file over the PR at url, or "" for none.
//
// The answers come from each story in Stories and, for a PR in the board's repo, each epics/*.md and
// stories/*.md under the board's prefix that it changes, both as the board has it and as the PR's
// head has it (prHLDHeadView). All must name one HLD (prHLDOne): an item under none, or two HLDs,
// puts the PR under none. A PR no story lists that changes any file but those is under none too, and
// so is one no story lists outside the board's repo, whose files are not read.
//
// A PR touching a protected path (Protected) that merge_protected does not lift is under none. So is
// one touching the board's hld/, except the board PR that plans an HLD (PlanHLD), which is under that
// HLD when its head only plans it (PlanRides).
//
// With pin, the head must be pin and the base branch base: else the error is a *PRHLDMoved. The files
// are then base...pin's, at most 300. Any other error is a die message: gh cannot read the PR or a
// head file other than one the head lacks, cannot list every file, or a board read failed.
func (p PRHLD) Find(ctx context.Context, url, pin, base string) (string, error) {
	// $(tr ...) lowers it and drops its trailing newlines.
	url = strings.TrimRight(prHLDLower(url), "\n")
	m := prHLDURL.FindStringSubmatch(url)
	if m == nil {
		return "", nil
	}
	repo, n := m[1], m[2]
	boardRepo := ""
	if p.InRepo {
		if p.BoardRepo == "" {
			return "", nil
		}
		boardRepo = p.BoardRepo
	}
	if len(p.Stories) == 0 && repo != boardRepo {
		return "", nil
	}
	count, now, head, err := p.prHLDInfo(ctx, repo, n, url, pin)
	if err != nil {
		return "", err
	}
	if pin != "" {
		if now == prHLDNoBase {
			return "", fmt.Errorf("grants: gh gave no base branch for %s", url)
		}
		if head+" "+now != pin+" "+base {
			return "", &PRHLDMoved{Head: head, Base: now}
		}
	}
	status, err := p.prHLDFiles(repo, n, count, now, pin, url)
	if err != nil {
		return "", err
	}
	paths := prHLDPaths(status)
	if len(p.prHLDUnlifted(Protected(paths, OwnRepo(repo, p.PluginRepo, p.PluginRepo != ""), false))) > 0 {
		return "", nil
	}
	plan := ""
	switch {
	case repo != boardRepo:
		head = "" // none of the PR's files is a board file
	case prHLDTouches(paths, p.Board.Prefix+planHLDDir):
		if plan, err = p.Board.PlanHLD(status); err != nil {
			return "", fmt.Errorf("grants: cannot tell whether %s plans an HLD: %w", url, err)
		}
		if plan == "" || head == "" {
			return "", nil
		}
	}
	view := prHLDHeadView{files: p.Board.Files, board: p.Board.Board, head: map[string][]byte{}, gone: map[string]bool{}}
	if head != "" {
		if err := p.prHLDReadHead(ctx, &view, prHLDHeadRead{repo: repo, head: head, url: url, plan: plan}, paths); err != nil {
			return "", err
		}
	}
	if plan != "" {
		if ok, err := p.Board.PlanRides(plan, paths, view); err != nil || !ok {
			return "", err
		}
	}
	answers, err := p.prHLDAnswers(view, head != "", plan, paths)
	if err != nil {
		return "", err
	}
	return prHLDOne(answers), nil
}

// prHLDInfo is pr_hld's read of the PR through gh pr view, bounded by prHLDReadSeconds: its changed
// files' count, its base branch (prHLDNoBase for none) and its head SHA. Python joined the three
// with spaces and `read -r count base head` split the line, and prHLDFields splits it the same way.
// A gh that fails, an answer Python could not join, and a head that is not a SHA are die messages. An
// empty head passes only with no pin: the PR is then under no board file's HLD.
func (p PRHLD) prHLDInfo(ctx context.Context, repo, n, url, pin string) (count, base, head string, err error) {
	ctx, cancel := context.WithTimeout(ctx, prHLDReadSeconds*time.Second)
	defer cancel()
	run := p.Host.Run(ctx, "pr", "view", n, "--repo", repo, "--json", prHLDView)
	line, ok := "", run.NoStart == nil && !run.CutShort && run.Signal == 0 && run.Exit == 0 && utf8.Valid(run.Stdout)
	if ok {
		line, ok = prHLDJoin(string(run.Stdout))
	}
	if !ok {
		return "", "", "", fmt.Errorf("grants: gh cannot read %s", url)
	}
	count, base, head = prHLDFields(line)
	if (head != "" || pin != "") && !prHLDSHA.MatchString(head) {
		return "", "", "", fmt.Errorf("grants: gh gave no head SHA for %s", url)
	}
	return count, base, head, nil
}

// prHLDJoin is pr_hld's Python over gh's answer, str(d['changedFiles']) + ' ' + (d.get('baseRefName')
// or '-') + ' ' + d['headRefOid'], and false where Python fails: text json.loads refuses, an answer
// that is not an object, a key left out, a base or head that is not a string, and a line print cannot
// write, which holds a lone surrogate.
func prHLDJoin(out string) (string, bool) {
	v, err := Loads(out)
	if err != nil {
		return "", false
	}
	o, ok := v.(*Object)
	if !ok {
		return "", false
	}
	changed, ok := o.Get("changedFiles")
	if !ok {
		return "", false
	}
	base := prHLDNoBase
	if b := pyGet(o, "baseRefName"); pyTruthy(b) {
		if base, ok = b.(string); !ok {
			return "", false
		}
	}
	h, _ := o.Get("headRefOid")
	head, ok := h.(string)
	line := Str(changed) + " " + base + " " + head
	return line, ok && utf8.ValidString(line)
}

// prHLDFields is `read -r count base head <<< "<line>"`: line's first line split at runs of spaces
// and tabs, the first two words and then the rest, less the blanks around it.
func prHLDFields(line string) (count, base, head string) {
	line, _, _ = strings.Cut(line, "\n")
	count, rest := prHLDWord(strings.TrimLeft(line, prHLDBlank))
	base, rest = prHLDWord(rest)
	return count, base, strings.TrimRight(rest, prHLDBlank)
}

// prHLDWord is s's first word, up to a space or tab, and the rest past the blanks after it.
func prHLDWord(s string) (word, rest string) {
	i := strings.IndexAny(s, prHLDBlank)
	if i < 0 {
		return s, ""
	}
	return s[:i], strings.TrimLeft(s[i:], prHLDBlank)
}

// prHLDFiles is `ci_gate files-status <repo> <n> <count> [<base> <pin>]`, run through the mode
// registry: the PR's files, "<status> <path>" one to an entry, or base...pin's with a pin. A run that
// fails is the die message pr_hld gives, with what the mode printed.
func (p PRHLD) prHLDFiles(repo, n, count, base, pin, url string) ([]string, error) {
	args := []string{prHLDFilesMode, repo, n, count}
	if pin != "" {
		args = append(args, base, pin)
	}
	var out strings.Builder
	code := runMode(modes, Deps{Host: p.Host, Stdout: &out, Stderr: io.Discard}, args)
	st := strings.TrimRight(out.String(), "\n")
	if code != 0 {
		return nil, fmt.Errorf("grants: cannot list every file %s changes: %s", url, st)
	}
	return strings.Split(st, "\n"), nil
}

// prHLDPaths is `cut -d' ' -f2-` over the status lines: each line past its first space, or the whole
// line when it has none.
func prHLDPaths(status []string) []string {
	paths := make([]string, len(status))
	for i, l := range status {
		if _, after, ok := strings.Cut(l, " "); ok {
			l = after
		}
		paths[i] = l
	}
	return paths
}

// prHLDUnlifted is protected_unlifted: the protected paths merge_protected does not lift, in the
// order given. on lifts every one; code lifts those under CodeDir, in any case of letters; any other
// value lifts none.
func (p PRHLD) prHLDUnlifted(paths []string) []string {
	switch p.MergeProtected {
	case prHLDLiftAll:
		return nil
	case prHLDLiftCode:
		var held []string
		for _, path := range paths {
			if !CodeDir(path, true) {
				held = append(held, path)
			}
		}
		return held
	}
	return paths
}

// prHLDTouches reports whether a path starts with dir.
func prHLDTouches(paths []string, dir string) bool {
	for _, path := range paths {
		if strings.HasPrefix(path, dir) {
			return true
		}
	}
	return false
}

// prHLDHeadRead is what a read of the PR's head names: its repo and head SHA, the PR's URL for a die
// message, and the HLD the PR plans, or "" when it is no plan.
type prHLDHeadRead struct {
	repo, head, url, plan string
}

// prHLDReadHead reads into view each board file among paths (an epics/, stories/ or hld/ *.md under
// the board's prefix) at the PR's head, each read bounded by prHLDReadSeconds. A file the head lacks
// (ErrContentsAbsent) is gone from view, the board's copy too. In a plan PR the first one ends the
// reads: PlanRides puts a plan whose head lacks a file it changes under none. Any other failed read
// is a die message naming the file and gh's last line.
func (p PRHLD) prHLDReadHead(ctx context.Context, view *prHLDHeadView, r prHLDHeadRead, paths []string) error {
	for _, path := range paths {
		rel, ok := strings.CutPrefix(path, p.Board.Prefix)
		if !ok || !planBoardFile.MatchString(rel) {
			continue
		}
		text, err := prHLDContents(ctx, p.Host, r.repo, path, r.head)
		switch {
		case err == nil:
			view.head[rel] = text
			delete(view.gone, rel)
		case errors.Is(err, ErrContentsAbsent):
			delete(view.head, rel)
			view.gone[rel] = true
			if r.plan != "" {
				return nil
			}
		default:
			msg := err.Error()
			return fmt.Errorf("grants: gh cannot read %s at %s's head: %s", path, r.url, msg[strings.LastIndexByte(msg, '\n')+1:])
		}
	}
	return nil
}

// prHLDContents is Contents of path at ref, cut short after prHLDReadSeconds with errPRHLDTookOver.
func prHLDContents(ctx context.Context, host iface.CodeHost, repo, path, ref string) ([]byte, error) {
	ctx, cancel := context.WithTimeoutCause(ctx, prHLDReadSeconds*time.Second, errPRHLDTookOver)
	defer cancel()
	return Contents(ctx, host, repo, path, ref)
}

// prHLDAnswers is item_hld's answer for each item the PR is under. First each story in Stories, on the
// board. Then, when read is true (the head was read), each of paths: plan for one under the board's
// hld/; for an epic or story under the prefix, its board copy's answer and its head copy's, each that
// is there, and "" when neither is; for any other path, "" when no story lists the PR.
func (p PRHLD) prHLDAnswers(view prHLDHeadView, read bool, plan string, paths []string) ([]string, error) {
	var answers []string
	for _, s := range p.Stories {
		item := p.Board.Board + "/stories/" + s + planMD
		a, err := p.Items.ItemHLD(item)
		if err != nil {
			return nil, fmt.Errorf("grants: cannot tell which HLD is over %s: %w", item, err)
		}
		answers = append(answers, a)
	}
	if !read {
		return answers, nil
	}
	for _, path := range paths {
		if strings.HasPrefix(path, p.Board.Prefix+planHLDDir) {
			answers = append(answers, plan)
			continue
		}
		rel, ok := strings.CutPrefix(path, p.Board.Prefix)
		if !ok || !prHLDItemPath.MatchString(rel) {
			if len(p.Stories) == 0 {
				answers = append(answers, "")
			}
			continue
		}
		item := p.Board.Board + "/" + rel
		onBoard := p.Board.Files.IsFile(item)
		_, atHead := view.head[rel]
		if onBoard {
			a, err := p.Items.ItemHLD(item)
			if err != nil {
				return nil, fmt.Errorf("grants: cannot tell which HLD is over %s: %w", item, err)
			}
			answers = append(answers, a)
		}
		if atHead {
			a, err := p.Items.ViewHLD(view, rel)
			if err != nil {
				return nil, fmt.Errorf("grants: cannot tell which HLD is over %s at the PR's head: %w", path, err)
			}
			answers = append(answers, a)
		}
		if !onBoard && !atHead {
			answers = append(answers, "")
		}
	}
	return answers, nil
}

// prHLDOne is one_hld: the HLD every answer names, or "" when there is no answer, one is "" (an item
// under none), or two differ. It is the grant decision's last step, so it sits here beside the rest
// of it.
func prHLDOne(answers []string) string {
	if len(answers) == 0 {
		return ""
	}
	for _, a := range answers {
		if a == "" || a != answers[0] {
			return ""
		}
	}
	return answers[0]
}

// prHLDLower is `tr '[:upper:]' '[:lower:]'` on ASCII letters alone. A letter past ASCII stays as it
// is, so prHLDURL refuses it and the PR is under none: Go's Unicode lowering would read the Kelvin
// sign as k.
func prHLDLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// prHLDHeadView is pr_hld's view of the PR's head, kept in memory: head holds each board file read at
// the head, by its path under the board, and gone each one the head lacks. Any other epics/*.md is
// the board's, as pr_hld's cp copied them.
type prHLDHeadView struct {
	files iface.Store
	board string
	head  map[string][]byte
	gone  map[string]bool
}

// File gives rel's text in the view: the head's copy, nothing for one the head lacks, and for any
// other epics/<name>.md the board's file. A name the glob epics/*.md misses (one with a /, or one
// starting with a dot) and a board file that cannot be read, which cp skipped, are not in the view.
func (v prHLDHeadView) File(rel string) ([]byte, bool) {
	if text, ok := v.head[rel]; ok {
		return text, true
	}
	name, ok := strings.CutPrefix(rel, planEpicsDir)
	if v.gone[rel] || !ok || !strings.HasSuffix(name, planMD) || strings.HasPrefix(name, ".") || strings.Contains(name, "/") {
		return nil, false
	}
	text, err := v.files.ReadFile(v.board + "/" + rel)
	return text, err == nil
}
