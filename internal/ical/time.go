package ical

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ErrUnknownZone means that a time is in a zone this system does not know, for
// example one that is only defined in the calendar file.
var ErrUnknownZone = errors.New("unknown time zone")

// Time is the start or end of an event.
type Time struct {
	// T is in the zone of the event, or midnight UTC for an all-day event.
	T      time.Time
	AllDay bool
	// Zone is "UTC", a TZID, or "" for a local time without a zone.
	Zone string
}

// ParseTime reads the value of DTSTART or DTEND. A time without a zone is in
// local. A time in an unknown zone is returned as if it were in local, together
// with ErrUnknownZone.
func ParseTime(value, params string, local *time.Location) (Time, error) {
	if slices.Contains(strings.Split(strings.ToUpper(params), ";"), "VALUE=DATE") || len(value) == 8 {
		t, err := time.Parse("20060102", value)
		return Time{T: t, AllDay: true}, err
	}
	const format = "20060102T150405"
	if raw, ok := strings.CutSuffix(value, "Z"); ok {
		t, err := time.Parse(format, raw)
		return Time{T: t, Zone: "UTC"}, err
	}
	zone := tzid(params)
	location := local
	var zoneErr error
	if zone != "" {
		if location, zoneErr = time.LoadLocation(zone); zoneErr != nil {
			location, zoneErr = local, fmt.Errorf("%w %q", ErrUnknownZone, zone)
		}
	}
	t, err := time.ParseInLocation(format, value, location)
	if err != nil {
		return Time{}, err
	}
	return Time{T: t, Zone: zone}, zoneErr
}

// ParseTimeLine reads a whole DTSTART or DTEND line without folds.
func ParseTimeLine(line string, local *time.Location) (Time, error) {
	_, params, value := parseLine(line)
	return ParseTime(value, params, local)
}

// Display returns the time in loc, or the date of an all-day event.
func (t Time) Display(loc *time.Location) string {
	if t.AllDay {
		return t.T.Format("2006-01-02")
	}
	return t.T.In(loc).Format("2006-01-02T15:04:05")
}

var durationPattern = regexp.MustCompile(`^\+?P(?:(\d+)W)?(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?)?$`)

// AddDuration returns the end of an event that has no DTEND. Without a valid
// duration, an all-day event lasts one day and any other event ends at its start.
func (t Time) AddDuration(duration string) Time {
	var n [5]int
	if m := durationPattern.FindStringSubmatch(strings.ToUpper(duration)); m != nil {
		for i := range n {
			n[i], _ = strconv.Atoi(m[i+1])
		}
	}
	days := 7*n[0] + n[1]
	if t.AllDay {
		t.T = t.T.AddDate(0, 0, max(1, days))
		return t
	}
	// Days keep the time of day, also over a clock change. Hours are exact.
	exact := time.Duration(n[2])*time.Hour + time.Duration(n[3])*time.Minute + time.Duration(n[4])*time.Second
	t.T = t.T.AddDate(0, 0, days).Add(exact)
	return t
}

// tzid pulls the timezone identifier from an ICS parameter string
// like "TZID=Europe/Lisbon".
func tzid(params string) string {
	idx := strings.Index(strings.ToUpper(params), "TZID=")
	if idx < 0 {
		return ""
	}
	rest := params[idx+5:]
	if end := strings.IndexByte(rest, ';'); end >= 0 {
		rest = rest[:end]
	}
	return strings.Trim(rest, `"`)
}
