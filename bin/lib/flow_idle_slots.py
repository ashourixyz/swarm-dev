# Idle slots, a flow section (flow_report.py gives its globals): one TSV row per epic, then `all`; with
# --epic, that epic's row alone. idle_min: the minutes in the window when at least one of its stories
# was ready with no build, clashed with no running build, and its conductor ran; no_conductor_min: the
# same minutes while no conductor of its epic ran; most_ready: the most of its stories ready with no
# build at once, clashing or not. `all` takes the union of the epics' minutes, and the stories with no
# epic (the backlog conductor's). A story goes ready at an ok unblock, `reconcile ... ok (reopened)`,
# reset or reset:held event, or a close that sent it back: any close but the one that ended a build
# after its review or kept event (the builder's close leaves the story in review; a later close, the
# drop, sends it back). Its first wait runs from its first build's start less its ready_wait_min
# (outcomes' column), or from the last event before it that readied it if later (a reset), to that
# start; each later wait from the last such event since the build before to the next build's start;
# a story whose own build runs is not waiting. One on the board now that
# next would build (buildable_story: `status: ready`, a kind in SWARM_AGENT_KINDS or none, no epic or an
# active one; and not held), under what swarm.sh wrote to .swarm/board-state as touches_rows.front
# reads it, with no build since it went ready (one past that time that started at it or later)
# waits from then to the window's end; there the board's
# last commit to its status line on its default branch also readies it, dated by the merge as
# outcomes' board_log reads it, and a build with no start (no session log yet) on that day or later
# counts as built since, unless a close readied it. Builds keep agents.tsv's order: each runs from
# its started (with none, 00:00 local on its agents.tsv day, and no earlier than its slug's build
# before it ended, as throughput's) to its first ok close, or `reconcile ... ok (finished...)` (a
# merged story's builder, which reconcile closes itself), after that which no earlier build of its
# slug took, by the slug's next build with a known start (a close in its first second is the earlier
# build's), else to that start, else to the
# window's end. Two stories clash as touches_rows.py reads touches (the same file and part, or a part
# and one that starts with it, in the same repo, or both naming the bare file, but never a list file merge keeps both sides of;
# with SWARM_REPOS_DIR as build.sh's REPOS_DIR), unless one
# depends on the other (a stacked start), each story read as story_text reads it, so a build before
# --since counts too. A
# conductor runs from an ok `conduct` event to its next one, an ok close of its agent, a report event
# for it or its report file's time, as outcomes' held reads it; the backlog's agent is conduct-backlog
# or SWARM_BACKLOG_CONDUCTOR (conductor_name backlog).
# ponytail: a build with no close runs to the window's end; read its session log's last entry, as throughput does, if that misleads.
# ponytail: a story readied, never built and gone from the board (or set blocked) is not counted; read the board's history if those matter.
import collections, datetime, functools, glob, os, re, subprocess, sys, time
import touches_rows
from events_outcome import outcome
from report import AGENT_NAME_MAX, agent_name, cut_records
from touches_rows import deps as front_deps, entries, front, front_text, overlap
project_dir = os.path.dirname(os.path.dirname(findings))
board, repos_dir = os.environ.get("SWARM_BOARD", ""), os.environ.get("SWARM_REPOS_DIR", "")
board_state = os.path.join(os.path.dirname(events), "board-state")
touches_rows.state = os.path.join(board_state, "stories")   # front's overlay for a story

warned = []

def git(*args, quiet=False):
    # Its output, or "" when it fails; the first failure that is not quiet warns on stderr, as what it
    # read (a merged story's touches, a ready time) is then left out.
    got = subprocess.run(["git", "-C", board, *args], capture_output=True, encoding="utf-8", errors="replace")
    if got.returncode and not quiet and not warned:
        warned.append(args)
        why = (got.stderr.strip().splitlines() or [f"exit {got.returncode}"])[0]
        print(f"warning: idle_slots: git {args[0]} in {board} failed ({why}): what it reads is left out", file=sys.stderr)
    return got.stdout if got.returncode == 0 else ""

@functools.lru_cache(maxsize=None)
def board_ref():
    # The board's default branch (origin/HEAD, else HEAD); None with no commit yet.
    git("rev-parse", "--git-dir")   # warns when the board is no git repo
    return next((r for r in ("origin/HEAD", "HEAD") if git("rev-parse", "-q", "--verify", r, quiet=True)), None)

def board_log(*args):
    # internal/recurring's BoardLog, which outcomes reads the board through: git log on the board's default
    # branch, a commit dated by the merge that brought it.
    ref = board_ref()
    return git("log", ref, "--first-parent", "--diff-merges=first-parent", "--no-renames", *args) if ref else ""

def buildable(fm):
    # board.sh's buildable_story: ready, an agent's kind (or none), no epic or an active one.
    if fm.get("status") != "ready" or fm.get("kind", "") not in [""] + os.environ.get("SWARM_AGENT_KINDS", "").split():
        return False
    f = os.path.join(board, "epics", fm.get("epic", "") + ".md")
    if not fm.get("epic"):
        return True
    touches_rows.state = os.path.join(board_state, "epics")
    try:
        return os.path.isfile(f) and front(f).get("status") == "active"
    finally:
        touches_rows.state = os.path.join(board_state, "stories")

def story(slug):
    # Its front matter, as story_text finds it: on the board, else as the commit that deleted it left it.
    f = os.path.join(board, "stories", slug + ".md")
    if os.path.isfile(f):
        return front(f)
    c = git("log", "--diff-filter=D", "-1", "--format=%H", "--", f"stories/{slug}.md").strip()
    return {k: v.strip() for k, v in front_text(git("show", f"{c}^:./stories/{slug}.md")).items()} if c else {}

def secs(t):
    # A time in epoch seconds (local when it names no zone); None when it does not parse.
    try:
        return datetime.datetime.fromisoformat(t.replace("Z", "+00:00")).timestamp()
    except ValueError:
        return None

lo = secs(since) or float("-inf")   # since's 0000-00-00 placeholder does not parse
hi = min((datetime.datetime.fromisoformat(until) + datetime.timedelta(days=1)).timestamp(), time.time())

evs = []   # (time, fields) of each ok line, its outcome without the key=value tail
for line in open(events, errors="ignore") if os.path.exists(events) else ():
    e = line.rstrip("\n").split("\t")
    o = outcome(e)
    t = secs(e[0]) if len(e) == 5 and (o == "ok" or o.startswith("ok (")) else None
    if t is not None:
        evs.append((t, e[:4] + [o]))

# Stories are keyed by their full slug, conductors by their exact name. A close may name an agent by
# herdr's name, and a build with no session log has only agents.tsv's: agent_name's, which may be cut
# to AGENT_NAME_MAX characters or start with an added s. full gives such a name the one record whose
# agent_name it is (cut_records), and keeps it as it is when none or two are. Records are names whole
# by how they were written: the board's stories, those its history deleted, the briefs, conduct-<epic>
# for each ok conduct event, each slug a session log names that is no agent name, and the targets of
# the events a command logs under the slug it was given (all but close). Two slugs that share their
# first 32 characters stay two keys.
recorded = [os.path.basename(f)[:-3] for d in ([os.path.join(board, "stories")] if board else []) + [os.path.join(os.path.dirname(events), "briefs")]
            for f in glob.glob(os.path.join(glob.escape(d), "*.md")) if "." not in os.path.basename(f)[:-3]]
# Those the board's history deleted, read only for a name that may be a cut (AGENT_NAME_MAX long: its
# story, or any it starts) or start with agent_name's added s (its story, and the slug without it), so
# a run with no such name reads no history.
deleted = set()
for n in {e[2] for _, e in evs if e[1].split(":")[0] == "close"} | {r["slug"] for r in rows}:
    if re.fullmatch(r"s[0-9][a-z0-9_-]*", n):
        deleted |= {f"stories/{n}.md", f"stories/{n[1:]}.md"} | ({f"stories/{n[1:]}*.md"} if len(n) == AGENT_NAME_MAX else set())
    if re.fullmatch(r"[a-z][a-z0-9_-]*", n) and len(n) == AGENT_NAME_MAX:
        deleted.add(f"stories/{n}*.md")
recorded += [os.path.basename(f)[:-3] for f in (git("log", "--diff-filter=D", "--name-only", "--format=", "--", *sorted(deleted), quiet=True)
                                                 if board and deleted else "").split() if f.endswith(".md")]
recorded += ["conduct-" + e[2] for _, e in evs if e[1] == "conduct" and e[2] != "--backlog"]
recorded += [r["slug"] for r in rows if r["started"] and agent_name(r["slug"]) != r["slug"]]   # else maybe agents.tsv's name (slug_of)
recorded += [e[2] for _, e in evs if e[1] in ("unblock", "reset", "reset:held", "reconcile", "review", "kept")]
recorded = set(recorded) - {"README", "-"}
cuts = cut_records(recorded)
under = collections.defaultdict(set)   # agent_name -> the records it is, for a build keyed by a shared one
for n in recorded:
    under[agent_name(n)].add(n)

def full(n):
    return cuts.get(n) or n

conducts, closes, reports = collections.defaultdict(list), collections.defaultdict(list), collections.defaultdict(list)
readies, reviews = collections.defaultdict(list), collections.defaultdict(list)   # by full name: ready events; review or kept
stops = collections.defaultdict(list)   # by full name: what ends a build, its closes and reconcile's finishes
for t, e in evs:
    if e[1] in ("unblock", "reset", "reset:held") or e[1] == "reconcile" and e[4] == "ok (reopened)":
        readies[full(e[2])].append(t)
    elif e[1] in ("review", "kept"):
        reviews[full(e[2])].append(t)
    elif e[1] == "conduct":
        conducts[e[2]].append(t)
    elif e[1].split(":")[0] == "close":
        closes[full(e[2])].append(t)
        stops[full(e[2])].append(t)
    elif e[1] == "reconcile" and e[4].startswith("ok (finished"):
        stops[full(e[2])].append(t)
    elif e[1] == "report" and secs(e[4][len("ok ("):-1]) is not None:
        reports["--backlog" if e[2] == "backlog" else e[2]].append(secs(e[4][len("ok ("):-1]))

def conductor_runs(key):
    # The (start, end) of each run of the epic's conductor (key --backlog for the backlog's).
    if key == "--backlog":
        ends = [t for n in {"conduct-backlog", os.environ.get("SWARM_BACKLOG_CONDUCTOR", "")} - {""} for t in closes[n]]
    else:
        ends = list(closes["conduct-" + key])
    report = os.path.join(os.path.dirname(events), f"conduct-{'backlog' if key == '--backlog' else key}.report.md")
    ends += reports[key] + ([os.path.getmtime(report)] if os.path.exists(report) else [])
    starts = sorted(conducts[key])
    return [(s, min([t for t in ends + starts[i + 1:] if t > s] + [hi])) for i, s in enumerate(starts)]

by_slug = collections.defaultdict(list)   # key -> its rows, in agents.tsv order
for r in rows:
    by_slug[full(r["slug"])].append(r)
builds, starts, own = [], collections.defaultdict(list), collections.defaultdict(list)   # (key, start, end); key -> starts; key -> (start, end, its day when it has no start)
for slug, rs in by_slug.items():
    known, taken, ended = [secs(r["started"]) for r in rs], set(), None
    for i, r in enumerate(rs):
        b0 = known[i] if known[i] is not None else secs(r["date"] + "T00:00:00")
        if b0 is None:
            continue
        if known[i] is None:
            b0 = max(b0, ended) if ended is not None else b0
        upto = next((k for k in known[i + 1:] if k is not None), hi)
        c = min(((t, k) for k, t in enumerate(stops[slug]) if b0 <= t <= upto and k not in taken), default=None)
        taken.add(c[1] if c else None)   # by index, as throughput's: two in one second are two
        # A close at the next build's start is this build's: the retry started once it closed.
        ended = c[0] if c else upto
        builds.append((slug, b0, ended))
        starts[slug].append(b0)
        own[slug].append((b0, ended, r["date"] if known[i] is None else None))

def sent_back(slug, c):
    # Whether the close at c sent the story back to ready: not the first close after a review or kept
    # event since the build before it started, which leaves the story in review.
    since = [r for r in reviews[slug] if max((b for b in starts[slug] if b <= c), default=float("-inf")) <= r <= c]
    return not since or any(max(since) <= x < c for x in closes[slug])   # kept and its close share a second

def readied(slug):
    return readies[slug] + [c for c in closes[slug] if sent_back(slug, c)]

def built_since(slug, t, day):
    # A build that ran past t and started at t or later (one with no start: on day or later). A build
    # the readying close ended (it ends at t) is before it, however short.
    return any(b1 > t and (b0 >= t or d and d >= day) for b0, b1, d in own[slug])

epic_of, earliest = {}, {}   # key -> its epic; key -> (its first build's start, that build's ready_wait_min)
for r in rows:
    t, k = secs(r["started"]), full(r["slug"])
    epic_of[k] = r["epic"] or epic_of.get(k, "")   # a log-less build of a long slug: outcomes found no story, so no epic
    if t is not None and (k not in earliest or t < earliest[k][0]):
        earliest[k] = (t, r["ready_wait_min"])
ready = []
for slug, (t, w) in earliest.items():
    # The later of ready_wait's start and the last event before it that readied the story (a reset).
    t0 = max([x for x in readied(slug) if x < t] + ([t - 60 * int(w)] if w else []), default=None)
    if t0 is not None:
        ready.append((slug, t0, t))
for slug, bs in starts.items():
    bs = sorted(bs)
    for prev, b0 in zip(bs, bs[1:]):
        t = max((x for x in readied(slug) if prev < x <= b0), default=None)
        if t is not None:
            ready.append((slug, t, b0))
for f in sorted(glob.glob(os.path.join(glob.escape(board), "stories", "*.md"))) if board else ():
    name = os.path.basename(f)[:-3]
    fm = {} if name == "README" else front(f)
    if not buildable(fm) or fm.get("held_by"):
        continue
    slug = name
    commit = board_log("-1", "-s", "--format=%ct", "-G^status:", "--", f"stories/{name}.md").strip()
    t = max(readied(slug) + ([float(commit)] if commit else []), default=None)
    # After a close that sent it back, only a build past it is since (a build with no start after it
    # starts no earlier); else one with no start on its day or later is too.
    day = "~" if t is None or t in closes[slug] else datetime.date.fromtimestamp(t).isoformat()
    if t is not None and not built_since(slug, t, day):
        epic_of[slug] = fm.get("epic", "") or epic_of.get(slug, "")   # the board's own word on its epic
        ready.append((slug, t, hi))
files, needs = {}, {}   # slug -> its touches' entries; slug -> its depends_on

def known(s):
    if s not in files:
        fm = story(s)
        files[s], needs[s] = entries(fm, project_dir, repos_dir), {d for d in front_deps(fm) if d}
    return files[s]

# The keys of builds with no session log whose agents.tsv name two or more records are: such a build
# may be any of their stories'.
shared = {r["slug"] for r in rows if not r["started"] and len(under[r["slug"]]) > 1}

@functools.lru_cache(maxsize=None)
def clashes(a, b):
    # Whether waiting story a clashes with running build b. A shared build may be a's own, when a is one
    # of its stories, and clashes with what any of the others touches; no depends_on spares it.
    xs = known(a)
    if b in shared:
        return a != b and (a in under[b] or any(overlap(x, y) for x in xs for n in sorted(under[b] - {a}) for y in known(n)))
    return a != b and any(overlap(x, y) for x in xs for y in known(b)) and a not in needs[b] and b not in needs[a]

runs = {k: conductor_runs(k) for k in {epic_of[s] or "--backlog" for s, _, _ in ready}}
points = sorted({min(max(t, lo), hi) for _, s, e in ready + builds for t in (s, e)}
                | {min(max(t, lo), hi) for rs in runs.values() for s, e in rs for t in (s, e)})
idle, none, most, measured = collections.Counter(), collections.Counter(), collections.Counter(), set()
for a, b in zip(points, points[1:]):
    mid = (a + b) / 2
    running = [s for s, b0, b1 in builds if b0 <= mid < b1]
    # Each story once (two spans can cover one wait); not while its own build runs (reopened during it).
    waiting = {s for s, r0, r1 in ready if r0 <= mid < r1 and s not in running}
    # epic ("" for none) -> "idle" or "none": its stories share one conductor
    hit = {epic_of[s]: "idle" if any(r0 <= mid < r1 for r0, r1 in runs[epic_of[s] or "--backlog"]) else "none"
           for s in waiting if not any(clashes(s, o) for o in running)}
    for g, kind in hit.items():
        (idle if kind == "idle" else none)[g] += b - a
    # The project row apart, so an epic named all is still an epic.
    idle[None] += (b - a) * ("idle" in hit.values())
    none[None] += (b - a) * ("none" in hit.values())
    measured |= {epic_of[s] for s in waiting}   # epics a story waited in, for some minutes
    for g, n in collections.Counter(epic_of[s] for s in waiting).items():
        most[g] = max(most[g], n)
    most[None] = max(most[None], len(waiting))

# A zero row only for what had a story waiting in the window: with none, a line says so.
if epic and epic not in measured or not measured:
    print(f"no story{f' of epic {epic}' if epic else ''} was ready in the window")
    sys.exit()   # ends this section alone (flow_report.py)
print("epic\tidle_min\tno_conductor_min\tmost_ready")
for g in [epic] if epic else sorted(measured - {""}) + [None]:
    print("\t".join([g or "all", str(round(idle[g] / 60)), str(round(none[g] / 60)), str(most[g])]))
