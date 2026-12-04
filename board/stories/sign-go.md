---
kind: code
status: blocked
epic: helpers-panes
risk: high
costs: none
port: true
depends_on: [helpers-shared-base, helpers-shared-report]
needs: Nothing from helpers-shared: plain Go, no interface edit.; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [internal/signing/signing.go, internal/signing/signing_test.go]
estimate_lines: 300
easy: false
---

# sign_blocked's rules run as Go, over an interface of their own

No deps. New rules package internal/signing: panes.py's sign_blocked, gpg_blocked, signing_keygrip, ssh_fingerprint and ssh_blocked (panes.py:222-330), rule for rule. It gives blocked, clear or unknown. gpgsign off, or a clean tree, is clear before any signer call, and gpg.format picks the rest. It takes three funcs over plain Go types, which sign-blocked-binary wires: run (argv and dir to exit code, stdout and whether the bound cut it; Repo.RunSigner, signer-run), lookPath (a bare name to its path on PATH; Repo.LookPath, signer-run) and exists (a path to whether it exists; Store.Stat, on main). It edits no line of iface.go. The gpg is the one git would run: the last of gpg.program and gpg.openpgp.program, else gpg. A program with a / is joined to the worktree only when it is relative. An absolute one stays as it is, since os.path.join drops the worktree (panes.py:253), where Go's filepath.Join would give /wt/opt/... and turn the probe off. A bare name goes to PATH through lookPath, as shutil.which does. gpg-connect-agent is the one in the resolved gpg's directory (panes.py:261), never one on PATH. A.pub path is ~-expanded from HOME (os.Getenv, which a rules package may call, internal/layers/names_test.go:16), then joined the same way (panes.py:318). A ~user/ path stays as it is, where Python reads the password database; no fixture has one, and the PR says so. A.pub is fingerprinted by ssh-keygen -l. The private key beside it is only checked to exist, through exists, never opened (panes.py:330). A key! spec matches by suffix on the key's ids and fingerprints (panes.py:290, i.endswith(exact)). That is gpg's own rule for a key ID, so a 16-hex ID names its key. It is kept on purpose: rules.md's line on exact records does not apply, and a reviewer must not change it to equality. Nothing calls it yet.

**Done when:**
- (1) Unit tests over fake funcs give each verdict: gpgsign off, a clean tree, a cached key, a key with no passphrase (C), a protected key not cached (blocked), a stub secret (#) passed over for the next signing subkey, a key! spec naming a subkey by its 16-hex id (a suffix of its fingerprint), an ssh key:: key listed and one not listed, a.pub whose private file exists (unknown), a call cut at the bound (unknown). (2) And the path shapes, each with its verdict: an absolute gpg.program, kept as it is; a relative one with a /, joined to the worktree; a bare-name gpg.program found by lookPath, and one it does not find (unknown); the gpg-connect-agent from the resolved gpg's directory; an absolute.pub, a ~/.pub from HOME, and a relative.pub joined to the worktree. (3) On a worktree copy without.git, a test goes red for each rule broken in turn: the newest-subkey pick, the cached check, the worktree join of an absolute path, PATH's gpg-connect-agent, the exists check beside a.pub, and the key! match made an equality.
