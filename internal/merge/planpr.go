package merge

import (
	"errors"
	"io/fs"
	"regexp"
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The plan-PR rules: whether a board PR is the one that plans an agreed HLD into epics, and whether
// its head does only that, so it rides the HLD's grants. They are bin/lib/board.sh's plan_hld,
// plan_head, draft_epics and planned_lines, and pr_hld's lines for a plan PR: it is under none when
// its head deletes a board file it changes, and it calls the last three. The HLD and its grants are
// always the board's, so a PR cannot grant itself.
//
// Where bash read a file that is there but cannot be read as having no value, these return the read's
// error, and the caller dies. Neither way gives a grant.

// HLDLookups is what the plan-PR rules read about HLDs through internal/hld and internal/frontmatter,
// which a protected package may not import. Each method is the bash function it names, on the
// board's files. grants-port wires it.
type HLDLookups interface {
	// Grants is hld_grants: the HLD file's grants, one to an entry, or the error hld_grants dies with.
	Grants(hld string) ([]string, error)
	// HLDDue is hld_due: plan or finish for the HLD file, or "" for neither.
	HLDDue(hld string) (string, error)
	// HLDTop is hld_top over an HLD's text: HLDLines up to and including the last body line that is
	// exactly ## Epics, or none when there is no such line.
	HLDTop(text []byte) []string
	// HLDLines is hld_lines over an HLD's text: its lines, less its front matter's planned: lines.
	HLDLines(text []byte) []string
	// EpicLinks is epic_links: true when each line is blank or exactly `- [<slug>](../epics/<slug>.md)`,
	// with the same slug both times and epic(slug) true.
	EpicLinks(lines []string, epic func(slug string) bool) bool
	// EpicsLast is epics_last: true when ## Epics is the HLD file's last section, with only blank lines
	// and links to the board's epics after it.
	EpicsLast(hld string) (bool, error)
	// FrontMatter is get_fm over an item's text: key's value in its front matter, as $(get_fm) gives
	// it with its newline gone, or "" when there is none.
	FrontMatter(text []byte, key string) string
}

// PlanView is a board PR's head as PlanRides reads it, kept in memory: the board's epics, with the
// head's copy of each board file the PR changes over them. File gives the text of rel, a path under
// the board such as epics/<slug>.md or hld/<name>.md. It gives false for a file the view does not
// have, such as one the head deletes.
type PlanView interface {
	File(rel string) ([]byte, bool)
}

// PlanBoard is the board the plan-PR rules read. Files reads its files and Look its HLDs. Board is its
// folder, bash's BOARD. Prefix is its path in its repo (board_rel), empty or ending in /: every path a
// PR changes on the board starts with it.
type PlanBoard struct {
	Files  iface.Store
	Look   HLDLookups
	Board  string
	Prefix string
}

// The files-status words a plan PR's files may carry: its one HLD modified, each epic added.
const (
	planModified = "modified"
	planAdded    = "added"
)

// The values the plan-PR rules compare: an HLD's status, an epic's status, hld_due's answer for an HLD
// due a plan, and the grant that lets a plan add epics that are not drafts.
const (
	planStatusKey  = "status"
	planAgreed     = "agreed"
	planDraft      = "draft"
	planDue        = "plan"
	planEpicsGrant = "epics"
)

// The board's folders a plan PR changes, the suffix of each item file, and the front matter's delimiter
// and planned: key, as planned_lines reads them.
const (
	planHLDDir     = "hld/"
	planEpicsDir   = "epics/"
	planMD         = ".md"
	planFMDelim    = "---"
	planPlannedKey = "planned:"
)

var (
	// planHLDPath is a board path plan_hld reads as an HLD, with its name.
	planHLDPath = regexp.MustCompile(`^hld/([A-Za-z0-9._-]+)\.md$`)
	// planEpicPath is a board path plan_hld and draft_epics read as an epic.
	planEpicPath = regexp.MustCompile(`^epics/[^/]+\.md$`)
	// planBoardFile is a board path pr_hld reads at the PR's head.
	planBoardFile = regexp.MustCompile(`^(epics|stories|hld)/[^/]+\.md$`)
	// planDated is the one planned: line plan_head takes: what /plan-hld writes.
	planDated = regexp.MustCompile(`^planned: [0-9]{4}-[0-9]{2}-[0-9]{2}$`)
)

// PlanHLD is plan_hld: the agreed HLD file on the board (Board/hld/<name>.md) that a board PR plans into
// epics, or "" when the PR is no plan. status holds the PR's files as ci_gate's files-status lists
// them, "<status> <path>" one to an entry, each path under Prefix. They are one hld/<name>.md,
// modified (an added, copied, renamed or removed HLD is no plan), and at least one epics/*.md, every one
// added (a modified, renamed or removed epic is no plan: the plan adds epics carrying hld: <name>). Any
// other file is no plan. The HLD must be a file on the board, agreed, with ## Epics as its last section
// (EpicsLast). It reads no gh: PlanRides then checks the PR's head.
func (b PlanBoard) PlanHLD(status []string) (string, error) {
	name, epics := "", 0
	for _, l := range status {
		// ${l%% *} and ${l#* }: the status before the first space, the path after it, a line with no
		// space whole in both.
		st, p, ok := strings.Cut(l, " ")
		if !ok {
			st, p = l, l
		}
		if p, ok = strings.CutPrefix(p, b.Prefix); !ok {
			return "", nil
		}
		if m := planHLDPath.FindStringSubmatch(p); name == "" && m != nil && st == planModified {
			name = m[1]
		} else if planEpicPath.MatchString(p) && st == planAdded {
			epics++
		} else {
			return "", nil
		}
	}
	f := b.Board + "/" + planHLDDir + name + planMD
	if name == "" || epics == 0 || !b.Files.IsFile(f) {
		return "", nil
	}
	text, err := b.planRead(f)
	if err != nil || b.Look.FrontMatter(text, planStatusKey) != planAgreed {
		return "", err
	}
	if last, err := b.Look.EpicsLast(f); err != nil || !last {
		return "", err
	}
	return f, nil
}

// PlanRides is pr_hld's check of a plan PR's head, for plan, the HLD file PlanHLD gave, and paths, the
// PR's files. It is false when view lacks a board file among paths (an epics/, stories/ or hld/ *.md
// under Prefix): the plan PR deletes its HLD or an epic. Otherwise it is true when the head's copy of
// the HLD only plans it (planHead), and every epic among paths is a draft in view (planDraftEpics),
// unless the HLD grants epics. Without that grant, an epic the plan adds waits on the user's /epic. Its
// error is a read's or Grants': the caller dies on it, as pr_hld exits when hld_grants dies. Its Held
// says why the PR rides no HLD, and is set exactly when it gives false with no error: the head deletes
// a board file, planHead's reason, or an epic that is not a draft without the epics grant. Each names
// the file as the PR's paths do, under Prefix.
func (b PlanBoard) PlanRides(plan string, paths []string, view PlanView) (bool, Held, error) {
	for _, p := range paths {
		if rel, ok := strings.CutPrefix(p, b.Prefix); ok && planBoardFile.MatchString(rel) {
			if _, ok := view.File(rel); !ok {
				return false, heldFor("the PR's head deletes %s, a board file the PR changes", p), nil
			}
		}
	}
	head, _ := view.File(planHLDRel(plan))
	epic := func(slug string) bool {
		_, ok := view.File(planEpicsDir + slug + planMD)
		return ok
	}
	ok, held, err := b.planHead(plan, head, epic)
	if err != nil {
		return false, Held{}, err
	}
	if !ok {
		return false, held, nil
	}
	grants, err := b.Look.Grants(plan)
	if err != nil {
		return false, Held{}, err
	}
	if slices.Contains(grants, planEpicsGrant) {
		return true, Held{}, nil
	}
	if stray, ok := b.planDraftEpics(paths, view); !ok {
		return false, heldFor("epic %s is not a draft at the PR's head, and %s does not grant epics", stray, b.Prefix+planHLDRel(plan)), nil
	}
	return true, Held{}, nil
}

// planHead is plan_head: true when head, the PR head's copy of the board's HLD file hld, only plans it.
// head has one planned: line, exactly `planned: YYYY-MM-DD` (what /plan-hld writes, and planned as
// next reads it). hld is due a plan (HLDDue): no epic on the board names it and its planned: is empty
// there. A planned HLD, or one an epic carries, is never due a plan, so a second plan PR rides no
// grant. head starts with the board's HLDTop, and after it has only blank lines and links to epics
// that epic finds (EpicLinks): the head adds links under the board's last ## Epics and nothing else.
// When it is false with no error, its Held names the first of these the head fails, and the HLD as
// the PR's paths name it. With an error, its Held is the zero Held.
func (b PlanBoard) planHead(hld string, head []byte, epic func(string) bool) (bool, Held, error) {
	name := b.Prefix + planHLDRel(hld)
	if p := plannedLines(head); len(p) != 1 || !planDated.MatchString(p[0]) {
		return false, heldFor("%s at the PR's head has not exactly one planned: YYYY-MM-DD line", name), nil
	}
	due, err := b.Look.HLDDue(hld)
	if err != nil {
		return false, Held{}, err
	}
	if due != planDue {
		return false, heldFor("%s is not due a plan, as it is planned already or an epic names it", name), nil
	}
	text, err := b.planRead(hld)
	if err != nil {
		return false, Held{}, err
	}
	top, lines := b.Look.HLDTop(text), b.Look.HLDLines(head)
	if len(lines) < len(top) || !slices.Equal(top, lines[:len(top)]) {
		return false, heldFor("the PR changes %s above its last ## Epics", name), nil
	}
	if !b.Look.EpicLinks(lines[len(top):], epic) {
		return false, heldFor("the PR adds more than links to its epics under the last ## Epics of %s", name), nil
	}
	return true, Held{}, nil
}

// planDraftEpics is draft_epics: true when each epics/*.md among paths, past Prefix, is a draft in view,
// the PR's head. When one is not, it is false and gives that path as paths has it. A plan PR only adds
// epics (PlanHLD), so none has a board copy to keep.
func (b PlanBoard) planDraftEpics(paths []string, view PlanView) (string, bool) {
	for _, p := range paths {
		rel := strings.TrimPrefix(p, b.Prefix)
		if !planEpicPath.MatchString(rel) {
			continue
		}
		if text, ok := view.File(rel); !ok || b.Look.FrontMatter(text, planStatusKey) != planDraft {
			return p, false
		}
	}
	return "", true
}

// planHLDRel is the board path of the HLD file hld, hld/ and ${hld##*/}, its file name.
func planHLDRel(hld string) string {
	return planHLDDir + hld[strings.LastIndexByte(hld, '/')+1:]
}

// plannedLines is planned_lines: text's front-matter planned: lines, as they are. The front matter is
// the lines after the first line that is exactly ---, wherever it is, and before the next.
func plannedLines(text []byte) []string {
	var out []string
	delims := 0
	for _, l := range planLines(text) {
		if l == planFMDelim {
			delims++
			continue
		}
		if delims == 1 && strings.HasPrefix(l, planPlannedKey) {
			out = append(out, l)
		}
	}
	return out
}

// planLines is text's lines as awk reads them: split at each newline, the last one with or without
// its newline, and none for empty text.
func planLines(text []byte) []string {
	lines := strings.Split(string(text), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// planRead is path's text through Files, with nothing for a path that is gone, as awk and get_fm read
// one. Any other error is the read's.
func (b PlanBoard) planRead(path string) ([]byte, error) {
	text, err := b.Files.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return text, err
}
