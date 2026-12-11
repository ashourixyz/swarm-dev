// Package boardsnap is the board snapshot a report reads from, moved to Go from bin/lib/board.sh's
// board_snapshot to board_snap_written. At its start a report reads every story, epic and HLD file
// and their board-state files once (Take). fm and get_fm then answer from that read for the rest of
// the report, so an edit another process makes during it shows only on the next report. A write the
// report's own process makes ends the snapshot (Written), so every later read sees it.
// Records gives the snapshot as board_snap_records' lines, which release.Reads' snapshot-first get_fm
// reads, so one snapshot can serve every reader of a Go next.
// Nothing runs it yet.
package boardsnap
