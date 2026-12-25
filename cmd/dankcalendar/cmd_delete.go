package main

import (
	"context"
	"flag"
	"fmt"

	"github.com/alcxyz/DankCalendar/internal/config"
	"github.com/alcxyz/DankCalendar/internal/ical"
	"github.com/alcxyz/DankCalendar/internal/output"
)

func cmdDelete(args []string) {
	fs := flag.NewFlagSet("delete", flag.ExitOnError)
	calIdx := fs.Int("calendar", 0, "calendar index")
	calID := fs.String("calendar-id", "", "calendar ID from list or calendars, used instead of the index")
	filename := fs.String("filename", "", "event ICS filename (e.g. uuid.ics)")
	listed := fs.String("etag", "", "event version from list; the server refuses the change if the event is newer")
	fs.Parse(args)

	if *filename == "" {
		exitError("--filename is required")
	}
	if err := ical.ValidateFilename(*filename); err != nil {
		exitError(err.Error())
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

	client, err := newCalendarClient(context.Background(), cfg, cal)
	if err != nil {
		exitError(err.Error())
	}

	target, err := eventURL(cal, *filename)
	if err != nil {
		exitError(err.Error())
	}

	event, err := client.ReadEvent(cal.URL, target)
	if err != nil {
		exitError("fetch event: " + err.Error())
	}
	if isRepeating(event.ICSData) {
		exitError(repeatingError)
	}
	etag := event.ETag
	if flagProvided(fs, "etag") {
		etag = *listed
	}
	if err := checkVersion(etag, event.ETag); err != nil {
		exitError(err.Error())
	}

	status, err := client.Delete(target, etag)
	if err != nil {
		exitError("DELETE: " + err.Error())
	}

	if status >= 200 && status < 300 {
		output.JSON(map[string]any{"success": true})
	} else {
		msg := fmt.Sprintf("server returned %d", status)
		switch status {
		case 403:
			msg = "this calendar is read-only"
		case 404:
			msg = "event not found"
		case 412:
			msg = changedError
		case 401:
			msg = "authentication failed"
		}
		output.JSON(map[string]any{"success": false, "error": msg})
	}
}
