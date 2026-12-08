package signing

import (
	"encoding/base64"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
)

// wt is the worktree every scene probes.
const wt = "/wt"

// errNoProgram is what the fake Run gives for an argv no reply is set for: a program that cannot
// start.
var errNoProgram = errors.New("no such program")

// fake answers Probe's three funcs from tables, and records each call.
type fake struct {
	t *testing.T
	// replies is each argv's run, by the argv joined with spaces.
	replies map[string]Ran
	// paths is LookPath's table; a name not in it is not found.
	paths map[string]string
	// files is the paths Exists says are there.
	files map[string]bool
	// calls, looked and checked are the argvs Run got, the names LookPath got and the paths
	// Exists got, in order.
	calls, looked, checked []string
}

func (f *fake) funcs() Funcs {
	return Funcs{
		Run: func(argv []string, dir string) (Ran, error) {
			if dir != "" {
				f.t.Errorf("Run got dir %q for %q, want empty: each call runs in the caller's working directory", dir, argv)
			}
			k := strings.Join(argv, " ")
			f.calls = append(f.calls, k)
			r, ok := f.replies[k]
			if !ok {
				return Ran{}, errNoProgram
			}
			return r, nil
		},
		LookPath: func(name string) (string, error) {
			f.looked = append(f.looked, name)
			if p, ok := f.paths[name]; ok {
				return p, nil
			}
			return "", errNoProgram
		},
		Exists: func(path string) bool {
			f.checked = append(f.checked, path)
			return f.files[path]
		},
	}
}

// probe runs Probe on wt with the fake's funcs.
func (f *fake) probe() Verdict { return Probe(wt, f.funcs()) }

// ok is a run that exited 0 with stdout; unset is git config's exit 1 for a key it does not have.
func ok(stdout string) Ran { return Ran{Code: exitOK, Stdout: []byte(stdout)} }

var unset = Ran{Code: exitUnset}

// gitArgv is the argv of a git call the probe makes in wt.
func gitArgv(args ...string) string {
	return strings.Join(append([]string{"git", "--no-optional-locks", "-C", wt}, args...), " ")
}

// The git calls a scene answers.
var (
	callGpgsign  = gitArgv("config", "--type=bool", "--get", "commit.gpgsign")
	callStatus   = gitArgv("status", "--porcelain")
	callFormat   = gitArgv("config", "--get", "gpg.format")
	callKey      = gitArgv("config", "--get", "user.signingkey")
	callPrograms = gitArgv("config", "--type=path", "--get-regexp", `^gpg\.(openpgp\.)?program$`)
	callIdent    = gitArgv("var", "GIT_COMMITTER_IDENT")
)

// listArgv is the argv of gpg's listing of spec, run as gpg.
func listArgv(gpg, spec string) string {
	return gpg + " --batch --no-autostart --with-colons --with-keygrip --list-secret-keys -- " + spec
}

// agentArgv is the argv of the KEYINFO query of grip, run as the gpg-connect-agent in dir.
func agentArgv(dir, grip string) string {
	return dir + "/gpg-connect-agent --no-autostart KEYINFO " + grip + " /bye"
}

// keyinfoLine is gpg-agent's reply for grip: on disk, with cached and protection as given.
func keyinfoLine(grip, cached, protection string) string {
	return "S KEYINFO " + grip + " D - - " + cached + " " + protection + " - - -\nOK\n"
}

// colons is one --with-colons line of kind with the given fields set, as long as gpg prints it.
func colons(kind string, fields map[int]string) string {
	f := make([]string, 21)
	f[0] = kind
	for i, v := range fields {
		f[i] = v
	}
	return strings.Join(f, ":") + "\n"
}

// fprOf is a 40-hex fingerprint that ends with the 16-hex key ID id, as gpg's do.
func fprOf(id string) string { return strings.Repeat("F", 24) + id }

// record is a sec or ssb record with its fpr and grp lines.
func record(kind, validity, id, created, caps, token, grip string) string {
	return colons(kind, map[int]string{colValidity: validity, colKeyID: id, colCreated: created, colCaps: caps, colToken: token}) +
		colons(recFpr, map[int]string{colValue: fprOf(id)}) +
		colons(recGrip, map[int]string{colValue: grip})
}

// primary is a usable primary key that can sign, created at 100; sub is a usable signing subkey.
func primary(id, grip string) string { return record(recPrimary, "u", id, "100", "scESC", "+", grip) }
func sub(id, created, grip string) string {
	return record(recSubkey, "u", id, created, "s", "+", grip)
}

// The key IDs and keygrips of the scenes.
const (
	idPrimary = "1111111111111111"
	idOld     = "00000000DEADBEEF"
	idNew     = "2222222222222222"
	idMid     = "3333333333333333"
	idStub    = "4444444444444444"
	gripPrim  = "GRIPPRIMARY"
	gripOld   = "GRIPOLD"
	gripNew   = "GRIPNEW"
	gripMid   = "GRIPMID"
	gripStub  = "GRIPSTUB"
	spec      = "KEYSPEC"
	gpgPath   = "/usr/bin/gpg"
	gpgDir    = "/usr/bin"
)

// gpgScene is a dirty worktree with gpgsign on, gpg.format unset, user.signingkey set to keySpec,
// no gpg.program, gpg on PATH at gpgPath, keySpec's listing as given, and gpg-agent's reply for
// grip: on disk, protected and not cached, which is blocked.
func gpgScene(t *testing.T, keySpec, listing, grip string) *fake {
	return &fake{
		t: t,
		replies: map[string]Ran{
			callGpgsign:                ok("true\n"),
			callStatus:                 ok(" M file.go\n"),
			callFormat:                 unset,
			callKey:                    ok(keySpec + "\n"),
			callPrograms:               unset,
			listArgv(gpgPath, keySpec): ok(listing),
			agentArgv(gpgDir, grip):    ok(keyinfoLine(grip, "-", "P")),
		},
		paths: map[string]string{"gpg": gpgPath},
		files: map[string]bool{},
	}
}

// oneKey is a primary with one signing subkey, gripOld's.
var oneKey = primary(idPrimary, gripPrim) + sub(idOld, "200", gripOld)

// sshBlob is a base64 public key blob that ssh-add lists, and otherBlob one it does not.
var (
	sshBlob   = base64.StdEncoding.EncodeToString([]byte("the listed key"))
	otherBlob = base64.StdEncoding.EncodeToString([]byte("some other key"))
)

// sshScene is a dirty worktree with gpgsign on, gpg.format ssh, user.signingkey keySpec, and an
// agent that lists sshBlob.
func sshScene(t *testing.T, keySpec string) *fake {
	return &fake{
		t: t,
		replies: map[string]Ran{
			callGpgsign:  ok("true\n"),
			callStatus:   ok("?? new.go\n"),
			callFormat:   ok("ssh\n"),
			callKey:      ok(keySpec + "\n"),
			"ssh-add -L": ok("ssh-ed25519 " + sshBlob + " me@host\n"),
		},
		files: map[string]bool{},
	}
}

// keygenArgv is ssh-keygen's fingerprint call on path.
func keygenArgv(path string) string { return "ssh-keygen -l -E sha256 -f " + path }

// keygenLine is what ssh-keygen -l prints for a key with fingerprint fp.
func keygenLine(fp string) string { return "256 " + fp + " me@host (ED25519)\n" }

// TestGpgsignAndTree: gpgsign off, unset or a clean tree is clear before any signer call, and a
// gpgsign git cannot read is unknown. If someone reads gpgsign off as on, or runs a signer before
// the tree check, this goes red.
func TestGpgsignAndTree(t *testing.T) {
	for _, c := range []struct {
		name    string
		gpgsign Ran
		status  Ran
		want    Verdict
		calls   []string
	}{
		{"gpgsign off", ok("false\n"), ok(" M f\n"), Clear, []string{callGpgsign}},
		{"gpgsign unset", unset, ok(" M f\n"), Clear, []string{callGpgsign}},
		{"gpgsign not a bool", Ran{Code: 128}, ok(" M f\n"), Unknown, []string{callGpgsign}},
		{"gpgsign cut at the bound", Ran{Code: exitOK, Stdout: []byte("true\n"), Cut: true}, ok(" M f\n"), Unknown, []string{callGpgsign}},
		{"a clean tree", ok("true\n"), ok(""), Clear, []string{callGpgsign, callStatus}},
		{"a tree of whitespace is clean", ok("true\n"), ok(" \n\n"), Clear, []string{callGpgsign, callStatus}},
		{"status fails", ok("true\n"), Ran{Code: 128}, Unknown, []string{callGpgsign, callStatus}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := gpgScene(t, spec, oneKey, gripOld)
			f.replies[callGpgsign], f.replies[callStatus] = c.gpgsign, c.status
			if got := f.probe(); got != c.want {
				t.Errorf("Probe = %q, want %q", got, c.want)
			}
			if !slices.Equal(f.calls, c.calls) {
				t.Errorf("calls = %q, want %q", f.calls, c.calls)
			}
		})
	}
}

// TestGpgVerdicts: each KEYINFO reply and each listing gives its verdict, with the query naming the
// (sub)key gpg -u would sign with. If someone drops the cached check, the C check, or the newest
// subkey pick, or stops passing over a stub, this goes red.
func TestGpgVerdicts(t *testing.T) {
	for _, c := range []struct {
		name    string
		keySpec string
		listing string
		grip    string
		// agent replaces the agent's reply for grip when set.
		agent string
		want  Verdict
	}{
		{"a cached key", spec, oneKey, gripOld, keyinfoLine(gripOld, "1", "P"), Clear},
		{"a key with no passphrase (C)", spec, oneKey, gripOld, keyinfoLine(gripOld, "-", "C"), Clear},
		{"a protected key not cached", spec, oneKey, gripOld, "", Blocked},
		{"a protected key not on disk", spec, oneKey, gripOld, "S KEYINFO " + gripOld + " T - - - P - - -\n", Unknown},
		{"a key the agent does not know", spec, oneKey, gripOld, "ERR 67108891 Not found <GPG Agent>\n", Unknown},
		{"the agent's keygrip in another case", spec, oneKey, gripOld, keyinfoLine(strings.ToLower(gripOld), "1", "P"), Clear},
		{"the agent's reply in CRLF lines", spec, oneKey, gripOld, strings.ReplaceAll(keyinfoLine(gripOld, "1", "P"), "\n", "\r\n"), Clear},
		{"a stub secret (#) passed over for the next signing subkey", spec,
			primary(idPrimary, gripPrim) + sub(idOld, "100", gripOld) + record(recSubkey, "u", idStub, "200", "s", tokenStub, gripStub),
			gripOld, "", Blocked},
		{"the newest of three signing subkeys", spec,
			primary(idPrimary, gripPrim) + sub(idOld, "100", gripOld) + sub(idNew, "300", gripNew) + sub(idMid, "200", gripMid),
			gripNew, "", Blocked},
		{"the first of two created last", spec,
			primary(idPrimary, gripPrim) + sub(idNew, "300", gripNew) + sub(idMid, "300", gripMid),
			gripNew, "", Blocked},
		{"a newer subkey that cannot sign passed over", spec,
			primary(idPrimary, gripPrim) + sub(idOld, "100", gripOld) + record(recSubkey, "u", idNew, "300", "e", "+", gripNew) +
				record(recSubkey, "r", idMid, "400", "s", "+", gripMid),
			gripOld, "", Blocked},
		{"the primary when no subkey signs", spec,
			primary(idPrimary, gripPrim) + record(recSubkey, "e", idOld, "200", "s", "+", gripOld),
			gripPrim, "", Blocked},
		{"no key that can sign", spec, record(recPrimary, "u", idPrimary, "100", "cC", "+", gripPrim), gripPrim, "", Unknown},
		{"the first key with a signer", spec,
			record(recPrimary, "u", idPrimary, "100", "cC", "+", gripPrim) + primary(idNew, gripNew),
			gripNew, "", Blocked},
		{"a key! spec naming a subkey by its 16-hex id", "0x" + strings.ToLower(idOld) + "!",
			primary(idPrimary, gripPrim) + sub(idOld, "100", gripOld) + sub(idNew, "300", gripNew),
			gripOld, "", Blocked},
		{"a key! spec naming a subkey by its short id, a suffix of its fingerprint", "DEADBEEF!",
			primary(idPrimary, gripPrim) + sub(idOld, "100", gripOld) + sub(idNew, "300", gripNew),
			gripOld, "", Blocked},
		{"a key! spec naming a subkey by its fingerprint", fprOf(idOld) + "!",
			primary(idPrimary, gripPrim) + sub(idOld, "100", gripOld) + sub(idNew, "300", gripNew),
			gripOld, "", Blocked},
		{"a key! spec naming a subkey that cannot sign", idOld + "!",
			primary(idPrimary, gripPrim) + record(recSubkey, "u", idOld, "100", "e", "+", gripOld),
			gripOld, "", Unknown},
		{"a key! spec naming no key", "99999999!", oneKey, gripOld, "", Unknown},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := gpgScene(t, c.keySpec, c.listing, c.grip)
			if c.agent != "" {
				f.replies[agentArgv(gpgDir, c.grip)] = ok(c.agent)
			}
			if got := f.probe(); got != c.want {
				t.Errorf("Probe = %q, want %q; calls %q", got, c.want, f.calls)
			}
			if c.want != Unknown && !slices.Contains(f.calls, agentArgv(gpgDir, c.grip)) {
				t.Errorf("calls = %q, want the KEYINFO query of %s", f.calls, c.grip)
			}
		})
	}
}

// TestGpgUnknowns: a call cut at the bound, a program that cannot start, and the setups the probe
// does not read are unknown. If someone reads a cut call's output, this goes red.
func TestGpgUnknowns(t *testing.T) {
	cached := keyinfoLine(gripOld, "1", "P")
	for _, c := range []struct {
		name string
		edit func(f *fake)
	}{
		{"a call cut at the bound", func(f *fake) {
			f.replies[agentArgv(gpgDir, gripOld)] = Ran{Code: exitOK, Stdout: []byte(cached), Cut: true}
		}},
		{"a listing cut at the bound", func(f *fake) {
			f.replies[listArgv(gpgPath, spec)] = Ran{Code: exitOK, Stdout: []byte(oneKey), Cut: true}
		}},
		{"an agent that cannot start", func(f *fake) { delete(f.replies, agentArgv(gpgDir, gripOld)) }},
		{"a listing that fails", func(f *fake) { f.replies[listArgv(gpgPath, spec)] = Ran{Code: 2, Stdout: []byte(oneKey)} }},
		{"user.signingkey set empty", func(f *fake) { f.replies[callKey] = ok("  \n") }},
		{"user.signingkey git cannot read", func(f *fake) { f.replies[callKey] = Ran{Code: 128} }},
		{"gpg.format git cannot read", func(f *fake) { f.replies[callFormat] = Ran{Code: 128} }},
		{"gpg.format x509", func(f *fake) { f.replies[callFormat] = ok("x509\n") }},
		{"gpg.program git cannot read", func(f *fake) { f.replies[callPrograms] = Ran{Code: 128} }},
		{"no gpg on PATH", func(f *fake) { delete(f.paths, "gpg") }},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := gpgScene(t, spec, oneKey, gripOld)
			f.replies[agentArgv(gpgDir, gripOld)] = ok(cached)
			c.edit(f)
			if got := f.probe(); got != Unknown {
				t.Errorf("Probe = %q, want unknown; calls %q", got, f.calls)
			}
		})
	}
}

// TestCommitterIdent: with no user.signingkey, gpg lists the committer's `Name <email>`, read as
// Python's text mode reads it, bad UTF-8 replaced. If someone drops the cut at the last >, or reads
// the raw bytes, this goes red.
func TestCommitterIdent(t *testing.T) {
	for _, c := range []struct {
		name, ident, spec string
	}{
		{"a plain ident", "A U Thor <a@example.com> 1700000000 +0000\n", "A U Thor <a@example.com>"},
		{"bad UTF-8 replaced", "A \xff Thor <a@example.com> 1700000000 +0000\n", "A \uFFFD Thor <a@example.com>"},
		// The one place the probe reads a \r outside a line split: text mode makes it \n.
		{"a \\r read as \\n", "A\rU Thor <a@example.com> 1700000000 +0000\r\n", "A\nU Thor <a@example.com>"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := gpgScene(t, c.spec, oneKey, gripOld)
			f.replies[callKey] = unset
			f.replies[callIdent] = ok(c.ident)
			if got := f.probe(); got != Blocked {
				t.Errorf("Probe = %q, want blocked; calls %q", got, f.calls)
			}
		})
	}
	t.Run("an ident with no >", func(t *testing.T) {
		f := gpgScene(t, spec, oneKey, gripOld)
		f.replies[callKey] = unset
		f.replies[callIdent] = ok("A U Thor\n")
		if got := f.probe(); got != Unknown {
			t.Errorf("Probe = %q, want unknown", got)
		}
	})
	t.Run("git var runs even with no gpg", func(t *testing.T) {
		f := gpgScene(t, spec, oneKey, gripOld)
		f.replies[callKey] = unset
		delete(f.paths, "gpg")
		if got := f.probe(); got != Unknown {
			t.Errorf("Probe = %q, want unknown", got)
		}
		if want := []string{callGpgsign, callStatus, callFormat, callKey, callPrograms, callIdent}; !slices.Equal(f.calls, want) {
			t.Errorf("calls = %q, want %q", f.calls, want)
		}
	})
}

// TestGpgPaths: the gpg is the one git would run, and gpg-connect-agent is the one in its
// directory. If someone joins an absolute gpg.program to the worktree, takes the first of the two
// keys, leaves a relative one unjoined, or takes PATH's gpg-connect-agent, this goes red.
func TestGpgPaths(t *testing.T) {
	for _, c := range []struct {
		name     string
		programs Ran
		gpg, dir string
		want     Verdict
	}{
		{"an absolute gpg.program, kept as it is", ok("gpg.program /opt/gnupg/bin/gpg\n"), "/opt/gnupg/bin/gpg", "/opt/gnupg/bin", Blocked},
		{"the last of gpg.program and gpg.openpgp.program",
			ok("gpg.program /opt/a/gpg\ngpg.openpgp.program /opt/gnupg/bin/gpg\n"), "/opt/gnupg/bin/gpg", "/opt/gnupg/bin", Blocked},
		{"a relative gpg.program with a /, joined to the worktree", ok("gpg.program tools/bin/gpg\n"), wt + "/tools/bin/gpg", wt + "/tools/bin", Blocked},
		{"a bare-name gpg.program found by lookPath", ok("gpg.program gpg2\n"), "/usr/local/bin/gpg2", "/usr/local/bin", Blocked},
		{"no gpg.program: gpg on PATH", unset, gpgPath, gpgDir, Blocked},
		{"a gpg.program line with no value is passed over", ok("gpg.program\n"), gpgPath, gpgDir, Blocked},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := gpgScene(t, spec, oneKey, gripOld)
			f.replies[callPrograms] = c.programs
			f.replies[listArgv(c.gpg, spec)] = ok(oneKey)
			f.replies[agentArgv(c.dir, gripOld)] = ok(keyinfoLine(gripOld, "-", "P"))
			f.paths["gpg2"] = "/usr/local/bin/gpg2"
			// A gpg-connect-agent on PATH, and the bare name, each say cached: one taken in place of
			// the one beside gpg turns blocked into clear.
			f.paths[gpgAgent] = "/usr/sbin/" + gpgAgent
			f.replies[agentArgv("/usr/sbin", gripOld)] = ok(keyinfoLine(gripOld, "1", "P"))
			f.replies[gpgAgent+" --no-autostart KEYINFO "+gripOld+" /bye"] = ok(keyinfoLine(gripOld, "1", "P"))
			if c.dir != gpgDir {
				delete(f.replies, agentArgv(gpgDir, gripOld))
			}
			if got := f.probe(); got != c.want {
				t.Errorf("Probe = %q, want %q; calls %q", got, c.want, f.calls)
			}
			for _, want := range []string{listArgv(c.gpg, spec), agentArgv(c.dir, gripOld)} {
				if !slices.Contains(f.calls, want) {
					t.Errorf("calls = %q, want %q among them", f.calls, want)
				}
			}
			if slices.Contains(f.looked, gpgAgent) {
				t.Errorf("LookPath got %q, want gpg-connect-agent never looked up on PATH", f.looked)
			}
		})
	}
	t.Run("a bare-name gpg.program lookPath does not find", func(t *testing.T) {
		f := gpgScene(t, spec, oneKey, gripOld)
		f.replies[callPrograms] = ok("gpg.program gpg2\n")
		if got := f.probe(); got != Unknown {
			t.Errorf("Probe = %q, want unknown", got)
		}
		if !slices.Equal(f.looked, []string{"gpg2"}) {
			t.Errorf("LookPath got %q, want gpg2 alone", f.looked)
		}
		for _, c := range f.calls {
			if strings.Contains(c, "--list-secret-keys") {
				t.Errorf("calls = %q, want no gpg run", f.calls)
			}
		}
	})
}

// TestSSHVerdicts: an ssh key the agent lists is clear and one it does not is blocked, unless a
// private key file sits beside its .pub. If someone drops the exists check, reads an agent that
// cannot be reached as listing nothing, or matches a key by its literal text, this goes red.
func TestSSHVerdicts(t *testing.T) {
	listedFP, otherFP := fingerprint(sshBlob), fingerprint(otherBlob)
	for _, c := range []struct {
		name    string
		keySpec string
		edit    func(f *fake)
		want    Verdict
		checked []string
	}{
		{"a key:: key listed", "key::ssh-ed25519 " + sshBlob + " me", nil, Clear, nil},
		{"a key:: key not listed", "key::ssh-ed25519 " + otherBlob + " me", nil, Blocked, nil},
		{"an ssh- key listed", "ssh-ed25519 " + sshBlob, nil, Clear, nil},
		{"an agent listing the key in another line form", "key::ssh-ed25519 " + sshBlob,
			func(f *fake) {
				f.replies["ssh-add -L"] = ok("ssh-rsa " + otherBlob + "\r\nssh-ed25519\t" + sshBlob + "\r\n")
			}, Clear, nil},
		{"an agent with no keys", "key::ssh-ed25519 " + sshBlob,
			func(f *fake) {
				f.replies["ssh-add -L"] = Ran{Code: exitUnset, Stdout: []byte("The agent has no identities.\n")}
			}, Blocked, nil},
		{"ssh-add reaches no agent", "key::ssh-ed25519 " + sshBlob,
			func(f *fake) { f.replies["ssh-add -L"] = Ran{Code: 2} }, Unknown, nil},
		{"ssh-add cut at the bound", "key::ssh-ed25519 " + sshBlob,
			func(f *fake) {
				f.replies["ssh-add -L"] = Ran{Code: exitOK, Stdout: []byte("ssh-ed25519 " + sshBlob + "\n"), Cut: true}
			}, Unknown, nil},
		{"a key:: key that is not base64", "key::ssh-ed25519 not*base64", nil, Unknown, nil},
		{"a key:: key with no blob", "key::ssh-ed25519", nil, Unknown, nil},
		{"a private key file as the key", "/home/u/.ssh/id_ed25519", nil, Unknown, nil},
		{"a .pub listed", "/keys/id.pub",
			func(f *fake) { f.replies[keygenArgv("/keys/id.pub")] = ok(keygenLine(listedFP)) }, Clear, nil},
		{"a .pub whose private file exists", "/keys/id.pub",
			func(f *fake) {
				f.replies[keygenArgv("/keys/id.pub")] = ok(keygenLine(otherFP))
				f.files["/keys/id"] = true
			}, Unknown, []string{"/keys/id"}},
		{"a .pub with no private file", "/keys/id.pub",
			func(f *fake) { f.replies[keygenArgv("/keys/id.pub")] = ok(keygenLine(otherFP)) }, Blocked, []string{"/keys/id"}},
		{"a -cert.pub's private file", "/keys/id-cert.pub",
			func(f *fake) {
				f.replies[keygenArgv("/keys/id-cert.pub")] = ok(keygenLine(otherFP))
				f.files["/keys/id"] = true
			}, Unknown, []string{"/keys/id"}},
		{"a .pub ssh-keygen cannot read", "/keys/id.pub",
			func(f *fake) { f.replies[keygenArgv("/keys/id.pub")] = Ran{Code: 255} }, Unknown, nil},
		{"a .pub ssh-keygen gives no SHA256 for", "/keys/id.pub",
			func(f *fake) { f.replies[keygenArgv("/keys/id.pub")] = ok("256 MD5:aa:bb me (ED25519)\n") }, Unknown, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := sshScene(t, c.keySpec)
			if c.edit != nil {
				c.edit(f)
			}
			if got := f.probe(); got != c.want {
				t.Errorf("Probe = %q, want %q; calls %q", got, c.want, f.calls)
			}
			if !slices.Equal(f.checked, c.checked) {
				t.Errorf("Exists got %q, want %q", f.checked, c.checked)
			}
		})
	}
	t.Run("no user.signingkey", func(t *testing.T) {
		f := sshScene(t, "")
		f.replies[callKey] = unset
		if got := f.probe(); got != Unknown {
			t.Errorf("Probe = %q, want unknown", got)
		}
		if slices.Contains(f.calls, "ssh-add -L") {
			t.Errorf("calls = %q, want no ssh-add", f.calls)
		}
	})
}

// TestPubPaths: a .pub path is ~-expanded from HOME and joined to the worktree only when relative,
// and its private file is the path without .pub. If someone joins an absolute .pub to the worktree,
// drops the ~ expansion or reads the private path from the wrong place, this goes red.
func TestPubPaths(t *testing.T) {
	otherFP := fingerprint(otherBlob)
	for _, c := range []struct {
		name, keySpec, home, path string
	}{
		{"an absolute .pub", "/keys/id.pub", "/home/u", "/keys/id.pub"},
		{"a ~/.pub from HOME", "~/.ssh/id.pub", "/home/u", "/home/u/.ssh/id.pub"},
		{"a ~/.pub from a HOME that ends with /", "~/.ssh/id.pub", "/home/u/", "/home/u/.ssh/id.pub"},
		{"a relative .pub joined to the worktree", "keys/id.pub", "/home/u", wt + "/keys/id.pub"},
		{"a ~user/.pub stays as it is, joined to the worktree", "~other/id.pub", "/home/u", wt + "/~other/id.pub"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("HOME", c.home)
			f := sshScene(t, c.keySpec)
			f.replies[keygenArgv(c.path)] = ok(keygenLine(otherFP))
			if got := f.probe(); got != Blocked {
				t.Errorf("Probe = %q, want blocked; calls %q", got, f.calls)
			}
			if want := []string{strings.TrimSuffix(c.path, ".pub")}; !slices.Equal(f.checked, want) {
				t.Errorf("Exists got %q, want %q", f.checked, want)
			}
		})
	}
	t.Run("a ~/.pub with HOME unset stays as it is", func(t *testing.T) {
		t.Setenv("HOME", "/home/u")
		if err := os.Unsetenv("HOME"); err != nil {
			t.Fatal(err)
		}
		f := sshScene(t, "~/id.pub")
		f.replies[keygenArgv(wt+"/~/id.pub")] = ok(keygenLine(otherFP))
		if got := f.probe(); got != Blocked {
			t.Errorf("Probe = %q, want blocked; calls %q", got, f.calls)
		}
	})
}

// TestFingerprint pins ssh_fingerprint's output on blobs Python 3.14's strict base64 decode takes
// and refuses, as it printed them. If someone swaps the decoder for one that skips bad input or
// pads, this goes red.
func TestFingerprint(t *testing.T) {
	for blob, want := range map[string]string{
		"":         "SHA256:47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU",
		"QQ==":     "SHA256:VZrq0IJk1XldOQlxjN0Fq9SVcuhP5VWQ7vMaiKCP3/0",
		"QR==":     "SHA256:VZrq0IJk1XldOQlxjN0Fq9SVcuhP5VWQ7vMaiKCP3/0",
		"QUI=":     "SHA256:OBZPvRdgPXP2lri01yZk1zW7anyIV3aH/SrjP9aWQVM",
		"QUJD":     "SHA256:tdQEXD9Gb6kf4sxqvnkjKhpXzfEE96JucW4KHieJ33g",
		"QQ":       "",
		"QUI":      "",
		"Q":        "",
		"==":       "",
		"QUJD=":    "",
		"QU=I":     "",
		"QQ==QQ==": "",
		"QQ\n==":   "",
		"QQ\r==":   "",
		"-_8=":     "",
		"\u00e9":   "",
	} {
		if got := fingerprint(blob); got != want {
			t.Errorf("fingerprint(%q) = %q, want %q", blob, got, want)
		}
	}
}

// TestPythonHelpers pins the Python string and path functions the probe copies, each against what
// Python 3.14 gives. If someone swaps one for Go's own (filepath.Join, strings.Fields,
// strings.Split at \n), this goes red.
func TestPythonHelpers(t *testing.T) {
	joins := [][3]string{
		{"/wt", "/opt/gpg", "/opt/gpg"}, {"/wt/", "a/gpg", "/wt/a/gpg"}, {"", "a/gpg", "a/gpg"},
		{"wt", "a//gpg", "wt/a//gpg"}, {"/wt", "./a/../gpg", "/wt/./a/../gpg"},
	}
	for _, c := range joins {
		if got := pyJoin(c[0], c[1]); got != c[2] {
			t.Errorf("pyJoin(%q, %q) = %q, want %q", c[0], c[1], got, c[2])
		}
	}
	for p, want := range map[string]string{
		"/gpg": "/", "//x/gpg": "//x", "a/gpg": "a", "a//gpg": "a", "///gpg": "///", "gpg": "", "/a/b/": "/a/b",
	} {
		if got := pyDirname(p); got != want {
			t.Errorf("pyDirname(%q) = %q, want %q", p, got, want)
		}
	}
	for _, c := range []struct {
		home string
		want map[string]string
	}{
		{"/h/", map[string]string{"~/a.pub": "/h/a.pub", "~": "/h", "~/": "/h/", "~.pub": "~.pub", "~x/a.pub": "~x/a.pub", "x/~/a.pub": "x/~/a.pub"}},
		{"", map[string]string{"~/a.pub": "/a.pub", "~": "/", "~/": "/"}},
		{"///", map[string]string{"~/a.pub": "/a.pub", "~": "/", "~/": "/"}},
	} {
		t.Setenv("HOME", c.home)
		for in, want := range c.want {
			if got := expandUser(in); got != want {
				t.Errorf("HOME=%q: expandUser(%q) = %q, want %q", c.home, in, got, want)
			}
		}
	}
	for in, want := range map[string][]string{
		"":                       nil,
		"\n":                     {""},
		"a\r\nb\rc\n\nd e  ":     {"a", "b", "c", "", "d e  "},
		"a\x1cb\u0085c d\n":      {"a", "b", "c d"},
		"x\v\fy\u2028z\u2029":    {"x", "", "y", "z"},
		"no break, then\x1d\x1e": {"no break, then", ""},
	} {
		if got := pySplitlines(in); !slices.Equal(got, want) {
			t.Errorf("pySplitlines(%q) = %q, want %q", in, got, want)
		}
	}
	if got, want := pyFields(" a\x1fb\u00a0c\u3000d "), []string{"a", "b", "c", "d"}; !slices.Equal(got, want) {
		t.Errorf("pyFields = %q, want %q", got, want)
	}
	if got, want := pyStrip(" \x1c x \x1f "), "x"; got != want {
		t.Errorf("pyStrip = %q, want %q", got, want)
	}
	for _, c := range [][3]string{{"9", "10", "<"}, {"0010", "9", ">"}, {"100", "100", "="}, {"99999999999999999999", "100000000000000000000", "<"}} {
		less, more := decimalLess(c[0], c[1]), decimalLess(c[1], c[0])
		if want := (c[2] == "<"); less != want || more != (c[2] == ">") {
			t.Errorf("decimalLess(%q, %q) = %v, reversed %v, want %s", c[0], c[1], less, more, c[2])
		}
	}
	for in, want := range map[string]string{"": "0", "123": "123", "12a": "0", "-5": "0", "+5": "0"} {
		if got := digitsOrZero(in); got != want {
			t.Errorf("digitsOrZero(%q) = %q, want %q", in, got, want)
		}
	}
}
