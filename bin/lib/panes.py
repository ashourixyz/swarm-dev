import calendar, glob, json, os, re, shlex, subprocess, time
WHY_MAX = 60
def pane_records(state, keep):
    seen = set()
    for path in sorted(glob.glob(os.path.join(state, "*"))):
        if not os.path.isfile(path) or path.endswith(".tmp"):
            continue
        for line in open(path, errors="replace"):
            f = line.split()
            if not f or f[0] not in keep or f[0] in seen:
                continue
            seen.add(f[0])
            yield os.path.basename(path), f[0], (f[1] if len(f) > 1 else "-")
# herdr_labels: {id: label} from herdr's workspace or tab list as read, an entry with no id skipped (else
# its label would answer for every pane with no id); {} for one herdr did not give.
def herdr_labels(raw, key, id_key):
    try:
        return {x[id_key]: x.get("label") for x in json.loads(raw)["result"][key] if isinstance(x, dict) and x.get(id_key)}
    except (ValueError, KeyError, TypeError, AttributeError):
        return {}
# pane_ids: (workspace id, tab id) of a pane, each from the first of its herdr entries (its pane list's,
# its agent list's) that has it; the workspace else by the pane id's prefix, the tab else None.
def pane_ids(pane, entries):
    ids = lambda k: next((e.get(k) for e in entries if isinstance(e, dict) and e.get(k)), None)
    return ids("workspace_id") or pane.split(":")[0], ids("tab_id")
# pane_where: (workspace label, tab label) of a pane, by pane_ids, from labels = (workspace labels, tab
# labels). A workspace herdr gives no label for is "-". A tab herdr gives no label for (or no tab list)
# is record, the name swarm-dev gave the tab (its tab record's), with the tab's id when herdr gave one,
# `t1 (w1:t3)`, so where's and status's rows all tell swarm-dev's name from herdr's label.
def pane_where(pane, entries, labels, record="-"):
    ws, tab = pane_ids(pane, entries)
    return labels[0].get(ws) or "-", labels[1].get(tab) or (f"{record} ({tab})" if tab else record)
def agent_state(a, name, s=None):
    if a is None:
        return "EMPTY", True
    if s is not None:
        st = {"busy": "working", "waiting": "WAITING"}.get(s[0], s[0])
        return st, st not in ("working", "idle")
    st = a.get("agent_status") or "unknown"
    if st == "blocked":
        return "WAITING", True
    if st == "working":
        return "working", False
    if re.search(r"-done\d*$", name):
        return "retired", False
    return st, False
def session_id(log, name):
    line = None
    try:
        for l in open(log, encoding="utf-8", errors="replace"):
            f = l.rstrip("\n").split("\t")
            if len(f) == 7 and f[2] == name:
                line = f
    except OSError:
        pass
    return line[6] if line and line[3] == "claude" and line[6] not in ("", "-") else None
AUTOMATED_PROMPTS = ("<task-notification>", "[Request interrupted", "<command-name>", "<local-command")
def is_prompt(d):
    c = (d.get("message") or {}).get("content")
    if isinstance(c, list):
        c = next((x.get("text") for x in c if isinstance(x, dict) and x.get("type") == "text"), "")
    return not d.get("isMeta") and not str(c or "").startswith(AUTOMATED_PROMPTS)
def login_expired(log, name, projects):
    sid, last = session_id(log, name), None
    for path in glob.glob(os.path.join(projects, "*", sid + ".jsonl")) if sid else []:
        try:
            for l in open(path, encoding="utf-8", errors="replace"):
                if "\"type\":\"assistant\"" not in l and "\"type\":\"user\"" not in l:
                    continue
                try:
                    d = json.loads(l)
                except ValueError:
                    continue
                if not isinstance(d, dict) or d.get("isSidechain"):
                    continue
                if d.get("type") == "assistant" or (d.get("type") == "user" and is_prompt(d)):
                    last = d
        except OSError:
            return False
        break
    return last is not None and last.get("type") == "assistant" and last.get("error") == "authentication_failed"
def logged_at(d):   # a transcript entry's UTC timestamp as epoch seconds; 0 (long ago) when it has none
    try:
        t = d.get("timestamp")
        return calendar.timegm(time.strptime(t[:19], "%Y-%m-%dT%H:%M:%S")) if t.endswith("Z") else 0
    except (AttributeError, TypeError, ValueError):
        return 0
# SWARM_WAITS: the swarm.sh commands that wait with an end of their own (a timeout, a verdict, a merge's
# rounds); SWARM_AFTER: the swarm.sh commands a brief runs after one (`wait ... && swarm.sh tell ...`), which
# end at once; SHELL_GLUE: the words a background command may hold beside them and still be only that wait.
SWARM_WAITS = ("wait", "watch", "wait-pr", "merge")
SWARM_AFTER = ("tell",)
SHELL_GLUE = ("unset", "cd", "export", "echo", "printf", "true", "exit")
# swarm_wait(cmd): True when a Bash command is only swarm.sh waits: each part (split on ;, &&, ||, |, & and
# newlines, after 2>&1-style redirections go) is `[VAR=x ...] <path/>swarm.sh <a SWARM_WAITS or SWARM_AFTER
# word> ...` or starts with a SHELL_GLUE word, and one part at least is the wait. Any other part (#891's `$=x 2>/dev/null`,
# a script, a loop) or a command that does not parse is no swarm.sh wait.
def swarm_wait(cmd):
    if not isinstance(cmd, str):
        return False
    waits = 0
    for part in re.split(r"&&|\|\||[;|&\n]", re.sub(r"\d*>&\d*|&>>?", " ", cmd)):
        try:
            words = shlex.split(part)
        except ValueError:
            return False
        while words and re.match(r"^[A-Za-z_]\w*=", words[0]):
            words = words[1:]
        if not words or words[0] in SHELL_GLUE:
            continue
        if os.path.basename(words[0]) != "swarm.sh" or len(words) < 2 or words[1] not in SWARM_WAITS + SWARM_AFTER:
            return False
        waits += words[1] in SWARM_WAITS
    return waits > 0
# TASK_SECONDS: how long task_ended's lsof may take; past it the task is not called ended.
TASK_SECONDS = 10
def task_text(content):   # a tool_result's content as text: a string, or its text blocks joined
    if isinstance(content, str):
        return content
    return "\n".join(c.get("text") or "" for c in content if isinstance(c, dict)) if isinstance(content, list) else ""
def task_ended(path):
    # True when no process holds <path>, a background Bash task's output file, open: the task's shell and
    # everything it started have exited. Claude Code's launch result names that file, and the task's shell
    # and its children write their stdout and stderr to it until they end. A file that is gone, or a
    # process list that cannot be read (/proc on Linux, lsof elsewhere), is no end: the task counts as before.
    # lsof exits 1 with no PID both when no process holds the file and when it failed (a file deleted since
    # the check above, say), so only an lsof that also printed no error is an end.
    real = os.path.realpath(path)
    if not os.path.isfile(real):
        return False
    if os.path.isdir("/proc/self/fd"):
        for fd in glob.glob("/proc/[0-9]*/fd/*"):
            try:
                if os.readlink(fd) == real:
                    return False
            except OSError:
                continue
        return True
    try:
        p = subprocess.run(["lsof", "-t", "-w", "--", real], stdin=subprocess.DEVNULL, capture_output=True,
                           text=True, timeout=TASK_SECONDS)
    except (OSError, subprocess.SubprocessError):
        return False
    return p.returncode == 1 and not p.stdout.strip() and not p.stderr.strip()   # 0 lists the holders
def bg_running(log, name, projects, stall_minutes="", now=""):
    sid, live, monitors = session_id(log, name), {}, set()   # live: task id -> when its launch was logged
    outs = {}   # outs: a background Bash task's id -> the output file its launch result names
    bash, waits = {}, set()   # bash: a background Bash call's tool_use id -> its command; waits: swarm_wait tasks
    for path in glob.glob(os.path.join(projects, "*", sid + ".jsonl")) if sid else []:
        try:
            for l in open(path, encoding="utf-8", errors="replace"):
                if not any(k in l for k in ("backgroundTaskId", "async_launched", "taskId", "<task-notification>", '"Monitor"', "run_in_background")):
                    continue
                try:
                    d = json.loads(l)
                except ValueError:
                    continue
                if not isinstance(d, dict) or d.get("isSidechain"):
                    continue
                content = (d.get("message") or {}).get("content")
                items = [c for c in content if isinstance(c, dict)] if isinstance(content, list) else []
                if d.get("type") == "assistant":   # which tool_use ids are Monitor calls, and background Bash's commands
                    uses = [c for c in items if c.get("type") == "tool_use"]
                    monitors.update(c.get("id") for c in uses if c.get("name") == "Monitor")
                    bash.update((c.get("id"), (c.get("input") or {}).get("command")) for c in uses
                                if c.get("name") == "Bash" and isinstance(c.get("input"), dict) and c["input"].get("run_in_background"))
                    continue
                r = d.get("toolUseResult")
                if isinstance(r, dict):
                    if isinstance(r.get("backgroundTaskId"), str):
                        live[r["backgroundTaskId"]] = logged_at(d)
                        out = re.search(r"Output is being written to: (/[^\n]*/tasks/%s\.output)" % re.escape(r["backgroundTaskId"]),
                                        "\n".join(task_text(c.get("content")) for c in items))
                        if out:
                            outs[r["backgroundTaskId"]] = out.group(1)
                        if any(swarm_wait(bash.get(c.get("tool_use_id"))) for c in items):
                            waits.add(r["backgroundTaskId"])
                    if r.get("status") == "async_launched" and isinstance(r.get("agentId"), str):
                        live[r["agentId"]] = logged_at(d)
                    # A Monitor's taskId only: a task-list tool's (TaskUpdate) gets no notification.
                    if isinstance(r.get("taskId"), str) and any(c.get("tool_use_id") in monitors for c in items):
                        live[r["taskId"]] = logged_at(d)
                    continue
                text = json.dumps([(d.get("message") or {}).get("content"), (d.get("attachment") or {}).get("prompt")])
                for n in re.findall(r"<task-notification>.*?</task-notification>", text):
                    if "<status>" in n:   # an end; a check-in on a running shell carries none
                        for t in re.findall(r"<task-id>([\w-]+)</task-id>", n):
                            live.pop(t, None)
        except OSError:
            return False
        break
    # A task whose output file no process holds has ended, notified or not: on 2026-11-15 three builders sat
    # idle for 3 hours on background test runs that had finished, their end never delivered. Read last, and
    # only for a task that would count, so most calls read no process list.
    gone = lambda k: k in outs and task_ended(outs[k])
    if not stall_minutes:
        return any(not gone(k) for k in live)
    cap, t = TEST_RUN_STALLS * int(stall_minutes) * 60, float(now) if now else time.time()
    return any((k in waits or t - at < cap) and not gone(k) for k, at in live.items())
# USAGE_TAIL: how many of the pane's last non-empty lines the live usage-limit dialog's options sit in.
USAGE_TAIL = 8
USAGE_OPTION = r"[\s│]*(?:❯\s*)?(\d+)\.\s*"
USAGE_PROMPT = re.compile(r"[\s│]*(>|❯)(\s|$)(?!\s*\d+\.)")
def usage_limit(text):
    lines = [l for l in (text or "").splitlines() if l.strip()]
    tail = lines[max([i for i, l in enumerate(lines) if re.match("(⏺|●)", l)] or [-1]) + 1:]
    # The live dialog: both options among the last lines, and no prompt line (an input box) under the
    # second, which a submitted prompt quoting the dialog always has.
    last = tail[-USAGE_TAIL:]
    stop = [i for i, l in enumerate(last) if re.match(USAGE_OPTION + "Stop and wait for limit to reset", l)]
    go = [(i, m.group(1)) for i, l in enumerate(last) for m in [re.match(USAGE_OPTION + "Wait here, then continue automatically", l)] if m]
    if stop and go and not any(USAGE_PROMPT.match(l) for l in last[go[-1][0] + 1:]):
        return "dialog", go[-1][1]
    joined = "\n".join(tail)
    if "Usage limit reached" in joined and re.search("Continuing shortly|limit resets", joined):
        return "waiting", ""
    return None
# READ_SECONDS: how long one pane read (pane_text) may take.
READ_SECONDS = 10
def pane_text(pane):
    # Under a report's deadline (SWARM_REPORT_END, an epoch to the millisecond, with SWARM_REPORT_SKIP_FILE:
    # status sets them on status_report.py), the read takes at
    # most the time left, and one due at or past the deadline never starts. Either way it is recorded as
    # skipped, as report_read (merge.sh) records a read it cuts, under the name the shell's herdr wrapper
    # gives the same read. With no deadline (tidy, the agents.sh snippets), READ_SECONDS, and
    # nothing is recorded.
    timeout, end = READ_SECONDS, os.environ.get("SWARM_REPORT_END")
    if end:
        try:
            timeout = min(READ_SECONDS, float(end) - time.time())
        except ValueError:
            end = None
        if end and timeout < 0.001:
            read_skipped()
            return ""
    try:
        return subprocess.run(["herdr", "agent", "read", pane, "--source", "recent-unwrapped"], capture_output=True, text=True, timeout=timeout).stdout
    except subprocess.TimeoutExpired:
        if end:
            read_skipped()
        return ""
    except (OSError, subprocess.SubprocessError):
        return ""
def read_skipped():
    path = os.environ.get("SWARM_REPORT_SKIP_FILE")
    if path:
        try:
            with open(path, "a") as f:
                f.write("herdr agent read\n")
        except OSError:
            pass
# BRIEF_PASTE: how Claude Code shows a collapsed paste, a brief herdr typed into the pane.
BRIEF_PASTE = re.compile(r"\[Pasted text #\d+")
def box_borders(lines):
    # The last two border lines at the margin (─, ╭─ or ╰─), with no reply from the upper one down: the
    # input box pane_stop (agents.sh) reads when the pane has two or more. None when there is no such
    # pair. pane_stop also takes a lone border line as the box's top; turn_lines reads that.
    borders = [i for i, l in enumerate(lines) if re.match("(╭|╰)?─", l)]
    if len(borders) < 2 or any(re.match("(⏺|●)", l) for l in lines[borders[-2]:]):
        return None
    return borders[-2], borders[-1]
def input_box(text):
    # The input box: the lines between its borders (box_borders). None when there is no such box.
    lines = (text or "").splitlines()
    b = box_borders(lines)
    return None if b is None else lines[b[0] + 1:b[1]]
def unsent_brief(text):
    # A paste left in the input box. A submitted one above the box (`> [Pasted text #1 ...]`) is not.
    return any(BRIEF_PASTE.search(l) for l in input_box(text) or [])
# PROMPT_OPTION: the selected option of a live menu, a permission prompt's or a dialog's (`❯ 1. Yes`).
PROMPT_OPTION = re.compile(r"[\s│]*❯\s*\d+\.\s*\S")
# BOX_PROMPT: the input box's first line, its prompt at the margin. A dialog between two border lines
# starts with an indented title, a framed one with │.
BOX_PROMPT = re.compile(r"(>|❯)(\s|$)")
# STOP_LINE: a reply (⏺ or ●, at any indent) or a submitted prompt (`> text` or `❯ text` at the margin):
# the lines on which pane_stop (agents.sh) starts or clears a stop. pane_stop's auto-denied tool result
# is no stop here.
STOP_LINE = re.compile(r"\s*(⏺|●)|(>|❯) +\S")
# LOGIN_STOP: Claude Code's "<reason> · Please run /login", not a reply that only mentions /login.
LOGIN_STOP = re.compile(r"(⏺|●)\s*([^·]*·\s*)?Please run /login\s*(·|$)")
API_STOP = re.compile(r"(⏺|●)\s*API Error( \([^)]*\))?:")
MANUAL_MODE = re.compile(r"\s*⏸ manual mode on")
MID_COMMAND = "esc to interrupt"
def turn_lines(lines):
    # The lines pane_stop (agents.sh) reads for a stop: those above the input box's top border (the
    # second-to-last border line at the margin, or the only one), or every line when a reply (⏺ or ● at
    # the margin) sits on or below that border.
    borders = [i for i, l in enumerate(lines) if re.match("(╭|╰)?─", l)]
    top = borders[-2] if len(borders) > 1 else borders[-1] if borders else len(lines)
    return lines if any(re.match("(⏺|●)", l) for l in lines[top:]) else lines[:top]
def stuck_kind(text):
    # What the pane's last screen is stuck on, else None. It reads the lines after the last reply (⏺ or
    # ● at the margin), and the input box: box_borders' pair when the first line between them is
    # BOX_PROMPT, so a dialog between two border lines is no box.
    #   prompt: a live menu, a permission prompt ("Do you want to proceed?") or a dialog ("Teach auto
    #     mode about your environment?"): a selected option after the last reply and outside the input
    #     box, with no input box and no running command (esc to interrupt) under it. usage_limit's
    #     dialog is none (wait answers it);
    #   login: the turn ended (the last STOP_LINE in turn_lines) on Claude Code's "<reason> · Please
    #     run /login" ("Login expired · Please run /login");
    #   api-error: the turn ended on an `API Error:` (or `API Error (<model>):`) reply at the margin, as
    #     pane_stop reads it, a model error (pane_stop's model-error) included;
    #   manual: the footer under the input box says manual mode.
    # Else a pane mid-command (esc to interrupt after the last reply), at an empty input box or on a
    # menu above the input box is none.
    lines = (text or "").splitlines()
    reply = max([i for i, l in enumerate(lines) if re.match("(⏺|●)", l)] or [-1])
    b = box_borders(lines)
    if b and not BOX_PROMPT.match(lines[b[0] + 1]):
        b = None
    sel = [i for i in range(reply + 1, len(lines))
           if PROMPT_OPTION.match(lines[i]) and not (b and b[0] < i < b[1])]
    if sel and not (b and b[0] > sel[-1]) and not any(MID_COMMAND in l for l in lines[sel[-1] + 1:]):
        return None if (usage_limit(text) or ("",))[0] == "dialog" else "prompt"
    if any(MID_COMMAND in l for l in lines[reply + 1:]):
        return None
    stop = ([""] + [l for l in turn_lines(lines) if STOP_LINE.match(l)])[-1]
    if LOGIN_STOP.match(stop):
        return "login"
    if API_STOP.match(stop):
        return "api-error"
    footer = lines[b[1] + 1:] if b else []
    return "manual" if any(MANUAL_MODE.match(l) for l in footer) else None
def turn_since(log, name, projects, since, slack):
    # True when <name>'s Claude session log has a turn start (a prompt typed or pasted in, not a tool
    # result or an automated prompt) stamped later than <slack> seconds before <since> (an events.tsv
    # time, written once the command that sent the prompt returned, so a turn it started may be stamped
    # before it). With <since> "-", any turn start in the session counts. None when it cannot say: no
    # session on record, or no readable log of it (Claude Code writes the log before the first prompt,
    # so a missing one is no sign that no turn ran).
    sid, cut = session_id(log, name), ""
    try:
        if since != "-":
            cut = time.strftime("%Y-%m-%dT%H:%M:%S", time.gmtime(calendar.timegm(time.strptime(since[:19], "%Y-%m-%dT%H:%M:%S")) - int(slack)))
    except (ValueError, OverflowError):
        return True   # an unreadable time: never resend on it
    for path in glob.glob(os.path.join(glob.escape(projects), "*", glob.escape(sid) + ".jsonl")) if sid else []:
        try:
            for l in open(path, encoding="utf-8", errors="replace"):
                if "\"timestamp\"" not in l:
                    continue
                try:
                    d = json.loads(l)
                except ValueError:
                    continue
                m = d.get("message") if isinstance(d, dict) else None
                c = m.get("content") if isinstance(m, dict) else None
                typed = isinstance(c, str) or (isinstance(c, list) and any(isinstance(x, dict) and x.get("type") == "text" for x in c))
                if typed and d.get("type") == "user" and not d.get("isSidechain") and is_prompt(d) \
                        and str(d.get("timestamp") or "")[:19] > cut:
                    return True
        except OSError:
            return None
        return False
    return None
def shown_state(a, name, s, log, projects):
    st, look = agent_state(a, name, s)
    if st == "idle" and s is not None and login_expired(log, name, projects):
        return "auth", True
    u = usage_limit(pane_text(a["pane_id"])) if st in ("working", "idle", "done", "WAITING") and a and a.get("pane_id") else None
    # The waiting line counts only while the turn runs: an idle session under it is idle.
    if u and (u[0] == "dialog" or st in ("working", "WAITING")):
        return "usage-limit", False
    return st, look
def session_state(log, name, listing):
    sid = session_id(log, name)
    if sid is None:
        return None
    try:
        entries = json.loads(listing) if listing is not None else None
    except ValueError:
        entries = None
    if not isinstance(entries, list):
        return "unknown", ""
    e = next((x for x in entries if isinstance(x, dict) and x.get("sessionId") == sid), None)
    st = e.get("status") if e is not None else None
    if st is None:
        return "gone", ""
    if st == "waiting":
        why = " ".join(str(e.get("waitingFor") or "").split())
        return st, why if len(why) <= WHY_MAX else why[:WHY_MAX - 1] + "…"
    return (st, "") if st in ("busy", "idle") else ("unknown", "")
# TEST_RUN_STALLS: how many stall_minutes a background task (bg_running; a swarm.sh wait has no limit) counts as work for, and how old a
# builder's own last sign of life may be for an unsignable worktree to hold its stall (agents.sh's sign_held).
# A test run (agents.sh's test_running) has no such limit: it is work for as long as it runs.
TEST_RUN_STALLS = 3
