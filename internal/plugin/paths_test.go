package plugin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// latestURLCase is the LATEST_URL line on one marketplace and override value.
type latestURLCase struct {
	Why         string `json:"why"`
	Marketplace string `json:"marketplace"`
	Override    string `json:"override"`
	Want        string `json:"want"`
}

// layoutEntry is one path under a release_path case's root: kind exec is a 0755 file, file a 0644 one,
// and dir a folder.
type layoutEntry struct {
	Path string `json:"path"`
	Kind string `json:"kind"`
}

// releasePathCase is release_path on one new bin, beside upgrade_path's answer on the same PATH.
type releasePathCase struct {
	Why         string `json:"why"`
	NewBin      string `json:"new_bin"`
	UpgradePath string `json:"upgrade_path"`
	Want        string `json:"want"`
}

// pathsLayout makes layout under a new temp folder and returns that folder.
func pathsLayout(t *testing.T, layout []layoutEntry) string {
	t.Helper()
	root := t.TempDir()
	for _, e := range layout {
		p := filepath.Join(root, e.Path)
		if e.Kind == "dir" {
			if err := os.MkdirAll(p, 0o755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		mode := os.FileMode(0o644)
		if e.Kind == "exec" {
			mode = 0o755
		}
		if err := os.WriteFile(p, nil, mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(p, mode); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// TestLatestURLAsLatestURLLine: on each recorded case, LatestURL gives what LATEST_URL held. If someone
// gives prerelease to swarm-dev, or to a marketplace that only starts with swarm-dev-pre, or lets an
// empty override win, the case for it goes red.
func TestLatestURLAsLatestURLLine(t *testing.T) {
	for _, c := range installReadRecord(t).LatestURL {
		t.Run(c.Why, func(t *testing.T) {
			if got := LatestURL(c.Marketplace, c.Override); got != c.Want {
				t.Errorf("LatestURL(%q, %q) gives %q; LATEST_URL held %q", c.Marketplace, c.Override, got, c.Want)
			}
		})
	}
}

// TestReleasePathAsReleasePathAnswered: on each recorded case, ReleasePath over upgrade_path's answer
// gives what release_path printed. If someone keeps a gh-shim, drops a folder that is not one, puts the
// new bin anywhere but first, or joins empty entries otherwise, the case for it goes red.
func TestReleasePathAsReleasePathAnswered(t *testing.T) {
	r := installReadRecord(t)
	root := pathsLayout(t, r.Layout)
	for _, c := range r.ReleasePath {
		t.Run(c.Why, func(t *testing.T) {
			at := func(s string) string { return strings.ReplaceAll(s, installRootMark, root) }
			got := strings.ReplaceAll(ReleasePath(store.Files{}, at(c.UpgradePath), at(c.NewBin)), root, installRootMark)
			if got != c.Want {
				t.Errorf("ReleasePath gives %q; release_path printed %q", got, c.Want)
			}
		})
	}
}
