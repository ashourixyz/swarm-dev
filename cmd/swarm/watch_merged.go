package main

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// watchMergedGhBound bounds one read of a PR's state, so a hung gh cannot stall the watch's poll.
const watchMergedGhBound = 30 * time.Second

// watchMergedFilter is the read's -q filter: merged for a merged PR, else the PR's state (open or
// closed), as watch.Merged takes it.
const watchMergedFilter = `if .merged_at then "merged" else .state end`

// watchMergedState reads PR <n> of <repo> with gh api through host, within watchMergedGhBound: its
// filter's answer, or false when gh did not start, was cut short or failed. It is the watch entry's
// merged read (watch.go), which a scoped watch's poll makes for a PR it saw open that left the list.
func watchMergedState(host iface.CodeHost, repo string, n int) (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), watchMergedGhBound)
	defer cancel()
	res := host.Run(ctx, "api", "repos/"+repo+"/pulls/"+strconv.Itoa(n), "-q", watchMergedFilter)
	if res.NoStart != nil || res.CutShort || res.Signal != 0 || res.Exit != 0 {
		return "", false
	}
	return strings.TrimSpace(string(res.Stdout)), true
}
