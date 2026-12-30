package main

// pull_forward.go is what merge's pull forward (merge_checks.go) runs internal/merge's PullForward with: the
// git it reads through, and the text its answer is handed on as.

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// pullForwardTell starts the line that says the worktree was left as it is, and why; the message for
// the builder follows it.
const pullForwardTell = "tell: "

// pullForwardRepo is the git a pull forward runs through, its group killed whole at its bound or stop's end.
func pullForwardRepo(stop context.Context) iface.Repo { return git.Repo{Group: true, Stop: stop} }

// pullForwardPrint writes r as DirectPullForward reads it: nothing, the pulled: line, or the tell: line and
// the message.
func pullForwardPrint(w io.Writer, r merge.PullForwardResult) error {
	var err error
	switch {
	case r.Pulled != "":
		_, err = fmt.Fprintln(w, r.Pulled)
	case r.Why != "":
		_, err = io.WriteString(w, pullForwardTell+r.Why+"\n"+strings.Join(r.Tell, "\n")+"\n")
	}
	return err
}
