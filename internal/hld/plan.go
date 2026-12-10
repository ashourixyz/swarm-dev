// Package hld reads the board's high-level designs as bin/lib/board.sh does.
//
// plan.go holds the planning reads: hld_due, hld_epics, hld_planned, hld_resumable and hld_resuming,
// which say whether an HLD is due for /plan-hld, and epics_last with hld_top, hld_lines and
// epic_links, which say whether its last section is its ## Epics. cmd/swarm/reader_hld.go's _reader
// forms run them for bash's hld_due, hld_epics, epics_last and plannable_epics. Every file is read
// through iface.Store, and every front-matter value through frontmatter.Reader and graph.FMList,
// so a value is the one get_fm and fm_list give.
//
// A read that fails is one bash prints a message for and then reads as no value. Each method here
// gives bash's answer all the same, and the read's error beside it, joined when there are several.
package hld

import (
	"errors"
	"io/fs"
	"path"
	"regexp"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The answers PlanBoard.Due gives, as hld_due prints them.
const (
	DuePlan   = "plan"
	DueFinish = "finish"
)

// The keys and values the planning reads look for.
const (
	planStatusKey  = "status"
	planAgreed     = "agreed"
	planHLDKey     = "hld"
	planPlannedKey = "planned"
	planEpicKey    = "epic"
	planParentKey  = "parent"
)

// The paths the planning reads use, under the board and the project, as bash names them: joined as
// strings, never cleaned, as bash joins them.
const (
	planStoriesDir = "stories"
	planEpicsDir   = "epics"
	planHLDDir     = "hld"
	planItemSuffix = ".md"
	planReadme     = "README.md"
	planItemGlob   = "*" + planItemSuffix
	// planMarker is the file /plan-hld writes in <project>/.swarm/<hld name>/ on a board outside the
	// repo, one epic slug a line (commands/plan-hld.md).
	planMarker = "writing-epics"
	// planSwarmDir is the project's .swarm folder.
	planSwarmDir = ".swarm"
	// planEventsLog is EVENTS_LOG under the project.
	planEventsLog = ".swarm/events.tsv"
)

// The lines hld_lines and hld_top look for.
const (
	planDelimiter   = "---"
	planPlannedLine = "planned:"
	planEpicsHead   = "## Epics"
	// planBlank is bash's [:blank:]: a space and a tab.
	planBlank = " \t"
	// planSpace is bash's [:space:] for ASCII.
	planSpace = " \t\n\v\f\r"
)

// The events log's fields (tab-separated) and the events hld_resumable counts as work started.
const (
	planEventField = 1
	planSlugField  = 2
	planConduct    = "conduct"
	planFinish     = "finish"
)

// planLinkRE is epic_links' regex: a link to an epic, its text and its file's slug in two groups.
var planLinkRE = regexp.MustCompile(`^- \[([A-Za-z0-9._-]+)\]\(\.\./epics/([A-Za-z0-9._-]+)\.md\)$`)

// PlanBoard is the board the planning reads see: Reader's Store, Board and ProjectDir as bash's BOARD
// and PROJECT_DIR, and InRepo for BOARD_IN_REPO = 1 (a board inside the project's repo).
type PlanBoard struct {
	Reader frontmatter.Reader
	InRepo bool
}

// Due is `hld_due <hld file>`: for an agreed HLD (get_fm status: is exactly agreed) that no epic
// names (Epics), DuePlan with no planned: (Planned) and DueFinish with it. Else "": an epic carrying
// its hld: means it was decomposed. One exception, on a board outside the repo (InRepo false), where
// /plan-hld writes epics in place with no PR: an HLD that epics name, with no planned:, whose marker
// says the run wrote them and no work has started on them (Resumable), is DuePlan again.
func (b PlanBoard) Due(file string) (string, error) {
	status, _, err := b.Reader.GetFM(file, planStatusKey)
	if strings.TrimRight(string(status), "\n") != planAgreed {
		return "", err
	}
	name := planName(file)
	epics, eerr := b.Epics(name, true)
	planned, perr := b.Planned(file)
	errs := errors.Join(err, eerr, perr)
	if len(epics) == 0 {
		if planned {
			return DueFinish, errs
		}
		return DuePlan, errs
	}
	if b.InRepo || planned {
		return "", errs
	}
	resumable, rerr := b.Resumable(name)
	if resumable {
		return DuePlan, errors.Join(errs, rerr)
	}
	return "", errors.Join(errs, rerr)
}

// Epics is `hld_epics <hld name> [-1]`: the board's epic files whose hld: (graph.FMList) is name
// exactly, in board order; with first, only the first, for a test of presence. An epic that cannot be
// read has no hld:.
func (b PlanBoard) Epics(name string, first bool) ([]string, error) {
	var out []string
	var errs []error
	for _, f := range b.planItems(planEpicsDir) {
		h, err := graph.FMList(b.Reader, f, planHLDKey)
		errs = append(errs, err)
		if h != name {
			continue
		}
		out = append(out, f)
		if first {
			break
		}
	}
	return out, errors.Join(errs...)
}

// Planned is `hld_planned <hld file>`: true when its planned: (graph.FMList) holds anything but
// whitespace, which /plan-hld's board PR sets. Links under ## Epics decide nothing.
func (b PlanBoard) Planned(file string) (bool, error) {
	v, err := graph.FMList(b.Reader, file, planPlannedKey)
	return strings.Trim(v, planSpace) != "", err
}

// Resumable is `hld_resumable <hld name>`: true when an interrupted /plan-hld wrote the epics naming
// the HLD and a rerun may overwrite them. Its marker (<project>/.swarm/<name>/writing-epics) is a
// file and has a line that is exactly each such epic's slug, and no work has started on them: no
// story names one in epic: and no epic names one in parent:, and the events log has no conduct or
// finish line whose third field is one of them or a slug the marker lists. A log that cannot be read
// has no such line.
func (b PlanBoard) Resumable(name string) (bool, error) {
	st := b.Reader.Store
	marker := b.Reader.ProjectDir + "/" + planSwarmDir + "/" + name + "/" + planMarker
	if !st.IsFile(marker) {
		return false, nil
	}
	data, merr := st.ReadFile(marker)
	markerLines := planSplit(data)
	epics, err := b.Epics(name, false)
	errs := []error{err, merr}
	slugs := " "
	for _, f := range epics {
		s := planName(f)
		if merr != nil || !planHas(markerLines, s) {
			return false, errors.Join(errs...)
		}
		slugs += s + " "
	}
	for _, uses := range [][2]string{{planStoriesDir, planEpicKey}, {planEpicsDir, planParentKey}} {
		for _, f := range b.planItems(uses[0]) {
			e, err := graph.FMList(b.Reader, f, uses[1])
			errs = append(errs, err)
			if e != "" && strings.Contains(slugs, " "+e+" ") {
				return false, errors.Join(errs...)
			}
		}
	}
	started, err := b.planStarted(slugs + strings.ReplaceAll(string(data), "\n", " ") + " ")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		errs = append(errs, err)
	}
	return !started, errors.Join(errs...)
}

// Resuming is `hld_resuming <epic file>`: true, on a board outside the repo, when the epic's hld:
// (graph.SlugList of get_fm) names a file <board>/hld/<hld>.md that a rerun of an interrupted
// /plan-hld will overwrite (Due is DuePlan).
func (b PlanBoard) Resuming(epic string) (bool, error) {
	if b.InRepo {
		return false, nil
	}
	h, err := graph.FMList(b.Reader, epic, planHLDKey)
	if h == "" {
		return false, err
	}
	file := b.Reader.Board + "/" + planHLDDir + "/" + h + planItemSuffix
	if !b.Reader.Store.IsFile(file) {
		return false, err
	}
	due, derr := b.Due(file)
	return due == DuePlan, errors.Join(err, derr)
}

// EpicsLast is `epics_last <hld file>`: true when ## Epics is the HLD's last section: PlanTop has a
// line, and the lines of PlanLines after PlanTop's pass PlanEpicLinks against <board>/epics. A file
// that cannot be read has no lines.
func (b PlanBoard) EpicsLast(file string) (bool, error) {
	data, err := b.Reader.Store.ReadFile(file)
	if err != nil {
		return false, err
	}
	lines, top := planScan(data)
	return top > 0 && PlanEpicLinks(b.Reader.Store, b.Reader.Board+"/"+planEpicsDir, lines[top:]), nil
}

// PlanLines is `hld_lines` over an HLD's bytes: its lines, each without its newline, less the
// front matter's planned: lines. The front matter runs from the first line that is exactly --- to
// the second, wherever they are, as awk reads them; a CR stays in its line.
func PlanLines(data []byte) []string {
	lines, _ := planScan(data)
	return lines
}

// PlanTop is `hld_top` over an HLD's bytes: PlanLines up to and including the last line past the
// front matter that is exactly ## Epics, the template's last section. Nothing without one, and
// nothing for a file with no front matter.
func PlanTop(data []byte) []string {
	lines, top := planScan(data)
	return lines[:top]
}

// PlanEpicLinks is `epic_links <epics dir>` over lines: true when each line is blank (spaces and
// tabs only) or exactly `- [<slug>](../epics/<slug>.md)`, the same slug both times and <slug>.md a
// regular file in dir (a symlink followed). EpicsLast passes the board's epics folder.
func PlanEpicLinks(st iface.Store, dir string, lines []string) bool {
	for _, l := range lines {
		if strings.Trim(l, planBlank) == "" {
			continue
		}
		m := planLinkRE.FindStringSubmatch(l)
		if m == nil || m[1] != m[2] || !st.IsFile(dir+"/"+m[2]+planItemSuffix) {
			return false
		}
	}
	return true
}

// planScan is hld_lines' and hld_top's awk over data: the lines less the front matter's planned:
// lines, and how many of them hld_top keeps (0 for none).
func planScan(data []byte) (lines []string, top int) {
	n := 0
	for _, l := range planSplit(data) {
		if l == planDelimiter && n < 2 {
			n++
		}
		if n == 1 && strings.HasPrefix(l, planPlannedLine) {
			continue
		}
		lines = append(lines, l)
		if n == 2 && l == planEpicsHead {
			top = len(lines)
		}
	}
	return lines, top
}

// planStarted says whether the events log has a conduct or finish line whose third field, set off by
// spaces, is in s, as hld_resumable's awk reads it. The error is the log's read error.
func (b PlanBoard) planStarted(s string) (bool, error) {
	data, err := b.Reader.Store.ReadFile(b.Reader.ProjectDir + "/" + planEventsLog)
	if err != nil {
		return false, err
	}
	for _, l := range planSplit(data) {
		f := strings.Split(l, "\t")
		if len(f) <= planEventField {
			continue
		}
		slug := ""
		if len(f) > planSlugField {
			slug = f[planSlugField]
		}
		if (f[planEventField] == planConduct || f[planEventField] == planFinish) && strings.Contains(s, " "+slug+" ") {
			return true, nil
		}
	}
	return false, nil
}

// planItems is `board <dir>`: the .md files in <board>/<dir>/ that are there (a symlink followed),
// never the README, in byte order (bash's glob in the C locale). A dot name is no item, as bash's
// glob reads it. Order decides only which epic Epics finds first, never an answer.
func (b PlanBoard) planItems(dir string) []string {
	paths, err := b.Reader.Store.Glob(b.Reader.Board+"/"+dir, planItemGlob)
	if err != nil {
		return nil
	}
	var out []string
	for _, p := range paths {
		if path.Base(p) == planReadme {
			continue
		}
		if _, err := b.Reader.Store.Stat(p); err == nil {
			out = append(out, p)
		}
	}
	return out
}

// planName is `basename <file> .md`: the file's last part, less a .md that is not the whole of it.
func planName(file string) string {
	base := path.Base(file)
	if base == planItemSuffix {
		return base
	}
	return strings.TrimSuffix(base, planItemSuffix)
}

// planSplit is data's lines as awk and grep read them: split at each newline, with no empty line
// after a last newline.
func planSplit(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

// planHas says whether a line of lines is exactly s, as grep -qxF does.
func planHas(lines []string, s string) bool {
	for _, l := range lines {
		if l == s {
			return true
		}
	}
	return false
}
