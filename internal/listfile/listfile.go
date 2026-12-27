// Package listfile decides which files are the append-only list files: the files most Go-port PRs
// only add rows to. Two rules read it. swarm.sh merge resolves a base conflict in one by keeping both
// sides (internal/merge's Union, which the binary's _base-update runs as its resolver). The clash rule
// (touchesrows.Overlap) lets two stories that both name one build at once, as merge keeps both
// sides of what they add. Both read Set, so the two cannot drift. touchesrows' comparison
// test holds Set to its recorded answer in internal/touchesrows/testdata/py/text.json, which a change
// to Set changes too. bin/lib/touches_rows.py's Python copy is run by tests alone.
package listfile

import "strings"

// Rule is a set of list files: each path in Names, and each file right under a Dir folder whose
// name ends in that Dir's Ext.
type Rule struct {
	Names []string
	Dirs  []Dir
}

// Dir is a folder whose files are list files when their names end in Ext. Dir ends in /, and a file
// in a folder below it is not one.
type Dir struct {
	Dir, Ext string
}

// Set is the list files: a .tsv file right under docs/port/, tests/nopy_list.txt,
// tests/speed_list.txt and scripts/test-map.tsv.
var Set = Rule{
	Names: []string{"tests/nopy_list.txt", "tests/speed_list.txt", "scripts/test-map.tsv"},
	Dirs:  []Dir{{Dir: "docs/port/", Ext: ".tsv"}},
}

// Is reports whether path, relative to its repo's root, is one of Set's list files.
func Is(path string) bool {
	return Set.Has(path)
}

// Has reports whether path is one of r's list files. The path is compared as it is written: no ./
// is dropped and nothing is cleaned.
func (r Rule) Has(path string) bool {
	for _, n := range r.Names {
		if path == n {
			return true
		}
	}
	for _, d := range r.Dirs {
		if rest, ok := strings.CutPrefix(path, d.Dir); ok && strings.HasSuffix(rest, d.Ext) && !strings.Contains(rest, "/") {
			return true
		}
	}
	return false
}
