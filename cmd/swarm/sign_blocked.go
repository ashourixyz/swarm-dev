package main

import (
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/signing"
)

// signBound is how long each program the probe runs (git, gpg, gpg-connect-agent, ssh-add,
// ssh-keygen) may take. One past it is killed with its process group, and the probe says unknown.
const signBound = 5 * time.Second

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
