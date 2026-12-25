package main

import (
	"testing"
	"time"
)

func TestNewEventTimes(t *testing.T) {
	oldLocal := time.Local
	defer func() { time.Local = oldLocal }()
	for _, tc := range []struct {
		name, computer, timezone string
		start, end               string
		allDay                   bool
		want                     string // "" means refused
	}{
		{"timed", "Europe/Oslo", "Europe/Oslo", "2027-01-10T10:00", "2027-01-10T11:30", false, "20270110T100000 20270110T113000"},
		{"no end", "Europe/Oslo", "Europe/Oslo", "2027-01-10T10:00", "", false, "20270110T100000 20270110T110000"},
		{"overnight", "Europe/Oslo", "Europe/Oslo", "2027-01-10T23:15", "2027-01-11T00:15", false, "20270110T231500 20270111T001500"},
		{"end before start", "Europe/Oslo", "Europe/Oslo", "2027-01-10T23:15", "2027-01-10T00:15", false, ""},
		{"no length", "Europe/Oslo", "Europe/Oslo", "2027-01-10T10:00", "2027-01-10T10:00", false, ""},
		{"all-day", "America/Santiago", "America/Santiago", "2027-09-05", "", true, "20270905T000000 20270906T000000"},
		{"all-day without days", "Europe/Oslo", "Europe/Oslo", "2027-01-10", "2027-01-10", true, ""},
		{"end shown twice", "America/New_York", "America/New_York", "2027-11-07T00:30", "2027-11-07T01:30", false, ""},
		{"no end, end shown twice", "America/New_York", "America/New_York", "2027-11-07T00:30", "", false, ""},
		{"before the repeated hour", "America/New_York", "America/New_York", "2027-11-06T23:30", "2027-11-07T00:30", false, "20271106T233000 20271107T003000"},
		{"start skipped", "Europe/Oslo", "Europe/Oslo", "2027-03-28T02:30", "2027-03-28T04:00", false, ""},
		{"over the skipped hour", "Europe/Oslo", "Europe/Oslo", "2027-03-27T23:00", "2027-03-28T07:00", false, "20270327T230000 20270328T070000"},
		{"skipped only on the computer", "Europe/Oslo", "UTC", "2027-03-28T02:30", "2027-03-28T03:30", false, "20270328T023000 20270328T033000"},
		{"not a time", "UTC", "UTC", "tomorrow", "", false, ""},
	} {
		computer, err1 := time.LoadLocation(tc.computer)
		local, err2 := time.LoadLocation(tc.timezone)
		if err1 != nil || err2 != nil {
			t.Fatal(err1, err2)
		}
		time.Local = computer
		const layout = "20060102T150405"
		start, end, err := newEventTimes(tc.start, tc.end, tc.allDay, local)
		if tc.want == "" {
			if err == nil {
				t.Errorf("%s: got %s to %s, want an error", tc.name, start, end)
			}
		} else if got := start.Format(layout) + " " + end.Format(layout); err != nil || got != tc.want {
			t.Errorf("%s: got %q, %v, want %q", tc.name, got, err, tc.want)
		}
	}
}
