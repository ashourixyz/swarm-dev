package prqueue

// bases.go is bin/lib/lifecycle.sh's lead_base, lead_bases, lead_base_failed and lead_base_read,
// rule for rule: each repo's base, and the heads pass's read of each base's head and its CI, the
// lines bash keeps in LEAD_BASES for the lead queue's main-red: lines. ci_gate base runs in-process, through
// internal/merge, where bash runs the binary's _ci-gate base.
//
// Inputs the Go reads differently, none of which a run writes: an <epoch> in LEAD_BASES with a
// leading zero or past int64, which bash's arithmetic reads as octal or wraps; a base_branches entry
// with a glob character, which bash's unquoted for may expand against the folder it runs in; and a
// name or base with a backslash, whose escapes awk's -v reads. A key LEAD_BASE_FAILS holds twice,
// which bash's arithmetic fails on, counts from its first line; no run writes one twice.

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// basesRecheck is LEAD_BASE_RECHECK: how long a base head read green is read again, for a rerun
// that fails on the same sha.
const basesRecheck = 7200

// The verdicts of a LEAD_BASES line, by ci_gate base's exit.
const (
	basesGreen   = "green"   // exit 0
	basesRed     = "red"     // exit 1
	basesPending = "pending" // exit 2: running, or no check run or status yet
	basesUnread  = "unread"  // any other exit
)

// basesClosed is the verdict of a base's second line, which stands after its red one while a check the
// base requires is red at its head: swarm.sh merge refuses every PR into it but its fix's own.
const basesClosed = "closed"

const (
	basesGateMode  = "base"        // the ci_gate mode lead_bases runs
	basesReqMode   = "required"    // the ci_gate mode that lists the checks a base requires
	basesHeadsRef  = "refs/heads/" // the prefix of a branch's whole name in matching-refs' answer
	basesShortSHA  = 7             // the characters of a sha a warning or why names
	basesFailSep   = "\t"          // the separator of LEAD_BASE_FAILS' key and count
	basesNewSuffix = ".new"        // the file LEAD_BASES is written through
	// basesWarn is lead_base_failed's warning, filled with what it could not do and the count.
	basesWarn = "warning: wait --lead could not %s on %d heads passes in a row (gh failed or timed out), so its main-red: line " +
		"stands as last seen and no new one comes: check gh auth status, that gh can see the repo, and base_branches\n"
)

var (
	// basesRefBad is LEAD_REF_BAD: what git refuses in a branch name (a space, a control character,
	// ~ ^ : ? * [ \).
	basesRefBad = regexp.MustCompile(`[[:space:][:cntrl:]~^:?*\[\\]`)
	// basesSHA is a whole commit sha, as lead_bases tests a head and a line's sha.
	basesSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)
	// basesEpoch is a line's <epoch>, as lead_bases tests it.
	basesEpoch = regexp.MustCompile(`^[0-9]+$`)
)

// BaseReads is what Base and Bases read through: RepoReads for Nwo, whose WarnAfter, bash's
// LEAD_PRS_WARN_AFTER, counts a base's failed passes too, and the values bash passes in.
type BaseReads struct {
	RepoReads
	// Gate is what ci_gate base works through. Bases sets its Host to RepoReads' Host, bounded by
	// CIWait, its Stdout to a buffer and its Stderr to io.Discard, as bash's 2>/dev/null drops it.
	Gate      merge.Deps
	HeadWait  time.Duration // BASE_HEAD_WAIT: how long one read of a base or its head may take
	CIWait    time.Duration // BASE_CI_WAIT: how long ci_gate base, with all its reads, may take
	Branches  string        // the base_branches setting, branch names split by spaces
	BasesFile string        // LEAD_BASES, the file the lines are written to through BasesFile.new
	Now       func() time.Time
	// RedChecks is `red_names_only <first line> | ci_data` as $( ) gives it: the red checks of
	// ci_gate base's first line, each URL dropped, cut fit to quote.
	RedChecks func(first string) string
	// Requires is whether a red check on ci_gate base's first line is one of required, ci_gate
	// required's output, as swarm.sh merge judges it. nil writes no closed line and reads no
	// required checks.
	Requires func(first, required string) bool
	// ClearRed is clear_red_main <key> <sha> <why>: it clears a red main of key, `<owner/repo>
	// <base>`, once ci_gate fixed shows sha fixed. bash drops what it prints and its exit.
	ClearRed func(key, sha, why string)
}

// Base is lead_base: nwo's base as base_for picks it. It is the memory's entry, else the first
// base_branches entry that matching-refs lists as a whole name, else, with base_branches empty,
// the repo's default branch, each gh read within HeadWait. A name git refuses is no base. A base
// found is added to m.BaseOf, so each repo costs its reads once a run. false when a read fails or
// GitHub has none of the branches, and the next pass asks again.
func (r BaseReads) Base(m *Memory, nwo string) (string, bool) {
	if b := reposFirst(m.BaseOf, nwo); b != "" {
		return b, true
	}
	b := ""
	if strings.ReplaceAll(r.Branches, " ", "") != "" {
		for _, want := range basesWords(r.Branches) {
			// A ref prefix, so it also lists dev-x for dev: only the whole name counts.
			out, ok := reposRead(r.Host, r.HeadWait, "api", "--paginate", "--jq", ".[].ref", "repos/"+nwo+"/git/matching-refs/heads/"+want)
			if !ok {
				return "", false
			}
			if slices.Contains(strings.Split(reposStrip(string(out)), "\n"), basesHeadsRef+want) {
				b = want
				break
			}
		}
	} else if out, ok := reposRead(r.Host, r.HeadWait, "api", "--jq", ".default_branch", "repos/"+nwo); ok {
		b = reposStrip(string(out))
	}
	if b == "" || basesRefBad.MatchString(b) {
		return "", false
	}
	m.BaseOf += nwo + " " + b + "\n"
	return b, true
}

// Bases is lead_bases: the heads pass's read of each base's CI, written to BasesFile for
// main_red_lines to read each poll with no gh call. reds is red_mains' rows, `<sha> <owner/repo>
// <base> ...`.
//
// It covers the base (Base) of the project's repo and of each repo m.Repos holds, the repo
// lowercased, then the repo and base of each red main. For each it reads the base's head within
// HeadWait and that head's CI (ci_gate base) within CIWait, and writes `<owner/repo> <base> <sha>
// <verdict> <epoch> [<red checks>]`, <epoch> when <sha> first read as <verdict>. A green head is read
// again for basesRecheck seconds, then only once the base moves. A line stands as it was when its
// head or its CI cannot be read, when its red head reads pending or red again, and when its repo's
// base cannot be told; every old line no read replaced stands when gh cannot name a repo. A green
// head that reads pending is written pending. Each failed read counts towards a warning
// (basesFailed). After a red head's line comes `<owner/repo> <base> <sha> closed <epoch>` when a check
// the base requires is red there (basesOne), which BaseClosed reads. On a concluded line of a base reds holds, it runs ClearRed. It prints nothing; the
// error is a write of BasesFile's that failed, which bash's caller ignores.
func (r BaseReads) Bases(m *Memory, reds string) error {
	now := r.Now().Unix()
	var todo []string
	lost, unresolved := false, map[string]bool{}
	for _, name := range basesNames(m.Repos) {
		nwo, rc := r.Nwo(m, name)
		if rc != NwoFound {
			// A repo gh could not name: which of the old lines are its is unknown, so none goes this pass.
			lost = lost || rc == NwoUnread
			continue
		}
		nwo = strings.ToLower(nwo)
		if b, ok := r.Base(m, nwo); ok {
			todo = append(todo, nwo+" "+b)
			m.BaseFails = basesDrop(m.BaseFails, nwo)
		} else {
			// Its lines stand as last read: the base they name may be one no longer, so nothing reads it.
			unresolved[nwo] = true
			r.basesFailed(m, nwo, "tell the base of "+nwo)
		}
	}
	for _, rec := range reposRecords(reds + "\n") {
		if f := reposFields(rec); len(f) > 2 {
			todo = append(todo, f[1]+" "+f[2])
		}
	}
	old, _ := r.Store.ReadFile(r.BasesFile)
	oldText := string(old)
	newFile := r.BasesFile + basesNewSuffix
	if err := r.Store.WriteFile(newFile, nil); err != nil {
		return err
	}
	got := map[string]bool{}
	for _, item := range basesOnce(todo) {
		nwo, base, _ := strings.Cut(item, " ")
		line, closed := r.basesOne(m, oldText, nwo, base, now, reds)
		if line != "" {
			_ = r.Store.AppendLine(newFile, line)
			got[basesKey(line)] = true
		}
		if closed != "" {
			_ = r.Store.AppendLine(newFile, closed)
		}
	}
	if keep := basesKept(oldText, got, lost, unresolved); keep != "" {
		_ = r.Store.AppendLine(newFile, keep)
	}
	return r.Store.Rename(newFile, r.BasesFile)
}

// basesOne is lead_bases' loop body for one base: the line it writes for nwo's base, "" for none.
// old is the first line of oldText for the base. A head that cannot be read keeps old. A green
// line under basesRecheck seconds old, or any other, has its head's CI read (basesGate); then an
// unread CI with an old sha, or a red line whose head reads pending or red, keeps old, and any other
// verdict is written with the epoch it first read so and, when red, its checks (RedChecks). A
// concluded line of a base reds holds runs ClearRed with this pass's head.
//
// closed is the base's closed line, "" for none. Unlike the red line, it follows what this pass read: a
// red head gives it when a check the base requires is red, or its required checks cannot be read, as
// merge refuses then too, and a head read green or pending drops it. A head or CI that cannot be read
// keeps the last pass's.
func (r BaseReads) basesOne(m *Memory, oldText, nwo, base string, now int64, reds string) (line, closed string) {
	key := nwo + " " + base
	what := "read CI on " + base + " of " + nwo
	old := basesOld(oldText, nwo, base)
	f := reposFields(old)
	sha, v, at := basesField(f, 2), basesField(f, 3), basesField(f, 4)
	if !basesSHA.MatchString(sha) || !basesEpoch.MatchString(at) {
		sha, v = "", ""
	}
	closed = basesClosedLine(oldText, key)
	head := ""
	if out, ok := reposRead(r.Host, r.HeadWait, "api", "--jq", ".sha", "repos/"+nwo+"/commits/"+base); ok {
		head = reposStrip(string(out))
	}
	if !basesSHA.MatchString(head) {
		r.basesFailed(m, key, what)
		return old, closed
	}
	if head != sha {
		v = ""
	}
	line = old
	if since, err := strconv.ParseInt(at, 10, 64); v != basesGreen || err != nil || now-since < basesRecheck {
		nv, first := r.basesGate(nwo, head, base)
		if nv == basesUnread {
			r.basesFailed(m, key, what)
		} else {
			m.BaseFails = basesDrop(m.BaseFails, key)
			closed = ""
			if nv == basesRed && r.basesCloses(nwo, base, first) {
				closed = strings.Join([]string{nwo, base, head, basesClosed, strconv.FormatInt(now, 10)}, " ")
			}
		}
		// A CI read that fails, on the line's head or a new one, replaces nothing. A red head whose
		// rerun is under way keeps its line too, so main-red: stands until the rerun concludes.
		if !(nv == basesUnread && sha != "") && !(v == basesRed && (nv == basesPending || nv == basesRed)) {
			if nv != v {
				at = strconv.FormatInt(now, 10)
			}
			checks := ""
			if nv == basesRed {
				checks = " " + r.RedChecks(first)
			}
			line = strings.Join([]string{nwo, base, head, nv, at}, " ") + checks
		}
	}
	if lv := basesField(reposFields(line), 3); (lv == basesGreen || lv == basesRed) && basesRedHas(reds, key) {
		r.ClearRed(key, head, "CI on "+base+" is green at "+head[:basesShortSHA])
	}
	return line, closed
}

// basesCloses is whether a head red on ci_gate base's first line closes base to merges: a check the base
// requires is among the red ones (Requires), or the checks it requires cannot be read.
func (r BaseReads) basesCloses(nwo, base, first string) bool {
	if r.Requires == nil {
		return false
	}
	code, required := r.basesRun(basesReqMode, nwo, base)
	return code != 0 || r.Requires(first, required)
}

// basesClosedLine is text's closed line of key, `<owner/repo> <base>`, or "".
func basesClosedLine(text, key string) string {
	for _, rec := range reposRecords(text) {
		if basesKey(rec) == key && basesField(reposFields(rec), 3) == basesClosed {
			return rec
		}
	}
	return ""
}

// BaseClosed is whether bases, LEAD_BASES' text, says the last heads pass read a check that key's base
// requires red at its head. key is fixmain.MainKey's `<owner/repo> <base>`. A base no pass reads is not
// closed: builds open every story PR, a stacked one too, into its repo's one base, which Bases always reads.
// Reading another branch there would give it a main-red: line and a fix-main run.
func BaseClosed(bases, key string) bool { return basesClosedLine(bases, key) != "" }

// basesGate is `_ci-gate base <nwo> <head> <base>` (basesRun): its verdict by its exit, and the first line of
// what it printed.
func (r BaseReads) basesGate(nwo, head, base string) (verdict, first string) {
	code, out := r.basesRun(basesGateMode, nwo, head, base)
	switch code {
	case 0:
		verdict = basesGreen
	case 1:
		verdict = basesRed
	case 2:
		verdict = basesPending
	default:
		verdict = basesUnread
	}
	first, _, _ = strings.Cut(out, "\n")
	return verdict, first
}

// basesRun is `within BASE_CI_WAIT _ci-gate <args>`, run in-process: its exit, and what it printed as
// $( ) gives it. Every gh read it makes ends by CIWait's deadline,
// floored at a second as within floors it. The run as a whole ends there too, as within's kill ends
// it: a run past the deadline, such as one waiting on the poll cache's lock, which no context
// reaches, exits -1, and its goroutine is left to end on its own.
func (r BaseReads) basesRun(args ...string) (int, string) {
	ctx, cancel := context.WithTimeout(context.Background(), max(r.CIWait, reposMinWait))
	defer cancel()
	type gateRun struct {
		code int
		out  string
	}
	done := make(chan gateRun, 1)
	go func() {
		var out bytes.Buffer
		d := r.Gate
		d.Host, d.Stdout, d.Stderr = basesBounded{host: r.Host, bound: ctx}, &out, io.Discard
		code := merge.CIGate(d, args)
		done <- gateRun{code: code, out: out.String()}
	}()
	run := gateRun{code: -1}
	select {
	case run = <-done:
	case <-ctx.Done():
	}
	return run.code, reposStrip(run.out)
}

// basesBounded is a CodeHost whose every run ends by bound's deadline, as within's kill ends the
// binary and every gh it started.
type basesBounded struct {
	host  iface.CodeHost
	bound context.Context
}

func (b basesBounded) Run(ctx context.Context, args ...string) iface.GhResult {
	d, _ := b.bound.Deadline()
	c, cancel := context.WithDeadline(ctx, d)
	defer cancel()
	return b.host.Run(c, args...)
}

// basesFailed is lead_base_failed: count a pass that could not read a base, key `<owner/repo>`
// when it could not tell the base and `<owner/repo> <base>` when it could not read the head or its
// CI, as `\n<key>\t<n>` after the other keys' lines. The WarnAfter-th in a row warns on Stderr that
// it could not do what, once until a read clears the count.
func (r BaseReads) basesFailed(m *Memory, key, what string) {
	n, _ := strconv.Atoi(basesFailField(basesFirstFail(m.BaseFails, key), 1))
	n++
	m.BaseFails = basesDrop(m.BaseFails, key) + "\n" + key + basesFailSep + strconv.Itoa(n)
	if n == r.WarnAfter {
		_, _ = fmt.Fprintf(r.Stderr, basesWarn, what, n)
	}
}

// basesNames is `{ echo .; awk 'NF { print $1 }' <<< "$repos"; } | sort -u`: "." and the first
// field of each of the memory's repo lines, sorted in byte order with each once.
func basesNames(repos string) []string {
	names := []string{reposProject}
	for _, rec := range reposRecords(repos + "\n") {
		if f := reposFields(rec); len(f) > 0 {
			names = append(names, f[0])
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// basesWords is the unquoted ${CFG_base_branches} a for loop reads: its words between spaces, tabs
// and newlines.
func basesWords(s string) []string {
	return strings.FieldsFunc(s, func(c rune) bool { return c == ' ' || c == '\t' || c == '\n' })
}

// basesOnce is `awk 'NF == 2 && !seen[$0]++'` over the bases to read: each `<owner/repo> <base>`
// once, in its first place.
func basesOnce(todo []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, t := range todo {
		if len(reposFields(t)) == 2 && !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}

// basesOld is `awk '$1 == r && $2 == b { print; exit }'` over LEAD_BASES' text, as $( ) keeps it:
// the first line of that repo and base, every NUL byte dropped, or "".
func basesOld(text, nwo, base string) string {
	for _, rec := range reposRecords(text) {
		if f := reposFields(rec); basesField(f, 0) == nwo && basesField(f, 1) == base {
			return strings.ReplaceAll(rec, "\x00", "")
		}
	}
	return ""
}

// basesKept is the awk over LEAD_BASES.new and LEAD_BASES, as $( ) keeps it: the old lines whose
// repo and base no line of this pass has, every one when a repo could not be named (lost), else
// those of each repo whose base could not be told. "" when neither happened.
func basesKept(text string, got map[string]bool, lost bool, unresolved map[string]bool) string {
	if !lost && len(unresolved) == 0 {
		return ""
	}
	var b strings.Builder
	for _, rec := range reposRecords(text) {
		f := reposFields(rec)
		if !got[basesKey(rec)] && (lost || unresolved[basesField(f, 0)]) {
			b.WriteString(rec + "\n")
		}
	}
	return reposStrip(b.String())
}

// basesRedHas is `awk -v k=<key> '$2 " " $3 == k { f = 1 } END { exit !f }'` over red_mains' rows:
// whether a red main of that repo and base stands.
func basesRedHas(reds, key string) bool {
	for _, rec := range reposRecords(reds + "\n") {
		if f := reposFields(rec); basesField(f, 1)+" "+basesField(f, 2) == key {
			return true
		}
	}
	return false
}

// basesKey is awk's `$1 " " $2` of a line: its repo and base.
func basesKey(line string) string {
	f := reposFields(line)
	return basesField(f, 0) + " " + basesField(f, 1)
}

// basesField is awk's $(i+1) of fields: the field, or "" past the last.
func basesField(f []string, i int) string {
	if i < len(f) {
		return f[i]
	}
	return ""
}

// basesFirstFail is LEAD_BASE_FAILS' first line whose key, before its first tab, is key, or "".
func basesFirstFail(text, key string) string {
	for _, rec := range reposRecords(text + "\n") {
		if basesFailField(rec, 0) == key {
			return rec
		}
	}
	return ""
}

// basesFailField is the $(i+1) that awk -F'\t' reads in a LEAD_BASE_FAILS line: the field between its tabs, or "".
func basesFailField(rec string, i int) string {
	if rec == "" {
		return ""
	}
	return basesField(strings.Split(rec, basesFailSep), i)
}

// basesDrop is lead_base_read's `$(awk -F'\t' -v k=<key> '$1 != k' <<< "$text")`: text's lines but
// those whose key is key, the trailing newlines cut as $( ) cuts them.
func basesDrop(text, key string) string {
	var b strings.Builder
	for _, rec := range reposRecords(text + "\n") {
		if rec == "" || basesFailField(rec, 0) != key {
			b.WriteString(rec + "\n")
		}
	}
	return strings.TrimRight(b.String(), "\n")
}
