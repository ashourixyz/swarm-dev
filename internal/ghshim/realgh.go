package ghshim

import (
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// ShimDepthMax is how many shims may run inside one another before the next refuses.
const ShimDepthMax = 4

// depthRE is the shim-depth value the shim takes; any other reads as 0.
var depthRE = regexp.MustCompile(`^[0-9]{1,3}$`)

// ErrNoGh is the shim's exit-127 line: no gh on PATH but a gh-shim folder's.
var ErrNoGh = errors.New("gh: command not found (no gh on PATH besides swarm-dev's gh-shim)")

// RealGh gives <folder>/gh for the first folder on path (a PATH value) that is not empty, does not
// end /gh-shim (one trailing slash aside) and holds a gh that is executable and not a folder, as
// bin/gh-shim/gh's loop finds it. Every gh-shim folder is skipped, an older version's too, so two
// shims never call each other. Executable is any x bit of the gh's mode, its symlinks followed, the
// nearest a Stat gives to bash's -x. With none it gives ErrNoGh.
func RealGh(s iface.Store, path string) (string, error) {
	// bash reads PATH with read -r, which stops at the first newline.
	path, _, _ = strings.Cut(path, "\n")
	for _, d := range strings.Split(path, ":") {
		if d == "" || strings.HasSuffix(strings.TrimSuffix(d, "/"), "/gh-shim") {
			continue
		}
		gh := d + "/gh"
		info, err := s.Stat(gh)
		if err != nil || info.IsDir() || info.Mode().Perm()&0o111 == 0 {
			continue
		}
		return gh, nil
	}
	return "", ErrNoGh
}

// Refuse gives the shim's exit-1 line for found, the gh RealGh gave, or "" when the shim may run
// it, and the depth the shim exports for the gh it starts. self is the shim's own path. It refuses
// a found that is self, both stated with symlinks followed (bash's -ef), which a copy of the shim
// outside a gh-shim folder finds, and a depth of ShimDepthMax or more, which stops one shim that
// finds another. depth is the shim-depth variable's value: 1 to 3 digits, else 0. bash reads a
// leading 0 as octal and dies, with exit 1, on 08 or 09; read in decimal, each of those refuses too,
// and no other value moves across ShimDepthMax.
func Refuse(s iface.SameStore, found, self, depth string) (line string, next int) {
	if s.SameFile(found, self) {
		return "gh: the next gh on PATH, " + strings.TrimSuffix(found, "/gh") + ", is this shim itself (" + self +
			"); put the real gh on PATH after it", 0
	}
	if !depthRE.MatchString(depth) {
		depth = "0"
	}
	n, _ := strconv.Atoi(depth) // depthRE leaves only digits
	if n >= ShimDepthMax {
		return "gh: shims are running inside one another " + depth + " deep; the gh found, " + found +
			", is another shim. Put the real gh on PATH", 0
	}
	return "", n + 1
}
