// Package signing decides whether the signer git is set to use in a worktree can sign the
// worktree's uncommitted work without a prompt, rule for rule as panes.py's sign_blocked,
// gpg_blocked, signing_keygrip, ssh_fingerprint and ssh_blocked decided it. Probe gives blocked,
// clear or unknown. It reaches git and the signer programs only through the three funcs a caller
// passes in Funcs, over plain Go types.
package signing

import (
	"crypto/sha256"
	"encoding/base64"
	"os"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/pytext"
)

// Verdict is what Probe decides.
type Verdict string

// The three verdicts, as sign_blocked printed them.
const (
	// Blocked: the signer needs a passphrase or a key it does not have, so a commit would prompt.
	Blocked Verdict = "blocked"
	// Clear: gpgsign is off, the tree is clean, or the signer has what it needs.
	Clear Verdict = "clear"
	// Unknown: a call failed, ran past its bound, or the setup is one the probe does not read.
	Unknown Verdict = "unknown"
)

// Ran is what one run of a program gave: its exit code, its stdout as raw bytes, and whether the
// bound cut the run. Probe reads Stdout as Python's text mode did, so a caller passes the bytes
// as the program wrote them.
type Ran struct {
	Code   int
	Stdout []byte
	Cut    bool
}

// Funcs is how Probe reaches the machine.
type Funcs struct {
	// Run runs argv in dir with no stdin and its stderr dropped, and cuts it at a bound. Its error
	// says the program could not start. Probe always passes dir empty, so each call runs in the
	// caller's working directory, as sign_call ran it.
	Run func(argv []string, dir string) (Ran, error)
	// LookPath gives a bare program name's path on PATH, as shutil.which finds it. Its error says
	// there is none.
	LookPath func(name string) (string, error)
	// Exists reports whether a file is at path, following a symlink, as os.path.exists does.
	Exists func(path string) bool
}

// callerDir is the dir Probe passes Run: empty, the caller's working directory.
const callerDir = ""

// The exit codes the probe reads.
const (
	// exitOK: git config found the key; any other program succeeded.
	exitOK = 0
	// exitUnset: git config found no such key. ssh-add -L exits 1 too, for an agent with no keys
	// or a locked one.
	exitUnset = 1
)

// The values git config gives that the probe compares.
const (
	gitTrue       = "true"
	formatOpenPGP = "openpgp"
	formatSSH     = "ssh"
)

// programKeys is the --get-regexp pattern for the config keys that name the gpg git runs. git
// reads the pattern; the probe compiles no regexp.
const programKeys = `^gpg\.(openpgp\.)?program$`

// The programs the probe runs by name. gpg and gpg-connect-agent may come from git config instead.
const (
	gitProgram   = "git"
	gpgDefault   = "gpg"
	gpgAgent     = "gpg-connect-agent"
	sshKeygen    = "ssh-keygen"
	sshAdd       = "ssh-add"
	committerVar = "GIT_COMMITTER_IDENT"
)

// call is one run's exit code and its stdout as text.
type call struct {
	code int
	text string
}

// probe is one Probe of one worktree.
type probe struct {
	worktree string
	funcs    Funcs
}

// Probe decides whether the signer git is set to use in worktree can sign the worktree's
// uncommitted work unprompted. gpgsign off or a clean tree is clear before any signer call;
// gpg.format picks the rest: openpgp (the default) goes to gpg, ssh to ssh-add, and any other is
// unknown.
func Probe(worktree string, funcs Funcs) Verdict {
	p := probe{worktree: worktree, funcs: funcs}
	on := p.git("config", "--type=bool", "--get", "commit.gpgsign")
	if !foundOrUnset(on) {
		return Unknown
	}
	if pyStrip(on.text) != gitTrue {
		return Clear
	}
	st := p.git("status", "--porcelain")
	if st == nil || st.code != exitOK {
		return Unknown
	}
	if pyStrip(st.text) == "" {
		return Clear
	}
	format, key := p.git("config", "--get", "gpg.format"), p.git("config", "--get", "user.signingkey")
	if !foundOrUnset(format) || !foundOrUnset(key) {
		return Unknown
	}
	name := formatOpenPGP
	if format.code == exitOK {
		name = pyStrip(format.text)
	}
	// spec is user.signingkey, and set says git has one: Python's None is an unset key.
	spec, set := "", key.code == exitOK
	if set {
		spec = pyStrip(key.text)
		if spec == "" {
			return Unknown
		}
	}
	switch name {
	case formatOpenPGP:
		return p.gpgBlocked(spec, set)
	case formatSSH:
		return p.sshBlocked(spec, set)
	}
	return Unknown
}

// gpgBlocked runs the gpg git would (the last of gpg.program and gpg.openpgp.program, else gpg on
// PATH) and asks the gpg-connect-agent in its directory, never one on PATH, whether gpg-agent
// caches the passphrase of the (sub)key `gpg -u <spec>` signs with. With no spec set it is git's
// own: the committer's `Name <email>`.
func (p probe) gpgBlocked(spec string, set bool) Verdict {
	prog := p.git("config", "--type=path", "--get-regexp", programKeys)
	if !foundOrUnset(prog) {
		return Unknown
	}
	name := gpgDefault
	for _, line := range pySplitlines(prog.text) {
		if _, value, ok := strings.Cut(line, " "); ok {
			name = value
		}
	}
	gpg := ""
	if strings.Contains(name, "/") {
		// A relative program is joined to the worktree; an absolute one stays as it is, as
		// os.path.join drops the worktree. filepath.Join would keep both.
		gpg = pyJoin(p.worktree, name)
	} else if path, err := p.funcs.LookPath(name); err == nil {
		gpg = path
	}
	if !set {
		ident := p.git("var", committerVar)
		if ident != nil && ident.code == exitOK {
			spec = ident.text[:strings.LastIndex(ident.text, ">")+1]
		}
	}
	if gpg == "" || spec == "" {
		return Unknown
	}
	list := p.run(gpg, "--batch", "--no-autostart", "--with-colons", "--with-keygrip", "--list-secret-keys", "--", spec)
	if list == nil || list.code != exitOK {
		return Unknown
	}
	grip := signingKeygrip(list.text, spec)
	if grip == "" {
		return Unknown
	}
	// The agent's exit code is not read, as gpg_blocked did not read it: only its lines.
	info := p.run(pyJoin(pyDirname(gpg), gpgAgent), "--no-autostart", "KEYINFO "+grip, "/bye")
	if info == nil {
		return Unknown
	}
	return keyinfo(info.text, grip)
}

// The fields of gpg-agent's `S KEYINFO <keygrip> <type> <serial> <idstr> <cached> <protection>`.
const (
	infoGrip       = 2
	infoType       = 3
	infoCached     = 6
	infoProtection = 7
)

// The KEYINFO values the probe reads.
const (
	infoOnDisk     = "D"
	infoIsCached   = "1"
	infoClearKey   = "C"
	infoPassphrase = "P"
)

// keyinfo reads the first `S KEYINFO <grip>` line of the agent's reply: cached, or protection C
// (no passphrase), signs; a key on disk (D) that is protected (P) and not cached needs a prompt.
// Anything else, and no such line, is unknown.
func keyinfo(text, grip string) Verdict {
	// Both keygrips upper-cased and compared, as Python's .upper() == did. strings.EqualFold folds
	// case by other rules, which differ from upper() on a few non-ASCII letters.
	want := strings.ToUpper(grip)
	for _, line := range pySplitlines(text) {
		f := pyFields(line)
		if len(f) <= infoProtection || f[0] != "S" || f[1] != "KEYINFO" || strings.ToUpper(f[infoGrip]) != want {
			continue
		}
		if f[infoCached] == infoIsCached || f[infoProtection] == infoClearKey {
			return Clear
		}
		if f[infoType] == infoOnDisk && f[infoProtection] == infoPassphrase {
			return Blocked
		}
		return Unknown
	}
	return Unknown
}

// The fields of gpg's --with-colons lines that signingKeygrip reads.
const (
	colValidity = 1
	colKeyID    = 4
	colCreated  = 5
	// colValue holds a fpr line's fingerprint and a grp line's keygrip.
	colValue = 9
	colCaps  = 11
	// colToken is # for a stub: a secret key that is not on this machine.
	colToken = 14
)

// The --with-colons values signingKeygrip reads.
const (
	recPrimary  = "sec"
	recSubkey   = "ssb"
	recFpr      = "fpr"
	recGrip     = "grp"
	capSign     = "s"
	tokenStub   = "#"
	exactSuffix = "!"
)

// unusable are the validity values of a key that cannot sign: revoked, expired, invalid.
var unusable = []string{"r", "e", "i"}

// key is one sec or ssb record of a listing, with the fpr and grp lines that follow it.
type key struct {
	// ids is the key ID, then each fingerprint, upper-cased.
	ids []string
	// grip is the first grp line's keygrip, and gripSet says one was read, even an empty one.
	grip    string
	gripSet bool
	// created is the creation time's decimal digits, "0" when the field is not digits.
	created string
	// sign: s among its own capabilities, not revoked, expired or invalid, and not a stub.
	sign bool
}

// signingKeygrip gives the keygrip of the (sub)key `gpg -u <spec>` signs with, from gpg's
// --with-colons --with-keygrip --list-secret-keys listing of spec. With spec ending ! it is the
// (sub)key spec names; else, in the first key that has one, the newest usable signing subkey, else
// the primary when it can sign. It is empty when none can sign.
func signingKeygrip(listing, spec string) string {
	exact := ""
	if strings.HasSuffix(spec, exactSuffix) {
		exact = strings.ToUpper(trimHexPrefix(strings.TrimSuffix(spec, exactSuffix)))
	}
	for _, keys := range keyBlocks(listing) {
		var k *key
		if exact != "" {
			k = named(keys, exact)
		} else {
			k = newest(keys)
		}
		if k != nil && k.sign && k.grip != "" {
			return k.grip
		}
	}
	return ""
}

// keyBlocks parses a listing into one block per sec line, each the keys in its order. A sec line
// too short to read still starts a block; an ssb, fpr or grp line before any sec is dropped.
func keyBlocks(listing string) [][]*key {
	var blocks [][]*key
	for _, line := range pySplitlines(listing) {
		f := strings.Split(line, ":")
		if f[0] == recPrimary {
			blocks = append(blocks, nil)
		}
		last := len(blocks) - 1
		switch {
		case (f[0] == recPrimary || f[0] == recSubkey) && last >= 0 && len(f) > colToken:
			blocks[last] = append(blocks[last], &key{
				ids:     []string{strings.ToUpper(f[colKeyID])}, // outcome-scan: ok gpg's --with-colons listing on stdout, not a row of events.tsv
				created: digitsOrZero(f[colCreated]),
				sign:    strings.Contains(f[colCaps], capSign) && !slices.Contains(unusable, f[colValidity]) && f[colToken] != tokenStub,
			})
		case (f[0] == recFpr || f[0] == recGrip) && last >= 0 && len(blocks[last]) > 0 && len(f) > colValue:
			k := blocks[last][len(blocks[last])-1]
			if f[0] == recFpr {
				k.ids = append(k.ids, strings.ToUpper(f[colValue]))
			} else if !k.gripSet {
				k.grip, k.gripSet = f[colValue], true
			}
		}
	}
	return blocks
}

// named is the first key one of whose non-empty IDs ends with exact. A suffix, not equality: that is
// gpg's own rule for a key ID, so a short or long ID names the key its fingerprint ends with.
func named(keys []*key, exact string) *key {
	for _, k := range keys {
		for _, id := range k.ids {
			if id != "" && strings.HasSuffix(id, exact) {
				return k
			}
		}
	}
	return nil
}

// newest is the newest subkey that can sign, the first of those created last; with none, the
// primary when it can sign; else nil.
func newest(keys []*key) *key {
	var pick *key
	if len(keys) > 1 {
		for _, k := range keys[1:] {
			if k.sign && (pick == nil || decimalLess(pick.created, k.created)) {
				pick = k
			}
		}
	}
	if pick != nil {
		return pick
	}
	if len(keys) > 0 && keys[0].sign {
		return keys[0]
	}
	return nil
}

// sshBlocked is blocked when key is a public key (a key:: literal, an ssh- one git reads as key::,
// or a .pub path, fingerprinted by ssh-keygen -l) that ssh-add -L, on SSH_AUTH_SOCK, does not list
// (exit 0, or 1 for an empty or locked agent); clear when it lists it. It is unknown when ssh-add
// reaches no agent (any other exit), and for a .pub not listed with a file at its private key path
// (the path without -cert.pub or .pub), which ssh-keygen -Y sign falls back to and which signs
// unprompted when it has no passphrase. That file is only checked to exist, through Exists, never
// opened. A private key file as key is unknown for the same reason. gpg.ssh.program and ssh-keygen
// -Y sign never run.
func (p probe) sshBlocked(key string, set bool) Verdict {
	if !set {
		return Unknown
	}
	want, private := "", ""
	switch {
	case strings.HasPrefix(key, "key::") || strings.HasPrefix(key, "ssh-"):
		if f := pyFields(strings.TrimPrefix(key, "key::")); len(f) > 1 {
			want = fingerprint(f[1])
		}
	case strings.HasSuffix(key, ".pub"):
		path := pyJoin(p.worktree, expandUser(key))
		fp := p.run(sshKeygen, "-l", "-E", "sha256", "-f", path)
		if fp != nil && fp.code == exitOK {
			if f := pyFields(fp.text); len(f) > 1 && strings.HasPrefix(f[1], fingerprintPrefix) {
				want = f[1]
			}
		}
		private = privatePath(path)
	default:
		return Unknown
	}
	if want == "" {
		return Unknown
	}
	listed := p.run(sshAdd, "-L")
	if !foundOrUnset(listed) {
		return Unknown
	}
	for _, line := range pySplitlines(listed.text) {
		if f := pyFields(line); len(f) > 1 && fingerprint(f[1]) == want {
			return Clear
		}
	}
	if private != "" && p.funcs.Exists(private) {
		return Unknown
	}
	return Blocked
}

// fingerprintPrefix starts each OpenSSH SHA256 fingerprint.
const fingerprintPrefix = "SHA256:"

// fingerprint is OpenSSH's SHA256 fingerprint of a base64 public key blob, as ssh-keygen -l prints
// it; empty when blob is not base64. Go's decoder skips \r and \n, where Python's strict decode
// refuses them, so a blob with either is refused here first.
func fingerprint(blob string) string {
	if strings.ContainsAny(blob, "\r\n") {
		return ""
	}
	raw, err := base64.StdEncoding.DecodeString(blob)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return fingerprintPrefix + base64.RawStdEncoding.EncodeToString(sum[:])
}

// privatePath is a .pub path's private key path: the path without -cert.pub, else without .pub.
func privatePath(path string) string {
	if strings.HasSuffix(path, "-cert.pub") {
		return strings.TrimSuffix(path, "-cert.pub")
	}
	return strings.TrimSuffix(path, ".pub")
}

// expandUser is os.path.expanduser for a ~ or ~/ path, from HOME. A ~user path, and a ~ path while
// HOME is unset, stay as they are: Python reads the password database for those, and a rules
// package reads no file.
func expandUser(path string) string {
	if !strings.HasPrefix(path, "~") {
		return path
	}
	end := len(path)
	if i := strings.Index(path[1:], "/"); i >= 0 {
		end = i + 1
	}
	if end != 1 {
		return path
	}
	home, ok := os.LookupEnv("HOME")
	if !ok {
		return path
	}
	if expanded := strings.TrimRight(home, "/") + path[end:]; expanded != "" {
		return expanded
	}
	return "/"
}

// run runs argv as sign_call did: nil when it cannot start or the bound cut it, else its exit code
// and its stdout read as Python's text mode reads it.
func (p probe) run(argv ...string) *call {
	r, err := p.funcs.Run(argv, callerDir)
	if err != nil || r.Cut {
		return nil
	}
	return &call{code: r.Code, text: textMode(pytext.DecodeReplace(r.Stdout))}
}

// git runs git in the worktree, taking no optional locks.
func (p probe) git(args ...string) *call {
	return p.run(append([]string{gitProgram, "--no-optional-locks", "-C", p.worktree}, args...)...)
}

// foundOrUnset says c ran and exited 0 or 1: git config's found and not set, or ssh-add's listed
// and empty. nil, a call that did not run to its end, is neither.
func foundOrUnset(c *call) bool {
	return c != nil && (c.code == exitOK || c.code == exitUnset)
}

// textMode makes \r\n and a lone \r into \n, as Python's text mode reads a program's output.
func textMode(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

// lineBreaks are the breaks Python's str.splitlines splits at; \r\n is one break.
const lineBreaks = "\n\r\v\f\x1c\x1d\x1e\u0085\u2028\u2029"

// pySplitlines is Python's str.splitlines(): s cut at each line break, with no empty line after a
// last break.
func pySplitlines(s string) []string {
	var lines []string
	start := 0
	for i := 0; i < len(s); {
		r, w := utf8.DecodeRuneInString(s[i:])
		if !strings.ContainsRune(lineBreaks, r) {
			i += w
			continue
		}
		lines = append(lines, s[start:i])
		i += w
		if r == '\r' && i < len(s) && s[i] == '\n' {
			i++
		}
		start = i
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}

// pySpace is what Python's str.isspace takes as whitespace: Go's unicode.IsSpace and the four
// separators 0x1c to 0x1f.
func pySpace(r rune) bool {
	return unicode.IsSpace(r) || r >= 0x1c && r <= 0x1f
}

// pyFields is Python's str.split(): s cut at each run of whitespace.
func pyFields(s string) []string {
	return strings.FieldsFunc(s, pySpace)
}

// pyStrip is Python's str.strip(): s without its leading and trailing whitespace.
func pyStrip(s string) string {
	return strings.TrimFunc(s, pySpace)
}

// pyJoin is os.path.join(a, b): b alone when it is absolute, else b after a and a slash, with no
// slash added after an empty a or one that ends with a slash. Unlike filepath.Join, it cleans
// nothing.
func pyJoin(a, b string) string {
	switch {
	case strings.HasPrefix(b, "/"):
		return b
	case a == "" || strings.HasSuffix(a, "/"):
		return a + b
	}
	return a + "/" + b
}

// pyDirname is os.path.dirname(p): p up to its last slash, with the slashes it ends with dropped
// unless it is all slashes.
func pyDirname(p string) string {
	head := p[:strings.LastIndex(p, "/")+1]
	if strings.Trim(head, "/") != "" {
		head = strings.TrimRight(head, "/")
	}
	return head
}

// trimHexPrefix drops one leading 0x or 0X, as re.sub("^0[xX]", "", s) does.
func trimHexPrefix(s string) string {
	if len(s) >= 2 && s[0] == '0' && (s[1] == 'x' || s[1] == 'X') {
		return s[2:]
	}
	return s
}

// digitsOrZero is s when it is a non-empty run of ASCII digits, else "0": Python's
// int(s) if s.isdigit() else 0, for the digits gpg prints.
func digitsOrZero(s string) string {
	if s == "" || strings.ContainsFunc(s, func(r rune) bool { return r < '0' || r > '9' }) {
		return "0"
	}
	return s
}

// decimalLess compares two runs of ASCII digits by their value, at any length.
func decimalLess(a, b string) bool {
	a, b = strings.TrimLeft(a, "0"), strings.TrimLeft(b, "0")
	if len(a) != len(b) {
		return len(a) < len(b)
	}
	return a < b
}
