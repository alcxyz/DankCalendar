package main

import (
	"errors"
	"testing"
	"time"

	"github.com/alcxyz/DankCalendar/internal/caldav"
	"github.com/alcxyz/DankCalendar/internal/ical"
)

func TestDueReminders(t *testing.T) {
	const before = 15 * time.Minute
	morning := time.Date(2027, 3, 10, 8, 0, 0, 0, time.UTC) // 09:00 in Oslo
	series := "DTSTART:20270101T081800Z\nRRULE:FREQ=DAILY"
	tests := []struct {
		name string
		now  time.Time
		// The events that the server returns for the longer and the shorter time.
		long, short []string
		err         error
		due         int
		next        time.Duration
	}{
		{name: "nothing", now: morning, next: 5 * time.Minute},
		{name: "upcoming", now: morning, long: []string{"DTSTART;TZID=Europe/Oslo:20270310T091800"}, next: 3 * time.Minute},
		{name: "other time zone", now: morning, long: []string{"DTSTART;TZID=America/New_York:20270310T031800"}, next: 3 * time.Minute},
		{name: "due and upcoming", now: morning, long: []string{"DTSTART:20270310T081000Z", "DTSTART:20270310T081800Z"}, due: 1, next: 3 * time.Minute},
		{name: "going on", now: morning, long: []string{"DTSTART:20270310T073000Z"}, due: 1, next: 5 * time.Minute},
		{name: "all-day", now: morning, long: []string{"DTSTART;VALUE=DATE:20270310"}, next: 5 * time.Minute},
		{name: "birthday, not expanded", now: morning, long: []string{"DTSTART;VALUE=DATE:19900310\nRRULE:FREQ=YEARLY"}, next: 5 * time.Minute},
		{name: "second 02:18 when the clock is set back", now: time.Date(2027, 10, 31, 1, 0, 0, 0, time.UTC), long: []string{"DTSTART:20271031T011800Z"}, next: 3 * time.Minute},
		{name: "series not expanded, not due", now: morning, long: []string{series}, next: time.Minute},
		{name: "series not expanded, due", now: morning, long: []string{series}, short: []string{series}, due: 1, next: time.Minute},
		{name: "no answer", now: morning, err: errors.New("offline"), next: time.Minute},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			list := func(end time.Time) ([]ical.Event, error) {
				lines := tt.long
				if end.Equal(tt.now.Add(before)) {
					lines = tt.short
				}
				var results []caldav.EventResult
				for _, line := range lines {
					results = append(results, caldav.EventResult{ICSData: "BEGIN:VEVENT\nUID:1\n" + line + "\nEND:VEVENT"})
				}
				return timedEvents(results, 0, "Europe/Oslo"), tt.err
			}
			due, next := dueReminders(list, tt.now, before)
			if len(due) != tt.due || next != tt.next {
				t.Errorf("%d due, next look in %v, want %d and %v", len(due), next, tt.due, tt.next)
			}
		})
	}
}
