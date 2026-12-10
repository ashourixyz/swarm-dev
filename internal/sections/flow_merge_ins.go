package sections

import (
	"errors"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/redscaresu/swarm-dev/internal/ghcache"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/mergeins"
	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// flowMergeInsName is the merge_ins section's name: its marker is bin/sections/flow/merge_ins.
const flowMergeInsName = "merge_ins"

func init() {
	Register(FlowRunner, flowMergeInsName, Section{Run: flowMergeIns})
}

// The context values the section reads, and the words it prints of its own.
const (
	flowMergeInsNoSince   = "0000-00-00"      // since when flow has no --since
	flowMergeInsDays      = 30                // with no --since or --epic, the window is this many days up to its end
	flowMergeInsEnvRepos  = "SWARM_REPO_DIRS" // <slug>\t<its repo's folder, or !<why>>, a line each
	flowMergeInsMerged    = "MERGED"          // a row's pr_state once its PR merged
	flowMergeInsBad       = "!"               // how a repo folder SWARM_REPO_DIRS could not resolve starts
	flowMergeInsHeader    = "cause\tmerge_ins\tprs\treference_docs"
	flowMergeInsFiles     = "file\tconflicts"
	flowMergeInsNoneHit   = "none conflicted" // merge-ins were read and none conflicted
	flowMergeInsNoneRead  = "none read"       // no merge-in was read
	flowMergeInsTopFiles  = 3                 // how many of the files conflicts hit most it prints
	flowMergeInsLeftOut   = "merge ins: left out "
	flowMergeInsNotGitHub = "not a github.com PR"
	flowMergeInsShaMax    = 40 // how many characters of a sha that is not one a why quotes
	flowMergeInsNoRow     = "-"
)

// flowMergeInsCauses are the causes in the order their rows print, as flow_merge_ins.py's CAUSES.
var flowMergeInsCauses = []string{mergeins.Conflict, mergeins.Behind, mergeins.Neither, mergeins.Unread}

// flowMergeInsSha is a sha git may be given: a fork's PR is not ours to pass to git as an option.
var flowMergeInsSha = regexp.MustCompile(`^[0-9a-f]{40}$`)

// flowMergeInsReference is a reference doc, matched whole: docs/reference.md and
// docs/reference-<part>.md, swarm-dev's own doc layout.
var flowMergeInsReference = regexp.MustCompile(`^docs/reference(-[^/]*)?\.md$`)

// flowMergeInsTally is what the section counts: merge-ins and PRs by cause, the conflict merge-ins on
// a reference doc, the files conflicts hit and the notes, in the order flow_merge_ins.py appends them.
type flowMergeInsTally struct {
	counts    map[string]int
	prs       map[string]map[string]bool
	reference int
	files     map[string]int
	notes     []string
}

// flowMergeIns is flow's merge_ins section, which flow_merge_ins.py was: why the merged PRs whose
// main_merges is above 0 merged their base in. It prints:
//   - with no --since or --epic, the window's line: the flowMergeInsDays days up to --until or today
//     (clock.Today), as each PR costs 2 gh calls;
//   - the TSV of each cause's merge-ins and PRs, with reference_docs on the conflict row;
//   - after a blank line, the three files conflicts hit most, or none conflicted, or none read;
//   - the notes: each fetch of a PR's head, and each merge-in left out, with why.
//
// The PRs are the rows dated in the window (and --epic's), the last one per pr_key, that merged with
// main_merges above 0. Each PR's repo is its slug's folder in SWARM_REPO_DIRS, else the project. gh's
// PR and its commits come through ghcache's Pull and Commits over one report.GH, which shares the
// hourly limit through flow's gh state file; internal/mergeins reads each merge-in with git. It takes
// no lock. Where flow_merge_ins.py raises, the section fails through in.Fail with the message str(e)
// gives, after the window's line; the wrong number of arguments exits 2.
func flowMergeIns(in Input) int {
	f, err := ReadFlow(in.Args, in.Getenv)
	if err != nil {
		_, _ = io.WriteString(in.Stderr, flowMergeInsName+": "+err.Error()+"\n")
		return 2
	}
	since, until, epic := flowLeadQueueArg(f, "since"), flowLeadQueueArg(f, "until"), flowLeadQueueArg(f, "epic")
	end, err := flowCIHealthEnd(until)
	if err != nil {
		return in.Fail(err.Error())
	}
	if since == flowMergeInsNoSince && epic == "" {
		start := end.AddDate(0, 0, -flowMergeInsDays)
		if start.Year() < 1 {
			return in.Fail(flowCIHealthDateRange)
		}
		since = start.Format(time.DateOnly)
		if !flowCIHealthPrint(in.Stdout, "PRs from the last "+strconv.Itoa(flowMergeInsDays)+" days, "+since+" on; --since sets the start") {
			return 1
		}
	}
	prs, err := flowMergeInsPRs(f.Rows, since, until, epic)
	if err != nil {
		return in.Fail(err.Error())
	}
	t, err := flowMergeInsRead(in, prs, flowMergeInsDirname(flowMergeInsDirname(flowLeadQueueArg(f, "events"))))
	if err != nil {
		return in.Fail(err.Error())
	}
	if !flowCIHealthPrint(in.Stdout, t.lines()...) {
		return 1
	}
	return 0
}

// flowMergeInsPR is one PR the section reads: its key, its row's columns and main_merges as a number.
type flowMergeInsPR struct {
	key  string
	row  []Field
	want int
}

// flowMergeInsPRs is the PRs the section reads, by key in Python's sorted order: of the rows with a
// PR dated since to until (and of --epic), the last per pr_key, kept in the order its key first came;
// of those, the ones merged (pr_state MERGED, or a merged_at) whose main_merges str.isdigit takes and
// int() reads above 0. A column a read needs that a row lacks fails as Python's KeyError, and a
// main_merges int() refuses as its ValueError, at the first row Python reads it on.
func flowMergeInsPRs(rows [][]Field, since, until, epic string) ([]flowMergeInsPR, error) {
	var order []string
	last := map[string][]Field{}
	for _, r := range rows {
		keep, err := flowMergeInsWindowed(r, since, until, epic)
		if err != nil {
			return nil, err
		}
		if !keep {
			continue
		}
		pr, _ := flowMergeInsCol(r, "pr") // flowMergeInsWindowed read it
		key := report.PRKey(pr)
		if _, seen := last[key]; !seen {
			order = append(order, key)
		}
		last[key] = r
	}
	var prs []flowMergeInsPR
	for _, key := range order {
		pr, ok, err := flowMergeInsMergedPR(key, last[key])
		if err != nil {
			return nil, err
		}
		if ok {
			prs = append(prs, pr)
		}
	}
	sort.Slice(prs, func(i, j int) bool { return prs[i].key < prs[j].key })
	return prs, nil
}

// flowMergeInsWindowed reports whether row has a PR, is dated since to until and, with an epic, is
// of it, reading its columns in Python's order: pr, then date, then epic.
func flowMergeInsWindowed(row []Field, since, until, epic string) (bool, error) {
	pr, err := flowMergeInsCol(row, "pr")
	if err != nil || pr == "" {
		return false, err
	}
	date, err := flowMergeInsCol(row, "date")
	if err != nil || since > date || date > until || epic == "" {
		return err == nil && since <= date && date <= until, err
	}
	e, err := flowMergeInsCol(row, "epic")
	return e == epic, err
}

// flowMergeInsMergedPR is row's PR when it merged with main_merges above 0, and false otherwise.
func flowMergeInsMergedPR(key string, row []Field) (flowMergeInsPR, bool, error) {
	state, err := flowMergeInsCol(row, "pr_state")
	if err != nil {
		return flowMergeInsPR{}, false, err
	}
	if state != flowMergeInsMerged {
		at, err := flowMergeInsCol(row, "merged_at")
		if err != nil || at == "" {
			return flowMergeInsPR{}, false, err
		}
	}
	merges, err := flowMergeInsCol(row, "main_merges")
	if err != nil || !flowTestRunsIsDigit(merges) {
		return flowMergeInsPR{}, false, err
	}
	want, msg := flowTestRunsInt(merges)
	if msg != "" {
		return flowMergeInsPR{}, false, errors.New(msg)
	}
	return flowMergeInsPR{key: key, row: row, want: want}, want > 0, nil
}

// flowMergeInsRead reads each PR's merge-ins and tallies them. project is the folder a PR whose
// slug SWARM_REPO_DIRS does not name is read in.
func flowMergeInsRead(in Input, prs []flowMergeInsPR, project string) (*flowMergeInsTally, error) {
	t := &flowMergeInsTally{counts: map[string]int{}, prs: map[string]map[string]bool{}, files: map[string]int{}}
	repos := flowMergeInsRepos(in.Getenv(flowMergeInsEnvRepos))
	gh := &report.GH{Host: in.Host, Store: in.Store, State: in.Getenv(envGHState)}
	cache := ghcache.Cache{Store: in.Store}
	git := mergeins.NewGit(in.Repo)
	for _, p := range prs {
		url, _ := flowMergeInsCol(p.row, "pr") // flowMergeInsPRs read it
		slug, err := flowMergeInsCol(p.row, "slug")
		if err != nil {
			return nil, err
		}
		root := repos[slug]
		if root == "" {
			root = project
		}
		n := p.key[strings.LastIndex(p.key, "#")+1:]
		if bad, ok := strings.CutPrefix(root, flowMergeInsBad); ok {
			t.add(p.key, url, mergeins.Unread, p.want, nil, "its story's repo: "+bad)
			continue
		}
		m := report.Github.FindStringSubmatch(url)
		if m == nil {
			t.add(p.key, url, mergeins.Unread, p.want, nil, flowMergeInsNotGitHub)
			continue
		}
		oids, why, err := flowMergeInsOids(gh, cache, m[1], n)
		if err != nil {
			return nil, err
		}
		if oids == nil {
			t.add(p.key, url, mergeins.Unread, p.want, nil, why)
			continue
		}
		if len(oids) < p.want {
			t.add(p.key, url, mergeins.Unread, p.want-len(oids), nil,
				"gh lists "+strconv.Itoa(len(oids))+" of the "+strconv.Itoa(p.want)+" merge-ins outcomes counted")
		}
		if err := t.causes(git, flowMergeInsOne{key: p.key, url: url, root: root, repo: m[1], n: n}, oids); err != nil {
			return nil, err
		}
	}
	return t, nil
}

// flowMergeInsOne is one PR whose merge-ins git reads: its key, URL, story's repo folder, owner/repo
// as its URL names it, and number.
type flowMergeInsOne struct {
	key, url, root, repo, n string
}

// causes tallies each of one PR's merge-ins: a sha that is not one is unread, and a sha its repo
// lacks (once Missing fetched the PR's head, where origin is the PR's repo) is unread too; git reads
// the cause of the rest. Each fetch's note goes in where Missing made it.
func (t *flowMergeInsTally) causes(git *mergeins.Git, p flowMergeInsOne, oids []any) error {
	pr, err := git.PR(p.root, p.repo, p.n)
	if err != nil {
		return err
	}
	for _, oid := range oids {
		sha, ok := oid.(string)
		if !ok || !flowMergeInsSha.MatchString(sha) {
			t.add(p.key, p.url, mergeins.Unread, 1, nil, "gh gives "+pyfmt.Repr(flowMergeInsCut(flowMergeInsStr(oid)))+" as a merge-in's sha")
			continue
		}
		gone, err := git.Missing(pr, sha)
		t.notes, git.Notes = append(t.notes, git.Notes...), nil
		if err != nil {
			return err
		}
		c := mergeins.GitCause{Cause: mergeins.Unread, Why: gone}
		if gone == "" {
			if c, err = git.Cause(p.root, sha); err != nil {
				return err
			}
		}
		t.add(p.key, p.url, c.Cause, 1, c.Files, c.Why)
	}
	return nil
}

// add counts n merge-ins of PR key under cause c, with the files a conflict hit and why they are
// left out, as flow_merge_ins.py's tally: a conflict on a reference doc counts once under reference,
// and the files and the why lose their control characters.
func (t *flowMergeInsTally) add(key, url, c string, n int, conflicted []string, why string) {
	t.counts[c] += n
	if c == mergeins.Conflict {
		for _, f := range conflicted {
			if flowMergeInsReference.MatchString(f) {
				t.reference++ // only Cause gives a conflict, one merge-in a call
				break
			}
		}
	}
	if t.prs[c] == nil {
		t.prs[c] = map[string]bool{}
	}
	t.prs[c][key] = true
	for _, f := range conflicted {
		t.files[report.Control.ReplaceAllString(f, "")]++ // a fork names its files
	}
	if why != "" {
		t.notes = append(t.notes, flowMergeInsLeftOut+url+": "+report.Control.ReplaceAllString(why, ""))
	}
}

// lines is what the section prints after the window's line: the cause rows, a blank line, the files
// conflicts hit most (by count, then name) or why there are none, then the notes.
func (t *flowMergeInsTally) lines() []string {
	out := []string{flowMergeInsHeader}
	for _, c := range flowMergeInsCauses {
		ref := flowMergeInsNoRow
		if c == mergeins.Conflict {
			ref = strconv.Itoa(t.reference)
		}
		out = append(out, c+"\t"+strconv.Itoa(t.counts[c])+"\t"+strconv.Itoa(len(t.prs[c]))+"\t"+ref)
	}
	switch {
	case len(t.files) > 0:
		out = append(out, "", flowMergeInsFiles)
	case t.counts[mergeins.Conflict]+t.counts[mergeins.Behind]+t.counts[mergeins.Neither] > 0:
		out = append(out, "", flowMergeInsNoneHit)
	default:
		out = append(out, "", flowMergeInsNoneRead)
	}
	files := make([]string, 0, len(t.files))
	for f := range t.files {
		files = append(files, f)
	}
	sort.Slice(files, func(i, j int) bool {
		if t.files[files[i]] != t.files[files[j]] {
			return t.files[files[i]] > t.files[files[j]]
		}
		return files[i] < files[j]
	})
	for _, f := range files[:min(len(files), flowMergeInsTopFiles)] {
		out = append(out, f+"\t"+strconv.Itoa(t.files[f]))
	}
	return append(out, t.notes...)
}

// flowMergeInsOids is PR n's merge-ins in repo: the shas of the commits gh lists whose headline merges
// its base in (mergeins.BaseMerge), each as gh gives it, in order. They are nil with why when gh's
// answer cannot be read: GH's Error for a PR gh could not read, or commits that are not pages of
// commits with a message, and its own words for a PR with no base branch. The error is for a raise in
// flow_merge_ins.py, as ghcache's keep steps give one.
func flowMergeInsOids(gh *report.GH, cache ghcache.Cache, repo, n string) ([]any, string, error) {
	var answer any // gh's last answer, for the error a keep step fails with
	call := func(args ...string) any {
		answer = gh.Call(report.GHSeconds, report.JSON, args...)
		return answer
	}
	pr, err := cache.Pull(repo, n, call)
	if err != nil {
		return nil, "", flowMergeInsKeepError(err, flowMergeInsObjects(answer, false), "head", "base")
	}
	if pr == nil {
		return nil, gh.Error, nil
	}
	o, _ := pr.(pyjson.Object)
	base, _ := flowMergeInsGet(o, "base").(pyjson.Object)
	ref, ok := flowMergeInsGet(base, "ref").(string)
	if !ok {
		return nil, "gh api repos/" + repo + "/pulls/" + n + ": an answer with no base branch", nil
	}
	pages, err := cache.Commits(repo, n, pr, call)
	if err != nil {
		return nil, "", flowMergeInsKeepError(err, flowMergeInsObjects(answer, true), "commit")
	}
	oids, ok := flowMergeInsShas(pages, ref)
	if !ok {
		return nil, gh.Error, nil
	}
	return oids, "", nil
}

// flowMergeInsShas is the shas of pages' base merges into base, or false where Python's read of them
// raises TypeError, KeyError or AttributeError: pages or a page Python cannot iterate, a commit that
// is no object or has no commit, a commit that is no object or has no message, a message that is no
// string, or a base merge with no sha.
func flowMergeInsShas(pages any, base string) ([]any, bool) {
	list, ok := flowMergeInsIter(pages)
	if !ok {
		return nil, false
	}
	oids := []any{}
	for _, page := range list {
		commits, ok := flowMergeInsIter(page)
		if !ok {
			return nil, false
		}
		for _, c := range commits {
			commit, ok := c.(pyjson.Object)
			if !ok {
				return nil, false
			}
			inner, ok := commit.Get("commit")
			if !ok {
				return nil, false
			}
			msg, ok := inner.(pyjson.Object)
			if !ok {
				return nil, false
			}
			text, ok := flowMergeInsGet(msg, "message").(string)
			if !ok { // no message is a KeyError, and one that is no string has no split
				return nil, false
			}
			headline, _, _ := strings.Cut(text, "\n")
			if !mergeins.BaseMerge(headline, base) {
				continue
			}
			sha, ok := commit.Get("sha")
			if !ok {
				return nil, false
			}
			oids = append(oids, sha)
		}
	}
	return oids, true
}

// flowMergeInsIter is what Python's for loop goes through in v: a list's items, a string's characters
// and an object's keys, each as a string; false for a value Python cannot iterate.
func flowMergeInsIter(v any) ([]any, bool) {
	switch x := v.(type) {
	case []any:
		return x, true
	case string:
		out := []any{}
		for _, r := range x {
			out = append(out, string(r))
		}
		return out, true
	case pyjson.Object:
		out := []any{}
		for _, m := range x {
			out = append(out, m.Key)
		}
		return out, true
	}
	return nil, false
}

// flowMergeInsGet is o's key, or nil when o lacks it, as Python's dict.get.
func flowMergeInsGet(o pyjson.Object, key string) any {
	v, _ := o.Get(key)
	return v
}

// flowMergeInsKeepError is the AttributeError a keep step of gh_cache.py raises where ghcache gives
// ErrNotObject: the first of the members, over the objects in order, that Python reads as true and
// is no object, has no get. Any other error is given as it is.
func flowMergeInsKeepError(err error, objects []pyjson.Object, members ...string) error {
	if !errors.Is(err, ghcache.ErrNotObject) {
		return err
	}
	for _, o := range objects {
		for _, m := range members {
			v, _ := o.Get(m)
			if _, isObject := v.(pyjson.Object); !isObject && flowMergeInsTruthy(v) {
				return errors.New("'" + flowMergeInsType(v) + "' object has no attribute 'get'")
			}
		}
	}
	return err
}

// flowMergeInsObjects is what a keep step reads its members from: the PR gh answered when it is an
// object, or with commits, each commit that is an object on each page that is a list, in order.
func flowMergeInsObjects(answer any, commits bool) []pyjson.Object {
	if !commits {
		if o, ok := answer.(pyjson.Object); ok {
			return []pyjson.Object{o}
		}
		return nil
	}
	var out []pyjson.Object
	pages, _ := answer.([]any)
	for _, page := range pages {
		list, _ := page.([]any)
		for _, c := range list {
			if o, ok := c.(pyjson.Object); ok {
				out = append(out, o)
			}
		}
	}
	return out
}

// flowMergeInsTruthy is Python's bool() of a value pyjson decodes.
func flowMergeInsTruthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case int64:
		return x != 0
	case float64:
		return x != 0 // NaN is true, as in Python
	case []any:
		return len(x) > 0
	case pyjson.Object:
		return len(x) > 0
	}
	return true // a BigInt, past int64, is never zero
}

// flowMergeInsType is the name Python's errors give the type of v, a value pyjson decodes.
func flowMergeInsType(v any) string {
	switch v.(type) {
	case nil:
		return "NoneType"
	case bool:
		return "bool"
	case int64, pyjson.BigInt:
		return "int"
	case float64:
		return "float"
	case string:
		return "str"
	case []any:
		return "list"
	}
	return "dict"
}

// flowMergeInsStr is Python's str(v) of a value pyjson decodes: a string as it is, anything else as
// its repr.
func flowMergeInsStr(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return merge.Str(flowMergeInsValue(v))
}

// flowMergeInsValue is v as merge's writers take it: an int as a merge.Int and an object as a
// *merge.Object, its keys in order.
func flowMergeInsValue(v any) any {
	switch x := v.(type) {
	case int64:
		return merge.Int(strconv.FormatInt(x, 10))
	case pyjson.BigInt:
		return merge.Int(x)
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = flowMergeInsValue(item)
		}
		return out
	case pyjson.Object:
		o := &merge.Object{}
		for _, m := range x {
			o.Set(m.Key, flowMergeInsValue(m.Value))
		}
		return o
	}
	return v
}

// flowMergeInsCut is s[:40]: its first flowMergeInsShaMax characters, or all of a shorter one.
func flowMergeInsCut(s string) string {
	r := []rune(s)
	if len(r) > flowMergeInsShaMax {
		r = r[:flowMergeInsShaMax]
	}
	return string(r)
}

// flowMergeInsCol is row's column key, or Python's KeyError when the row has none.
func flowMergeInsCol(row []Field, key string) (string, error) {
	for _, c := range row {
		if c.Key == key {
			return c.Value, nil
		}
	}
	return "", flowHoldsKeyError(key)
}

// flowMergeInsRepos is SWARM_REPO_DIRS as flow_merge_ins.py reads it: each line's slug, up to its
// first tab, and the rest stripped; a slug's last line wins.
func flowMergeInsRepos(text string) map[string]string {
	repos := map[string]string{}
	for _, l := range splitLines(text) {
		slug, dir, _ := strings.Cut(l, "\t")
		repos[slug] = strings.TrimFunc(dir, func(r rune) bool { return unicode.IsSpace(r) || r >= '\x1c' && r <= '\x1f' })
	}
	return repos
}

// flowMergeInsDirname is Python's os.path.dirname on POSIX: p up to its last /, with the slashes
// that end it dropped, unless it is slashes alone.
func flowMergeInsDirname(p string) string {
	head := p[:strings.LastIndex(p, "/")+1]
	if trimmed := strings.TrimRight(head, "/"); trimmed != "" {
		return trimmed
	}
	return head
}
