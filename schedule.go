package main

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

var hhmmRe = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

func defaultSchedule() Schedule {
	return Schedule{
		SecurityOnly: true,
		Days:         []int{0, 1, 2, 3, 4, 5, 6},
		Time:         "03:00",
		RebootFrom:   "03:30",
		RebootTo:     "05:00",
	}
}

func normalizeSchedule(s *Schedule) {
	def := defaultSchedule()
	if !hhmmRe.MatchString(s.Time) {
		if s.Time == "" && len(s.Days) == 0 && !s.Enabled {
			// Settings saved by an older version: start from the defaults.
			*s = def
			return
		}
		s.Time = def.Time
	}
	if !hhmmRe.MatchString(s.RebootFrom) {
		s.RebootFrom = def.RebootFrom
	}
	if !hhmmRe.MatchString(s.RebootTo) {
		s.RebootTo = def.RebootTo
	}
	seen := map[int]bool{}
	days := []int{}
	for _, d := range s.Days {
		if d >= 0 && d <= 6 && !seen[d] {
			seen[d] = true
			days = append(days, d)
		}
	}
	s.Days = days
}

// weekdayIndex maps time.Weekday to 0 = Monday … 6 = Sunday.
func weekdayIndex(t time.Time) int { return (int(t.Weekday()) + 6) % 7 }

func minutesOf(hhmm string) int {
	var h, m int
	fmt.Sscanf(hhmm, "%d:%d", &h, &m)
	return h*60 + m
}

// inWindow tells whether now (minutes since midnight) is inside [from, to);
// the window may cross midnight (23:00–01:00).
func inWindow(now, from, to int) bool {
	if from == to {
		return false
	}
	if from < to {
		return now >= from && now < to
	}
	return now >= from || now < to
}

func (s Schedule) dayOn(d int) bool {
	for _, x := range s.Days {
		if x == d {
			return true
		}
	}
	return false
}

// dueUpdate: the schedule is on, today is a chosen day, the time has passed (a
// missed run is made up later the same day) and it has not run today yet.
func dueUpdate(s Schedule, lastRun string, now time.Time) bool {
	if !s.Enabled || !s.dayOn(weekdayIndex(now)) || lastRun == now.Format("2006-01-02") {
		return false
	}
	return now.Hour()*60+now.Minute() >= minutesOf(s.Time)
}

// dueReboot: automatic reboot is on, a reboot is needed, now is inside the
// window and the host was not rebooted automatically today.
func dueReboot(s Schedule, needed bool, lastReboot string, now time.Time) bool {
	if !s.AutoReboot || !needed || lastReboot == now.Format("2006-01-02") {
		return false
	}
	return inWindow(now.Hour()*60+now.Minute(), minutesOf(s.RebootFrom), minutesOf(s.RebootTo))
}

// nextRun returns when the next scheduled update starts ("" when off).
func nextRun(s Schedule, lastRun string, now time.Time) string {
	if !s.Enabled || len(s.Days) == 0 {
		return ""
	}
	for i := 0; i < 8; i++ {
		d := now.AddDate(0, 0, i)
		if !s.dayOn(weekdayIndex(d)) {
			continue
		}
		at := time.Date(d.Year(), d.Month(), d.Day(), minutesOf(s.Time)/60, minutesOf(s.Time)%60, 0, 0, now.Location())
		if i == 0 && lastRun == now.Format("2006-01-02") {
			continue
		}
		if i == 0 && at.Before(now) {
			return now.Format("2006-01-02 15:04")
		}
		return at.Format("2006-01-02 15:04")
	}
	return ""
}

// autoReboot reboots unless an update or a clean-up runs. Then nothing is
// recorded, and the scheduler asks again a minute later inside the window.
func autoReboot(now time.Time) bool {
	if beginReboot() != "" {
		return false
	}
	mu.Lock()
	state.LastAutoReboot = now.Format("2006-01-02")
	mu.Unlock()
	addHistory("auto_reboot", "", "ok", []string{})
	saveState()
	audit("system", "auto_reboot", "", "")
	notifyEvent("reboot_auto", nil)
	addLog("Automatic reboot (reboot required, inside the allowed window).")
	background(func() { rebootAfter(5 * time.Second) })
	return true
}

const schedRetry = 30 * time.Minute

func scheduler() {
	var notBefore time.Time // the last scheduled check failed: wait until then
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		now := time.Now()
		mu.Lock()
		s := state.Settings.Schedule
		last, lastReboot := state.LastAutoRun, state.LastAutoReboot
		needReboot, busy := state.RebootRequired, state.Updating || state.Checking
		state.NextAutoRun = nextRun(s, last, now)
		mu.Unlock()

		if !busy && !now.Before(notBefore) && dueUpdate(s, last, now) {
			if usingDefaultPassword() {
				addLog("Scheduled update skipped: the sample password from docker-compose.yml is still in use.")
				mu.Lock()
				state.LastAutoRun = now.Format("2006-01-02")
				mu.Unlock()
				saveState()
			} else {
				mu.Lock()
				state.LastAutoRun = now.Format("2006-01-02") // once a day, also when the install fails
				mu.Unlock()
				saveState()
				addLog("Scheduled update started.")
				if !doCheck() {
					// Installing from old lists would fail or miss patches.
					addLog("Scheduled update: the package lists could not be loaded. Trying again in 30 minutes.")
					mu.Lock()
					state.LastAutoRun = last
					mu.Unlock()
					saveState()
					notBefore = time.Now().Add(schedRetry)
					<-tick.C
					continue
				}
				kind := "auto"
				names := upgradeNames(kind, "")
				if left := dockerLeftOut(kind); len(left) > 0 {
					addLog("Left for a manual update, because it restarts Docker and this app drops off: " + strings.Join(left, ", "))
				}
				if len(names) == 0 {
					addLog("Scheduled update: nothing to install.")
				} else if startUpgrade(kind, "", len(names)) {
					runUpgrade(kind, "", names)
				}
			}
		} else if !busy && dueReboot(s, needReboot, lastReboot, now) {
			if usingDefaultPassword() {
				addLog("Automatic reboot skipped: the sample password from docker-compose.yml is still in use.")
				mu.Lock()
				state.LastAutoReboot = now.Format("2006-01-02")
				mu.Unlock()
				saveState()
			} else {
				autoReboot(now)
			}
		}
		<-tick.C
	}
}
