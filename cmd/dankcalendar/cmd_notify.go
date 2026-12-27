package main

import (
	"context"
	"encoding/json"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/alcxyz/DankCalendar/internal/caldav"
	"github.com/alcxyz/DankCalendar/internal/config"
	"github.com/alcxyz/DankCalendar/internal/ical"
	"github.com/alcxyz/DankCalendar/internal/output"
)

const (
	// notifyRecheck is the time to the next look if no event is near. Events
	// added elsewhere are noticed after that time.
	notifyRecheck = 5 * time.Minute
	// notifyRetry is the time to the next look otherwise.
	notifyRetry = time.Minute
)

// dueReminders returns the events that need a reminder now, and the time to the
// next look. list asks the servers for the events between now and the given time,
// without all-day events. Only the server decides whether an event is due, as the
// times of series and of unknown time zones cannot be trusted here.
func dueReminders(list func(end time.Time) ([]ical.Event, error), now time.Time, before time.Duration) ([]ical.Event, time.Duration) {
	due, err := list(now.Add(before))
	if err != nil || len(due) > 0 {
		return due, notifyRetry
	}
	near, err := list(now.Add(before + notifyRecheck))
	if err != nil || len(near) > 0 {
		return nil, notifyRetry
	}
	return nil, notifyRecheck
}

// timedEvents returns the events that are not all-day.
func timedEvents(results []caldav.EventResult, calIdx int, timezone string) []ical.Event {
	var events []ical.Event
	for _, r := range results {
		if ev := ical.ParseVEvent(r.ICSData, r.Href, calIdx, timezone); ev != nil && !ev.AllDay {
			events = append(events, *ev)
		}
	}
	return events
}

func cmdNotify(args []string) {
	fs := flag.NewFlagSet("notify", flag.ExitOnError)
	minutes := fs.Int("before", 15, "minutes before event to notify")
	fs.Parse(args)

	cfg, err := config.Load()
	if err != nil {
		exitError("config: " + err.Error())
	}

	now := time.Now()
	before := time.Duration(*minutes) * time.Minute

	clients := make([]*caldav.Client, len(cfg.Calendars))
	var clientErr error
	for i, cal := range cfg.Calendars {
		if clients[i], err = newCalendarClient(context.Background(), cfg, cal); err != nil {
			clients[i], clientErr = nil, err
		}
	}
	// A calendar that does not answer must not stop the reminders of the others.
	list := func(end time.Time) ([]ical.Event, error) {
		var events []ical.Event
		listErr := clientErr
		for i, cal := range cfg.Calendars {
			if clients[i] == nil {
				continue
			}
			results, err := clients[i].ListEvents(cal.URL, now, end)
			if err != nil {
				listErr = err
				continue
			}
			events = append(events, timedEvents(results, i, cfg.Timezone)...)
		}
		return events, listErr
	}
	allEvents, nextCheck := dueReminders(list, now, before)

	notified := loadNotified()
	count := 0

	for _, ev := range allEvents {
		key := ev.Summary + "|" + ev.Start
		if _, seen := notified[key]; seen {
			continue
		}

		// Build notification body
		var body []string
		if t := extractTime(ev.Start); t != "" {
			endT := extractTime(ev.End)
			if endT != "" && endT != t {
				body = append(body, t+" - "+endT)
			} else {
				body = append(body, t)
			}
		}
		if ev.Location != "" {
			body = append(body, ev.Location)
		}

		exec.Command("notify-send", "-i", "calendar", "-u", "normal",
			"-a", "DankCalendar", ev.Summary, strings.Join(body, "\n")).Run()

		notified[key] = now.Format(time.RFC3339)
		count++
	}

	if count > 0 {
		saveNotified(notified)
	}

	// The widget waits this many seconds before it runs the command again.
	output.JSON(map[string]any{"notified": count, "nextCheck": int(nextCheck.Seconds())})
}

func extractTime(isoStr string) string {
	if idx := strings.IndexByte(isoStr, 'T'); idx >= 0 {
		t := isoStr[idx+1:]
		if len(t) >= 5 {
			return t[:5]
		}
	}
	return ""
}

func notifyStatePath() string {
	cache := os.Getenv("XDG_CACHE_HOME")
	if cache == "" {
		home, _ := os.UserHomeDir()
		cache = filepath.Join(home, ".cache")
	}
	return filepath.Join(cache, "dankcalendar", "notified.json")
}

func loadNotified() map[string]string {
	data, err := os.ReadFile(notifyStatePath())
	if err != nil {
		return make(map[string]string)
	}
	var m map[string]string
	if err := json.Unmarshal(data, &m); err != nil {
		return make(map[string]string)
	}
	// Prune entries older than 24h
	cutoff := time.Now().Add(-24 * time.Hour).Format(time.RFC3339)
	for k, v := range m {
		if v < cutoff {
			delete(m, k)
		}
	}
	return m
}

func saveNotified(m map[string]string) {
	p := notifyStatePath()
	os.MkdirAll(filepath.Dir(p), 0700)
	data, _ := json.Marshal(m)
	os.WriteFile(p, data, 0600)
}
