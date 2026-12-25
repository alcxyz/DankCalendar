package main

import (
	"strings"
	"testing"
)

func TestSetICSPropertyInsertsDescription(t *testing.T) {
	ics := "BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:one\nEND:VEVENT\nEND:VCALENDAR\n"

	got := setICSProperty(ics, "DESCRIPTION", "Bring notes")

	if !strings.Contains(got, "DESCRIPTION:Bring notes\nEND:VEVENT") {
		t.Fatalf("description was not inserted before END:VEVENT:\n%s", got)
	}
}

func TestSetICSPropertyReplacesFoldedDescription(t *testing.T) {
	ics := "BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:one\nDESCRIPTION:Old detail\n continued detail\nEND:VEVENT\nEND:VCALENDAR\n"

	got := setICSProperty(ics, "DESCRIPTION", "New detail")

	if !strings.Contains(got, "DESCRIPTION:New detail\nEND:VEVENT") {
		t.Fatalf("description was not replaced:\n%s", got)
	}
	if strings.Contains(got, "continued detail") {
		t.Fatalf("folded continuation was not removed:\n%s", got)
	}
}

func TestSetICSPropertyClearsExistingDescription(t *testing.T) {
	ics := "BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:one\nDESCRIPTION:Old detail\nEND:VEVENT\nEND:VCALENDAR\n"

	got := setICSProperty(ics, "DESCRIPTION", "")

	if !strings.Contains(got, "DESCRIPTION:\nEND:VEVENT") {
		t.Fatalf("description was not cleared:\n%s", got)
	}
}

const eventWithZoneAndAlarm = "BEGIN:VCALENDAR\r\nBEGIN:VTIMEZONE\r\nTZID:Europe/Oslo\r\nBEGIN:STANDARD\r\nDTSTART:19701025T030000\r\nRRULE:FREQ=YEARLY;BYMONTH=10;BYDAY=-1SU\r\nEND:STANDARD\r\nEND:VTIMEZONE\r\n" +
	"BEGIN:VEVENT\r\nUID:one\r\nDTSTART;TZID=Europe/Oslo:20260105T100000\r\nSUMMARY:Old\r\nBEGIN:VALARM\r\nDESCRIPTION:Reminder\r\nEND:VALARM\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"

func TestEditLeavesZoneAndAlarmAlone(t *testing.T) {
	got := replaceICSPrefixed(eventWithZoneAndAlarm, "DTSTART", "DTSTART;VALUE=DATE:20260106")
	got = setICSProperty(got, "DESCRIPTION", "Bring notes")

	want := strings.Replace(eventWithZoneAndAlarm, "DTSTART;TZID=Europe/Oslo:20260105T100000\r", "DTSTART;VALUE=DATE:20260106", 1)
	want = strings.Replace(want, "BEGIN:VALARM", "DESCRIPTION:Bring notes\nBEGIN:VALARM", 1)
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestIsRepeating(t *testing.T) {
	if isRepeating(eventWithZoneAndAlarm) {
		t.Error("a single event with a repeating time zone rule counts as repeating")
	}
	for _, line := range []string{"RRULE:FREQ=DAILY", "RDATE;VALUE=DATE:20260107", "RECURRENCE-ID:20260105T090000Z", "rrule:FREQ=DAILY", "RRU\r\n LE:FREQ=DAILY"} {
		ics := strings.Replace(eventWithZoneAndAlarm, "SUMMARY:Old", line+"\r\nSUMMARY:Old", 1)
		if !isRepeating(ics) {
			t.Errorf("event with %s does not count as repeating", line)
		}
	}
}

func TestCheckVersion(t *testing.T) {
	for _, tc := range []struct {
		etag, read string
		ok         bool
	}{
		{`"1"`, `"1"`, true}, {`"1"`, `W/"1"`, false}, {`"1"`, `"2"`, false}, {`"1"`, "", false},
		{"", "", false}, {"", `"1"`, false}, {`W/"1"`, `W/"1"`, false},
	} {
		if err := checkVersion(tc.etag, tc.read); (err == nil) != tc.ok {
			t.Errorf("checkVersion(%q, %q) = %v, want ok %v", tc.etag, tc.read, err, tc.ok)
		}
	}
}
