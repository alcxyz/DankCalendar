package main

import (
	"strings"
	"testing"
	"time"
)

func TestChangeICSTimes(t *testing.T) {
	old := time.Local
	defer func() { time.Local = old }()
	time.Local = time.UTC
	at := func(date, clock string) requestedTime { return requestedTime{date, clock} }
	day := func(date string) requestedTime { return requestedTime{date, ""} }
	none := requestedTime{}
	const nyc, oslo = "DTSTART;TZID=America/New_York:", "Europe/Oslo"
	for _, tc := range []struct {
		name       string
		old        string
		start, end requestedTime
		timezone   string
		want       string // "" means refused
	}{
		{"local time, end only", "DTSTART:20260105T090000|DTEND:20260105T100000", at("20260105", "0900"), at("20260105", "1100"), oslo, "DTSTART:20260105T090000|DTEND:20260105T110000"},
		{"UTC", "DTSTART:20260105T090000Z|DTEND:20260105T100000Z", at("20260105", "1030"), at("20260105", "1100"), oslo, "DTSTART:20260105T093000Z|DTEND:20260105T100000Z"},
		{"own zone", nyc + "20260105T090000|DTEND;TZID=America/New_York:20260105T100000", at("20260105", "1500"), at("20260105", "1700"), oslo, nyc + "20260105T090000|DTEND;TZID=America/New_York:20260105T110000"},
		{"quoted zone", `DTSTART;TZID="America/New_York":20260105T090000|DTEND;TZID="America/New_York":20260105T100000`, at("20260105", "1530"), at("20260105", "1600"), oslo, nyc + `20260105T093000|DTEND;TZID="America/New_York":20260105T100000`},
		{"lower case and explicit type", "dtstart;value=date-time:20260105T090000|dtend:20260105T100000", at("20260105", "0930"), at("20260105", "1000"), oslo, "DTSTART:20260105T093000|dtend:20260105T100000"},
		{"seconds stay", "DTSTART:20260105T090015|DTEND:20260105T100030", at("20260105", "0900"), at("20260105", "1030"), oslo, "DTSTART:20260105T090015|DTEND:20260105T103000"},
		{"nothing changed", "DTSTART:20260105T090015|DURATION:PT1H", at("20260105", "0900"), at("20260105", "1000"), oslo, "DTSTART:20260105T090015|DURATION:PT1H"},
		{"no dates given", "DTSTART;TZID=Unknown:20260105T090000|DURATION:PT1H", none, none, oslo, "DTSTART;TZID=Unknown:20260105T090000|DURATION:PT1H"},
		{"only the start given", "DTSTART:20260105T090000|DTEND:20260105T100000", at("20260105", "0930"), none, oslo, "DTSTART:20260105T093000|DTEND:20260105T100000"},

		{"unknown zone", "DTSTART;TZID=Unknown:20260105T090000|DTEND;TZID=Unknown:20260105T100000", at("20260105", "0900"), at("20260105", "1100"), oslo, ""},
		{"unknown zone to all-day", "DTSTART;TZID=Unknown:20260105T090000|DTEND;TZID=Unknown:20260105T100000", day("20260105"), day("20260106"), oslo, "DTSTART;VALUE=DATE:20260105|DTEND;VALUE=DATE:20260106"},

		{"duration, new end", "DTSTART:20260105T090000Z|DURATION:PT1H", at("20260105", "1000"), at("20260105", "1200"), oslo, "DTSTART:20260105T090000Z|DTEND:20260105T110000Z"},
		{"duration, new start", "DTSTART:20260105T090000|DURATION:PT1H0M30S", at("20260105", "0915"), at("20260105", "1000"), oslo, "DTSTART:20260105T091500|DTEND:20260105T100030"},
		{"duration to times", "DTSTART;VALUE=DATE:20260105|DURATION:P1D", at("20260105", "0900"), at("20260105", "1000"), oslo, "DTSTART:20260105T080000Z|DTEND:20260105T090000Z"},
		{"no end, moved", "DTSTART:20260105T090000", at("20260106", "0900"), at("20260106", "0900"), oslo, "DTSTART:20260106T090000"},
		{"no end, new end", "DTSTART:20260105T090000", at("20260105", "0900"), at("20260105", "1000"), oslo, "DTSTART:20260105T090000|DTEND:20260105T100000"},
		{"end at the start", "DTSTART:20260105T090000|DTEND:20260105T100000", at("20260105", "0900"), at("20260105", "0900"), oslo, ""},

		{"to all-day", "DTSTART:20260105T090000Z|DTEND:20260105T100000Z", day("20260105"), day("20260106"), oslo, "DTSTART;VALUE=DATE:20260105|DTEND;VALUE=DATE:20260106"},
		{"all-day moved", "DTSTART;VALUE=DATE:20260105|DTEND;VALUE=DATE:20260110", day("20260106"), day("20260111"), oslo, "DTSTART;VALUE=DATE:20260106|DTEND;VALUE=DATE:20260111"},
		{"all-day without days", "DTSTART;VALUE=DATE:20260105|DTEND;VALUE=DATE:20260106", day("20260105"), day("20260105"), oslo, ""},
		{"only the start all-day", "DTSTART:20260105T090000|DTEND:20260105T100000", day("20260105"), none, oslo, ""},

		{"overnight", "DTSTART:20260105T090000|DTEND:20260105T100000", at("20260105", "2200"), at("20260106", "0100"), oslo, "DTSTART:20260105T220000|DTEND:20260106T010000"},
		{"end before start", "DTSTART:20260105T090000|DTEND:20260105T100000", at("20260105", "2200"), at("20260105", "0100"), oslo, ""},
		{"end before start in the repeated hour", "DTSTART:20271107T063000Z|DTEND:20271107T073000Z", at("20271107", "0130"), at("20271107", "0145"), "America/New_York", ""},
		{"start and end shown alike in the repeated hour", "DTSTART:20271107T053000Z|DURATION:PT1H", at("20271108", "0130"), at("20271108", "0130"), "America/New_York", ""},
		{"length shown wrong in the repeated hour", "DTSTART:20271107T043000Z|DTEND:20271107T063000Z", at("20271108", "0030"), at("20271108", "0130"), "America/New_York", ""},
		{"duration ending in the repeated hour", nyc + "20271107T015000|DURATION:PT30M", at("20271107", "0540"), at("20271107", "0620"), "UTC", ""},
		{"duration ending before the repeated hour", nyc + "20271107T002000|DURATION:PT30M", at("20271107", "0410"), at("20271107", "0450"), "UTC", nyc + "20271107T001000|DTEND;TZID=America/New_York:20271107T005000"},
		{"moved onto the repeated hour", "DTSTART:20271029T233000Z|DURATION:PT1H", at("20271031", "0130"), at("20271031", "0230"), oslo, ""},
		{"moved around the repeated hour", "DTSTART:20271029T233000Z|DURATION:PT1H", at("20271031", "0030"), at("20271031", "0130"), oslo, "DTSTART:20271030T223000Z|DTEND:20271030T233000Z"},
		{"moved after the repeated hour", "DTSTART:20271029T233000Z|DURATION:PT1H", at("20271031", "0300"), at("20271031", "0400"), oslo, "DTSTART:20271031T020000Z|DTEND:20271031T030000Z"},
		{"moved onto the skipped hour", "DTSTART:20280325T003000Z|DTEND:20280325T013000Z", at("20280326", "0130"), at("20280326", "0230"), oslo, ""},
		{"from the repeated hour to all-day", "DTSTART:20271031T003000Z|DTEND:20271031T013000Z", day("20271031"), day("20271101"), oslo, "DTSTART;VALUE=DATE:20271031|DTEND;VALUE=DATE:20271101"},
		{"invalid date", "DTSTART:20260105T090000|DTEND:20260105T100000", at("NaN", "0900"), at("20260105", "1000"), oslo, ""},
	} {
		event := func(times string) string {
			return "BEGIN:VEVENT\n" + strings.ReplaceAll(times, "|", "\n") + "\nBEGIN:VALARM\nDURATION:PT5M\nEND:VALARM\nEND:VEVENT\n"
		}
		allDay := tc.start.date != "" && tc.start.clock == ""
		got, err := changeICSTimes(event(tc.old), tc.start, tc.end, allDay, tc.timezone)
		if tc.want == "" {
			if err == nil {
				t.Errorf("%s: got %q, want an error", tc.name, got)
			}
		} else if err != nil || got != event(tc.want) {
			t.Errorf("%s: got %q, %v, want %q", tc.name, got, err, event(tc.want))
		}
	}
}

func TestChangeICSTimesDoesNotDependOnTheComputer(t *testing.T) {
	old := time.Local
	defer func() { time.Local = old }()
	event := func(times string) string { return "BEGIN:VEVENT\n" + times + "\nEND:VEVENT\n" }
	for _, tc := range []struct {
		name, computer, timezone, old string
		start, end                    requestedTime
		want                          string // "" means refused
	}{
		{"moved onto a clock change", "UTC", "Europe/Oslo", "DTSTART:20270327T003000Z\nDURATION:PT2H", requestedTime{"20270328", "0130"}, requestedTime{"20270328", "0330"}, ""},
		{"moved away from a clock change", "UTC", "Europe/Oslo", "DTSTART:20270328T003000Z\nDURATION:PT2H", requestedTime{"20270330", "0130"}, requestedTime{"20270330", "0430"}, ""},
		{"moved past a clock change", "UTC", "Europe/Oslo", "DTSTART:20270327T003000Z\nDURATION:PT2H", requestedTime{"20270329", "0130"}, requestedTime{"20270329", "0330"}, "DTSTART:20270328T233000Z\nDTEND:20270329T013000Z"},
		{"the same on a computer in that zone", "Europe/Oslo", "Europe/Oslo", "DTSTART:20270327T003000Z\nDURATION:PT2H", requestedTime{"20270328", "0130"}, requestedTime{"20270328", "0330"}, ""},
		{"clocks change only on the computer", "Europe/Oslo", "UTC", "DTSTART:20270328T003000Z\nDTEND:20270328T023000Z", requestedTime{"20270329", "0030"}, requestedTime{"20270329", "0230"}, "DTSTART:20270329T003000Z\nDTEND:20270329T023000Z"},
	} {
		computer, err := time.LoadLocation(tc.computer)
		if err != nil {
			t.Fatal(err)
		}
		time.Local = computer
		got, err := changeICSTimes(event(tc.old), tc.start, tc.end, false, tc.timezone)
		if tc.want == "" && err == nil || tc.want != "" && (err != nil || got != event(tc.want)) {
			t.Errorf("%s: got %q, %v, want %q", tc.name, got, err, tc.want)
		}
	}
}

func TestChangeICSTimesUsesTheSystemZoneByDefault(t *testing.T) {
	old := time.Local
	defer func() { time.Local = old }()
	oslo, err := time.LoadLocation("Europe/Oslo")
	if err != nil {
		t.Fatal(err)
	}
	time.Local = oslo
	const event = "BEGIN:VEVENT\nDTSTART:20260105T090000Z\nDTEND:20260105T100000Z\nEND:VEVENT\n"
	got, err := changeICSTimes(event, requestedTime{"20260105", "1000"}, requestedTime{"20260105", "1200"}, false, "")
	if want := strings.Replace(event, "T100000Z", "T110000Z", 1); err != nil || got != want {
		t.Errorf("got %q, %v, want %q", got, err, want)
	}
}
