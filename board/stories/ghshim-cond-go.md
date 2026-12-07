---
kind: code
status: blocked
epic: port-hooks
port: true
depends_on: [path-hash-entry, readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers]
needs: path-hash-entry: internal/pathhash's cksum CRC, which this exports as CRC and reuses.; the epics this one waits on (readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers): this epic is planned ahead of them, so every story waits until they land
touches: [internal/ghshim/cond.go, internal/ghshim/cond_test.go, internal/ghshim/kept.go, internal/ghshim/kept_test.go, internal/ghshim/testdata/cond/, internal/pathhash/pathhash.go:CRC, internal/pathhash/pathhash_test.go:CRC cases]
estimate_lines: 280
easy: false
---

# Go decides which gh api reads go conditional, and keeps their answers as the shim does, with no caller yet

Needs path-hash-entry: internal/pathhash, whose POSIX cksum CRC this reuses, so the module keeps one cksum. Adds files to internal/ghshim with no package comment (ghshim-log-go owns doc.go; neither story needs the other's code). No caller: ghshim-switch wires it. (1) CondArgs(args) is bin/gh-shim/gh:105-124 rule for rule: api, then one REST path with no { that is not graphql, and only --paginate (which sets paged), -H/--header (not an If- header), -q/--jq not naming now, env or $ENV as a word, -X/--method GET, --hostname and -p/--preview. (2) Key(host, args): printf '%q ' of GH_HOST and each arg (:181), so old and new shims share one file (P4). Match bash 3.2 and 5 on the ASCII args the swarm passes; any other arg may key differently, which costs only a plain read. (3) Checksum(s): cksum's CRC and length of s plus the LF the here-string adds, as <crc>-<length> (:126-131). The CRC is internal/pathhash's: export it there as CRC(data) uint32 beside PathHash, which then uses it. (4) The kept file <SWARM_GH_ETAG>/<checksum of key>.etag: key, ETag (empty for many pages), the output's checksum, then the output. It is read whole, and trusted only when the key, the ETag's form (ETAG_RE, :45) and the checksum match (:185-190). It is written to .<pid>.new.tmp and renamed over (:136-140). (5) The prune: about one call in every, delete *.etag and *.tmp older than ETAG_KEEP_MINUTES, as find -mmin +1440 counts (:141-142); the caller draws the chance. Files go through iface.Store. Go testdata records the bash's key, checksum and file bytes for each case.

**Done when:**
- (1) go test ./internal/ghshim/ ./internal/pathhash/ pass, each want as the bash gave it: CondArgs on each flag form, a second path, {owner}, graphql, a jq with now and one with nowhere; Key on an arg with a space, a quote and a tab; Checksum on the empty string and on 1 MB; a kept file with a wrong key, a bad ETag, a short output, and a good one; the prune keeping a 1439-minute file and deleting a 1441-minute one; PathHash's cases unchanged. (2) On a worktree copy without .git, the test goes red with an If- header allowed, with Checksum dropping the LF, and with a file trusted when its checksum is wrong; the PR quotes the FAIL lines. (3) gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
