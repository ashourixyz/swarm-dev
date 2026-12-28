# shellcheck shell=bash
# binary.sh — only sources bin/binary.sh, where this file's functions live now, for whatever still names
# this path: a base's script run against this tree, or a test that sources bin/lib. retired-bin-lib-gone
# deletes it with the rest of bin/lib.
# shellcheck source=bin/binary.sh
source "${BASH_SOURCE[0]%/*}/../binary.sh"
