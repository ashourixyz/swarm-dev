package watch

import (
	"strings"
	"testing"
)

// sharedTestConfig is the gh config folder the cases read hosts.yml from, and sharedTestHash the first
// 12 hex characters of its sha256, written out (printf %s /home/u/.config/gh | shasum -a 256), so a
// change to the hash goes red.
const (
	sharedTestConfig = "/home/u/.config/gh"
	sharedTestHash   = "86bf4f426274"
)

// sharedTestHosts is a hosts.yml as gh 2.40 and later writes it with no keyring: a users: map whose
// entries hold a token, the active login's user: line, and a token beside it, then another host.
const sharedTestHosts = `github.com:
    users:
        other:
            oauth_token: other-secret
    git_protocol: https
    oauth_token: secret-value
    user: tester
ghe.example.com:
    user: enterprise
`

// If SharedDir took a user: line from another host's block, from under users:, or from past the
// block's end, or let a host or login through that adds or climbs a path level, the folder would be
// another login's or outside root, and a case here goes red. If it stopped lowercasing the host, the
// uppercase case does; if it dropped root's check, the empty root case does.
func TestSharedDirReadsOneLoginInOneHostsBlock(t *testing.T) {
	for _, c := range []struct {
		name, root, host, hosts, want string
	}{
		{"a well-formed hosts.yml", "/r", "github.com", sharedTestHosts, "/r/github.com/tester-" + sharedTestHash},
		{"another host's block", "/r", "ghe.example.com", sharedTestHosts, "/r/ghe.example.com/enterprise-" + sharedTestHash},
		{"an uppercase host reads the lowercase block", "/r", "GitHub.COM", sharedTestHosts, "/r/github.com/tester-" + sharedTestHash},
		{"no user: line", "/r", "github.com", "github.com:\n    git_protocol: https\n", ""},
		{"a user: line only under users:", "/r", "github.com", "github.com:\n    users:\n        user: tester\n", ""},
		{"a user: line past the block's end", "/r", "github.com", "github.com:\n    git_protocol: https\nx:\n    user: tester\n", ""},
		{"two user: lines", "/r", "github.com", "github.com:\n    user: tester\n    user: other\n", ""},
		{"only another host's block", "/r", "github.com", "ghe.example.com:\n    user: tester\n", ""},
		{"a host of .", "/r", ".", ".:\n    user: tester\n", ""},
		{"a host of ..", "/r", "..", "..:\n    user: tester\n", ""},
		{"a host of .x", "/r", ".x", ".x:\n    user: tester\n", ""},
		{"a host of a/b", "/r", "a/b", "a/b:\n    user: tester\n", ""},
		{"a login holding /", "/r", "github.com", "github.com:\n    user: a/b\n", ""},
		{"a login of ..", "/r", "github.com", "github.com:\n    user: ..\n", ""},
		{"a login holding ..", "/r", "github.com", "github.com:\n    user: a..b\n", ""},
		{"a login holding a space", "/r", "github.com", "github.com:\n    user: te ster\n", ""},
		{"root empty", "", "github.com", sharedTestHosts, ""},
	} {
		if got := SharedDir(c.root, c.host, sharedTestConfig, []byte(c.hosts)); got != c.want {
			t.Errorf("%s: SharedDir = %q, want %q", c.name, got, c.want)
		}
	}
}

// If SharedDir, or the reader of the login under it, returned any other line of the block, the token
// gh keeps beside user: on a machine with no keyring would reach the folder's path, and this goes red.
func TestSharedDirKeepsTheTokenOut(t *testing.T) {
	for _, got := range []string{
		SharedDir("/r", "github.com", sharedTestConfig, []byte(sharedTestHosts)),
		sharedUser("github.com", []byte(sharedTestHosts)),
	} {
		if got == "" || strings.Contains(got, "secret") {
			t.Errorf("got %q, want a login with no token in it", got)
		}
	}
}

// If the folder's name left out the config folder, one login under two config folders, which may hold
// two tokens with different grants, would share a folder, and this goes red.
func TestSharedDirSplitsConfigFolders(t *testing.T) {
	a := SharedDir("/r", "github.com", sharedTestConfig, []byte(sharedTestHosts))
	b := SharedDir("/r", "github.com", "/other/gh", []byte(sharedTestHosts))
	if a == "" || a == b {
		t.Errorf("two config folders gave %q and %q, want two folders", a, b)
	}
	if want := "/r/github.com/tester-6b9e5480a186"; b != want {
		t.Errorf("SharedDir for /other/gh = %q, want %q", b, want)
	}
}
