package noagent

// lines.go is no_agent_lines from bin/lib/lifecycle.sh, rule for rule, with the two functions only it
// reads through: stories_fm's one pass over the board (linesStoriesFM) and no_review_line
// (linesNoReview). Every other read comes in through Deps, so this file builds without the exit and
// busy readers: the switch wires them. Nothing runs it yet.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// ErrUnchecked is Lines' error when it could not check (the bash's return 2): no herdr list, a list
// whose JSON has no agent list, or a process list that failed. Nothing is printed then.
var ErrUnchecked = errors.New("no-agent lines: could not check")

// The values the lines compare against.
const (
	linesReady      = "ready"
	linesReview     = "review"
	linesMergeAgent = "agent"   // the merge setting under which review agents merge
	linesNone       = "-"       // an epic or repo of none, and an upgrade's scope of every agent
	linesBacklog    = "backlog" // an upgrade's scope for the backlog's agents
	linesReviewName = "review-" // a review agent's name is this and its story's slug
	linesReadme     = "README.md"
	linesItem       = ".md"
	linesFence      = "---"
)

// The paths the lines read under the board and the project.
const (
	linesStories = "/stories"
	linesBriefs  = "/.swarm/briefs/"
	linesReviews = "/.swarm/reviews/"
	linesStepUp  = ".step-up"
	linesHead    = ".head"
)

// The text of the lines and of stories_fm's warning.
const (
	linesUnread   = "swarm: cannot read "
	linesNoOrigin = "<its repo's origin>"
	linesFallback = ", or the fallback reviewer"
)

// The keys no_agent_lines asks stories_fm for, and linesKeys, all of them in its order.
const (
	linesStatus = "status"
	linesKind   = "kind"
	linesHeld   = "held_for"
	linesKept   = "kept"
	linesEpic   = "epic"
	linesRepo   = "repo"
	linesPRs    = "prs"
)

var linesKeys = []string{linesStatus, linesKind, linesHeld, linesKept, linesEpic, linesRepo, linesPRs}

// Deps is what Lines reads beyond the board's files, each named for the bash it stands for.
type Deps struct {
	Store      iface.Store
	Board      string   // BOARD
	StateDir   string   // BOARD_STATE_DIR, the board's state files
	ProjectDir string   // PROJECT_DIR
	UpgradePID string   // UPGRADE_PID: Upgrade is asked only while it is a file
	Merge      string   // the merge setting (CFG_merge)
	AgentKinds []string // AGENT_KINDS: the kinds an agent builds; an empty kind is code
	// StartsPerReview is STARTS_PER_REVIEW, which a no-review: line's note names.
	StartsPerReview int
	// AgentsOK and Agents are the poll's herdr list (LEAD_AGENTS_OK and LEAD_AGENTS): whether herdr
	// answered, and its JSON.
	AgentsOK bool
	Agents   []byte
	// OwnPanes is own_panes: the panes this project opened.
	OwnPanes func() []string
	// Upgrade is upgrade_holder: its line, `<scope> pid <pid>, log <log>`, and false when none runs.
	Upgrade func() (string, bool)
	// Granted is granted_merge: those of slugs whose agreed HLD grants merge.
	Granted func(slugs []string) []string
	// Events, ReviewEvents and RestartTry are no_agent_events, no_review_events and
	// review_restart_try (events.go) over events.tsv. An error reads as no lines, as the bash's
	// awk 2>/dev/null || true reads it.
	Events       func(stories []Story) ([]Agent, error)
	ReviewEvents func(reviewers []Reviewer) ([]Review, error)
	RestartTry   func(slug string) (Try, error)
	// Theirs is no_agent_theirs: a story in review that is the user's to merge.
	Theirs func(slug, status string, prs []string) bool
	// RepoDir is repo_dir: the checkout of a story's repo:, false when it cannot be found.
	RepoDir func(repo string) (string, bool)
	// BuildExists is build_exists: the story's worktree or story/<slug> branch is in src.
	BuildExists func(src, slug string) bool
	// Processes is `ps -A -ww -o pid=,command=`, the list the busy and step-up readers match.
	Processes func() ([]byte, error)
	// StepUpClosed and StepUpRunning are step_up_closed and step_up_running over the story's
	// .step-up marker, the second matching the process list.
	StepUpClosed  func(slug string) bool
	StepUpRunning func(slug string, ps []byte) bool
	// Busy is no_agent_busy: a process answers for the story (a tell pending for slug or name, or a
	// wait-pr or merge on one of urls).
	Busy func(slug, name string, urls []string, ps []byte) bool
	// Exit is no_agent_exit: what the lead does for the story's no-agent: line.
	Exit func(slug string) string
	// Record is `record_event no-agent <slug>`, whose failure the bash ignores.
	Record func(slug string)
	// ReviewPass is review_pass: the story's findings file passes on head.
	ReviewPass func(slug, head string) bool
	// BriefURL is review_brief_url: the PR URL on the first line of the story's review brief, or "".
	BriefURL func(slug string) string
	// ReviewPR is no_review_pr: the PR a review of slug is for when no failed start named one, or "".
	ReviewPR func(slug string, wrote bool, prs []string) string
	// Restart is review_restart: start review-<slug> again on url at try n; false when it started
	// nothing.
	Restart func(slug, url string, n int) bool
	// Origin is `git -C "$(repo_dir <repo>)" remote get-url origin`, false when it fails.
	Origin func(repo string) (string, bool)
}

// Result is what Lines prints: its lines on stdout, and stories_fm's warnings on stderr, which come
// back with ErrUnchecked too.
type Result struct {
	Lines  []string
	Stderr []string
}

// linesStory is one story's stories_fm values: its slug and each key's value, "" for none.
type linesStory struct {
	slug string
	v    map[string]string
}

// linesData is what the later passes read of a story that passed the first: its status, repo and PRs.
type linesData struct {
	status, repo string
	prs          []string
}

// linesBuilt is a story with a build record: its explaining event ("" for none) and agent names.
type linesBuilt struct {
	slug, ev, name, rname string
	prs                   []string
}

// Lines is no_agent_lines [record]: `no-agent: <slug>, exit: <exit>` for each started story no agent
// works on that is not the user's to move, `step-up failed: <slug>, exit: swarm.sh step-up --resume
// <slug>` for a ready story whose step-up left its marker and runs no more, and no_review_line's
// `no-review:` line for a story with a build record whose review agent never started or went.
//
// A story counts when it is ready, or in review and not kept: (under merge = human, only when its HLD
// grants merge); of a kind an agent builds and not held_for:; and, unless its ready story's .step-up
// marker makes it a step-up line, not in the scope of an upgrade running here. It then needs a build
// record (an ok builder start no close ended, or a worktree or branch for a slug with a start line),
// must not be the user's to merge (Theirs), no pane this project opened may list its builder or
// review agent, and no process may answer for it (Busy). It is printed only when an event explains
// the absence; with record set, a story with none gets its no-agent event so the next poll prints it.
// Under merge = human a review story whose build ended (an ok close after its newest start, the
// handover's close) gets the no-review: line alone. A story that got a no-agent: line gets no
// no-review: line in the same poll. It fails with ErrUnchecked as the bash returns 2.
func Lines(d Deps, record bool) (Result, error) {
	var res Result
	if !d.AgentsOK {
		return res, ErrUnchecked
	}
	up := ""
	if d.Store.IsFile(d.UpgradePID) {
		if line, ok := d.Upgrade(); ok {
			up, _, _ = strings.Cut(line, " ")
		}
	}
	rows, warns := linesStoriesFM(d.Store, d.Board, d.StateDir, linesKeys)
	res.Stderr = warns
	granted := linesGranted(d, rows)
	var stories []Story
	var marked []string
	data, revonly := map[string]linesData{}, map[string]bool{}
	for _, r := range rows {
		st, kept := r.v[linesStatus], r.v[linesKept]
		if (st != linesReady && st != linesReview) || (st == linesReview && kept != "") {
			continue
		}
		if !linesAgentKind(d.AgentKinds, r.v[linesKind]) || r.v[linesHeld] != "" {
			continue
		}
		if st == linesReview && d.Merge != linesMergeAgent {
			if !granted[r.slug] {
				continue
			}
			revonly[r.slug] = true
		}
		// A step-up runs only on a ready story, so only a ready one's marker is a failed step-up. It is
		// reported while an upgrade runs too: the upgrade restarts agents, and this story has none.
		if st == linesReady && linesExists(d.Store, d.ProjectDir+linesBriefs+r.slug+linesStepUp) {
			marked = append(marked, r.slug)
			continue
		}
		e := r.v[linesEpic]
		if e == "" {
			e = linesNone
		}
		if up != "" && (up == linesNone || up == e || (up == linesBacklog && e == linesNone)) {
			continue
		}
		stories = append(stories, Story{Slug: r.slug, Name: report.AgentName(r.slug),
			ReviewName: report.AgentName(linesReviewName + r.slug), Epic: e})
		data[r.slug] = linesData{status: st, repo: r.v[linesRepo], prs: frontmatter.PRWords(r.v[linesPRs])}
	}
	if len(stories) == 0 && len(marked) == 0 {
		return res, nil
	}
	built, handed := linesBuilds(d, stories, data, revonly)
	if len(built) == 0 && len(marked) == 0 {
		return res, nil
	}
	var reviews []Review
	if len(built) > 0 {
		revs := make([]Reviewer, 0, len(built))
		for _, b := range built {
			revs = append(revs, Reviewer{Slug: b.slug, ReviewName: b.rname})
		}
		reviews, _ = d.ReviewEvents(revs)
	}
	live, err := linesLive(d.Agents, d.OwnPanes())
	if err != nil {
		return res, ErrUnchecked
	}
	// With no process list a pending tell, wait-pr or merge, or a running step-up, cannot be ruled
	// out, so nothing is printed, as for herdr's list.
	ps, err := d.Processes()
	if err != nil {
		return res, ErrUnchecked
	}
	for _, slug := range marked {
		// A pane listed under the builder's name may be the old builder, never closed, unless the marker
		// says the close was done: then it is the new rung's, kept or left behind.
		if live[report.AgentName(slug)] && !d.StepUpClosed(slug) {
			continue
		}
		if !d.StepUpRunning(slug, ps) {
			res.Lines = append(res.Lines, "step-up failed: "+slug+", exit: swarm.sh step-up --resume "+slug)
		}
	}
	said := map[string]bool{}
	for _, b := range built {
		if handed[b.slug] || live[b.name] || live[b.rname] || d.Busy(b.slug, b.name, b.prs, ps) {
			continue
		}
		if b.ev == "" {
			if record {
				d.Record(b.slug)
			}
			continue
		}
		res.Lines = append(res.Lines, "no-agent: "+b.slug+", exit: "+d.Exit(b.slug))
		said[b.slug] = true
	}
	// The review case, whether the builder is listed or not. One line per story: its no-agent: exit
	// comes first, and the next poll brings no-review: once the builder is back.
	for _, r := range reviews {
		if said[r.Slug] {
			continue
		}
		if l, ok := linesNoReview(d, r, data[r.Slug], live, ps, record); ok {
			res.Lines = append(res.Lines, l)
		}
	}
	return res, nil
}

// linesGranted is the review stories whose HLD grants merge, under merge = human: those that pass the
// cheaper checks (not kept:, not held_for:, a kind an agent builds), asked of Granted at once.
func linesGranted(d Deps, rows []linesStory) map[string]bool {
	granted := map[string]bool{}
	if d.Merge == linesMergeAgent {
		return granted
	}
	var ask []string
	for _, r := range rows {
		if r.v[linesStatus] == linesReview && r.v[linesKept] == "" && r.v[linesHeld] == "" &&
			linesAgentKind(d.AgentKinds, r.v[linesKind]) {
			ask = append(ask, r.slug)
		}
	}
	if len(ask) > 0 {
		for _, s := range d.Granted(ask) {
			granted[s] = true
		}
	}
	return granted
}

// linesBuilds is the stories with a build record, in Events' order, and those whose build the
// handover ended. A story never started has none, and nothing more is read for it; one the user is
// to merge is left out; one whose builder is not running needs its worktree or branch.
func linesBuilds(d Deps, stories []Story, data map[string]linesData, revonly map[string]bool) ([]linesBuilt, map[string]bool) {
	handed := map[string]bool{}
	if len(stories) == 0 {
		return nil, handed
	}
	agents, _ := d.Events(stories)
	var built []linesBuilt
	for _, a := range agents {
		if a.Slug == "" || !a.Started {
			continue
		}
		x := data[a.Slug]
		if d.Theirs(a.Slug, x.status, x.prs) {
			continue
		}
		if !a.Running {
			src, ok := d.RepoDir(x.repo)
			if !ok || !d.BuildExists(src, a.Slug) {
				continue
			}
		}
		built = append(built, linesBuilt{slug: a.Slug, ev: a.Event, name: a.Name, rname: a.ReviewName, prs: x.prs})
		// Its build ended: an ok close of the builder after its newest start, as the handover leaves it.
		if !a.Running && revonly[a.Slug] {
			handed[a.Slug] = true
		}
	}
	return built, handed
}

// linesAgentKind is agent_kind: an empty kind is code, which an agent builds; any other must be one
// of kinds.
func linesAgentKind(kinds []string, kind string) bool {
	return kind == "" || slices.Contains(kinds, kind)
}

// linesNoReview is no_review_line [record]: `no-review: <slug> <pr>, exit: swarm.sh review-agent
// <slug> <pr>, or the fallback reviewer` for a story whose review agent never started or went, or
// false for none. There is none while review-<slug> is listed, while a round is under way by the
// events, for an ok start with no .head file or one whose findings pass on it, or while a process
// answers for the story on its PRs, the PR this line names or its review brief's. A URL a failed
// start names counts only when the story's PRs are none or hold it; with none, ReviewPR finds one. A
// start cut short takes its brief's PR; with record and a PR it is started again at its next try, and
// the line says so. A try cut off mid-start says so and names the lead's check. With no PR known, the
// exit finds it first.
func linesNoReview(d Deps, r Review, x linesData, live map[string]bool, ps []byte, record bool) (string, bool) {
	slug := r.Slug
	// The bash reads `<repo or -> <prs>` back as two words and the rest, so a repo of - is none.
	words := strings.Fields(linesOr(x.repo, linesNone) + " " + strings.Join(x.prs, " "))
	repo, prs := words[0], words[1:]
	if repo == linesNone {
		repo = ""
	}
	rname := report.AgentName(linesReviewName + slug)
	if live[rname] || r.Under {
		return "", false
	}
	if r.OK {
		b, err := d.Store.ReadFile(d.ProjectDir + linesReviews + slug + linesHead)
		if err != nil || len(b) == 0 || d.ReviewPass(slug, strings.TrimRight(string(b), "\n")) {
			return "", false
		}
	}
	url := r.URL
	if url != "" && len(prs) > 0 && !slices.Contains(prs, url) {
		url = ""
	}
	if url == "" {
		url = d.ReviewPR(slug, r.Wrote, prs)
	}
	// A wait-pr or merge on the PR of any earlier start of this review answers for the story too.
	urls := strings.Fields(strings.Join(append(slices.Clone(prs), url, d.BriefURL(slug)), " "))
	if d.Busy(slug, rname, urls, ps) {
		return "", false
	}
	try, err := d.RestartTry(slug)
	if err != nil {
		try = Try{}
	}
	// A start cut short wrote its brief before its first try, so the brief names its PR, whatever prs:
	// holds.
	if try.Kind != "" {
		if b := d.BriefURL(slug); b != "" {
			url = b
		}
	}
	note, check := "", ""
	switch {
	case try.Kind == TryRestart && url != "" && record:
		if d.Restart(slug, url, try.N) {
			note = fmt.Sprintf(" (started %d of %d)", try.N, d.StartsPerReview)
		}
	case try.Kind == TryUnclear:
		note = fmt.Sprintf(" (try %d of %d was cut off mid-start and may have sent the brief)", try.N, d.StartsPerReview)
		check = "check that no pane holds review-" + slug + " (swarm.sh status, then swarm.sh tidy for an empty one), then "
	}
	if url == "" {
		origin, ok := d.Origin(repo)
		if !ok {
			origin = linesNoOrigin
		}
		return "no-review: " + slug + note + ", exit: " + check + "gh pr list -R " + origin + " --head story/" + slug +
			", then swarm.sh review-agent " + slug + " <PR URL>" + linesFallback, true
	}
	return "no-review: " + slug + " " + url + note + ", exit: " + check + "swarm.sh review-agent " + slug + " " + url + linesFallback, true
}

// linesExists is bash's [[ -e <p> ]]: p is there, its symlinks followed.
func linesExists(st iface.Store, p string) bool {
	_, err := st.Stat(p)
	return err == nil
}

// linesOr is v, or alt when v is empty: bash's ${v:-alt}.
func linesOr(v, alt string) string {
	if v == "" {
		return alt
	}
	return v
}

// linesLive is the names of the agents herdr's list shows in one of own's panes, as the bash's json
// reads them: d['result']['agents'], each a dict, its name a.get('name'), read as empty when it is falsy. A list that is not
// that shape is an error, as Python's KeyError or TypeError is, and so is a name in one of own's panes
// that is set, not false and no string, which join refuses. The bash matches the names a line each,
// so a name holding a newline counts as its lines.
func linesLive(list []byte, own []string) (map[string]bool, error) {
	var top, result map[string]json.RawMessage
	var agents []map[string]json.RawMessage
	if err := json.Unmarshal(list, &top); err != nil {
		return nil, err
	}
	if err := linesField(top, "result", &result); err != nil || result == nil {
		return nil, linesShape("result", err)
	}
	if err := linesField(result, "agents", &agents); err != nil || agents == nil {
		return nil, linesShape("agents", err)
	}
	live := map[string]bool{}
	for _, a := range agents {
		if a == nil {
			return nil, linesShape("an agent", nil)
		}
		var pane, name any
		if err := linesField(a, "pane_id", &pane); err != nil && !errors.Is(err, errLinesMissing) {
			return nil, err
		}
		if p, ok := pane.(string); !ok || !slices.Contains(own, p) {
			continue
		}
		if err := linesField(a, "name", &name); err != nil && !errors.Is(err, errLinesMissing) {
			return nil, err
		}
		n, ok := name.(string)
		if !ok && !linesFalsy(name) {
			return nil, linesShape("a name", nil)
		}
		for _, l := range strings.Split(n, "\n") {
			live[l] = true
		}
	}
	return live, nil
}

// errLinesMissing is linesField's error for a key the object does not have.
var errLinesMissing = errors.New("no such key")

// linesField decodes m[key] into v, errLinesMissing when the key is missing.
func linesField[T any](m map[string]json.RawMessage, key string, v *T) error {
	raw, ok := m[key]
	if !ok {
		return errLinesMissing
	}
	return json.Unmarshal(raw, v)
}

// linesShape is the error for a herdr list whose part is missing, null or not what it should be.
func linesShape(part string, err error) error {
	return fmt.Errorf("herdr agent list: %s is not what the list should hold: %w", part, errors.Join(err, ErrUnchecked))
}

// linesFalsy is Python's falsiness for a decoded JSON value: null, false, 0, and an empty list or dict.
func linesFalsy(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case bool:
		return !x
	case float64:
		return x == 0
	case []any:
		return len(x) == 0
	case map[string]any:
		return len(x) == 0
	}
	return false
}

// linesStoriesFM is stories_fm <keys>: one row per story on the board, in the glob's order, its slug
// and each key's value. A value is the state file's (StateDir/stories/<slug>) first `<key>:` line
// unless its `<key>@base:` line is not the front matter's value now, else the front matter's first
// `<key>:` line (between the first two --- lines), each with its leading spaces and one trailing \r
// cut. README.md, a path that is not there and an empty file are left out with nothing said. A story
// file or state file that is there but cannot be read is named in the warnings (stories_fm's stderr,
// and its failure) and its story left out; a folder reads as one gone, as awk's getline reads it.
func linesStoriesFM(st iface.Store, board, stateDir string, keys []string) ([]linesStory, []string) {
	files, _ := st.Glob(board+linesStories, "*"+linesItem)
	var rows []linesStory
	var warns []string
	for _, f := range files {
		name := f[strings.LastIndex(f, "/")+1:]
		if name == linesReadme {
			continue
		}
		slug := strings.TrimSuffix(name, linesItem)
		info, err := st.Stat(f)
		if err != nil {
			continue
		}
		var b []byte
		if !info.IsDir() {
			if b, err = st.ReadFile(f); err != nil {
				if !linesGone(err) {
					warns = append(warns, linesUnread+f)
				}
				continue
			}
		}
		var state []byte
		s := stateDir + linesStories + "/" + slug
		if st.IsFile(s) {
			if state, err = st.ReadFile(s); err != nil && !linesGone(err) {
				warns = append(warns, linesUnread+s)
				continue
			}
		}
		if len(b) == 0 {
			continue
		}
		rows = append(rows, linesStory{slug: slug, v: linesValues(b, state, keys)})
	}
	return rows, warns
}

// linesGone is true for a read error that says the file is not there.
func linesGone(err error) bool {
	return errors.Is(err, fs.ErrNotExist)
}

// linesValues is one story's values: the state file's where its base agrees, else the front matter's.
func linesValues(story, state []byte, keys []string) map[string]string {
	own, fence := map[string]string{}, 0
	for _, l := range linesRecords(story) {
		if l == linesFence {
			fence++
			continue
		}
		if fence == 1 {
			linesTake(own, l, keys, ":")
		}
	}
	st, base := map[string]string{}, map[string]string{}
	for _, l := range linesRecords(state) {
		linesTake(st, l, keys, ":")
		linesTake(base, l, keys, "@base:")
	}
	out := make(map[string]string, len(keys))
	for _, k := range keys {
		v, inSt := st[k]
		b, inBase := base[k]
		if inSt && (!inBase || b == own[k]) {
			out[k] = v
		} else {
			out[k] = own[k]
		}
	}
	return out
}

// linesTake sets m[k] from line l for each key k not yet in m whose `<k><sep>` starts l.
func linesTake(m map[string]string, l string, keys []string, sep string) {
	for _, k := range keys {
		if _, done := m[k]; done {
			continue
		}
		if v, ok := strings.CutPrefix(l, k+sep); ok {
			m[k] = strings.TrimSuffix(strings.TrimLeft(v, " "), "\r")
		}
	}
}

// linesRecords is b's lines as awk reads them: split at each newline, a last line with none kept.
func linesRecords(b []byte) []string {
	if len(b) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}
