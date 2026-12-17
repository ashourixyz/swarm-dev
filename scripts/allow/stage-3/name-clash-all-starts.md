---
story: name-clash-all-starts
kind: fix
---

# Every agent start refuses a name that clashes in its first 32 characters

herdr cuts an agent name at 32 characters, so two full names that share their first 32 share one herdr
agent. Only `swarm.sh agent` and `review-agent` refused such a start before; `story`, `conduct`,
`step-up` (and `step-up --resume`) and `restart` freed the name, retiring an idle agent of another full
name, or refused a busy one as still working. Each now refuses with the clash line, naming its command,
before it frees the name, and opens no pane. A conductor is checked under its full conduct-<epic>,
and its holder's full name is read from its tab's label.

## clash_story stderr

```diff
-swarm: clash-start-with-a-slug-past-the: herdr could not start the agent: {"error":{"code":"agent_pane_busy","message":"the pane is busy"}}
+swarm: story: clash-start-with-a-slug-past-the-cut-one would run as clash-start-with-a-slug-past-the, its first 32 characters (herdr's limit on an agent name), and clash-start-with-a-slug-past-the-cut-two already runs under that name; nothing was started: herdr cannot tell the two apart, so clash-start-with-a-slug-past-the-cut-one cannot start while clash-start-with-a-slug-past-the-cut-two runs. Close clash-start-with-a-slug-past-the-cut-two once it is done, or give one of them a name that differs within its first 32 characters
```

## clash_story files

```diff
-written <root>/claude-config/swarm-dev/resume/<uuid-1>.argv
-written <root>/claude-config/swarm-dev/resume/<uuid-1>.py
-written <root>/h/agents
-written <root>/h/clash-start-with-a-slug-past-the.1
-written <root>/h/n
-written <root>/h/start-fail
```

```diff
-written <root>/proj/.swarm/retired.tsv
```

```diff
-written <root>/proj/.swarm/state/e
-written <root>/proj/.swarm/zdotdir/clash-start-with-a-slug-past-the/.zprofile
-written <root>/proj/.swarm/zdotdir/clash-start-with-a-slug-past-the/.zshenv
```

## clash_story file:<root>/proj/.swarm/events.tsv

```diff
-<time>	story	clash-start-with-a-slug-past-the-cut-one	w:lead	clash-start-with-a-slug-past-the: herdr could not start the agent: {"error":{"code":"agent_pane_busy","message":"the pane is busy"}} ~~ version=<version>
+<time>	story	clash-start-with-a-slug-past-the-cut-one	w:lead	story: clash-start-with-a-slug-past-the-cut-one would run as clash-start-with-a-slug-past-the, its first 32 characters (herdr's limit on an agent name), and clash-start-with-a-slug-past-the-cut-two already runs under that name; nothing was started: herdr cannot tell the two apart, so clash-start-with-a-slug-past-the-cut-one cannot start while clash-start-with-a-slug-past-the-cut-two runs. Close clash-start-with-a-slug-past-the-cut-two once it is done, or give one of them a name that differs within its first 32 characters ~~ version=<version>
```

## clash_story calls:fg

```diff
-herdr agent list
-herdr agent list
-herdr agent list
-herdr agent rename w:9 clash-start-with-a-slug-pas-done
-herdr agent list
-herdr pane list
-herdr pane split w:9 --direction right --cwd <root>/proj-wt/clash-start-with-a-slug-past-the-cut-one --no-focus
-herdr pane rename w:1 clash-start-with-a-slug-past-the-cut-one
-herdr pane run w:1 exec\ /usr/bin/env\ -i\ HERDR_ENV=1\ HERDR_PANE_ID=\"\$HERDR_PANE_ID\"\ HERDR_TAB_ID=\"\$HERDR_TAB_ID\"\ HERDR_WORKSPACE_ID=\"\$HERDR_WORKSPACE_ID\"\ HERDR_SOCKET_PATH=\"\$HERDR_SOCKET_PATH\"\ HERDR_BIN_PATH=\"\$HERDR_BIN_PATH\"\ /bin/bash\ <root>/proj/.swarm/launch/clash-start-with-a-slug-past-the.1
-herdr pane wait-output w:1 --match swarm:\ agent\ environment\ ready\ <pid>.1 --timeout 60000
-herdr agent start clash-start-with-a-slug-past-the --kind claude --pane w:1 --timeout 60000 -- --session-id <uuid-1> --model opus --effort high --permission-mode auto --disallowedTools Bash\(gh\ pr\ merge:\*\) --settings \{\"env\":\{\"SWARM_AGENT\":\"clash-start-with-a-slug-past-the\"\}\}
-herdr agent start clash-start-with-a-slug-past-the --kind claude --pane w:1 --timeout 60000 -- --session-id <uuid-1> --model opus --effort high --permission-mode auto --disallowedTools Bash\(gh\ pr\ merge:\*\) --settings \{\"env\":\{\"SWARM_AGENT\":\"clash-start-with-a-slug-past-the\"\}\}
-herdr pane close w:1
```

## clash_conduct_busy stderr

```diff
-swarm: conduct-clash-epic-past-the-cut-: an agent with this name is still working; wait for it, or use another name
+swarm: conduct: conduct-clash-epic-past-the-cut-one would run as conduct-clash-epic-past-the-cut-, its first 32 characters (herdr's limit on an agent name), and conduct-clash-epic-past-the-cut-two already runs under that name; nothing was started: herdr cannot tell the two apart, so conduct-clash-epic-past-the-cut-one cannot start while conduct-clash-epic-past-the-cut-two runs. Close conduct-clash-epic-past-the-cut-two once it is done, or give one of them a name that differs within its first 32 characters
```

## clash_conduct_busy file:<root>/proj/.swarm/events.tsv

```diff
-<time>	conduct	clash-epic-past-the-cut-one	w:lead	conduct-clash-epic-past-the-cut-: an agent with this name is still working; wait for it, or use another name ~~ version=<version>
+<time>	conduct	clash-epic-past-the-cut-one	w:lead	conduct: conduct-clash-epic-past-the-cut-one would run as conduct-clash-epic-past-the-cut-, its first 32 characters (herdr's limit on an agent name), and conduct-clash-epic-past-the-cut-two already runs under that name; nothing was started: herdr cannot tell the two apart, so conduct-clash-epic-past-the-cut-one cannot start while conduct-clash-epic-past-the-cut-two runs. Close conduct-clash-epic-past-the-cut-two once it is done, or give one of them a name that differs within its first 32 characters ~~ version=<version>
```

## clash_conduct_busy calls:fg

```diff
 herdr agent list
 herdr agent list
-herdr agent list
```

## clash_conduct_idle stderr

```diff
-swarm: conduct-clash-epic-past-the-cut-: herdr could not start the agent: {"error":{"code":"agent_pane_busy","message":"the pane is busy"}}
+swarm: conduct: conduct-clash-epic-past-the-cut-one would run as conduct-clash-epic-past-the-cut-, its first 32 characters (herdr's limit on an agent name), and conduct-clash-epic-past-the-cut-two already runs under that name; nothing was started: herdr cannot tell the two apart, so conduct-clash-epic-past-the-cut-one cannot start while conduct-clash-epic-past-the-cut-two runs. Close conduct-clash-epic-past-the-cut-two once it is done, or give one of them a name that differs within its first 32 characters
```

## clash_conduct_idle files

```diff
-written <root>/claude-config/swarm-dev/resume/<uuid-1>.argv
-written <root>/claude-config/swarm-dev/resume/<uuid-1>.py
-written <root>/h/agents
-written <root>/h/conduct-clash-epic-past-the-cut-.1
-written <root>/h/n
-written <root>/h/start-fail
-written <root>/h/workspaces
```

```diff
-written <root>/proj/.swarm/retired.tsv
-written <root>/proj/.swarm/state/clash-epic-past-the-cut-one
-written <root>/proj/.swarm/state/clash-epic-past-the-cut-two
-written <root>/proj/.swarm/zdotdir/conduct-clash-epic-past-the-cut-/.zprofile
-written <root>/proj/.swarm/zdotdir/conduct-clash-epic-past-the-cut-/.zshenv
```

## clash_conduct_idle file:<root>/proj/.swarm/events.tsv

```diff
-<time>	conduct	clash-epic-past-the-cut-one	w:lead	conduct-clash-epic-past-the-cut-: herdr could not start the agent: {"error":{"code":"agent_pane_busy","message":"the pane is busy"}} ~~ version=<version>
+<time>	conduct	clash-epic-past-the-cut-one	w:lead	conduct: conduct-clash-epic-past-the-cut-one would run as conduct-clash-epic-past-the-cut-, its first 32 characters (herdr's limit on an agent name), and conduct-clash-epic-past-the-cut-two already runs under that name; nothing was started: herdr cannot tell the two apart, so conduct-clash-epic-past-the-cut-one cannot start while conduct-clash-epic-past-the-cut-two runs. Close conduct-clash-epic-past-the-cut-two once it is done, or give one of them a name that differs within its first 32 characters ~~ version=<version>
```

## clash_conduct_idle calls:fg

```diff
-herdr agent list
-herdr agent list
-herdr agent list
-herdr agent rename w:9 conduct-clash-epic-past-the-done
-herdr agent list
-herdr workspace list
-herdr workspace create --label proj\ ·\ clash-epic-past-the-cut-one --cwd <root>/proj --no-focus
-herdr --version
-herdr agent list
-herdr agent list
-herdr tab create --workspace L --cwd <root>/proj --label clash-epic-past-the-cut-one --no-focus
-herdr pane rename w:1 conductor
-herdr pane run w:1 exec\ /usr/bin/env\ -i\ HERDR_ENV=1\ HERDR_PANE_ID=\"\$HERDR_PANE_ID\"\ HERDR_TAB_ID=\"\$HERDR_TAB_ID\"\ HERDR_WORKSPACE_ID=\"\$HERDR_WORKSPACE_ID\"\ HERDR_SOCKET_PATH=\"\$HERDR_SOCKET_PATH\"\ HERDR_BIN_PATH=\"\$HERDR_BIN_PATH\"\ /bin/bash\ <root>/proj/.swarm/launch/conduct-clash-epic-past-the-cut-.1
-herdr pane wait-output w:1 --match swarm:\ agent\ environment\ ready\ <pid>.1 --timeout 60000
-herdr agent start conduct-clash-epic-past-the-cut- --kind claude --pane w:1 --timeout 60000 -- --session-id <uuid-1> --model opus --effort high --permission-mode auto --disallowedTools Bash\(gh\ pr\ merge:\*\) --settings \{\"env\":\{\"SWARM_AGENT\":\"conduct-clash-epic-past-the-cut-\"\}\}
-herdr agent start conduct-clash-epic-past-the-cut- --kind claude --pane w:1 --timeout 60000 -- --session-id <uuid-1> --model opus --effort high --permission-mode auto --disallowedTools Bash\(gh\ pr\ merge:\*\) --settings \{\"env\":\{\"SWARM_AGENT\":\"conduct-clash-epic-past-the-cut-\"\}\}
-herdr pane close w:1
-herdr tab close L:t
```

## clash_step_up stderr

```diff
-swarm: clash-start-with-a-slug-past-the: herdr could not start the agent: {"error":{"code":"agent_pane_busy","message":"the pane is busy"}}
+swarm: step-up: clash-start-with-a-slug-past-the-cut-one would run as clash-start-with-a-slug-past-the, its first 32 characters (herdr's limit on an agent name), and clash-start-with-a-slug-past-the-cut-two already runs under that name; nothing was started: herdr cannot tell the two apart, so clash-start-with-a-slug-past-the-cut-one cannot start while clash-start-with-a-slug-past-the-cut-two runs. Close clash-start-with-a-slug-past-the-cut-two once it is done, or give one of them a name that differs within its first 32 characters
```

## clash_step_up files

```diff
-written <root>/claude-config/swarm-dev/resume/<uuid-1>.argv
-written <root>/claude-config/swarm-dev/resume/<uuid-1>.py
```

```diff
-written <root>/h/clash-start-with-a-slug-past-the.1
-written <root>/h/n
-written <root>/h/start-fail
```

```diff
-written <root>/proj/.swarm/retired.tsv
-written <root>/proj/.swarm/state/e
-written <root>/proj/.swarm/zdotdir/clash-start-with-a-slug-past-the/.zprofile
-written <root>/proj/.swarm/zdotdir/clash-start-with-a-slug-past-the/.zshenv
```

## clash_step_up file:<root>/h/agents

```diff
-clash-start-with-a-slug-pas-done w:9 idle
+clash-start-with-a-slug-past-the w:9 idle
```

## clash_step_up calls:fg

```diff
 herdr agent list
 herdr --version
 herdr agent list
-herdr agent list
-herdr agent list
-herdr agent list
-herdr agent rename w:9 clash-start-with-a-slug-pas-done
-herdr agent list
-herdr pane list
-herdr pane split w:9 --direction right --cwd <root>/proj-wt/clash-start-with-a-slug-past-the-cut-one --no-focus
-herdr pane rename w:1 clash-start-with-a-slug-past-the-cut-one
-herdr pane run w:1 exec\ /usr/bin/env\ -i\ HERDR_ENV=1\ HERDR_PANE_ID=\"\$HERDR_PANE_ID\"\ HERDR_TAB_ID=\"\$HERDR_TAB_ID\"\ HERDR_WORKSPACE_ID=\"\$HERDR_WORKSPACE_ID\"\ HERDR_SOCKET_PATH=\"\$HERDR_SOCKET_PATH\"\ HERDR_BIN_PATH=\"\$HERDR_BIN_PATH\"\ /bin/bash\ <root>/proj/.swarm/launch/clash-start-with-a-slug-past-the.1
-herdr pane wait-output w:1 --match swarm:\ agent\ environment\ ready\ <pid>.1 --timeout 60000
-herdr agent start clash-start-with-a-slug-past-the --kind claude --pane w:1 --timeout 60000 -- --session-id <uuid-1> --model opus --effort medium --permission-mode auto --disallowedTools Bash\(gh\ pr\ merge:\*\) --settings \{\"env\":\{\"SWARM_AGENT\":\"clash-start-with-a-slug-past-the\"\}\}
-herdr agent start clash-start-with-a-slug-past-the --kind claude --pane w:1 --timeout 60000 -- --session-id <uuid-1> --model opus --effort medium --permission-mode auto --disallowedTools Bash\(gh\ pr\ merge:\*\) --settings \{\"env\":\{\"SWARM_AGENT\":\"clash-start-with-a-slug-past-the\"\}\}
-herdr pane close w:1
```

## clash_resume stderr

```diff
-swarm: clash-start-with-a-slug-past-the: herdr could not start the agent: {"error":{"code":"agent_pane_busy","message":"the pane is busy"}}
+swarm: step-up: clash-start-with-a-slug-past-the-cut-one would run as clash-start-with-a-slug-past-the, its first 32 characters (herdr's limit on an agent name), and clash-start-with-a-slug-past-the-cut-two already runs under that name; nothing was started: herdr cannot tell the two apart, so clash-start-with-a-slug-past-the-cut-one cannot start while clash-start-with-a-slug-past-the-cut-two runs. Close clash-start-with-a-slug-past-the-cut-two once it is done, or give one of them a name that differs within its first 32 characters
```

## clash_resume files

```diff
-written <root>/claude-config/swarm-dev/resume/<uuid-1>.argv
-written <root>/claude-config/swarm-dev/resume/<uuid-1>.py
```

```diff
-written <root>/h/clash-start-with-a-slug-past-the.1
-written <root>/h/n
-written <root>/h/start-fail
```

```diff
-written <root>/proj/.swarm/retired.tsv
-written <root>/proj/.swarm/state/e
-written <root>/proj/.swarm/zdotdir/clash-start-with-a-slug-past-the/.zprofile
-written <root>/proj/.swarm/zdotdir/clash-start-with-a-slug-past-the/.zshenv
```

## clash_resume file:<root>/h/agents

```diff
-clash-start-with-a-slug-pas-done w:9 idle
+clash-start-with-a-slug-past-the w:9 idle
```

## clash_resume calls:fg

```diff
 herdr agent list
 herdr --version
 herdr agent list
-herdr agent list
-herdr agent list
-herdr agent list
-herdr agent rename w:9 clash-start-with-a-slug-pas-done
-herdr agent list
-herdr pane list
-herdr pane split w:9 --direction right --cwd <root>/proj-wt/clash-start-with-a-slug-past-the-cut-one --no-focus
-herdr pane rename w:1 clash-start-with-a-slug-past-the-cut-one
-herdr pane run w:1 exec\ /usr/bin/env\ -i\ HERDR_ENV=1\ HERDR_PANE_ID=\"\$HERDR_PANE_ID\"\ HERDR_TAB_ID=\"\$HERDR_TAB_ID\"\ HERDR_WORKSPACE_ID=\"\$HERDR_WORKSPACE_ID\"\ HERDR_SOCKET_PATH=\"\$HERDR_SOCKET_PATH\"\ HERDR_BIN_PATH=\"\$HERDR_BIN_PATH\"\ /bin/bash\ <root>/proj/.swarm/launch/clash-start-with-a-slug-past-the.1
-herdr pane wait-output w:1 --match swarm:\ agent\ environment\ ready\ <pid>.1 --timeout 60000
-herdr agent start clash-start-with-a-slug-past-the --kind claude --pane w:1 --timeout 60000 -- --session-id <uuid-1> --model opus --effort medium --permission-mode auto --disallowedTools Bash\(gh\ pr\ merge:\*\) --settings \{\"env\":\{\"SWARM_AGENT\":\"clash-start-with-a-slug-past-the\"\}\}
-herdr agent start clash-start-with-a-slug-past-the --kind claude --pane w:1 --timeout 60000 -- --session-id <uuid-1> --model opus --effort medium --permission-mode auto --disallowedTools Bash\(gh\ pr\ merge:\*\) --settings \{\"env\":\{\"SWARM_AGENT\":\"clash-start-with-a-slug-past-the\"\}\}
-herdr pane close w:1
```

## clash_restart stderr

```diff
-swarm: clash-start-with-a-slug-past-the: herdr could not start the agent: {"error":{"code":"agent_pane_busy","message":"the pane is busy"}}
+swarm: restart: clash-start-with-a-slug-past-the-cut-one would run as clash-start-with-a-slug-past-the, its first 32 characters (herdr's limit on an agent name), and clash-start-with-a-slug-past-the-cut-two already runs under that name; nothing was started: herdr cannot tell the two apart, so clash-start-with-a-slug-past-the-cut-one cannot start while clash-start-with-a-slug-past-the-cut-two runs. Close clash-start-with-a-slug-past-the-cut-two once it is done, or give one of them a name that differs within its first 32 characters
```

## clash_restart files

```diff
-written <root>/claude-config/swarm-dev/resume/<uuid-1>.argv
-written <root>/claude-config/swarm-dev/resume/<uuid-1>.py
```

```diff
-written <root>/h/clash-start-with-a-slug-past-the.1
-written <root>/h/n
-written <root>/h/start-fail
```

```diff
-written <root>/proj/.swarm/retired.tsv
-written <root>/proj/.swarm/state/e
-written <root>/proj/.swarm/zdotdir/clash-start-with-a-slug-past-the/.zprofile
-written <root>/proj/.swarm/zdotdir/clash-start-with-a-slug-past-the/.zshenv
```

## clash_restart file:<root>/h/agents

```diff
-clash-start-with-a-slug-pas-done w:9 idle
+clash-start-with-a-slug-past-the w:9 idle
```

## clash_restart calls:fg

```diff
 herdr agent list
 herdr --version
 herdr agent list
-herdr agent list
-herdr agent list
-herdr agent list
-herdr agent rename w:9 clash-start-with-a-slug-pas-done
-herdr agent list
-herdr pane list
-herdr pane split w:9 --direction right --cwd <root>/proj-wt/clash-start-with-a-slug-past-the-cut-one --no-focus
-herdr pane rename w:1 clash-start-with-a-slug-past-the-cut-one
-herdr pane run w:1 exec\ /usr/bin/env\ -i\ HERDR_ENV=1\ HERDR_PANE_ID=\"\$HERDR_PANE_ID\"\ HERDR_TAB_ID=\"\$HERDR_TAB_ID\"\ HERDR_WORKSPACE_ID=\"\$HERDR_WORKSPACE_ID\"\ HERDR_SOCKET_PATH=\"\$HERDR_SOCKET_PATH\"\ HERDR_BIN_PATH=\"\$HERDR_BIN_PATH\"\ /bin/bash\ <root>/proj/.swarm/launch/clash-start-with-a-slug-past-the.1
-herdr pane wait-output w:1 --match swarm:\ agent\ environment\ ready\ <pid>.1 --timeout 60000
-herdr agent start clash-start-with-a-slug-past-the --kind claude --pane w:1 --timeout 60000 -- --session-id <uuid-1> --model sonnet --effort high --permission-mode auto --disallowedTools Bash\(gh\ pr\ merge:\*\) --settings \{\"env\":\{\"SWARM_AGENT\":\"clash-start-with-a-slug-past-the\"\}\}
-herdr agent start clash-start-with-a-slug-past-the --kind claude --pane w:1 --timeout 60000 -- --session-id <uuid-1> --model sonnet --effort high --permission-mode auto --disallowedTools Bash\(gh\ pr\ merge:\*\) --settings \{\"env\":\{\"SWARM_AGENT\":\"clash-start-with-a-slug-past-the\"\}\}
-herdr pane close w:1
```
