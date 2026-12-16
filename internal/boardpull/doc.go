// Package boardpull holds reconcile's fast-forward pull of the main checkout, bin/lib/lifecycle.sh's
// pull_board_repo, and the rules it decides with which of the user's uncommitted board edits it may
// move into board state before the pull checks the file out (keys.go: keys_only, key_moves,
// keys_meet_base and board_story). Each git call runs through iface.Repo under the bound its caller
// gives, and each file and board-state read through iface.Store. Nothing runs it yet.
package boardpull
