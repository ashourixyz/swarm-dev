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
// and exits 0. gh runs with -i, its output and stderr to temp files in that folder, and Reply and
// Outcome decide what the caller sees: what a plain call would print. A many-page answer is run again
// plainly and its file marked, so later calls of it run plainly at once. About one keep in
// SWARM_GH_TRIM_EVERY prunes the folder (KeptPrune).
//
// The REST budget: with the budget file named (EnvRate), a conditional read whose reply names the
// core budget writes it there as the file's first line (ghrate's KeepREST).
//
// The log: with the log named (agentenv's SwarmGhLog), each call appends LogLine's line: time, agent,
// via, subcommand, budget, many and exit code, nothing past the subcommand and the API path. About one
// call in SWARM_GH_TRIM_EVERY trims the log to its newest SWARM_GH_LOG_KEEP lines (Trim). A log, kept
// file or budget file that cannot be written never fails the call.
package shim

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/ghrate"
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

// ghShimStore is the store the shim needs: SameFile for its refusal of itself and OpenOutput for gh's
// output on a conditional read. internal/adapter/store's Files is one.
type ghShimStore interface {
	iface.SameStore
	iface.OutputStore
}

// ghShimDeps are what one shim run reads and runs through.
type ghShimDeps struct {
	store   ghShimStore
	through iface.GhThrough
	files   iface.GhFiles // gh's stdin, stdout and stderr on a plain run, and the shim's own
	pid     int           // names the temp files in the kept answers' folder
	// chance reports, about one time in every, that this call trims or prunes; salt sets one draw apart
	// from the other.
	chance func(every int, salt uint64) bool
}

// Run is the shim for the shim at self, with gh's args: it runs gh with this process's stdin, stdout
// and stderr, and gives the code to exit with.
func Run(self string, args []string) int {
	return ghShim(ghShimDeps{
		store: store.Files{}, through: gh.Shim{}, pid: os.Getpid(), chance: ghShimChance,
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
		ghShimSay(d, err.Error())
		return ghShimNoGh
	}
	line, next := ghshim.Refuse(d.store, found, self, os.Getenv(ghShimDepth))
	if line != "" {
		ghShimSay(d, line)
		return ghShimRefused
	}
	_ = os.Setenv(ghShimDepth, strconv.Itoa(next)) // a valid name and value: it cannot fail
	every := ghShimWhole(ghShimTrimEvery, ghShimEveryDefault)
	code, free := ghShimCall(d, found, args, every)
	ghShimLog(d, ghshim.Call{
		Args: args, Caller: os.Getenv(agentenv.SwarmGhCaller), Agent: os.Getenv(agentenv.SwarmAgent),
		Via: os.Getenv(agentenv.SwarmGhVia), Free: free, Code: code,
	}, every)
	return code
}

// ghShimCall runs gh, conditionally when ghShimCond allows, and gives its exit code and whether a 304
// was served from the kept answer.
func ghShimCall(d ghShimDeps, ghPath string, args []string, every int) (int, bool) {
	r, ok := ghShimCond(d, args)
	if !ok {
		return ghShimRun(d, ghPath, args, d.files).Code, false
	}
	defer func() {
		_ = d.store.Remove(r.out) // best effort, as bash's rm -f: a prune deletes what is left
		_ = d.store.Remove(r.err)
	}()
	extra := []string{"-i"}
	if r.have {
		extra = append(extra, "-H", "If-None-Match: "+r.kept.ETag)
	}
	ran, ok := ghShimRunTo(d, ghPath, append(append([]string{}, args...), extra...), r)
	if !ok {
		return ghShimRun(d, ghPath, args, d.files).Code, false // no temp file: gh's redirect would fail it
	}
	out, _ := d.store.ReadFile(r.out) // a file gh could not leave reads as no output
	reply := ghshim.Reply(out)
	if reply.Code != "" {
		ghrate.File{Store: d.store, Path: os.Getenv(EnvRate)}.KeepREST(reply.Rate, ran.Signal)
	}
	o := ghshim.Outcome(reply, ghshim.ReplyCall{
		Kept: r.have, Body: []byte(r.kept.Output), Paged: r.paged, Signal: ran.Signal, Exit: ran.Code,
	})
	if o.Again {
		if o.Mark {
			ghShimKeep(d, r, ghshim.Kept{}, every)
		}
		return ghShimRun(d, ghPath, args, d.files).Code, false
	}
	_, _ = d.files.Stdout.Write(o.Stdout) // a caller that stopped reading loses it, as bash's printf
	if o.Stderr {
		if e, _ := d.store.ReadFile(r.err); len(e) > 0 {
			_, _ = d.files.Stderr.Write(e)
		}
	}
	if o.Keep {
		ghShimKeep(d, r, ghshim.Kept{ETag: reply.ETag, Output: string(o.Stdout)}, every)
	}
	return o.Exit, o.Free
}

// ghShimRead is a conditional read's call: its kept answers' folder and key, its kept answer, whether
// it pages, and the temp files gh -i's output and stderr go to.
type ghShimRead struct {
	dir, key string
	kept     ghshim.Kept
	have     bool // the file held a whole answer
	paged    bool
	out, err string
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
	tmp := filepath.Join(dir, "."+strconv.Itoa(d.pid))
	r.out, r.err = tmp+".out.tmp", tmp+".err.tmp"
	return r, true
}

// ghShimRunTo runs gh with args, its stdout and stderr to r's temp files, and false when either cannot
// be made.
func ghShimRunTo(d ghShimDeps, ghPath string, args []string, r ghShimRead) (iface.GhExit, bool) {
	out, err := ghShimOpen(d, r.out)
	if err != nil {
		return iface.GhExit{}, false
	}
	defer func() { _ = out.Close() }() // gh has ended and wrote its own copy; nothing is lost
	stderr, err := ghShimOpen(d, r.err)
	if err != nil {
		return iface.GhExit{}, false
	}
	defer func() { _ = stderr.Close() }()
	return ghShimRun(d, ghPath, args, iface.GhFiles{Stdin: d.files.Stdin, Stdout: out, Stderr: stderr}), true
}

// ghShimOpen opens path empty for gh's output, as a shell's > does.
func ghShimOpen(d ghShimDeps, path string) (*os.File, error) {
	w, err := d.store.OpenOutput(path, true)
	if err != nil {
		return nil, err
	}
	f, ok := w.(*os.File)
	if !ok {
		_ = w.Close()
		return nil, fmt.Errorf("the store opened %s as no file gh can hold", path)
	}
	return f, nil
}

// ghShimRun runs gh through Through with files. A gh, or an sh, that could not start gives ghShimCannotRun and
// its error on stderr.
func ghShimRun(d ghShimDeps, ghPath string, args []string, files iface.GhFiles) iface.GhExit {
	ran, err := d.through.Through(ghPath, args, files)
	if err != nil {
		ghShimSay(d, "gh: "+err.Error())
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

// ghShimLog appends c's line to the log, when one is named, then about one call in every trims it.
// A clock pin that cannot be read, or a log that cannot be written, loses the line and not the call.
func ghShimLog(d ghShimDeps, c ghshim.Call, every int) {
	log := os.Getenv(agentenv.SwarmGhLog)
	if log == "" {
		return
	}
	if line, err := ghshim.LogLine(c); err == nil {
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

// ghShimSay prints the shim's own line on its stderr.
func ghShimSay(d ghShimDeps, line string) {
	_, _ = io.WriteString(d.files.Stderr, line+"\n")
}
