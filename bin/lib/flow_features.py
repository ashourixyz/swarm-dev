# Features, a flow section (flow_report.py gives its globals): each feature's uses from --since (by
# default the 30 days up to --until, or up to today) to --until, its metric and baseline, and delete?
# when unused or unmeasured (that verdict reads the last 30 days, whatever the window). A feature whose
# uses are effect:<name> shows what it did in place of a use count (EFFECTS), off while its setting is
# off, and delete? only when it is on and did nothing in the last 30 days.
import collections, datetime, os, re, subprocess, sys
import clock
from events_outcome import fields, outcome
from report import *
builds = rows   # outcomes' rows, one per build, before rows() below takes the name
recent = (clock.today() - datetime.timedelta(days=30)).isoformat()
if since == "0000-00-00":
    end = clock.today() if until == "9999-12-30" else datetime.date.fromisoformat(until)
    since = (end - datetime.timedelta(days=30)).isoformat()

def rows(path):
    return [l.rstrip("\n").split("\t") for l in open(path, errors="ignore")] if os.path.exists(path) else []

# (source, name, day) for every use the logs hold.
def local_day(t):
    try:
        return datetime.datetime.fromisoformat(t.replace("Z", "+00:00")).astimezone().date().isoformat()
    except ValueError:
        return None

uses = [("event", f[1], local_day(f[0])) for f in rows(events) if len(f) == 5 and outcome(f).startswith("ok") and local_day(f[0])]
uses += [(k, f[i], f[0]) for f in rows(agents) if len(f) == 7 for k, i in (("role", 1), ("agent", 2))]
uses += [("reviewer", f[5], f[0]) for f in finding_rows(findings)]

def count(sources, after, upto="9999-12-30"):
    n = 0
    for s in sources.split():
        kind, _, want = s.partition(":")
        n += sum(1 for k, name, day in uses if k == kind and after <= day <= upto
                 and (name == want or kind == "event" and name.startswith(want + ":")))
    return n

# What effect:<name> features did, from events.tsv. Each takes a window of local days and gives the
# row's uses cell, whether its setting is on, and whether it did anything. swarm.sh flow passes the
# project's goal and stall_minutes settings in SWARM_GOAL and SWARM_STALL_MINUTES.
def when(f):
    try:
        return datetime.datetime.fromisoformat(f[0].replace("Z", "+00:00"))
    except ValueError:
        return None

timed = [(t, f) for t, f in ((when(f), f) for f in rows(events) if len(f) == 5) if t]

def on_days(t, after, upto):
    return after <= t.astimezone().date().isoformat() <= upto

def within(after, upto):
    return [(t, f) for t, f in timed if on_days(t, after, upto)]

def builds_in(after, upto):
    return sum(1 for b in builds if after <= b.get("date", "") <= upto)

def per_100(n, of):
    return f"{100 * n / of:.0f}"

def many(n, word):
    return f"{n} {word}" + ("" if n == 1 else "s")

NUDGES = ("nudge", "tell:nudge")   # wait's own nudge of an idle builder, and one a conductor or the lead sends
MOVES = ("pr-opened", "first-green")   # the build's PR opened or went green
STARTS = ("story", "escalate")   # a build starts: its story, or a step-up's next rung (and a fresh restart, starts_build)

def stalled(f):
    # A stall wait --stall caught: it logs a stalled incident for each, before any step-up it runs.
    return f[1] == "incident" and outcome(f).startswith("stalled:")

def moved(f):
    # The story a line shows moving: its PR opening or going green, or its codex-review run.
    if f[1] in MOVES and outcome(f).startswith("ok"):
        return f[2]
    return fields(f).get("slug") if f[1] == "codex-review" else None

def starts_build(f):
    # A build's first line: its story, a step-up's next rung, or a restart in a fresh session
    # (restart_fresh); a restart that resumes the session goes on with the same build.
    return (f[1] in STARTS and outcome(f).startswith("ok")) or (f[1] == "restart" and outcome(f).startswith("ok (fresh on "))

def attempts():
    # Each story's build start lines, by their place in events.tsv (lines are appended in order, and
    # timed to the second, so the place orders two lines of one second); and the story a nudge's agent
    # name is: the one full slug that agent_name cuts to that name (cut_records), or the name itself
    # when none or two are.
    begun = collections.defaultdict(list)
    for i, (_, f) in enumerate(timed):
        if starts_build(f):
            begun[f[2]].append(i)
    full = cut_records(set(begun) | {m for _, f in timed for m in [moved(f)] if m})
    return begun, lambda name: full.get(name) or name

def build_of(begun, slug, i):
    # A story's build at line i: (slug, its last start at or before it), so a rebuild is a build of its own.
    return slug, max((j for j in begun.get(slug, ()) if j <= i), default=None)

def stall_effect(after, upto):
    minutes = int(os.environ["SWARM_STALL_MINUTES"])
    n = builds_in(after, upto)
    caught = sum(1 for _, f in within(after, upto) if stalled(f))
    begun, story = attempts()
    nudged, window = collections.defaultdict(list), datetime.timedelta(minutes=minutes)
    for i, (t, f) in enumerate(timed):
        if on_days(t, after, upto) and f[1] in NUDGES and outcome(f).startswith("ok"):
            nudged[build_of(begun, story(f[2]), i)].append((i, t))
    # A build moved when a line after its nudge, and no later than one stall window after it, shows it move.
    went = {b for i, (t, f) in enumerate(timed) if moved(f) for b in [build_of(begun, moved(f), i)]
            if b in nudged and any(j < i and t <= u + window for j, u in nudged[b])}
    sent = sum(len(v) for v in nudged.values())
    rate = f" ({per_100(caught, n)} and {per_100(sent, n)} per 100 builds)" if n else " (no builds, so no rate)"
    after_nudge = f"{len(went)} of {many(len(nudged), 'nudged build')} moved within {minutes} min" if nudged else "no build nudged"
    return f"{many(caught, 'stall')} caught, {many(sent, 'nudge')} sent over {many(n, 'build')}{rate}; {after_nudge}", True, bool(caught or went)

GOAL_ENDS = ("met", "bound", "impossible")   # the close causes of a build under a goal

def goal_effect(after, upto):
    turns = os.environ.get("SWARM_GOAL", "off")
    if turns == "off":
        return "-", False, False
    ends = collections.Counter(f[1].partition(":")[2] for _, f in within(after, upto)
                               if f[1] in ["close:" + c for c in GOAL_ENDS] and outcome(f).startswith("ok"))
    total = sum(ends.values())
    if not total:
        return "no build closed under a goal", True, False
    return (f"{ends['met']} of {many(total, 'build')} closed under a goal met it"
            f" ({ends['bound']} bound, {ends['impossible']} impossible)"), True, ends["met"] > 0

EFFECTS = {"stall": stall_effect, "goal": goal_effect}

root = os.path.dirname(os.path.dirname(os.path.abspath(features)))   # the features file's repo
def git(*args):
    got = subprocess.run(["git", "-C", root, *args], capture_output=True, text=True)
    return got.stdout if got.returncode == 0 else ""

# The oldest commit day of each #N in a subject's last `(#N)`.
merged = {}
for line in git("log", "--format=%cs %s", "HEAD").splitlines():
    m = re.fullmatch(r"(\S+) .*\(#(\d+)\)", line)
    if m:
        merged["#" + m.group(2)] = m.group(1)
try:
    board_dir = re.search(r"^\s*board_dir\s*=\s*(\S+)", open(os.path.join(root, ".claude/swarm/config")).read(), re.M).group(1)
except (OSError, AttributeError):
    board_dir = "docs"

def landed_day(landed):
    # The day a date or #PR landed, or None when it cannot be read.
    try:
        return datetime.date.fromisoformat(merged.get(landed, landed)).isoformat()
    except ValueError:
        return None

def settled(feature, landed):
    # Whether its uses can judge it: landed 30 days ago or more, or an epic that has left the board.
    day = landed_day(landed)
    if not day and re.fullmatch(r"[a-z][a-z0-9_-]*", landed):
        epic = os.path.join(board_dir, "epics", landed + ".md")
        if os.path.exists(os.path.join(root, epic)):
            return False
        day = git("log", "-1", "--diff-filter=D", "--format=%cs", "HEAD", "--", epic).strip()
        return day < recent if day else True
    if day:
        return day < recent
    print(f"swarm.sh flow: features: {feature}: landed {landed!r} is not a date, a #PR git log knows, or an epic; judged by its uses",
          file=sys.stderr)
    return True

print("feature\tuses\tmetric\tbaseline\tverdict" if os.path.exists(features) else f"no feature list at {features}")
for f in rows(features)[1:]:
    feature, landed, metric, baseline, sources = (f + [""] * 5)[:5]
    if not feature:
        continue
    if sources.startswith("effect:"):
        effect = EFFECTS.get(sources[len("effect:"):])
        if not effect:
            print("\t".join([feature, f"no effect named {sources[len('effect:'):]!r}", metric, baseline, "delete?"]))
            continue
        cell, on, _ = effect(since, until)
        idle = on and not effect(recent, "9999-12-30")[2] and settled(feature, landed)
        print("\t".join([feature, cell, metric, baseline, "off" if not on else "delete?" if not metric.strip() or idle else ""]))
        continue
    unlogged = sources.startswith("unlogged:")
    stale = settled(feature, landed) and not unlogged and count(sources, recent) == 0
    print("\t".join([feature, "-" if unlogged else str(count(sources, since, until)), metric, baseline,
                     "delete?" if not metric.strip() or stale else ""]))
