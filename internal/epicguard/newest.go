package epicguard

import (
	"fmt"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// NewestTag is `newest_tag <ref>` (bin/lib/board.sh) for callers outside the gate, such as retro's
// default tag: the highest x.y.z among the v<x.y.z> tags in the clone at dir that ref contains, or ""
// for none. It runs stageNewestTag, the one Go copy, so the two can never differ, and reads what git
// printed whether or not git exited 0, as the bash does. The error is for a git that could not start
// or ran past stageGitBound, whose list may be cut short: the gate reads past it, and a caller that
// must not take an older tag for the newest checks it.
func NewestTag(repo iface.Repo, dir, ref string) (string, error) {
	r := &newestRepo{Repo: repo}
	v := stageNewestTag(r, dir, ref)
	return v, r.err
}

// newestRepo is repo with each git that could not start or ran past its bound kept as err.
type newestRepo struct {
	iface.Repo
	err error
}

func (r *newestRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	res, err := r.Repo.Run(call)
	switch {
	case err != nil:
		r.err = fmt.Errorf("git %s in %s could not start: %w", strings.Join(call.Args, " "), call.Dir, err)
	case res.TimedOut:
		r.err = fmt.Errorf("git %s in %s ran past %d s", strings.Join(call.Args, " "), call.Dir, int(call.Bound/time.Second))
	}
	return res, err
}
