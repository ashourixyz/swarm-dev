package main

// doctor_notify.go is doctor's test notification: sending it, and recording the user's yes to it, each a
// row of .swarm/notified.tsv (internal/notify).

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/doctor"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/notify"
	"github.com/redscaresu/swarm-dev/internal/quiethours"
)

// The test notification's title, and its text after the project's folder.
const (
	doctorNotifyTitle = "swarm-dev: test notification"
	doctorNotifyText  = ": this is how you hear that something waits on you. Tell Claude you saw it."
)

// The variables that hide a notification because of this session rather than the machine, beside
// leadCmdEnvAgent and leadCmdEnvGhCaller: internal/adapter/desktop's Hidden reads all four first.
const (
	doctorNotifyOffVar = "SWARM_NOTIFY"
	doctorNotifyOff    = "off"
	doctorNotifyCodex  = "CODEX_SANDBOX"
)

// The events.tsv line of a yes.
const (
	doctorNotifyEvent   = "doctor"
	doctorNotifyOutcome = "confirmed"
)

// doctorNotifyRefused is the exit code of a yes that is not recorded.
const doctorNotifyRefused = 1

// doctorNotify sends a test notification and records when, unless none can be shown here, the user has
// said they saw one, or it is quiet hours. It gives what doctor's line is made from.
func doctorNotify(c *call, d doctorDeps) doctor.Notification {
	if why := d.desktop.Hidden(); why != "" {
		return doctor.Notification{Hidden: why, SessionOnly: doctorNotifySession(d.getenv)}
	}
	now, record := d.now(), doctorNotifyRecord(c, d)
	yes, err := record.Row(notify.RowYes)
	if err != nil {
		return doctorNotifyErr("the record of what was sent could not be read, so no test was sent", err)
	}
	if !yes.IsZero() {
		return doctor.Notification{Yes: yes.In(now.Location()).Format(time.DateOnly)}
	}
	value := settingOf(c, "quiet_hours")
	hours, err := quiethours.Parse(value)
	if err != nil {
		return doctorNotifyErr("quiet_hours could not be read, so no test was sent", err)
	}
	if quiet, _ := hours.At(now); quiet {
		_, end, _ := strings.Cut(value, "-")
		return doctor.Notification{Quiet: end}
	}
	return doctorNotifySend(c, d, record)
}

// doctorNotifySend sends the test and records it.
func doctorNotifySend(c *call, d doctorDeps, record notify.File) doctor.Notification {
	if err := d.desktop.Notify(doctorNotifyTitle, filepath.Base(c.frame.project)+doctorNotifyText); err != nil {
		return doctorNotifyErr("the test could not be sent", err)
	}
	// A project that has not run init may have no .swarm/ yet.
	err := c.store.MkdirAll(filepath.Join(c.frame.project, ".swarm"))
	if err == nil {
		err = record.SetRow(notify.RowTest)
	}
	if err != nil {
		return doctorNotifyErr("a test was sent but could not be recorded, so a yes to it may be refused", err)
	}
	return doctor.Notification{}
}

// doctorNotifyErr is the notification's check stopped by err, on one line.
func doctorNotifyErr(what string, err error) doctor.Notification {
	return doctor.Notification{Err: what + ": " + strings.Join(strings.Fields(err.Error()), " ")}
}

// doctorNotifySession reports whether this session alone hides notifications, so the line must not speak
// for the machine.
func doctorNotifySession(getenv func(string) string) bool {
	return getenv(doctorNotifyOffVar) == doctorNotifyOff || doctorNotifyAgent(getenv) || getenv(doctorNotifyCodex) != ""
}

// doctorNotifyAgent reports whether this is an agent's session, by the variables swarm.sh lead reads.
func doctorNotifyAgent(getenv func(string) string) bool {
	return getenv(leadCmdEnvAgent) != "" || getenv(leadCmdEnvGhCaller) != ""
}

// doctorNotifyRecord is the project's .swarm/notified.tsv.
func doctorNotifyRecord(c *call, d doctorDeps) notify.File {
	return notify.File{Store: c.store, Now: d.now, Sleep: clock.Sleep, Project: c.frame.project}
}

// doctorNotifyYes is swarm.sh doctor --asked-file <file>: it records that the user saw the test, with their
// words from file (- for stdin), read and cleaned as merge's --asked-file is. It logs the line before it
// writes the row, so a yes that counts always has its words in the log. An agent's session, a file with no
// words and a project where no test was sent are each refused, writing nothing.
func doctorNotifyYes(c *call, d doctorDeps, file string) int {
	refuse := func(why string) int { return c.die(doctorNotifyRefused, "doctor: "+why) }
	if doctorNotifyAgent(d.getenv) {
		return refuse("an agent's session cannot record the user's yes, only the lead's can (" + leadCmdEnvAgent + " or " + leadCmdEnvGhCaller + " is set)")
	}
	words := &mergeRun{c: c, a: merge.RouteArgs{Asked: file}}
	if why := words.readAsked(); why != "" {
		return refuse(why)
	}
	record := doctorNotifyRecord(c, d)
	sent, err := record.Row(notify.RowTest)
	if err != nil {
		return refuse("cannot tell whether a test notification was sent: " + err.Error())
	}
	if sent.IsZero() {
		return refuse("no test notification was sent in this project, so there is no yes to record: run swarm.sh doctor first")
	}
	log := events.New(c.store, c.frame.project, c.frame.home, c.stderr)
	if err := log.Append(d.now(), doctorNotifyEvent, "-", doctorNotifyOutcome, words.asked); err != nil {
		return refuse("the yes is not recorded, as its line could not be logged: " + err.Error())
	}
	if err := record.SetRow(notify.RowYes); err != nil {
		return refuse("the yes is logged but does not count yet, so run this again: " + err.Error())
	}
	_, _ = fmt.Fprintln(c.stdout, "doctor: recorded that the user saw the test notification, so doctor sends no more in this project")
	return 0
}
