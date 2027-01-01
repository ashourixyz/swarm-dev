// Package shim is the gh shim's wiring. bin/gh-shim/gh execs the lean ghshim binary (cmd/ghshim), or
// with none beside the swarm binary that binary's _gh-shim entry (cmd/swarm/gh_shim.go), on every gh
// call that swarm.sh, an agent or a hook makes, and both run Run. It runs the real gh (internal/ghshim's RealGh: the next gh on
// PATH outside any gh-shim folder) with the same arguments, stdin and exit code, through the gh
// adapter's Through, which forwards TERM, INT (as TERM) and HUP to gh and ends gh when the shim is
// killed outright. It refuses, with exit 1, to run itself or a chain of shims too deep (Refuse), and
// runs gh with the agent variables a session sets unset, so a gh that would print hints for an agent
// prints none into a caller's answer.
//
// Conditional reads: with the kept answers' folder named (EnvEtag, which wait-pr and watch set on
// their polls), a gh api REST read that CondArgs allows keeps its answer there, one file per call
// (its arguments and GH_HOST). The next such call sends the kept ETag in If-None-Match; GitHub answers
// 304 Not Modified when nothing changed, which costs no rate limit, and the shim prints the kept output
// and exits 0. gh runs with -i, its output and stderr held in memory, and Reply and
// Outcome decide what the caller sees: what a plain call would print. A many-page answer is run again
// plainly and its file marked, so later calls of it run plainly at once. About one keep in
// SWARM_GH_TRIM_EVERY prunes the folder (KeptPrune).
//
// Reads with a REST form: with the log named, a read of a PR, a PR list or a repo that ghrest knows runs
// by GraphQL, as gh makes it, or by REST, as ghrate's rule gives for the gh_api setting (ghenv's API) over
// .swarm/gh-rate and the mark of a spent GraphQL budget, both in the log's folder. A REST run that fails
// goes on to the call itself. A GraphQL run goes on to REST only when GitHub refused it for a spent
// budget, which leaves the mark. Each form runs once at most, a signal ends the read, and the
// shim prints only the run it answers with: ghShimTwo.
//
// The REST budget: with the budget file named (EnvRate), a conditional read whose reply names the
// core budget writes it there as the file's first line (ghrate's KeepREST), and a read's REST form writes
// it to .swarm/gh-rate.
//
// The log: with the log named (agentenv's SwarmGhLog), each gh run appends LogLine's line: time, agent,
// via, subcommand, budget, many and exit code, nothing past the subcommand and the API path. About one
// call in SWARM_GH_TRIM_EVERY trims the log to its newest SWARM_GH_LOG_KEEP lines (Trim). A log, kept
// file or budget file that cannot be written never fails the call.
package shim

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/ghenv"
	"github.com/redscaresu/swarm-dev/internal/ghrate"
	"github.com/redscaresu/swarm-dev/internal/ghrest"
	"github.com/redscaresu/swarm-dev/internal/ghshim"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The variables wait-pr and watch set for the shim (cmd/swarm/gh_env.go hands them on): the kept
// answers' folder, which makes a REST read conditional, and the file the REST budget is left in.
const (
	EnvEtag = "SWARM_GH_ETAG"
	EnvRate = "SWARM_GH_RATE"
)

// The shim's own variables. It reads the log, caller, via and agent through agentenv's constants.
const (
	ghShimLogKeep   = "SWARM_GH_LOG_KEEP"   // the newest lines the log trim keeps
	ghShimTrimEvery = "SWARM_GH_TRIM_EVERY" // about one call in this many trims the log, and one keep in it prunes
	ghShimDepth     = "SWARM_GH_SHIM_DEPTH" // how many shims run inside one another; raised by one for gh
)

// Each variable's value when it is unset or no whole number above 0.
const (
	ghShimKeepDefault  = 50000 // a few days of a busy swarm's calls
	ghShimEveryDefault = 1000
)

// The shim's own exit codes; every other is gh's.
const (
	ghShimNoGh      = 127 // no real gh on PATH besides a gh-shim folder's
	ghShimRefused   = 1   // the gh found is this shim, or shims run too deep
	ghShimCannotRun = 126 // gh, or the sh that starts it (not on Linux), could not start
)

// ghShimStops are gh's exit codes for a HUP, an INT and a TERM that ended it.
var ghShimStops = []int{129, 130, 143}

// ghShimRateName is the budget file, in the log's folder.
const ghShimRateName = "gh-rate"

// ghShimGitBound bounds each git read of the folder's remotes, and ghShimLeft the wait for the end of gh's
// output once gh has ended, which a process gh left behind can hold open.
const (
	ghShimGitBound = 5 * time.Second
	ghShimLeft     = time.Second
)

// The salts of the two draws, so a call that prunes is not always one that trims.
const (
	ghShimPruneSalt = 1
	ghShimTrimSalt  = 2
)

// Usage is the line a run with no shim path stops with.
const Usage = "the gh shim takes its own path, then gh's arguments"

// ghShimAgentVars are the variables an agent's session sets. A gh that sees them may print hints on
// stderr, which a caller that reads stdout and stderr together takes for part of its answer.
var ghShimAgentVars = []string{"CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT", "AI_AGENT"}

// ghShimDeps are what one shim run reads and runs through.
type ghShimDeps struct {
	store   iface.SameStore // SameFile is for the shim's refusal of itself
	through iface.GhThrough
	repo    iface.Repo    // reads the folder's remotes
	files   iface.GhFiles // gh's stdin, stdout and stderr on a plain run, and the shim's own
	pid     int           // names the temp file a kept answer is written through
	// chance reports, about one time in every, that this call trims or prunes; salt sets one draw apart
	// from the other.
	chance func(every int, salt uint64) bool
}

// Run is the shim for the shim at self, with gh's args: it runs gh with this process's stdin, stdout
// and stderr, and gives the code to exit with.
func Run(self string, args []string) int {
	return ghShim(ghShimDeps{
		store: store.Files{}, through: gh.Shim{}, repo: git.Repo{}, pid: os.Getpid(), chance: ghShimChance,
		files: iface.GhFiles{Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr},
	}, self, args)
}

// ghShim runs gh with args for the shim at self, and gives the shim's exit code: gh's, 0 for a 304
// served from the kept answer, or one of the shim's own with its line on stderr.
func ghShim(d ghShimDeps, self string, args []string) int {
	for _, name := range ghShimAgentVars {
		_ = os.Unsetenv(name) // fails only for a name with = or a NUL in it, which these have not
	}
	found, err := ghshim.RealGh(d.store, os.Getenv("PATH"))
	if err != nil {
		ghShimSay(d.files.Stderr, err.Error())
		return ghShimNoGh
	}
	line, next := ghshim.Refuse(d.store, found, self, os.Getenv(ghShimDepth))
	if line != "" {
		ghShimSay(d.files.Stderr, line)
		return ghShimRefused
	}
	_ = os.Setenv(ghShimDepth, strconv.Itoa(next)) // a valid name and value: it cannot fail
	every := ghShimWhole(ghShimTrimEvery, ghShimEveryDefault)
	if rest, ok := ghShimREST(d, args); ok {
		h := ghShimTwo(d, found, args, rest, every)
		ghShimPrint(d, h)
		return h.code
	}
	code, free := ghShimCall(d, found, args, every)
	ghShimLog(d, args, ghShimHeld{code: code, free: free}, every)
	return code
}

// ghShimREST gives the REST form of args, and false for a call that has none or runs as it is: no log is
// named, so there is no project whose budgets to read. git runs only for a read that names no repo.
func ghShimREST(d ghShimDeps, args []string) ([]string, bool) {
	if os.Getenv(agentenv.SwarmGhLog) == "" {
		return nil, false
	}
	read := ghrest.Read{Args: args, GHHost: os.Getenv("GH_HOST"), GHRepo: os.Getenv("GH_REPO")}
	if rest, ok := ghrest.Args(read); ok {
		return rest, true
	}
	read.Default = "any/repo" // a form with this one lacks the folder's repo alone
	if _, ok := ghrest.Args(read); !ok {
		return nil, false
	}
	read.Default = ghShimFolderRepo(d.repo)
	return ghrest.Args(read)
}

// ghShimFolderRepo is the repo gh takes from the folder, or "" when that is not sure (ghrest.RemotesRepo).
func ghShimFolderRepo(repo iface.Repo) string {
	remotes, err := repo.Run(iface.GitCall{Dir: ".", Bound: ghShimGitBound, Args: []string{"remote", "-v"}})
	if err != nil || remotes.Code != 0 || remotes.TimedOut {
		return ""
	}
	resolved, err := repo.Run(iface.GitCall{Dir: ".", Bound: ghShimGitBound,
		Args: []string{"config", "--get-regexp", `^remote\..*\.gh-resolved$`}})
	if err != nil || resolved.Code > 1 || resolved.TimedOut { // 1 is no such key
		return ""
	}
	return ghrest.RemotesRepo(remotes.Stdout, resolved.Stdout)
}

// ghShimTwo answers a read that has both forms, args by GraphQL and rest by REST, each run once at most and
// logged as it ran. It gives the run to print: the first that worked or that a signal ended, else args's.
func ghShimTwo(d ghShimDeps, ghPath string, args, rest []string, every int) ghShimHeld {
	rate := ghrate.File{Store: d.store, Path: filepath.Join(filepath.Dir(os.Getenv(agentenv.SwarmGhLog)), ghShimRateName)}
	byREST := func() ghShimHeld {
		r, _ := ghShimCond(d, rest)
		h, again := ghShimAnswer(d, ghPath, rest, r, rate.Path, every)
		if again {
			h.code = 1 // an answer -i cannot carry: the other form gives it
		}
		ghShimLog(d, rest, h, every)
		return h
	}
	first := rate.Form(ghrate.Mode(os.Getenv(ghenv.API)), "", clock.Real().Unix())
	if first == ghrate.FormREST {
		if h := byREST(); h.final() {
			return h
		}
	}
	own := ghShimHold(d, ghPath, args)
	ghShimLog(d, args, own, every)
	if own.final() || !ghrate.RefusedGraphQL(args, iface.GhResult{Stderr: own.err, Exit: own.code}) {
		return own
	}
	rate.Mark(clock.Real().Unix()).Hold()
	if first == ghrate.FormGraphQL {
		if h := byREST(); h.final() {
			return h
		}
	}
	return own
}

// ghShimHeld is one gh run, its output held until the shim knows which run it prints.
type ghShimHeld struct {
	out, err []byte
	code     int
	signal   string // the signal the shim caught while gh ran, "" for none
	free     bool   // a 304 served from the kept answer
}

// final reports whether the run is the read's last: it worked, or TERM, INT or HUP ended it, sent to the
// shim or to gh alone.
func (h ghShimHeld) final() bool {
	return h.code == 0 || h.signal != "" || slices.Contains(ghShimStops, h.code)
}

// ghShimHold runs gh with args and holds its stdout and stderr in memory.
func ghShimHold(d ghShimDeps, ghPath string, args []string) ghShimHeld {
	out, outEnd, err := ghShimPipe()
	if err != nil {
		return ghShimHeld{err: []byte("gh: " + err.Error() + "\n"), code: ghShimCannotRun}
	}
	stderr, errEnd, err := ghShimPipe()
	if err != nil {
		_ = outEnd()
		return ghShimHeld{err: []byte("gh: " + err.Error() + "\n"), code: ghShimCannotRun}
	}
	ran := ghShimRun(d, ghPath, args, iface.GhFiles{Stdin: d.files.Stdin, Stdout: out, Stderr: stderr})
	return ghShimHeld{out: outEnd(), err: errEnd(), code: ran.Code, signal: ran.Signal}
}

// ghShimPipe gives a pipe's write end for gh, and the func to call once gh has ended, which gives all gh
// wrote. That func takes what is still in the pipe, then waits ghShimLeft for its end and no longer.
func ghShimPipe() (*os.File, func() []byte, error) {
	r, w, err := os.Pipe()
	if err != nil {
		return nil, nil, err
	}
	var held bytes.Buffer
	done := make(chan struct{})
	go func() {
		_, _ = held.ReadFrom(r) // ends at the pipe's end, or at the deadline set below
		close(done)
	}()
	return w, func() []byte {
		_ = w.Close()
		_ = r.SetReadDeadline(clock.Real()) // the read above may hold on for a process gh left
		<-done
		_ = r.SetReadDeadline(clock.Real().Add(ghShimLeft))
		_, _ = held.ReadFrom(r)
		_ = r.Close()
		return held.Bytes()
	}, nil
}

// ghShimPrint prints h's output, stdout first. A caller that stopped reading loses it, as bash's printf.
func ghShimPrint(d ghShimDeps, h ghShimHeld) {
	_, _ = d.files.Stdout.Write(h.out)
	_, _ = d.files.Stderr.Write(h.err)
}

// ghShimCall runs gh, conditionally when ghShimCond allows, and gives its exit code and whether a 304
// was served from the kept answer.
func ghShimCall(d ghShimDeps, ghPath string, args []string, every int) (int, bool) {
	if r, ok := ghShimCond(d, args); ok {
		if h, again := ghShimAnswer(d, ghPath, args, r, os.Getenv(EnvRate), every); !again {
			ghShimPrint(d, h)
			return h.code, h.free
		}
	}
	return ghShimRun(d, ghPath, args, d.files).Code, false
}

// ghShimAnswer runs gh api's args with -i and gives what a plain call of them prints, or true for an answer
// only a plain run gives whole (Outcome's Again). The reply's REST budget goes to the file rate. With r a
// conditional read's, it sends and keeps its ETag; the zero r keeps nothing.
func ghShimAnswer(d ghShimDeps, ghPath string, args []string, r ghShimRead, rate string, every int) (ghShimHeld, bool) {
	extra := []string{"-i"}
	if r.have {
		extra = append(extra, "-H", "If-None-Match: "+r.kept.ETag)
	}
	h := ghShimHold(d, ghPath, slices.Concat(args, extra))
	reply := ghshim.Reply(h.out)
	if reply.Code != "" {
		ghrate.File{Store: d.store, Path: rate}.KeepREST(reply.Rate, h.signal)
	}
	o := ghshim.Outcome(reply, ghshim.ReplyCall{
		Kept: r.have, Body: []byte(r.kept.Output), Paged: r.paged, Signal: h.signal, Exit: h.code,
	})
	if o.Again {
		if o.Mark && r.dir != "" {
			ghShimKeep(d, r, ghshim.Kept{}, every)
		}
		return ghShimHeld{}, true
	}
	if o.Keep && r.dir != "" {
		ghShimKeep(d, r, ghshim.Kept{ETag: reply.ETag, Output: string(o.Stdout)}, every)
	}
	h.out, h.code, h.free = o.Stdout, o.Exit, o.Free
	if !o.Stderr {
		h.err = nil
	}
	return h, false
}

// ghShimRead is a conditional read's call: its kept answers' folder and key, its kept answer and whether
// it pages.
type ghShimRead struct {
	dir, key string
	kept     ghshim.Kept
	have     bool // the file held a whole answer
	paged    bool
}

// ghShimCond gives the conditional read of args, and false for a plain call: the folder unset, a call
// CondArgs does not allow, a folder that cannot be made, or a file marked for many pages.
func ghShimCond(d ghShimDeps, args []string) (ghShimRead, bool) {
	dir := os.Getenv(EnvEtag)
	ok, paged := ghshim.CondArgs(args)
	if dir == "" || !ok || d.store.MkdirAll(dir) != nil {
		return ghShimRead{}, false
	}
	r := ghShimRead{dir: dir, key: ghshim.Key(os.Getenv("GH_HOST"), args), paged: paged}
	r.kept, r.have = ghshim.KeptRead(d.store, dir, r.key)
	if r.have && r.kept.ETag == "" {
		return ghShimRead{}, false
	}
	return r, true
}

// ghShimRun runs gh through Through with files. A gh, or an sh, that could not start gives ghShimCannotRun and
// its error on files's stderr.
func ghShimRun(d ghShimDeps, ghPath string, args []string, files iface.GhFiles) iface.GhExit {
	ran, err := d.through.Through(ghPath, args, files)
	if err != nil {
		ghShimSay(files.Stderr, "gh: "+err.Error())
		return iface.GhExit{Code: ghShimCannotRun}
	}
	return ran
}

// ghShimKeep writes kept as r's answer, then about one time in every prunes the folder. Best effort: a
// file not written costs only a later plain read.
func ghShimKeep(d ghShimDeps, r ghShimRead, kept ghshim.Kept, every int) {
	_ = ghshim.KeptWrite(d.store, r.dir, d.pid, r.key, kept)
	if d.chance(every, ghShimPruneSalt) {
		ghshim.KeptPrune(d.store, r.dir, clock.Real())
	}
}

// ghShimLog appends the line of gh's run h with args to the log, when one is named, then about one call in
// every trims it. A clock pin that cannot be read, or a log that cannot be written, loses the line and not
// the call.
func ghShimLog(d ghShimDeps, args []string, h ghShimHeld, every int) {
	log := os.Getenv(agentenv.SwarmGhLog)
	if log == "" {
		return
	}
	if line, err := ghshim.LogLine(ghshim.Call{
		Args: args, Caller: os.Getenv(agentenv.SwarmGhCaller), Agent: os.Getenv(agentenv.SwarmAgent),
		Via: os.Getenv(agentenv.SwarmGhVia), Free: h.free, Code: h.code,
	}); err == nil {
		_ = d.store.AppendLines(log, []string{line})
	}
	if d.chance(every, ghShimTrimSalt) {
		_ = ghshim.Trim(d.store, log, ghShimWhole(ghShimLogKeep, ghShimKeepDefault))
	}
}

// ghShimWhole is the variable name's value when it is a whole number above 0 with no sign or leading
// zero, as the bash shim's ^[1-9][0-9]*$ took it, else def.
func ghShimWhole(name string, def int) int {
	v := os.Getenv(name)
	n, err := strconv.Atoi(v)
	if err != nil || v[0] < '1' || v[0] > '9' {
		return def
	}
	return n
}

// ghShimChance reports, about one time in every, that this call draws: the clock's nanoseconds, the
// pid and salt, mixed by murmur3's finalizer, so a clock that ticks in microseconds (macOS) still
// spreads. ponytail: no random source, as math/rand is not on the wiring's imports; a real one if the
// trims bunch.
func ghShimChance(every int, salt uint64) bool {
	x := uint64(clock.Real().UnixNano()) + uint64(os.Getpid())<<32 + salt
	x ^= x >> 33
	x *= 0xff51afd7ed558ccd
	x ^= x >> 33
	return x%uint64(every) == 0
}

// ghShimSay prints the shim's own line on stderr.
func ghShimSay(stderr io.Writer, line string) {
	_, _ = io.WriteString(stderr, line+"\n")
}
