package main

import (
	"errors"
	"io/fs"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// signTestWorktree is the worktree each case probes.
const signTestWorktree = "/wt"

// signTestRepo answers RunSigner from replies, by the argv joined with spaces, with the git prefix the
// probe adds cut off; an argv it has no reply for fails to start. It records each call, and LookPath
// finds every name under /stub.
type signTestRepo struct {
	iface.Repo
	replies map[string]iface.SignerResult
	failAll bool
	calls   []iface.SignerCall
}

func (r *signTestRepo) RunSigner(call iface.SignerCall) (iface.SignerResult, error) {
	r.calls = append(r.calls, call)
	key := strings.TrimPrefix(strings.Join(call.Argv, " "), "git --no-optional-locks -C "+signTestWorktree+" ")
	got, ok := r.replies[key]
	if r.failAll || !ok {
		return iface.SignerResult{}, errors.New("no such program")
	}
	return got, nil
}

func (r *signTestRepo) LookPath(name string) (string, error) { return "/stub/" + name, nil }

// signTestStore answers Stat for the paths in present, and fs.ErrNotExist for every other.
type signTestStore struct {
	iface.Store
	present map[string]bool
}

func (s signTestStore) Stat(path string) (fs.FileInfo, error) {
	if s.present[path] {
		return nil, nil
	}
	return nil, fs.ErrNotExist
}

// signTestDirty is the replies of a worktree with gpgsign on and uncommitted work, before the signer.
func signTestDirty(format, key string) map[string]iface.SignerResult {
	formatReply := iface.SignerResult{Code: 1}
	if format != "" {
		formatReply = iface.SignerResult{Stdout: format + "\n"}
	}
	return map[string]iface.SignerResult{
		"config --type=bool --get commit.gpgsign": {Stdout: "true\n"},
		"status --porcelain":                      {Stdout: "?? work.txt\n"},
		"config --get gpg.format":                 formatReply,
		"config --get user.signingkey":            {Stdout: key + "\n"},
	}
}

// signTestGpg is signTestDirty's replies for an openpgp key, with gpg-agent's cached field as given.
func signTestGpg(cached string) map[string]iface.SignerResult {
	r := signTestDirty("", "KEY")
	r[`config --type=path --get-regexp ^gpg\.(openpgp\.)?program$`] = iface.SignerResult{Code: 1}
	r["/stub/gpg --batch --no-autostart --with-colons --with-keygrip --list-secret-keys -- KEY"] = iface.SignerResult{
		Stdout: "sec:u:255:22:1111111111111111:1700000000:::u:::scSC:::+::ed25519:::0:\ngrp:::::::::GRIP:\n"}
	r["/stub/gpg-connect-agent --no-autostart KEYINFO GRIP /bye"] = iface.SignerResult{
		Stdout: "S KEYINFO GRIP D - - " + cached + " P - - -\nOK\n"}
	return r
}

// signTestSSH is signTestDirty's replies for an ssh .pub key that ssh-agent does not list.
func signTestSSH() map[string]iface.SignerResult {
	r := signTestDirty("ssh", "/keys/id.pub")
	r["ssh-keygen -l -E sha256 -f /keys/id.pub"] = iface.SignerResult{Stdout: "256 SHA256:abc me (ED25519)\n"}
	r["ssh-add -L"] = iface.SignerResult{Code: 1, Stdout: "The agent has no identities.\n"}
	return r
}

// signTestRun runs the entry with args over repo and store, and gives its exit code, stdout and stderr.
func signTestRun(repo iface.Repo, st iface.Store, args ...string) (int, string, string) {
	var out, errs strings.Builder
	c := &call{args: args, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: st}
	return signBlocked(c, repo), out.String(), errs.String()
}

// If the entry exited 0 on clear or unknown, printed no verdict, gave a call a bound other than 5 s or a
// folder of its own, took a timed-out call's output, or asked anything but the store whether the private
// key beside a .pub exists, a row goes red.
func TestSignBlockedPrintsTheVerdict(t *testing.T) {
	timedOut := signTestGpg("-")
	timedOut["/stub/gpg-connect-agent --no-autostart KEYINFO GRIP /bye"] = iface.SignerResult{
		Stdout: "S KEYINFO GRIP D - - 1 P - - -\nOK\n", TimedOut: true}
	for _, tc := range []struct {
		name    string
		replies map[string]iface.SignerResult
		failAll bool
		present map[string]bool
		out     string
		code    int
	}{
		{"an uncached protected key", signTestGpg("-"), false, nil, "blocked\n", 0},
		{"a cached key", signTestGpg("1"), false, nil, "clear\n", signNotBlocked},
		{"gpgsign unset", map[string]iface.SignerResult{"config --type=bool --get commit.gpgsign": {Code: 1}}, false, nil,
			"clear\n", signNotBlocked},
		{"no program could start", nil, true, nil, "unknown\n", signNotBlocked},
		{"a gpg-connect-agent the bound cut, whose output said cached", timedOut, false, nil, "unknown\n", signNotBlocked},
		{"a .pub ssh-agent does not list, no private key beside it", signTestSSH(), false, nil, "blocked\n", 0},
		{"a .pub ssh-agent does not list, a private key beside it", signTestSSH(), false, map[string]bool{"/keys/id": true},
			"unknown\n", signNotBlocked},
	} {
		repo := &signTestRepo{replies: tc.replies, failAll: tc.failAll}
		code, out, errs := signTestRun(repo, signTestStore{present: tc.present}, signTestWorktree)
		if code != tc.code || out != tc.out || errs != "" {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, %q, nothing", tc.name, code, out, errs, tc.code, tc.out)
		}
		if len(repo.calls) == 0 {
			t.Errorf("%s: no call reached RunSigner", tc.name)
		}
		for _, c := range repo.calls {
			// Written out here, not taken from sign_blocked.go, so a change there goes red.
			if c.Bound != 5*time.Second || c.Dir != "" {
				t.Errorf("%s: %q ran with bound %v in %q; want 5s in the caller's folder", tc.name, c.Argv, c.Bound, c.Dir)
			}
		}
	}
}

// With a wrong number of arguments the entry stops in one line with exitUsage, running nothing.
func TestSignBlockedArgumentCount(t *testing.T) {
	for _, args := range [][]string{{}, {signTestWorktree, "extra"}} {
		repo := &signTestRepo{}
		code, out, errs := signTestRun(repo, signTestStore{}, args...)
		want := "swarm: _sign-blocked takes <worktree>, and was given " + strconv.Itoa(len(args)) + " argument(s)\n"
		if code != exitUsage || out != "" || errs != want || len(repo.calls) != 0 {
			t.Errorf("_sign-blocked %q: code %d, stdout %q, stderr %q, %d call(s); want %d, nothing, %q, none",
				args, code, out, errs, len(repo.calls), exitUsage, want)
		}
	}
}
