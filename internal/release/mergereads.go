package release

// mergereads.go is three reads merge --release makes, rule for rule from bin/lib/merge.sh: release_base
// (Base), release_queue_empty (QueueEmpty) and release_parent (Parent). Check and Moved run Base, and the
// _reader forms in cmd/swarm/reader_release_reads.go run the other two, for bash's wrappers.

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

const (
	// mergereadsParentWait is how long Parent's gh read of the merge commit may take, as bash's
	// PARENT_READ_WAIT was.
	mergereadsParentWait = 30 * time.Second
	// mergereadsQueueWait bounds QueueEmpty's gh read, which bash ran with no bound (contradictions): a
	// hung gh then ends in the read's refusal, where bash waited.
	mergereadsQueueWait = 30 * time.Second
	// mergereadsQuery is release_queue_empty's GraphQL query: the first 100 PRs in <base>'s merge queue
	// and how many it holds.
	mergereadsQuery = `query($o: String!, $r: String!, $b: String!) { repository(owner: $o, name: $r) { mergeQueue(branch: $b) { entries(first: 100) { totalCount nodes { pullRequest { number } } } } } }`
	// mergereadsNoEntries is the why for an answer the json helper could not read.
	mergereadsNoEntries = "an answer with no queue entries"
)

// Base is release_base <base>: origin/<base>'s commit, fetched now. fetch is fetch_branch for the
// project (base.Fetch, which the wiring gives), and true when it fetched origin's base into
// origin/<base>. ok is false when fetch fails, or `git rev-parse --verify -q origin/<base>^{commit}`
// fails or is cut at gitBound.
func (d Deps) Base(base string, fetch func(branch string) bool) (commit string, ok bool) {
	if !fetch(base) {
		return "", false
	}
	r, answered := d.Git("rev-parse", "--verify", "-q", fixesOriginRef+base+"^{commit}")
	if !answered || r.Code != 0 {
		return "", false
	}
	return strings.TrimRight(r.Stdout, "\n"), true
}

// QueueEmpty is release_queue_empty <repo> <base> <pr> <command>: merge --release's read of base's merge
// queue in repo (owner/name), just before it enqueues PR pr. It is nil when the queue holds no PR but pr.
// Else it is the refusal bash hands merge_fail, "--release: " first: the queue holds others (each as #n
// in the queue's order, then "<k> more" past the first 100), the read failed, or its answer has no
// queue entries, such as no queue on base. command is what the user runs again.
//
// bash read gh's two streams merged (2>&1). A failed read names stderr's last line, else stdout's, as
// gh writes its error after any body. A read that exits 0 is read as the merged text was: stdout, then
// stderr, so any stderr text but blanks makes it no JSON, and no queue entries (contradictions). The
// read is bounded by mergereadsQueueWait.
func (d Deps) QueueEmpty(repo, base, pr, command string) error {
	owner, name, found := strings.Cut(repo, "/")
	if !found {
		owner, name = repo, repo // ${1%%/*} and ${1#*/} of a repo with no /
	}
	ctx, cancel := context.WithTimeout(context.Background(), mergereadsQueueWait)
	defer cancel()
	r := d.Host.Run(ctx, "api", "graphql", "-f", "o="+owner, "-f", "r="+name, "-f", "b="+base, "-f", "query="+mergereadsQuery)
	again := ", so #" + pr + " was not enqueued: run " + command + " again"
	if why, failed := mergereadsFailed(r); failed {
		return fmt.Errorf("--release: cannot read the merge queue on %s (%s)%s", base, why, again)
	}
	// $(...) drops NUL bytes from the merged text before the json helper reads it.
	others, ok := mergereadsOthers(strings.ReplaceAll(string(r.Stdout)+string(r.Stderr), "\x00", ""), pr)
	if !ok {
		return fmt.Errorf("--release: cannot read the merge queue on %s (%s)%s", base, mergereadsNoEntries, again)
	}
	if others != "" {
		return fmt.Errorf("--release: the merge queue on %s holds %s, so #%s was not enqueued: a PR queued with the release "+
			"could land in its push and take its tag; run %s again once they have landed", base, others, pr, command)
	}
	return nil
}

// mergereadsFailed is whether the queue read failed, and the why its refusal names: the bound's, a gh
// that could not start, else stderr's last line, or stdout's when stderr has none.
func mergereadsFailed(r iface.GhResult) (why string, failed bool) {
	switch {
	case r.CutShort:
		return fmt.Sprintf("gh ran past %d s", int(mergereadsQueueWait/time.Second)), true
	case r.NoStart != nil:
		return "gh could not start", true
	case r.Exit == 0 && r.Signal == 0:
		return "", false
	}
	if why = mergereadsLastLine(string(r.Stderr)); why == "" {
		why = mergereadsLastLine(string(r.Stdout))
	}
	return why, true
}

// mergereadsLastLine is ${out##*$'\n'} of out as a command substitution holds it: its last line once
// its trailing newlines are off, NUL bytes dropped.
func mergereadsLastLine(out string) string {
	out = strings.TrimRight(strings.ReplaceAll(out, "\x00", ""), "\n")
	return out[strings.LastIndexByte(out, '\n')+1:]
}

// mergereadsOthers is the json helper's lambda over text: of
// d['data']['repository']['mergeQueue']['entries'], each node's '#%d' % number but pr's (int(pr)),
// joined by ", ", with '%d more' % (totalCount - len(nodes)) last when totalCount is above
// len(nodes). ok is false where Python raises: text not UTF-8 or not JSON, a key missing or on a value
// that is no dict, nodes not a list, or pr, a number or totalCount not an int. Python's %d also takes a
// float, and its len an empty dict or string as nodes: GitHub's GraphQL sends neither, so here those
// refuse as no entries.
func mergereadsOthers(text, pr string) (string, bool) {
	o, ok := confirmObject([]byte(text))
	if !ok {
		return "", false
	}
	var v any = o
	for _, k := range []string{"data", "repository", "mergeQueue", "entries"} {
		if v, ok = mergereadsGet(v, k); !ok {
			return "", false
		}
	}
	n, err := merge.PyInt(pr)
	if err != nil {
		return "", false
	}
	nodesV, ok := mergereadsGet(v, "nodes")
	if !ok {
		return "", false
	}
	nodes, ok := nodesV.([]any)
	if !ok {
		return "", false
	}
	var out []string
	for _, x := range nodes {
		p, ok := mergereadsGet(x, "pullRequest")
		if !ok {
			return "", false
		}
		num, ok := mergereadsGet(p, "number")
		if !ok {
			return "", false
		}
		s, ok := mergereadsInt(num)
		if !ok {
			return "", false
		}
		if s != n {
			out = append(out, "#"+s)
		}
	}
	total, ok := mergereadsGet(v, "totalCount")
	if !ok {
		return "", false
	}
	s, ok := mergereadsInt(total)
	if !ok {
		return "", false
	}
	count, err := strconv.Atoi(s)
	if err != nil {
		return "", false // past an int: GitHub's GraphQL Int is 32 bits
	}
	if count > len(nodes) {
		out = append(out, strconv.Itoa(count-len(nodes))+" more")
	}
	return strings.Join(out, ", "), true
}

// mergereadsGet is v[key] for a dict v; ok is false for a missing key or a v that is no dict.
func mergereadsGet(v any, key string) (any, bool) {
	o, ok := v.(*merge.Object)
	if !ok {
		return nil, false
	}
	return o.Get(key)
}

// mergereadsInt is a Python int's decimal digits, as %d writes them: a bool is the int 1 or 0. ok is
// false for any other value.
func mergereadsInt(v any) (string, bool) {
	switch v := v.(type) {
	case merge.Int:
		return string(v), true
	case bool:
		if v {
			return "1", true
		}
		return "0", true
	}
	return "", false
}

// ParentIn is what Parent reads: the merge commit Merge of a release PR in Repo (owner/name) on Base,
// and Checked, the commit of origin/<Base> the release check read (RELEASE_BASE). Fetch is
// fetch_branch for the project, as Base takes it.
type ParentIn struct {
	Repo, Merge, Base, Checked string
	Fetch                      func(branch string) bool
}

// Parent is release_parent: "" when the merge commit's first parent, read within mergereadsParentWait,
// is Checked. Else it is the why the caller logs as unchecked and prints as a warning. For a 40-hex
// parent, it fetches Base (a failed fetch ignored, as bash's `|| true`), then names the commits
// `git log --format=%h <checked>..<parent>` gives, space-joined, or the range <checked7>..<parent7>
// when git log fails, is cut at gitBound or names none. Any other parent, a failed or cut gh read
// among them, gives the unreadable why. An empty Checked, which bash never passes, matches no parent.
func (d Deps) Parent(in ParentIn) string {
	p := d.mergereadsFirstParent(in.Repo, in.Merge)
	if p != "" && p == in.Checked {
		return ""
	}
	if !confirmSHARE.MatchString(p) {
		return "gh cannot read the first parent of " + nonfixRulesCut(in.Merge) +
			", so whether it ships commits the release check never read is unknown"
	}
	in.Fetch(in.Base)
	log := ""
	if r, answered := d.Git("log", "--format=%h", in.Checked+".."+p); answered && r.Code == 0 {
		log = strings.ReplaceAll(strings.TrimRight(r.Stdout, "\n"), "\n", " ") // paste -sd' ' -
	}
	if log == "" {
		log = nonfixRulesCut(in.Checked) + ".." + nonfixRulesCut(p)
	}
	return nonfixRulesCut(in.Merge) + "'s first parent is " + nonfixRulesCut(p) + ", not " + nonfixRulesCut(in.Checked) +
		", the base the release check read, so it ships " + log + " unchecked"
}

// mergereadsFirstParent is what bash's `within PARENT_READ_WAIT gh api repos/<repo>/commits/<merge> | json
// "d['parents'][0]['sha']"` under pipefail: the sha as print writes it, "" when gh fails or is cut, or
// the json helper fails.
func (d Deps) mergereadsFirstParent(repo, mergeSHA string) string {
	ctx, cancel := context.WithTimeout(context.Background(), mergereadsParentWait)
	defer cancel()
	r := d.Host.Run(ctx, "api", "repos/"+repo+"/commits/"+mergeSHA)
	if r.Exit != 0 || r.NoStart != nil || r.CutShort || r.Signal != 0 {
		return ""
	}
	o, ok := confirmObject(r.Stdout)
	if !ok {
		return ""
	}
	parents, ok := o.Get("parents")
	if !ok {
		return ""
	}
	list, ok := parents.([]any)
	if !ok || len(list) == 0 {
		return ""
	}
	sha, ok := mergereadsGet(list[0], "sha")
	if !ok {
		return ""
	}
	return confirmPrint(sha)
}
