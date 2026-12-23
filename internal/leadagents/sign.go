package leadagents

// sign.go is wait --lead's sign-blocked: line, ported from bin/lib/lifecycle.sh's sign_blocked_lines
// and sign_seen: builders that cannot sign their work because the user's signing key is locked. A
// conductor's wait --stall writes the incident (internal/stall's SignHeld). The _sign-blocked-lines entry runs it
// (cmd/swarm/lead_agent_lines.go).

import (
	"slices"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// signStatusWait is bash's SIGN_STATUS_WAIT: how long each git read of one builder's worktree may take.
const signStatusWait = 10 * time.Second

// The words of an incident's outcome and of the line.
const (
	signIncident = "incident"
	signBlocked  = "sign-blocked: "
	signClear    = "sign-clear: "
	signSince    = "(unsigned work since "
	signLineTail = " (their signing key is locked; unsigned work in their worktrees), exit: unlock your signing key in your shell" +
		" (gpg-agent or ssh-agent), then swarm.sh tell <slug> resume <file> for each"
	// signNoLock keeps git from taking optional locks, so a read cut off leaves no index.lock to fail
	// the builder's next commit.
	signNoLock = "GIT_OPTIONAL_LOCKS=0"
)

// SignDeps is what SignBlockedLines reads.
type SignDeps struct {
	Store     iface.Store
	EventsLog string // events.tsv
	LeadSeen  string // LEAD_SEEN: the queue wait --lead's last poll read
	Board     string // the board folder; a story is <Board>/stories/<slug>.md
	AgentsOK  bool   // LEAD_AGENTS_OK: the poll read herdr's agent list
	// Pane is `list_field <name> pane_id` over the poll's list: the agent's pane, "" for none.
	Pane func(name string) string
	// RepoDir is `repo_dir "$(fm <story> repo)"`: the clone the story builds in, an error when it has none.
	RepoDir func(story string) (string, error)
	// Worktree is worktree_for: the worktree of slug's build in the clone repo.
	Worktree func(repo, slug string) string
	// Git runs one git read, killing it once its Bound passes, as Repo.Run does.
	Git func(call iface.GitCall) (iface.GitResult, error)
}

// signHeld is one builder whose newest sign incident is a sign-blocked one: its agent name, its
// slug, and the time of the commit its unsigned work follows.
type signHeld struct{ name, slug, since string }

// SignBlockedLines gives the sign-blocked: line, or none:
//
//	sign-blocked: <slug>, <slug> (their signing key is locked; unsigned work in their worktrees), exit: ...
//
// A builder is on it when its newest sign-blocked or sign-clear incident in events.tsv is a
// sign-blocked one, it still runs in a pane of the poll's herdr list, its worktree holds uncommitted
// work (git status --porcelain), and its last commit is still the one the incident names: a builder
// that committed since has signed. A git read that fails or is cut off says nothing: the builder stays
// on the line when the line in LEAD_SEEN names it (signSeen), and is left off otherwise. A worktree
// that is gone drops it. The slugs are sorted, so the line reads the same each poll for LEAD_SEEN. A
// poll with no herdr list gives the sign-blocked: lines LEAD_SEEN has. With no events.tsv there is no
// line at all.
func SignBlockedLines(d SignDeps) []string {
	if !d.Store.IsFile(d.EventsLog) {
		return nil
	}
	if !d.AgentsOK {
		var kept []string
		for _, l := range signLines(d.Store, d.LeadSeen) {
			if strings.HasPrefix(l, signBlocked) {
				kept = append(kept, l)
			}
		}
		return kept
	}
	var slugs []string
	for _, h := range signHeldRead(d.Store, d.EventsLog) {
		if d.Pane(h.name) == "" {
			continue
		}
		src, err := d.RepoDir(d.Board + "/stories/" + h.slug + ".md")
		if err != nil {
			continue
		}
		wt := d.Worktree(src, h.slug)
		if info, err := d.Store.Stat(wt); err != nil || !info.IsDir() {
			continue
		}
		st, ok := signGit(d, wt, []string{signNoLock}, "status", "--porcelain")
		if ok && st == "" {
			continue
		}
		at := ""
		if ok {
			at, ok = signGit(d, wt, []string{signNoLock, "TZ=UTC"}, "log", "-1", "--format=%cd",
				"--date=format-local:%Y-%m-%dT%H:%M:%SZ")
		}
		if !ok {
			if signSeen(d.Store, d.LeadSeen, h.slug) {
				slugs = append(slugs, h.slug)
			}
			continue
		}
		if at == h.since {
			slugs = append(slugs, h.slug)
		}
	}
	if len(slugs) == 0 {
		return nil
	}
	slices.Sort(slugs)
	slugs = slices.Compact(slugs)
	return []string{signBlocked + strings.ReplaceAll(strings.Join(slugs, ","), ",", ", ") + signLineTail}
}

// signGit runs one git read in wt and gives its output as $( ) does, its trailing newlines gone, and
// false for a read that could not start, failed or was cut off.
func signGit(d SignDeps, wt string, env []string, args ...string) (string, bool) {
	r, err := d.Git(iface.GitCall{Dir: wt, Env: env, Bound: signStatusWait, Args: args})
	if err != nil || r.TimedOut || r.Code != 0 {
		return "", false
	}
	return strings.TrimRight(r.Stdout, "\n"), true
}

// signHeldRead is each builder whose newest sign incident is sign-blocked, sorted by agent name, none
// when events.tsv cannot be read. The incident's target is the agent; its outcome names the slug
// (its first word) and, after `(unsigned work since `, the commit time.
func signHeldRead(store iface.Store, events string) []signHeld {
	newest := map[string]string{}
	for _, l := range signLines(store, events) {
		row := strings.Split(l, "\t")
		if len(row) < 2 || row[1] != signIncident {
			continue
		}
		o := eventsoutcome.Outcome(row)
		if !strings.HasPrefix(o, signBlocked) && !strings.HasPrefix(o, signClear) {
			continue
		}
		name := ""
		if len(row) > 2 {
			name = row[2]
		}
		newest[name] = o
	}
	var held []signHeld
	for name, o := range newest {
		if !strings.HasPrefix(o, signBlocked) {
			continue
		}
		slug, _, _ := strings.Cut(o[len(signBlocked):], " ")
		since := o
		if i := strings.Index(o, "("); i >= 0 && strings.HasPrefix(o[i:], signSince) {
			since = o[i+len(signSince):]
		}
		since = strings.TrimSuffix(since, ")")
		// read with IFS set to a tab takes a run of tabs as one, so an empty field drops out and the
		// next one moves up.
		f := slices.DeleteFunc([]string{name, slug, since}, func(s string) bool { return s == "" })
		f = append(f, "", "", "")
		held = append(held, signHeld{name: f[0], slug: f[1], since: f[2]})
	}
	slices.SortFunc(held, func(a, b signHeld) int { return strings.Compare(a.name+"\t"+a.slug, b.name+"\t"+b.slug) })
	return held
}

// signSeen is sign_seen: whether a sign-blocked: line in LEAD_SEEN names slug among its slugs.
func signSeen(store iface.Store, seen, slug string) bool {
	for _, l := range signLines(store, seen) {
		rest, ok := strings.CutPrefix(l, signBlocked)
		if !ok {
			continue
		}
		if i := strings.Index(rest, " ("); i >= 0 {
			rest = rest[:i]
		}
		if rest != "" && slices.Contains(strings.Split(rest, ", "), slug) {
			return true
		}
	}
	return false
}

// signLines is a file's lines as awk and grep read them, a last line with no newline included, and
// none for a file that cannot be read.
func signLines(store iface.Store, path string) []string {
	data, err := store.ReadFile(path)
	if err != nil || len(data) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}
