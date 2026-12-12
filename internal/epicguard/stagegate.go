// Package epicguard holds the epic guard's rules, ported from bin/lib/board.sh: whether a board PR
// may set an epic active. It decides whether an epic can start, not whether anything merges, so it is
// an ordinary rules package, and it may import internal/release.
package epicguard

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/release"
)

// This file is stage_gate (bin/lib/board.sh) with the helpers it calls: epic_was_active,
// allowed_stage, stage_rows, newest_tag and board_epics. version_gt and stage_of are release's
// VersionGT and StageOf, and fm_text is frontmatter's GetFMText; none is copied here.

const (
	// stageGitBound is the longest one git call of the gate may run. The bash's calls have no bound.
	stageGitBound = 30 * time.Second
	// stageActive is the status that sets an epic going.
	stageActive = "active"
	// stageChanged and stageNoStatus are stage_rows' status for an epic the PR changes, and for one
	// with no status: line.
	stageChanged  = "changed"
	stageNoStatus = "none"
	// stageNoTag is allowed_stage's tag when the base has none.
	stageNoTag = "-"
	// stageZero is the tag allowed_stage compares with when the base has none.
	stageZero = "0.0.0"
	// stageOrigin is the start of the base's name, which the refusal leaves off.
	stageOrigin = "origin/"
	// stageReadme is the one file under epics/ that is no epic.
	stageReadme = "README.md"
	// stageSuffix ends an epic's file name.
	stageSuffix = ".md"
	// stageTagGlob is the pattern newest_tag lists tags by.
	stageTagGlob = "v[0-9]*"
	// stageKey and stageHLDKey are the front-matter keys the gate reads.
	stageKey    = "stage"
	stageHLDKey = "hld"
)

// errStageAbsent is what a StageReader returns for a file that is not there at that end: bash's
// reader exit 1. Any other error is a read that failed, exit 2. It is the ticket rules' ErrAbsent, so
// one reader serves the gate and the tickets alike, as one bash reader served stage_gate and
// epic_unticketed.
var errStageAbsent = ErrAbsent

// StageReader reads the board as a board PR changes it, as bash's merge_read and board_read do.
type StageReader interface {
	// Base and Head give a file's bytes at the PR's base and at its head: errStageAbsent when the
	// file is not there, any other error when it cannot be read.
	Base(path string) ([]byte, error)
	Head(path string) ([]byte, error)
	// From gives the old path a rename moved path from, "" for none, and an error when it cannot tell.
	From(path string) (string, error)
	// Ref names the base, origin/<base> in the project's clone, fetched with its tags. On a failure,
	// the error's text is what the reader printed, which may be empty.
	Ref() (string, error)
}

// StageGate is what stage_gate reads, beside the paths a PR changes.
type StageGate struct {
	Reader     StageReader
	Repo       iface.Repo // runs git in ProjectDir: stage_rows' and newest_tag's reads of the base
	ProjectDir string     // PROJECT_DIR, the project's clone
	BoardRel   string     // board_rel: the board's folder in the repo with a trailing /, "" at its root
	// HLDTicket is hld_ticket over Reader for an HLD's path: true when that HLD is agreed and grants
	// epics at both ends. Only (true, nil) is a ticket.
	HLDTicket func(path string) (bool, error)
}

// Check is `stage_gate <reader> <paths> [changed]`: board-pr open's and merge's refusal of an epic set
// active above the stage the base allows, whatever lead_epics says (the gate reads no setting). paths
// and changed hold one path a line; changed, every path the PR changes, is paths when empty.
//
// For the first <board>/epics/<slug>.md among paths (README.md excepted) that goes active, it gives
// the line that refuses it, and a nil error. Goes active is status: active at the head and not at the
// base, as stageWasActive reads it, though an active epic the PR moves to another stage counts too.
// The line names a malformed stage: (StageOf's bad), or a stage stageAllowed refuses, and ends in the
// exit there is: next's stage step for a minor stage under an hld: whose HLDTicket passes, else
// /swarm-dev:epic once the base has the tag. An epic with no stage: passes. Reader.Ref is asked once,
// and only once an epic going active has a stage:. A read that fails gives "" and an error whose text
// is the bash's line. Each file's bytes, from the reader or from git, go through stageText first, as
// the bash reads each through $( ), so a NUL in a PR's file cannot hide a status: active from the
// gate. A path or a ref holds no NUL, so From's and Ref's text is taken as it is.
func (g StageGate) Check(paths, changed string) (string, error) {
	if changed == "" {
		changed = paths
	}
	ref := ""
	for _, p := range strings.Split(paths, "\n") {
		name, ok := stageEpicFile(g.BoardRel, p)
		if !ok {
			continue
		}
		slug := strings.TrimSuffix(name, stageSuffix)
		now, err := g.Reader.Head(p)
		if errors.Is(err, errStageAbsent) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("cannot read %s at the head", p)
		}
		now = stageText(now)
		if graph.RawStatus(now) != stageActive {
			continue
		}
		raw := stageFMText(now, stageKey)
		v := release.StageOf(raw)
		if v == release.StageNone {
			continue
		}
		// One already active goes on at the stage it had; moved to another, it could open that stage early.
		was, active, err := g.stageWasActive(p, now)
		if err != nil {
			return "", err
		}
		if active && was == v {
			continue
		}
		if v == release.StageBad {
			return fmt.Sprintf("%s goes active with stage: %s, which is not v<x.y.z>; fix the line, or commit it as status: draft", slug, raw), nil
		}
		if ref == "" {
			if ref, err = g.Reader.Ref(); err != nil {
				return "", stageRefError(err)
			}
		}
		a, err := g.stageAllowed(v, ref, changed)
		if err != nil {
			return "", err
		}
		if !a.ok {
			return g.stageRefusal(slug, now, a), nil
		}
	}
	return "", nil
}

// stageRefError is the line for a Reader.Ref that failed: what it printed, or "cannot name the base"
// when that is empty.
func stageRefError(err error) error {
	if err.Error() == "" {
		return errors.New("cannot name the base")
	}
	return err
}

// stageAllowance is allowed_stage's answer for stage v at ref: its "<P> <T>" as p and t, and ok when
// the base allows the stage.
type stageAllowance struct {
	v, ref, p, t string
	ok           bool
}

// stageRefusal is stage_gate's line for the epic slug going active above what the base allows, from
// allowed_stage's answer a. now is the epic's bytes at the head, read for its hld:.
func (g StageGate) stageRefusal(slug string, now []byte, a stageAllowance) string {
	v, want, tag := a.v, a.p, a.t
	why := "newest tag v" + tag
	if tag == stageNoTag {
		why = "no v<x.y.z> tag found"
	}
	ex := fmt.Sprintf("commit it as status: draft, then run /swarm-dev:epic %s again once v%s is tagged", slug, want)
	// next's stage step sets a staged draft active (staged_draft): a minor above 0, under its own hld:.
	h := graph.SlugList(stageFMText(now, stageHLDKey))
	y, _ := release.VersionField(strings.Split(v, ".")[1])
	if y > 0 && stageHLDName(h) && g.HLDTicket != nil {
		if ok, err := g.HLDTicket(g.BoardRel + "hld/" + h + stageSuffix); ok && err == nil {
			ex = fmt.Sprintf("commit it as status: draft: next's stage step sets it active once v%s is tagged", want)
		}
	}
	return fmt.Sprintf("%s goes active at stage v%s, above what %s allows (%s, below v%s, and no v%s epic active there); %s",
		slug, v, strings.TrimPrefix(a.ref, stageOrigin), why, want, v, ex)
}

// stageWasActive is `epic_was_active <reader> <path> <head bytes>`: active is true when the epic at p
// is active at the base, at p or, absent there, at the old path Reader.From names when that is an
// epic too and the epic keeps its heading (graph.EpicHeading), and stage is then that base copy's
// stage (StageOf). A read that fails gives an error whose text is the bash's line.
func (g StageGate) stageWasActive(p string, now []byte) (stage string, active bool, err error) {
	b := p
	was, err := g.Reader.Base(p)
	if errors.Is(err, errStageAbsent) {
		if b, err = g.Reader.From(p); err != nil {
			return "", false, fmt.Errorf("cannot tell what %s was renamed from", p)
		}
		if _, ok := stageEpicFile(g.BoardRel, b); !ok {
			return "", false, nil
		}
		was, err = g.Reader.Base(b)
	}
	if errors.Is(err, errStageAbsent) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("cannot read %s at the base", b)
	}
	was = stageText(was)
	if graph.RawStatus(was) != stageActive {
		return "", false, nil
	}
	if b != p {
		if h := graph.EpicHeading(now); h == "" || h != graph.EpicHeading(was) {
			return "", false, nil
		}
	}
	return release.StageOf(stageFMText(was, stageKey)), true, nil
}

// stageAllowed is `allowed_stage <x.y.z> <ref> <changed>`, its "<P> <T>" as the answer's p and t:
// ok when the base at ref lets an epic go active at stage v. That is when T, the newest v<x.y.z> tag
// on ref (stageNewestTag; - for none, which counts as 0.0.0), is at or above P, the minor before the
// stage (v0.31.0's is 0.30.0), or when an epic at ref that is not among changed is active at the same
// stage (stageRows). A v<x>.0.0 stage has no minor before it: its P is the highest v<x-1>.y.z stage
// an epic at ref carries, whatever its status (<x-1>.0.0 for none), and only a real tag reaches it.
// v0.0.0 has nothing before it. An error, whose text is the bash's line, is a git that cannot read
// ref's epics. Each field is a 64-bit number as bash's arithmetic reads it (release.VersionField), so
// a field that wraps negative past 2^63-1 can leave no rule to run: then P and T are empty.
func (g StageGate) stageAllowed(v, ref, changed string) (stageAllowance, error) {
	a := stageAllowance{v: v, ref: ref}
	f := strings.Split(v, ".")
	x, _ := release.VersionField(f[0])
	y, _ := release.VersionField(f[1])
	tag := stageNewestTag(g.Repo, g.ProjectDir, ref)
	cmp := tag
	a.t = tag
	if tag == "" {
		a.t, cmp = stageNoTag, stageZero
	}
	if y > 0 || x == 0 {
		prev := int64(0)
		if y > 0 {
			prev = y - 1
		}
		a.p = fmt.Sprintf("%d.%d.0", x, prev)
		if !release.VersionGT(a.p, cmp) {
			a.ok = true
			return a, nil
		}
	}
	// Read only when the tag alone does not decide.
	rows, err := g.stageRows(ref, changed)
	if err != nil {
		return stageAllowance{}, err
	}
	if !(y > 0 || x == 0) && !(y == 0 && x > 0) {
		// Neither rule runs, which only a field that wraps negative leaves: the bash dies on its unset
		// P under set -u, printing nothing, so the gate refuses with no P and no T.
		return stageAllowance{v: v, ref: ref}, nil
	}
	if y == 0 && x > 0 {
		major := fmt.Sprint(x - 1)
		a.p = major + ".0.0"
		for _, r := range rows {
			if s := stageRowStage(r); strings.SplitN(s, ".", 2)[0] == major && release.VersionGT(s, a.p) {
				a.p = s
			}
		}
		a.ok = tag != "" && !release.VersionGT(a.p, tag)
	}
	if !a.ok {
		a.ok = slices.ContainsFunc(rows, func(r string) bool {
			f := strings.FieldsFunc(r, stageBlank)
			return len(f) >= 2 && f[0] == stageActive && f[1] == v
		})
	}
	return a, nil
}

// stageBlanks are what splits a stage_rows line into words, for awk's default FS and for read's
// default IFS alike: a line holds no newline.
const stageBlanks = " \t"

// stageBlank says whether c is one of stageBlanks.
func stageBlank(c rune) bool { return strings.ContainsRune(stageBlanks, c) }

// stageRowStage is what `read -r _ v` gives v from a stage_rows line: the line after its first
// word and the blanks that follow it, with no blank at either end.
func stageRowStage(row string) string {
	row = strings.TrimLeft(row, stageBlanks)
	if i := strings.IndexAny(row, stageBlanks); i >= 0 {
		return strings.Trim(row[i:], stageBlanks)
	}
	return ""
}

// stageRows is `stage_rows <ref> <changed>`: "<status> <stage>" for each epic at ref in the project's
// clone (stageBoardEpics' paths), with its raw status, its blanks made commas (none for no status:
// line, changed when changed holds its path), and StageOf its stage:. An error, whose text is the
// bash's line, is a git that cannot list or read them.
func (g StageGate) stageRows(ref, changed string) ([]string, error) {
	list, ok := g.stageGit("ls-tree", "-r", "--name-only", ref, "--", g.BoardRel+"epics/")
	if !ok {
		return nil, fmt.Errorf("cannot list the epics at %s", ref)
	}
	lines := strings.Split(changed, "\n")
	var rows []string
	for _, p := range stageBoardEpics(g.BoardRel, list) {
		out, ok := g.stageGit("show", ref+":"+p)
		if !ok {
			return nil, fmt.Errorf("cannot read %s at %s", p, ref)
		}
		b := stageText([]byte(out))
		st := strings.ReplaceAll(graph.RawStatus(b), " ", ",")
		if slices.Contains(lines, p) {
			st = stageChanged
		}
		if st == "" {
			st = stageNoStatus
		}
		rows = append(rows, st+" "+release.StageOf(stageFMText(b, stageKey)))
	}
	return rows, nil
}

// stageNewestTag is `newest_tag <ref>`: the highest x.y.z among the v<x.y.z> tags in the clone at dir
// that ref contains, as release.HighestTag picks it, or "", from one git call. Like the bash, it reads
// what git printed whether or not git failed. This is the one Go copy of newest_tag's local read: the
// gates and retro reuse it, never copy it. next's stage step reads origin's tags instead.
func stageNewestTag(repo iface.Repo, dir, ref string) string {
	res, err := repo.Run(iface.GitCall{Dir: dir, Bound: stageGitBound, Args: []string{"tag", "--merged", ref, "--list", stageTagGlob}})
	if err != nil {
		return ""
	}
	names := strings.Split(res.Stdout, "\n")
	i := release.HighestTag(names)
	if i < 0 {
		return ""
	}
	v, _ := release.TagVersion(names[i])
	return v
}

// stageGit runs git with args in the project's clone: its stdout, and whether it exited 0 in time.
func (g StageGate) stageGit(args ...string) (string, bool) {
	res, err := g.Repo.Run(iface.GitCall{Dir: g.ProjectDir, Bound: stageGitBound, Args: args})
	return res.Stdout, err == nil && !res.TimedOut && res.Code == 0
}

// stageBoardEpics is board_epics over the lines of list: each that is a board epic (stageEpicFile).
func stageBoardEpics(rel, list string) []string {
	var out []string
	for _, p := range strings.Split(list, "\n") {
		if _, ok := stageEpicFile(rel, p); ok {
			out = append(out, p)
		}
	}
	return out
}

// stageEpicFile is the bash's test for a board epic: p is <rel>epics/<name>, with name one or more
// bytes and no / before .md, and not README.md. It gives name.
func stageEpicFile(rel, p string) (string, bool) {
	name, ok := strings.CutPrefix(p, rel+"epics/")
	if !ok || len(name) <= len(stageSuffix) || !strings.HasSuffix(name, stageSuffix) ||
		strings.Contains(name, "/") || name == stageReadme {
		return "", false
	}
	return name, true
}

// stageHLDName is item_hld's pattern for an hld: value, ^[A-Za-z0-9._-]+$: no /.
func stageHLDName(h string) bool {
	return h != "" && strings.Trim(h, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789._-") == ""
}

// stageText is b as bash's $( ) hands it on: with every NUL byte dropped, which bash 3.2 does
// silently and bash 5 with a warning. The trailing newlines $( ) also drops change no rule here.
func stageText(b []byte) []byte {
	return bytes.ReplaceAll(b, []byte{0}, nil)
}

// stageFMText is `fm_text <key>` over b: frontmatter's GetFMText, without the newline $( ) drops.
func stageFMText(b []byte, key string) string {
	out, _, _ := frontmatter.Reader{}.GetFMText(b, key)
	return strings.TrimSuffix(string(out), "\n")
}
