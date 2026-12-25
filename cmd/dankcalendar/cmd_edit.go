package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"slices"
	"strings"

	"github.com/alcxyz/DankCalendar/internal/config"
	"github.com/alcxyz/DankCalendar/internal/ical"
	"github.com/alcxyz/DankCalendar/internal/output"
)

func cmdEdit(args []string) {
	fs := flag.NewFlagSet("edit", flag.ExitOnError)
	calIdx := fs.Int("calendar", 0, "calendar index")
	calID := fs.String("calendar-id", "", "calendar ID from list or calendars, used instead of the index")
	filename := fs.String("filename", "", "event ICS filename (e.g. uuid.ics)")
	title := fs.String("title", "", "new event title")
	startDate := fs.String("start-date", "", "new start date (YYYYMMDD)")
	startTime := fs.String("start-time", "", "new start time (HHMM)")
	endDate := fs.String("end-date", "", "new end date (YYYYMMDD)")
	endTime := fs.String("end-time", "", "new end time (HHMM)")
	location := fs.String("location", "", "new location (use empty string to clear)")
	description := fs.String("description", "", "new description (use empty string to clear)")
	allDay := fs.Bool("all-day", false, "convert to all-day event")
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

	// Read the current event
	event, err := client.ReadEvent(cal.URL, target)
	if err != nil {
		exitError("fetch event: " + err.Error())
	}
	icsData := event.ICSData
	if isRepeating(icsData) {
		exitError(repeatingError)
	}
	etag := event.ETag
	if flagProvided(fs, "etag") {
		etag = *listed
	}
	if err := checkVersion(etag, event.ETag); err != nil {
		exitError(err.Error())
	}

	// Apply modifications
	if *title != "" {
		icsData = setICSProperty(icsData, "SUMMARY", ical.EscapeICS(*title))
	}
	icsData, err = changeICSTimes(icsData, requestedTime{*startDate, *startTime}, requestedTime{*endDate, *endTime}, *allDay, cfg.Timezone)
	if err != nil {
		exitError(err.Error())
	}
	if flagProvided(fs, "location") {
		icsData = setICSProperty(icsData, "LOCATION", ical.EscapeICS(*location))
	}
	if flagProvided(fs, "description") {
		icsData = setICSProperty(icsData, "DESCRIPTION", ical.EscapeICS(*description))
	}

	// PUT back
	status, err := client.Put(target, []byte(icsData), etag)
	if err != nil {
		exitError("PUT: " + err.Error())
	}

	if status >= 200 && status < 300 {
		output.JSON(map[string]any{"success": true})
	} else {
		msg := fmt.Sprintf("server returned %d", status)
		switch status {
		case 403:
			msg = "this calendar is read-only"
		case 412:
			msg = changedError
		}
		output.JSON(map[string]any{"success": false, "error": msg})
	}
}

// icsText returns a property of the event without folds, or "".
func icsText(ics, propName string) string {
	for _, line := range parseICSLines(ics) {
		if line.prop == propName {
			return line.text
		}
	}
	return ""
}

func setICSProperty(ics, propName, escapedValue string) string {
	if escapedValue == "" && !hasICSLine(ics, propName) {
		return ics
	}
	return putICSLine(ics, propName, propName+":"+escapedValue)
}

// putICSLine replaces a property of the event, or adds it if the event has none.
func putICSLine(ics, propName, newLine string) string {
	if hasICSLine(ics, propName) {
		return replaceICSPrefixed(ics, propName, newLine)
	}
	var result []string
	inserted := false
	for _, line := range parseICSLines(ics) {
		if !inserted && (line.prop == "BEGIN" || line.prop == "END") {
			result = append(result, newLine)
			inserted = true
		}
		result = append(result, line.raw)
	}
	return strings.Join(result, "\n")
}

func flagProvided(fs *flag.FlagSet, name string) bool {
	provided := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == name {
			provided = true
		}
	})
	return provided
}

// repeatingError explains why repeating events cannot be changed. The widget
// shows single occurrences, but the file it would change holds all of them.
const repeatingError = "This event repeats. Change it in your calendar app, because a change here would affect every occurrence."

// changedError explains a request that the server refused because of its ETag.
const changedError = "This event was changed by another app. Close the form and open the event again."

// checkVersion makes sure that a change is based on the version that was just
// read and checked. CalDAV requires a strong ETag. Without one, a change could
// overwrite the change of another app.
func checkVersion(etag, read string) error {
	if !strings.HasPrefix(etag, `"`) {
		return errors.New("the server does not say which version of the event this is")
	}
	if etag != read {
		return errors.New(changedError)
	}
	return nil
}

// isRepeating reports whether a calendar file holds more than one occurrence.
func isRepeating(ics string) bool {
	return hasICSLine(ics, "RRULE") || hasICSLine(ics, "RDATE") || hasICSLine(ics, "RECURRENCE-ID")
}

// icsLine is one line of a calendar file, including its folded continuations.
type icsLine struct {
	raw string
	// text is the line without folds and line ending.
	text string
	// prop is the upper-case name of a property of the event itself, "BEGIN" for
	// a component in it, such as an alarm, or "END" for its end. It is empty for
	// everything else, because time zones and alarms have properties with the
	// same names, such as DTSTART.
	prop string
}

func parseICSLines(ics string) []icsLine {
	var lines []icsLine
	for _, raw := range strings.Split(ics, "\n") {
		text := strings.TrimRight(raw, "\r")
		if last := len(lines) - 1; last >= 0 && (strings.HasPrefix(raw, " ") || strings.HasPrefix(raw, "\t")) {
			lines[last].raw += "\n" + raw
			lines[last].text += text[1:]
			continue
		}
		lines = append(lines, icsLine{raw: raw, text: text})
	}

	var components []string
	for i := range lines {
		text := strings.ToUpper(lines[i].text)
		inEvent := len(components) > 0 && components[len(components)-1] == "VEVENT"
		if end := strings.IndexAny(text, ":;"); inEvent && end >= 0 {
			lines[i].prop = text[:end]
		}
		if component, ok := strings.CutPrefix(text, "BEGIN:"); ok {
			components = append(components, component)
		} else if strings.HasPrefix(text, "END:") && len(components) > 0 {
			components = components[:len(components)-1]
		}
	}
	return lines
}

// replaceICSPrefixed replaces a property of the event, which may have params.
func replaceICSPrefixed(ics, propName, newLine string) string {
	var result []string
	for _, line := range parseICSLines(ics) {
		if line.prop == propName {
			result = append(result, newLine)
		} else {
			result = append(result, line.raw)
		}
	}
	return strings.Join(result, "\n")
}

// removeICSLines removes properties of the event.
func removeICSLines(ics string, propNames ...string) string {
	var result []string
	for _, line := range parseICSLines(ics) {
		if !slices.Contains(propNames, line.prop) {
			result = append(result, line.raw)
		}
	}
	return strings.Join(result, "\n")
}

func hasICSLine(ics, propName string) bool {
	return icsText(ics, propName) != ""
}
