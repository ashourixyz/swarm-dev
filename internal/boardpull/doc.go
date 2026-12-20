// Package boardpull holds reconcile's fast-forward pull of the main checkout (pull.go), and the rules it
// decides with which of the user's uncommitted board edits it may move into board state before the pull
// checks the file out (keys.go). Each git call runs through iface.Repo under the bound its caller gives,
// and each file and board-state read through iface.Store. cmd/swarm/pull_board.go runs it. The comments
// name the bash it was ported from (bin/lib/lifecycle.sh's keys_only, key_moves, keys_meet_base,
// keys_to_state, blob_of, put_back, board_story and pull_board_repo), which is gone but for pull_board_repo,
// the line that runs the entry.
package boardpull
