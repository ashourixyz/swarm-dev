// Package stepup holds step_up's rules (bin/lib/lifecycle.sh): the .step-up marker it writes and what
// a step-up that stopped after the old builder was closed does on its way out. Nothing runs it yet.
package stepup

import (
	"fmt"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// markerTmp is the suffix of the file Marker writes before it renames it over the marker.
const markerTmp = ".tmp"

// markerClosedLine is the line Marker adds once the old builder is closed, which internal/noagent's
// StepUpClosed reads.
const markerClosedLine = "closed"

// Marker is step_up_marker <file> <first> [closed]: it writes first (<trigger> <from> <to> <role>, then
// a stalled one's bg= test= sign=), then `pid <pid>`, then `closed` when closed is set, to <file>.tmp,
// and renames that over file, so a reader never sees half a marker. pid is the caller's: the
// dispatching swarm.sh's, whose ps line internal/noagent's StepUpRunning reads. When the write fails
// nothing is renamed, as the bash's && skips its mv; the error is the store's.
func Marker(st iface.Store, file, first string, pid int, closed bool) error {
	data := fmt.Sprintf("%s\npid %d\n", first, pid)
	if closed {
		data += markerClosedLine + "\n"
	}
	if err := st.WriteFile(file+markerTmp, []byte(data)); err != nil {
		return err
	}
	return st.Rename(file+markerTmp, file)
}
