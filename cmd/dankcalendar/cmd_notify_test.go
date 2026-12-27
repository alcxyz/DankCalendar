package main

import (
	"errors"
	"testing"
	"time"

	"github.com/alcxyz/DankCalendar/internal/caldav"
	"github.com/alcxyz/DankCalendar/internal/ical"
)

func TestDueReminders(t *testing.T) {
	const (
		before  = 15 * time.Minute
		meeting = "DTSTART;TZID=W. Europe Standard Time:20270310T150000"
		allDay  = "DTSTART;VALUE=DATE:19900310\nRRULE:FREQ=YEARLY"
	)
	now := time.Date(2027, 3, 10, 13, 45, 0, 0, time.UTC)
	offline := errors.New("offline")
	tests := []struct {
		name string
		// The answers for the time of the reminders and for the longer time.
		due, near       []string
		dueErr, nearErr error
		reminders       int
		next            time.Duration
	}{
		{name: "nothing", next: 5 * time.Minute},
		{name: "due", due: []string{meeting}, near: []string{meeting}, reminders: 1, next: time.Minute},
		{name: "near", near: []string{meeting}, next: time.Minute},
		{name: "all-day", due: []string{allDay}, near: []string{allDay}, next: 5 * time.Minute},
		{name: "all-day and due", due: []string{allDay, meeting}, reminders: 1, next: time.Minute},
		{name: "no answer", dueErr: offline, next: time.Minute},
		{name: "one calendar does not answer", due: []string{meeting}, dueErr: offline, reminders: 1, next: time.Minute},
		{name: "no second answer", nearErr: offline, next: time.Minute},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			list := func(end time.Time) ([]ical.Event, error) {
				lines, err := tt.near, tt.nearErr
				if end.Equal(now.Add(before)) {
					lines, err = tt.due, tt.dueErr
				}
				var results []caldav.EventResult
				for _, line := range lines {
					results = append(results, caldav.EventResult{ICSData: "BEGIN:VEVENT\nUID:1\n" + line + "\nEND:VEVENT"})
				}
				return timedEvents(results, 0, "Europe/London"), err
			}
			due, next := dueReminders(list, now, before)
			if len(due) != tt.reminders || next != tt.next {
				t.Errorf("%d due, next look in %v, want %d and %v", len(due), next, tt.reminders, tt.next)
			}
		})
	}
}
