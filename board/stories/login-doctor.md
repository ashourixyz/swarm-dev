---
kind: code
status: blocked
epic: login-check
depends_on: [login-before-build, outside-doctor]
needs: login-before-build (the checks of internal/logins and their words), outside-doctor (doctor's last line, which this one follows)
touches: ["internal/doctor/doctor.go:Checks and checkGhAuth", internal/doctor/logins.go, internal/doctor/logins_test.go, "cmd/swarm/doctor.go:ghAuthed and doctorCmd", "cmd/swarm/doctor_machine_test.go:the exact lines", "internal/doctor/doctor_test.go:the gh login", docs/running.md:doctor]
estimate_lines: 150
easy: false
---

# swarm.sh doctor says which logins are checked before a build, and which cannot be

Needs from login-before-build: internal/logins' checks and words. From outside-doctor: the order of doctor's lines.

- The gh login line uses the same check a build's start does, so doctor and a start cannot disagree. Bad is `missing:` with `gh auth login`, as now. When GitHub gave no answer on the login it is `not confirmed: gh login: GitHub did not answer, so it was not checked`, and not `missing:`.
- One more line for the provider this session runs on, after the outside check's. On a Claude login: `ok: Claude login: logged in, checked before each build; a login the server has ended shows only when an agent stops on it`, or `missing:` with `/login`.
- On Bedrock, Foundry or Vertex: `ok: <provider> login: not checked, since no command checks it without sending its key or token`. It is never `missing:` and never changes the exit code.
- doctor prints no account name and no word of what gh or claude printed.
- Docs: doctor in docs/running.md says which logins are checked, which are not and why.

**Done when:**

- A table test gives the exact line and exit for gh fine, bad and offline, and for the Claude login fine, bad and not checked. Say `missing:` for the offline case and it goes red.
- A test: on each of Bedrock, Foundry and Vertex the line says not checked, claude is not started and the exit is as without the line. Drop a provider and it goes red.
- A test: a stub that prints a made-up account name leaves it out of doctor's output. Print the stub's words and it goes red.
