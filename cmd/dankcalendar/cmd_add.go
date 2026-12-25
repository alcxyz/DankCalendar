package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/alcxyz/DankCalendar/internal/config"
	"github.com/alcxyz/DankCalendar/internal/ical"
	"github.com/alcxyz/DankCalendar/internal/output"
)

func cmdAdd(args []string) {
	fs := flag.NewFlagSet("add", flag.ExitOnError)
	calIdx := fs.Int("calendar", 0, "calendar index")
	calID := fs.String("calendar-id", "", "calendar ID from list or calendars, used instead of the index")
	summary := fs.String("summary", "", "event title")
	location := fs.String("location", "", "event location")
	description := fs.String("description", "", "event description")
	startStr := fs.String("start", "", "start time (YYYY-MM-DDTHH:MM or YYYY-MM-DD for all-day)")
	endStr := fs.String("end", "", "end time (YYYY-MM-DDTHH:MM or YYYY-MM-DD for all-day)")
	allDay := fs.Bool("all-day", false, "create all-day event")
	fs.Parse(args)

	if *summary == "" || *startStr == "" {
		exitError("--summary and --start are required")
	}

	cfg, err := config.Load()
	if err != nil {
		exitError("config: " + err.Error())
	}
	cal, err := selectCalendar(cfg, *calIdx, *calID)
	if err != nil {
		exitError(err.Error())
	}
	if cal.ReadOnly {
		output.JSON(map[string]any{"success": false, "error": "this calendar is read-only"})
		return
	}

	start, end, err := newEventTimes(*startStr, *endStr, *allDay, ical.LoadLocation(cfg.Timezone))
	if err != nil {
		exitError(err.Error())
	}

	uid := generateUID()
	filename := uid + ".ics"
	icsData := ical.BuildVEvent(uid, *summary, *location, *description, cfg.Timezone, start, end, *allDay)

	target, err := eventURL(cal, filename)
	if err != nil {
		exitError(err.Error())
	}

	client, err := newCalendarClient(context.Background(), cfg, cal)
	if err != nil {
		exitError(err.Error())
	}

	status, err := client.Put(target, []byte(icsData), "")
	if err != nil {
		exitError("PUT: " + err.Error())
	}

	if status >= 200 && status < 300 {
		output.JSON(map[string]any{"success": true})
	} else {
		msg := fmt.Sprintf("server returned %d", status)
		if status == 403 {
			msg = "this calendar is read-only"
		} else if status == 401 {
			msg = "authentication failed"
		}
		output.JSON(map[string]any{"success": false, "error": msg})
	}
}

// newEventTimes reads the start and end of a new event in the configured time
// zone. Without an end, the event lasts an hour or a day.
func newEventTimes(startStr, endStr string, allDay bool, local *time.Location) (start, end time.Time, err error) {
	layout, length := "2006-01-02T15:04", time.Hour
	if allDay {
		layout, length, local = "2006-01-02", 24*time.Hour, time.UTC
	}
	if start, err = time.ParseInLocation(layout, startStr, local); err != nil {
		return start, end, fmt.Errorf("invalid start: %w", err)
	}
	end = start.Add(length)
	if endStr != "" {
		if end, err = time.ParseInLocation(layout, endStr, local); err != nil {
			return start, end, fmt.Errorf("invalid end: %w", err)
		}
	}
	if !allDay {
		if start.Format(layout) != startStr || endStr != "" && end.Format(layout) != endStr {
			return start, end, errors.New(clockChangeError)
		}
		if err := checkClock([]ical.Time{{T: start}, {T: end}}, local); err != nil {
			return start, end, err
		}
	}
	if !end.After(start) {
		return start, end, errors.New("The event must end after it starts. Does it end on the next day?")
	}
	return start, end, nil
}

func generateUID() string {
	now := time.Now()
	return fmt.Sprintf("%d-%d", now.UnixNano(), os.Getpid())
}
