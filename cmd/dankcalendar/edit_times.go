package main

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/alcxyz/DankCalendar/internal/ical"
)

// requestedTime is a new start or end in the configured time zone. The clock is
// empty for an all-day event. An empty date means no change.
type requestedTime struct{ date, clock string }

// clockChangeError is about a time that the clock shows twice or never, on a day
// when the clocks change.
const clockChangeError = "The clocks change around the time of this event. Choose another time, or use your calendar app."

const endBeforeStartError = "The event must end after it starts. To end it on the next day, move the end hour up past midnight."

// shownTwice reports whether the clock in loc shows the time of t twice, because
// the clocks go back. Without its offset from UTC, such a time can mean two moments.
func shownTwice(t time.Time, loc *time.Location) bool {
	t = t.In(loc)
	_, offset := t.Zone()
	for _, day := range []time.Duration{-24 * time.Hour, 24 * time.Hour} {
		_, other := t.Add(day).Zone()
		twin := t.Add(time.Duration(offset-other) * time.Second)
		if !twin.Equal(t) && twin.Format(time.DateTime) == t.Format(time.DateTime) {
			return true
		}
	}
	return false
}

// sameLengthInForm reports whether the widget sees the real length of an event. It
// shows the times in the configured time zone, but calculates with them in the
// time zone of the computer, where the clocks can change on other days. A time
// that the clock there skips or shows twice has no certain meaning in the widget.
func sameLengthInForm(start, end ical.Time, local *time.Location) bool {
	const layout = "2006-01-02T15:04:05"
	var form [2]time.Time
	for i, shown := range []string{start.Display(local), end.Display(local)} {
		t, err := time.ParseInLocation(layout, shown, time.Local)
		if err != nil || t.Format(layout) != shown || shownTwice(t, time.Local) {
			return false
		}
		form[i] = t
	}
	return form[1].Sub(form[0]) == end.T.Sub(start.T)
}

// checkClockChange refuses times that can be misunderstood because the clocks
// change. The widget and the saved event both use times without an offset, so
// each must mean one moment in the widget's zone and in the event's zone, and the
// widget must have seen the real length of the event.
func checkClockChange(start, end ical.Time, local *time.Location) error {
	for _, t := range []ical.Time{start, end} {
		if shownTwice(t.T, local) || shownTwice(t.T, t.T.Location()) {
			return errors.New(clockChangeError)
		}
	}
	if !sameLengthInForm(start, end, local) {
		return errors.New(clockChangeError)
	}
	return nil
}

// changeICSTimes changes the start and end of an event. A start or end that
// already is at the requested minute stays as it is. A changed one keeps its
// form: UTC, its own time zone, or a local time without one.
func changeICSTimes(ics string, start, end requestedTime, allDay bool, timezone string) (string, error) {
	if start.date == "" && end.date == "" {
		return ics, nil
	}
	local := ical.LoadLocation(timezone)
	oldStart, startErr := ical.ParseTimeLine(icsText(ics, "DTSTART"), local)
	if startErr != nil && !errors.Is(startErr, ical.ErrUnknownZone) {
		return "", errors.New("the start of this event cannot be read")
	}
	_, duration, _ := strings.Cut(icsText(ics, "DURATION"), ":")
	oldEnd, endErr := oldStart.AddDuration(duration), startErr
	endLine := icsText(ics, "DTEND")
	if endLine != "" {
		oldEnd, endErr = ical.ParseTimeLine(endLine, local)
		if endErr != nil && !errors.Is(endErr, ical.ErrUnknownZone) {
			return "", errors.New("the end of this event cannot be read")
		}
	}

	newStart, err := start.apply(oldStart, allDay, local)
	if err != nil {
		return "", err
	}
	newEnd, err := end.apply(oldEnd, allDay, local)
	if err != nil {
		return "", err
	}
	if newStart == oldStart && newEnd == oldEnd {
		return ics, nil
	}
	if newStart.AllDay != newEnd.AllDay {
		return "", errors.New("start and end must both have a time, or neither")
	}
	if !newStart.AllDay && (startErr != nil || endErr != nil) {
		return "", errors.New("This event uses a time zone that is not known here. Change its time in your calendar app.")
	}
	if !newStart.AllDay {
		if !oldStart.AllDay {
			if err := checkClockChange(oldStart, oldEnd, local); err != nil {
				return "", err
			}
		}
		if err := checkClockChange(newStart, newEnd, local); err != nil {
			return "", err
		}
	}
	// Only an event that already had no length may keep having none.
	noLength := !newStart.AllDay && oldEnd.T.Equal(oldStart.T)
	if newEnd.T.Before(newStart.T) || newEnd.T.Equal(newStart.T) && !noLength {
		return "", errors.New(endBeforeStartError)
	}

	if newStart != oldStart {
		ics = replaceICSPrefixed(ics, "DTSTART", icsTime("DTSTART", newStart))
	}
	if newEnd.T.Equal(newStart.T) {
		// An end must be later than the start. Without one, it is the start.
		ics = removeICSLines(ics, "DTEND", "DURATION")
	} else if newEnd != oldEnd || endLine == "" {
		ics = removeICSLines(ics, "DURATION")
		ics = putICSLine(ics, "DTEND", icsTime("DTEND", newEnd))
	}
	return ics, nil
}

// apply returns old with the requested change.
func (r requestedTime) apply(old ical.Time, allDay bool, local *time.Location) (ical.Time, error) {
	if r.date == "" || r.clock == "" && !allDay {
		return old, nil
	}
	if r.clock == "" {
		t, err := time.Parse("20060102", r.date)
		if err != nil {
			return old, fmt.Errorf("invalid date: %w", err)
		}
		if old.AllDay && old.T.Equal(t) {
			return old, nil
		}
		return ical.Time{T: t, AllDay: true}, nil
	}
	const minute = "20060102T1504"
	t, err := time.ParseInLocation(minute, r.date+"T"+r.clock, local)
	if err != nil {
		return old, fmt.Errorf("invalid date or time: %w", err)
	}
	if t.Format(minute) != r.date+"T"+r.clock {
		return old, errors.New(clockChangeError)
	}
	if old.AllDay {
		// A named time zone would need a definition in the file.
		return ical.Time{T: t, Zone: "UTC"}, nil
	}
	if old.T.In(local).Format(minute) == t.Format(minute) {
		return old, nil
	}
	return ical.Time{T: t.In(old.T.Location()), Zone: old.Zone}, nil
}

func icsTime(prop string, t ical.Time) string {
	switch {
	case t.AllDay:
		return prop + ";VALUE=DATE:" + t.T.Format("20060102")
	case t.Zone == "UTC":
		return prop + ":" + t.T.UTC().Format("20060102T150405Z")
	case t.Zone == "":
		return prop + ":" + t.T.Format("20060102T150405")
	}
	return prop + ";TZID=" + t.Zone + ":" + t.T.Format("20060102T150405")
}
