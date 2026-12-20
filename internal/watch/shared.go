package watch

// The machine-wide poll cache's folder for one gh host, login and config folder. Watches started from
// two boards under one login share it. Two hosts, two logins, or one login under two config folders
// (which may hold two tokens with different grants) share nothing.

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	// sharedUserLine starts a host's active login in gh's hosts.yml: four spaces in, as gh writes it. A
	// user: line deeper in, such as one under users:, is not it.
	sharedUserLine = "    user: "
	// sharedConfigHex is how many hex characters of the config folder's sha256 the folder's name keeps.
	sharedConfigHex = 12
)

var (
	// sharedHost is a host as lowercase DNS labels, so no . or .. level and no / reaches the path.
	sharedHost = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*$`)
	// sharedLogin is a GitHub login: no /, no dot and no space, so it is one plain path level.
	sharedLogin = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*$`)
)

// SharedDir gives root/<host>/<login>-<c>: host lowercased, as gh does; login the value of the one
// user: line four spaces in inside hosts' <host>: block; c the first 12 hex characters of the sha256 of
// config, the gh config folder hosts came from. It gives "" when root is "", the block or its user: line
// is missing, or the host or login fails its check. It reads no other key of hosts, so a token beside
// user: never reaches its return.
func SharedDir(root, host, config string, hosts []byte) string {
	host = strings.ToLower(host)
	if root == "" || !sharedHost.MatchString(host) {
		return ""
	}
	login := sharedUser(host, hosts)
	if !sharedLogin.MatchString(login) {
		return ""
	}
	sum := sha256.Sum256([]byte(config))
	return filepath.Join(root, host, login+"-"+hex.EncodeToString(sum[:])[:sharedConfigHex])
}

// sharedUser gives the value of the user: line four spaces in inside host's block of hosts, or "" when
// the block has none or more than one. A block runs from its `<host>:` line at the left margin to the
// next line there.
func sharedUser(host string, hosts []byte) string {
	in, user, n := false, "", 0
	for line := range strings.SplitSeq(string(hosts), "\n") {
		if line != "" && line[0] != ' ' {
			in = line == host+":"
			continue
		}
		if v, ok := strings.CutPrefix(line, sharedUserLine); in && ok {
			user, n = v, n+1
		}
	}
	if n != 1 {
		return ""
	}
	return user
}
