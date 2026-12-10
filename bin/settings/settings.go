// Package settings carries this folder's setting files into the Go binary. bin/swarm.sh reads the
// same files from disk, through the binary's _settings-load, so a setting is added once, in a file of
// its own, and two PRs that each add one touch no shared line.
//
// Each setting is a file named <NNN>-<key>, read in name order: that order is the order
// `swarm.sh config` prints the settings in. A new setting takes a number that puts it where it
// belongs. It holds three lines:
//
//	default: <the value with no config line>
//	check: positive | non-negative | one of <word> <word>... | code
//	row: | `<key>` | <default as the docs say it> | <what it does> |
//
// `code` means load_config, and internal/config's check, have an arm of their own for the key.
// `row` is the setting's line in the table `swarm.sh config --table` prints.
package settings

import "embed"

// Files is every setting's file, at its own name.
//
//go:embed [0-9][0-9][0-9]-*
var Files embed.FS
