package main

import (
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/signing"
)

// signBlockedArgs is how many arguments _sign-blocked takes: <worktree>.
const signBlockedArgs = 1

// signNotBlocked is _sign-blocked's exit code for clear and unknown, as the inline program's exit 1.
const signNotBlocked = 1

// signBound is how long each program the probe runs (git, gpg, gpg-connect-agent, ssh-add,
// ssh-keygen) may take. One past it is killed with its process group, and the probe says unknown.
const signBound = 5 * time.Second

func init() {
	// The signer fixtures (tests/diff_fixtures_sign.sh) run it alone; the stall reads ask the probe in process.
	register("_sign-blocked", entry{needsFrame: true, run: func(c *call) int {
		return signBlocked(c, git.Repo{})
	}})
}

// signBlocked is the _sign-blocked entry, `binary_run _sign-blocked <worktree>`, which the signer
// fixtures run on their own; the stall reads ask signBlockedProbe in process (stall_reads.go). It prints
// blocked, clear or unknown, signBlockedProbe's verdict on <worktree>, and exits 0 only on blocked,
// signNotBlocked otherwise. With any other number of arguments it exits exitUsage with one line.
func signBlocked(c *call, repo iface.Repo) int {
	if len(c.args) != signBlockedArgs {
		return c.die(exitUsage, "_sign-blocked takes <worktree>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	verdict := signBlockedProbe(c, repo, c.args[0])
	// A stdout that fails to take the line leaves the same exit code, which is what bash reads beside it.
	_, _ = c.stdout.Write([]byte(string(verdict) + "\n"))
	if verdict != signing.Blocked {
		return signNotBlocked
	}
	return 0
}

// signBlockedProbe is signing.Probe's verdict on whether the signer git is set to use in worktree can
// sign its uncommitted work unprompted. The probe runs git and the signer programs through
// repo.RunSigner, each within signBound and in the caller's own folder, finds a bare program name with
// repo.LookPath, and asks whether a file exists with the store's Stat. It writes no file and takes no
// lock: the stall reads' SignHeld takes the sign lock.
func signBlockedProbe(c *call, repo iface.Repo, worktree string) signing.Verdict {
	return signing.Probe(worktree, signing.Funcs{
		Run: func(argv []string, dir string) (signing.Ran, error) {
			r, err := repo.RunSigner(iface.SignerCall{Dir: dir, Bound: signBound, Argv: argv})
			if err != nil {
				return signing.Ran{}, err
			}
			return signing.Ran{Code: r.Code, Stdout: []byte(r.Stdout), Cut: r.TimedOut}, nil
		},
		LookPath: repo.LookPath,
		Exists: func(path string) bool {
			_, err := c.store.Stat(path)
			return err == nil
		},
	})
}
