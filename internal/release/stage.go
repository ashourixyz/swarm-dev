package release

import (
	"path/filepath"
	"strconv"
	"strings"
)

// StageFixes is the patch gate's answer that ReleaseStage asks for on its patch branch alone, so a
// caller pays gh only there: release_fixes <tag> <base>. changes are its lines, one per change since
// the tag that no fix made, none when every change is a fix. err is a read that failed, and its text
// is the why release_fixes' last line names after "failed: ".
type StageFixes func() (changes []string, err error)

const (
	// stageChainDepth is how far stagedChain climbs an epic's parent: chain, so a cycle ends.
	stageChainDepth = 8
	// stageItemSuffix is an item file's suffix.
	stageItemSuffix = ".md"
	// stageReadme is the board folder's README, never an item.
	stageReadme = "README.md"
	// stageRowSep joins the slug, the stage: and the parent: of one epic row, as bash's printf joins
	// them for its IFS='|' read.
	stageRowSep = "|"
	// stageBlanks are what bash's default IFS and awk's default FS split words at.
	stageBlanks = " \t\n"
	// stageDone is the status a merged story keeps on the board.
	stageDone = "done"
	// stageHeld is the first line when the stage is held.
	stageHeld = "held"
	// stageUnread is the release-held: line when a slug could not be read.
	stageUnread = "release-held: an epic's parent: or a merged story's epic: could not be read, so no release is named"
)

// stageMap is release_stage's working state: the lines bash keeps in its here, map and badl strings,
// kept as bash's text so each read of them splits as bash's does.
type stageMap struct {
	here   []string // "<epic> <stage>": the board's epics and the base's copies
	rows   []string // "<epic> <stage> <parent>": those, then the epics deleted since the tag
	badl   []string // "<epic>\t<raw stage: value>": the malformed ones, here and on the base
	unread bool     // a parent: or an epic: that FirstSlug could not read
}

// ReleaseStage is release_stage <tag> <base> (bin/lib/board.sh): which release the commits since tag
// (v<x.y.z>) on origin/<base> make, given the epics' stage: v<x.y.z>. Every walk since the tag starts at
// tag.Commit, origin's commit for it as ReleaseDue read it, never a local tag ref. It gives no lines
// when the board is outside the repo, the tag is not x.y.z, or no epic carries a stage. Else its first line is one of
//
//	release <S>      no epic file of S, the lowest stage above the tag, is left on the board or the base
//	patch <x.y.z+1>  S is held and above that patch, no staged work merged since the tag, and fixes
//	                 found every change a fix
//	held             S is held and staged work merged, or a change is no fix, or fixes failed, or a
//	                 parent: or a merged story's epic: could not be read
//
// and, unless it is release, the release-held: line next prints after it.
//
// The epics read are, in order: the board's (Reads.Files and Reads.FM, so a report's snapshot
// answers), the copies origin/<base> has of the epics this checkout deleted or changed, and the epic
// files deleted on origin/<base> since the tag, each read at its deleting commit's parent. Staged
// work is a story deleted since the tag whose epic: chain carries a stage above the tag or a
// malformed one, or a story the board keeps at status: done under such a chain that was not done at
// the tag. fixes is called only on the patch branch.
//
// fixes' gh calls (release_fixes' origin read, then the gate's gh pr list) end at the report's
// deadline under a report. Outside one, with Deps.NonFixEnd set as next's release arm sets it, they
// share one wait of NonFixWait seconds (30 by default), taken at the first, so `swarm.sh _step` ends
// inside the lead's Stop hook's 45 s.
//
// Each git call runs through Deps.Git; one cut at gitBound reads as that call failing, which the bash
// skips as it skips a failed one. err is a board read that failed (Reads.Files or Reads.FM), which
// bash read as no value: there is then no answer, and the caller must not read it as "no stage".
func (d Deps) ReleaseStage(tag OriginTag, base string, fixes StageFixes) (lines []string, err error) {
	if !d.StageReads(tag.Name) {
		return nil, nil
	}
	xyz := strings.TrimPrefix(tag.Name, stagePrefix)
	var m stageMap
	rows, err := d.stageBoardRows()
	if err != nil {
		return nil, err
	}
	rows = append(rows, d.stageBaseRows(base)...)
	m.addRows(d.Reads, rows)
	bad := m.badText()
	stories := d.stageDeleted(tag.Commit, base, &m)
	if m.unread {
		return []string{stageHeld, stageUnread}, nil
	}
	s := m.lowestStage(xyz)
	if s == "" && bad == "" {
		return nil, nil
	}
	open := m.openEpics(s)
	if open == "" {
		return []string{"release " + s}, nil
	}
	work := false
	for _, e := range stories {
		if m.stagedChain(e, xyz) {
			work = true
			break
		}
	}
	if !work {
		if work, err = d.stageKeptDone(tag.Commit, xyz, &m); err != nil {
			return nil, err
		}
	}
	held := "release-held: v" + s
	if s == "" {
		held = "release-held: no valid stage"
	}
	patch := stagePatch(xyz)
	// The patch only below S: with S one patch above the tag, it would be the stage's own version.
	if s != "" && !VersionGT(s, patch) {
		work = true
	}
	first, nopatch := stageHeld, ""
	if !work {
		changes, ferr := fixes()
		text := strings.Join(changes, "\n")
		switch {
		case ferr != nil:
			nopatch = "; no patch: non_fix_change cannot tell the fixes (" + ferr.Error() + ")"
		case text == "":
			first = "patch " + patch
		default:
			line, _, _ := strings.Cut(text, "\n")
			nopatch = "; no patch: " + line
		}
	}
	return []string{first, held + ", open epics:" + open + ", patches only" + bad + nopatch}, nil
}

// StageReads is whether ReleaseStage reads anything for the tag name: only on a board inside the repo,
// and only for a tag that is v<x.y.z>. A caller that must find the tag's commit first finds it only
// then.
func (d Deps) StageReads(name string) bool {
	_, ok := TagVersion(stagePrefix + strings.TrimPrefix(name, stagePrefix))
	return d.BoardInRepo && ok
}

// stageBoardRows is one "<slug>|<stage:>|<parent:>" line for each of the board's epics, in board
// order, as bash's printf writes them.
func (d Deps) stageBoardRows() ([]string, error) {
	files, err := d.Reads.Files("epics")
	if err != nil {
		return nil, err
	}
	var rows []string
	for _, f := range files {
		v, err := d.Reads.FM(f, "stage")
		if err != nil {
			return nil, err
		}
		p, err := d.Reads.FM(f, "parent")
		if err != nil {
			return nil, err
		}
		rows = append(rows, stageBasename(f)+stageRowSep+v+stageRowSep+p)
	}
	return rows, nil
}

// stageBaseRows is one row, as stageBoardRows writes it, for each epic origin/<base> has that this
// checkout deleted or changed, in an edit not pushed yet or not committed: the base still ships its
// copy, so that copy holds its stage too. A copy git cannot show is left out.
func (d Deps) stageBaseRows(base string) []string {
	epics := d.BoardRel + "epics/"
	r, ok := d.Git("diff", "--name-only", "--diff-filter=DM", "origin/"+base, "--", epics)
	if !ok {
		return nil
	}
	var rows []string
	for _, p := range stageRecords(r.Stdout, "\n") {
		e := strings.TrimPrefix(p, epics)
		if !stageItemName(e) {
			continue
		}
		txt, ok := d.stageShow("origin/" + base + ":" + p)
		if !ok {
			continue
		}
		rows = append(rows, strings.TrimSuffix(e, stageItemSuffix)+stageRowSep+
			d.Reads.FMText(txt, "stage")+stageRowSep+d.Reads.FMText(txt, "parent"))
	}
	return rows
}

// addRows reads each row as bash's `IFS='|' read -r e v p` does and adds its here, map and badl
// lines. A newline in a value makes two rows of it, as it does in bash.
func (m *stageMap) addRows(reads Reads, rows []string) {
	var text strings.Builder
	for _, r := range rows {
		text.WriteString(r + "\n")
	}
	for _, line := range stageRecords(text.String(), "\n") {
		e, v, p := stagePipeRead(line)
		stage := StageOf(v)
		m.here = append(m.here, e+" "+stage)
		if stage == StageBad {
			m.badl = append(m.badl, e+"\t"+v)
		}
		q, err := reads.FirstSlug(p)
		if err != nil {
			m.unread = true
		}
		m.rows = append(m.rows, e+" "+stage+" "+q)
	}
}

// badText is each malformed epic named once, in the order read: an epic read here and on the base is
// one epic, named with the first value read.
func (m *stageMap) badText() string {
	var b strings.Builder
	seen := map[string]bool{}
	for _, line := range m.badl {
		f := strings.Split(line, "\t")
		if f[0] == "" || seen[f[0]] {
			continue
		}
		seen[f[0]] = true
		b.WriteString(" (" + f[0] + "'s stage: '" + f[1] + "' is not v<x.y.z>)")
	}
	return b.String()
}

// stageDeleted reads the epic and story files deleted on origin/<base> since the tag's commit from, each
// at its deleting commit's parent, in one git log: each epic's row goes into m (its malformed stage
// read as none), and each story's first epic: slug is returned, oldest last as git lists them.
func (d Deps) stageDeleted(from, base string, m *stageMap) []string {
	r, ok := d.Git("log", "-z", "--first-parent", "--diff-merges=first-parent", "--no-renames", "--diff-filter=D",
		"--name-only", "--format=%H", from+"..origin/"+base, "--", d.BoardRel+"epics/", d.BoardRel+"stories/")
	if !ok {
		return nil
	}
	var stories []string
	commit := ""
	for _, p := range stageRecords(r.Stdout, "\x00") {
		p = strings.TrimPrefix(p, "\n")
		if stageIsSHA(p) {
			commit = p
			continue
		}
		e := strings.TrimPrefix(p, d.BoardRel)
		kind, rest, found := strings.Cut(e, "/")
		if found {
			e = rest
		}
		if !stageItemName(e) {
			continue
		}
		txt, ok := d.stageShow(commit + "^:" + p)
		if !ok {
			continue
		}
		if kind == "epics" {
			v := StageOf(d.Reads.FMText(txt, "stage"))
			if v == StageBad {
				v = StageNone // a deleted epic's malformed stage is ignored
			}
			q, err := d.Reads.FirstSlug(d.Reads.FMText(txt, "parent"))
			m.unread = m.unread || err != nil
			m.rows = append(m.rows, strings.TrimSuffix(e, stageItemSuffix)+" "+v+" "+q)
			continue
		}
		q, err := d.Reads.FirstSlug(d.Reads.FMText(txt, "epic"))
		m.unread = m.unread || err != nil
		stories = append(stories, q)
	}
	return stories
}

// lowestStage is S: the lowest stage above xyz among m's rows, or "" for none.
func (m *stageMap) lowestStage(xyz string) string {
	s := ""
	for _, line := range m.rows {
		w := stageWords(line)
		if len(w) < 2 || w[1][0] < '0' || w[1][0] > '9' || !VersionGT(w[1], xyz) {
			continue
		}
		if s == "" || VersionGT(s, w[1]) {
			s = w[1]
		}
	}
	return s
}

// openEpics is " <slug>" for each epic on the board or the base that holds S (s, when there is one)
// or is malformed, once each, whichever copy says so.
func (m *stageMap) openEpics(s string) string {
	var b strings.Builder
	seen := map[string]bool{}
	for _, line := range m.here {
		w := stageWords(line)
		if len(w) < 2 || seen[w[0]] || w[1] != StageBad && (s == "" || w[1] != s) {
			continue
		}
		seen[w[0]] = true
		b.WriteString(" " + w[0])
	}
	return b.String()
}

// stageKeptDone is true when a story the board keeps at status: done is staged work merged since the
// tag: its epic: chain carries a stage (stagedChain) and the story was not done at from, the tag's
// commit. An epic:
// that FirstSlug cannot read may name a staged epic, so it counts too.
func (d Deps) stageKeptDone(from, xyz string, m *stageMap) (bool, error) {
	files, err := d.Reads.Files("stories")
	if err != nil {
		return false, err
	}
	for _, f := range files {
		status, err := d.Reads.FM(f, "status")
		if err != nil {
			return false, err
		}
		if status != stageDone {
			continue
		}
		epic, err := d.Reads.FM(f, "epic")
		if err != nil {
			return false, err
		}
		q, err := d.Reads.FirstSlug(epic)
		if err != nil {
			return true, nil
		}
		if !m.stagedChain(q, xyz) {
			continue
		}
		at := ""
		if r, ok := d.Git("show", from+":"+d.BoardRel+"stories/"+filepath.Base(f)); ok && r.Code == 0 {
			at = r.Stdout
		}
		if d.Reads.FMText(at, "status") != stageDone {
			return true, nil
		}
	}
	return false, nil
}

// stagedChain is what the bash staged_chain <epic> <tag> <map> gave: true when e, or an epic up its
// parent: chain in m's rows (stageChainDepth deep at most, so a cycle ends), carries a stage above
// xyz, or a malformed one. Each step reads the first row whose slug is e.
func (m *stageMap) stagedChain(e, xyz string) bool {
	for range stageChainDepth {
		if e == "" || e == StageNone {
			return false
		}
		row := ""
		for _, line := range m.rows {
			if w := stageWords(line); len(w) > 0 && w[0] == e {
				row = line
				break
			}
		}
		_, v, p := stageRead3(row)
		if v == StageBad || v != "" && v[0] >= '0' && v[0] <= '9' && VersionGT(v, xyz) {
			return true
		}
		e = p
	}
	return false
}

// stagePatch is the patch above x.y.z: its last field plus one, wrapping as bash's arithmetic does.
func stagePatch(xyz string) string {
	i := strings.LastIndex(xyz, versionSep)
	n, _ := VersionField(xyz[i+1:])
	return xyz[:i+1] + strconv.FormatInt(n+1, 10)
}

// stageShow is `git show <spec>` as a command substitution reads it: its output with the trailing
// newlines off, and ok only when git answered and exited 0.
func (d Deps) stageShow(spec string) (string, bool) {
	r, ok := d.Git("show", spec)
	if !ok || r.Code != 0 {
		return "", false
	}
	return strings.TrimRight(r.Stdout, "\n"), true
}

// stageRecords is what `while IFS= read -r -d <sep> x` reads from s: each record before a sep, and
// no record for the text after the last one.
func stageRecords(s, sep string) []string {
	f := strings.Split(s, sep)
	return f[:len(f)-1]
}

// stageItemName is true for an item file's name: x.md, with no folder, and not the README.
func stageItemName(e string) bool {
	return strings.HasSuffix(e, stageItemSuffix) && !strings.Contains(e, "/") && e != stageReadme
}

// stageBasename is `basename <f> .md`: f's last element with .md off, unless .md is all of it.
func stageBasename(f string) string {
	b := filepath.Base(f)
	if b == stageItemSuffix {
		return b
	}
	return strings.TrimSuffix(b, stageItemSuffix)
}

// stageIsSHA is bash's [[ <p> =~ ^[0-9a-f]{40,}$ ]]: a commit git log names.
func stageIsSHA(p string) bool {
	const shaMin = 40
	if len(p) < shaMin {
		return false
	}
	for i := range len(p) {
		if c := p[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// stagePipeRead is `IFS='|' read -r e v p <<< "$line"`: e and v cut at each |, and p the rest, with a
// lone trailing | off it as bash's read takes it off.
func stagePipeRead(line string) (e, v, p string) {
	e, rest, _ := strings.Cut(line, stageRowSep)
	v, p, _ = strings.Cut(rest, stageRowSep)
	if strings.Count(p, stageRowSep) == 1 && strings.HasSuffix(p, stageRowSep) {
		p = strings.TrimSuffix(p, stageRowSep)
	}
	return e, v, p
}

// stageWords is s split at blanks, as awk's default FS and bash's default IFS split it.
func stageWords(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(stageBlanks, r) })
}

// stageRead3 is `read -r a b c <<< "$s"` with bash's default IFS: the first two words, and the rest
// with its leading and trailing blanks off.
func stageRead3(s string) (a, b, c string) {
	s = strings.Trim(s, stageBlanks)
	a, s = stageCutWord(s)
	b, s = stageCutWord(s)
	return a, b, strings.Trim(s, stageBlanks)
}

// stageCutWord is s's first word and what follows it, its leading blanks off.
func stageCutWord(s string) (word, rest string) {
	if i := strings.IndexAny(s, stageBlanks); i >= 0 {
		return s[:i], strings.TrimLeft(s[i:], stageBlanks)
	}
	return s, ""
}
