---
kind: code
status: ready
epic: waits-notified
depends_on: []
touches: [bin/settings/360-notify_minutes, bin/settings/365-quiet_hours, internal/quiethours/quiethours.go, internal/quiethours/quiethours_test.go, "internal/config/config.go:check, quiet_hours", internal/config/config_test.go:quiet_hours, "internal/config/testdata/edge-every-key:notify_minutes and quiet_hours", "internal/config/testdata/golden/edge-every-key:notify_minutes and quiet_hours", "internal/config/testdata/golden/no-file:notify_minutes and quiet_hours", "docs/reference-models.md:Settings notify_minutes and quiet_hours", "docs/method.md:Configuring a project, notifications"]
estimate_lines: 100
easy: true
---

# notify_minutes and quiet_hours say how often, and when, a notification may come

Needs nothing. Both settings do nothing until notify-watch lands, and their docs say what they are for.

- bin/settings/360-notify_minutes: default 30, check positive. The least time between two grouped notifications.
- bin/settings/365-quiet_hours: default empty, for none. Otherwise HH:MM-HH:MM, 24 hour, this machine's local time, such as 22:00-07:00. It may cross midnight. Equal ends and anything else stop swarm.sh with the file and line.
- New rules package internal/quiethours: Parse(value), and At(now), which gives whether now is inside and when the last quiet hours ended (zero with none set). It takes the zone from now and reads no clock. The start is inside, and the end is not.
- internal/config's check() gets one arm that calls Parse, so the form is checked in one place.
- Docs: one item each in docs/reference-models.md § Settings, and a short paragraph in docs/method.md. Leave AGENTS.md and README.md alone: no test asks for a lever line, and gh-api-auto is editing both lists.

**Done when:**

- A table test of At with 22:00-07:00 in a fixed zone: 21:59 and 07:00 are outside, 22:00, 00:00 and 06:59 inside, and the end given at 07:30 is that day's 07:00. One case is a range inside one day, and one is empty. Compare without the midnight case and it goes red.
- A config test: 22:00-07:00 and empty load; 22:00, 25:00-07:00, 7:00-8:00, 07:00-07:00 and `off` each fail with the file, the line and the form wanted. Drop the arm and it goes red.
- TestDefaultsMatchGolden passes with both defaults in golden/no-file, and edge-every-key names both keys.
