package ical

import "testing"

func TestParseVEvent_Timed(t *testing.T) {
	ics := `BEGIN:VCALENDAR
VERSION:2.0
BEGIN:VEVENT
UID:test-123
SUMMARY:Team Meeting
DTSTART;TZID=Europe/Lisbon:20260424T100000
DTEND;TZID=Europe/Lisbon:20260424T110000
LOCATION:Room 42
DESCRIPTION:Weekly sync
END:VEVENT
END:VCALENDAR`

	ev := ParseVEvent(ics, "/cal/test-123.ics", 0, "Europe/Lisbon")
	if ev == nil {
		t.Fatal("expected event, got nil")
	}
	if ev.UID != "test-123" {
		t.Errorf("UID = %q, want %q", ev.UID, "test-123")
	}
	if ev.Summary != "Team Meeting" {
		t.Errorf("Summary = %q, want %q", ev.Summary, "Team Meeting")
	}
	if ev.Start != "2026-04-24T10:00:00" {
		t.Errorf("Start = %q, want %q", ev.Start, "2026-04-24T10:00:00")
	}
	if ev.End != "2026-04-24T11:00:00" {
		t.Errorf("End = %q, want %q", ev.End, "2026-04-24T11:00:00")
	}
	if ev.AllDay {
		t.Error("AllDay should be false")
	}
	if ev.Location != "Room 42" {
		t.Errorf("Location = %q, want %q", ev.Location, "Room 42")
	}
	if ev.Description != "Weekly sync" {
		t.Errorf("Description = %q, want %q", ev.Description, "Weekly sync")
	}
	if ev.Filename != "test-123.ics" {
		t.Errorf("Filename = %q, want %q", ev.Filename, "test-123.ics")
	}
}

func TestParseVEvent_AllDay(t *testing.T) {
	ics := `BEGIN:VCALENDAR
BEGIN:VEVENT
UID:allday-1
SUMMARY:Holiday
DTSTART;VALUE=DATE:20260501
DTEND;VALUE=DATE:20260502
END:VEVENT
END:VCALENDAR`

	ev := ParseVEvent(ics, "/cal/allday-1.ics", 1, "Europe/Lisbon")
	if ev == nil {
		t.Fatal("expected event, got nil")
	}
	if ev.Start != "2026-05-01" {
		t.Errorf("Start = %q, want %q", ev.Start, "2026-05-01")
	}
	if ev.End != "2026-05-02" {
		t.Errorf("End = %q, want %q", ev.End, "2026-05-02")
	}
	if !ev.AllDay {
		t.Error("AllDay should be true")
	}
	if ev.CalendarIdx != 1 {
		t.Errorf("CalendarIdx = %d, want 1", ev.CalendarIdx)
	}
}

func TestParseVEvent_FoldedLines(t *testing.T) {
	ics := "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nUID:fold-1\r\nSUMMARY:Very long\r\n  event title here\r\nDTSTART;VALUE=DATE:20260601\r\nEND:VEVENT\r\nEND:VCALENDAR"

	ev := ParseVEvent(ics, "", 0, "")
	if ev == nil {
		t.Fatal("expected event, got nil")
	}
	if ev.Summary != "Very long event title here" {
		t.Errorf("Summary = %q, want %q", ev.Summary, "Very long event title here")
	}
}

func TestParseVEvent_EscapedChars(t *testing.T) {
	ics := `BEGIN:VCALENDAR
BEGIN:VEVENT
UID:esc-1
SUMMARY:Meeting\, with\; special\\chars
DESCRIPTION:Line one\nLine two\NLine three
DTSTART;VALUE=DATE:20260601
END:VEVENT
END:VCALENDAR`

	ev := ParseVEvent(ics, "", 0, "")
	if ev == nil {
		t.Fatal("expected event, got nil")
	}
	if ev.Summary != "Meeting, with; special\\chars" {
		t.Errorf("Summary = %q", ev.Summary)
	}
	if ev.Description != "Line one\nLine two\nLine three" {
		t.Errorf("Description = %q", ev.Description)
	}
}

func TestParseVEvent_IgnoresAlarmDescription(t *testing.T) {
	ics := `BEGIN:VCALENDAR
BEGIN:VEVENT
UID:alarm-1
SUMMARY:PMU Brows
DESCRIPTION:Name: Biri Berge\nPhone Number: +47 95 23 62 50\nI've read and agree with <a target="_blank" href="https://annae.tattoo/terms"><strong>Terms of Service</strong></a>: Yes
DTSTART;TZID=Europe/Oslo:20260704T130000
DTEND;TZID=Europe/Oslo:20260704T133000
BEGIN:VALARM
TRIGGER:-PT10M
DESCRIPTION:This is an event reminder
ACTION:DISPLAY
END:VALARM
END:VEVENT
END:VCALENDAR`

	ev := ParseVEvent(ics, "", 0, "Europe/Oslo")
	if ev == nil {
		t.Fatal("expected event, got nil")
	}
	want := "Name: Biri Berge\nPhone Number: +47 95 23 62 50\nI've read and agree with Terms of Service: Yes"
	if ev.Description != want {
		t.Errorf("Description = %q", ev.Description)
	}
}

func TestParseVEvent_AlarmOnlyDescriptionIsIgnored(t *testing.T) {
	ics := `BEGIN:VCALENDAR
BEGIN:VEVENT
UID:alarm-2
SUMMARY:Reminder only
DTSTART;TZID=Europe/Oslo:20260704T130000
BEGIN:VALARM
DESCRIPTION:This is an event reminder
ACTION:DISPLAY
END:VALARM
END:VEVENT
END:VCALENDAR`

	ev := ParseVEvent(ics, "", 0, "Europe/Oslo")
	if ev == nil {
		t.Fatal("expected event, got nil")
	}
	if ev.Description != "" {
		t.Errorf("Description = %q, want empty", ev.Description)
	}
}

func TestParseVEvent_UTCTimestamp(t *testing.T) {
	ics := `BEGIN:VCALENDAR
BEGIN:VEVENT
UID:utc-1
SUMMARY:UTC Event
DTSTART:20260424T140000Z
DTEND:20260424T150000Z
END:VEVENT
END:VCALENDAR`

	// Target is Lisbon (UTC+1 in summer / WEST), so 14:00Z → 15:00
	ev := ParseVEvent(ics, "", 0, "Europe/Lisbon")
	if ev == nil {
		t.Fatal("expected event, got nil")
	}
	if ev.Start != "2026-04-24T15:00:00" {
		t.Errorf("Start = %q, want %q", ev.Start, "2026-04-24T15:00:00")
	}
	if ev.AllDay {
		t.Error("AllDay should be false for UTC datetime")
	}
}

func TestParseVEvent_NoEndAllDay(t *testing.T) {
	ics := `BEGIN:VCALENDAR
BEGIN:VEVENT
UID:noend-1
SUMMARY:Single Day
DTSTART;VALUE=DATE:20260701
END:VEVENT
END:VCALENDAR`

	ev := ParseVEvent(ics, "", 0, "")
	if ev == nil {
		t.Fatal("expected event, got nil")
	}
	if ev.End != "2026-07-02" {
		t.Errorf("End = %q, want %q (default next day)", ev.End, "2026-07-02")
	}
}

func TestParseVEvent_UTCToLocalConversion(t *testing.T) {
	// A UTC event and a TZID event that represent the same moment
	// should produce identical local times when parsed to the same target.
	icsUTC := `BEGIN:VCALENDAR
BEGIN:VEVENT
UID:cross-1
SUMMARY:UTC Call
DTSTART:20260428T090000Z
END:VEVENT
END:VCALENDAR`

	icsLisbon := `BEGIN:VCALENDAR
BEGIN:VEVENT
UID:cross-2
SUMMARY:Lisbon Call
DTSTART;TZID=Europe/Lisbon:20260428T100000
END:VEVENT
END:VCALENDAR`

	evUTC := ParseVEvent(icsUTC, "", 0, "Europe/Lisbon")
	evLisbon := ParseVEvent(icsLisbon, "", 1, "Europe/Lisbon")

	if evUTC == nil || evLisbon == nil {
		t.Fatal("expected both events, got nil")
	}
	if evUTC.Start != evLisbon.Start {
		t.Errorf("UTC start %q != Lisbon start %q — should be equal after normalisation",
			evUTC.Start, evLisbon.Start)
	}
}

func TestParseVEvent_MeetLinkAndAttendees(t *testing.T) {
	ics := `BEGIN:VCALENDAR
BEGIN:VEVENT
UID:meet-1
SUMMARY:Team Standup
DTSTART;TZID=Europe/Oslo:20260428T100000
DTEND;TZID=Europe/Oslo:20260428T103000
X-GOOGLE-CONFERENCE:https://meet.google.com/abc-defg-hij
ATTENDEE;PARTSTAT=ACCEPTED;CN=Alice:mailto:alice@example.com
ATTENDEE;PARTSTAT=DECLINED;CN=Bob:mailto:bob@example.com
ATTENDEE;PARTSTAT=ACCEPTED;CN=Carol:mailto:carol@example.com
ATTENDEE;PARTSTAT=TENTATIVE;CN=Dave:mailto:dave@example.com
END:VEVENT
END:VCALENDAR`

	ev := ParseVEvent(ics, "", 0, "Europe/Oslo")
	if ev == nil {
		t.Fatal("expected event, got nil")
	}
	if ev.MeetLink != "https://meet.google.com/abc-defg-hij" {
		t.Errorf("MeetLink = %q, want Google Meet URL", ev.MeetLink)
	}
	if ev.RsvpTotal != 4 {
		t.Errorf("RsvpTotal = %d, want 4", ev.RsvpTotal)
	}
	if ev.RsvpAccepted != 2 {
		t.Errorf("RsvpAccepted = %d, want 2", ev.RsvpAccepted)
	}
}

func TestParseVEvent_ConferenceProperty(t *testing.T) {
	ics := `BEGIN:VCALENDAR
BEGIN:VEVENT
UID:conf-1
SUMMARY:Video Call
DTSTART;VALUE=DATE:20260501
CONFERENCE:https://zoom.us/j/123456789
END:VEVENT
END:VCALENDAR`

	ev := ParseVEvent(ics, "", 0, "")
	if ev == nil {
		t.Fatal("expected event, got nil")
	}
	if ev.MeetLink != "https://zoom.us/j/123456789" {
		t.Errorf("MeetLink = %q, want Zoom URL", ev.MeetLink)
	}
}

func TestParseVEvent_RejectsNonHTTPSMeetLink(t *testing.T) {
	ics := `BEGIN:VCALENDAR
VERSION:2.0
BEGIN:VEVENT
UID:evil@example.com
SUMMARY:Sketchy meeting
DTSTART:20260101T100000Z
DTEND:20260101T110000Z
X-GOOGLE-CONFERENCE:file:///etc/passwd
END:VEVENT
END:VCALENDAR`
	ev := ParseVEvent(ics, "/cal/evil.ics", 0, "")
	if ev == nil {
		t.Fatal("expected event, got nil")
	}
	if ev.MeetLink != "" {
		t.Errorf("MeetLink = %q, want empty (non-https scheme must be dropped)", ev.MeetLink)
	}
}

func TestParseVEvent_AcceptsHTTPSMeetLink(t *testing.T) {
	ics := `BEGIN:VCALENDAR
VERSION:2.0
BEGIN:VEVENT
UID:ok@example.com
SUMMARY:Real meeting
DTSTART:20260101T100000Z
DTEND:20260101T110000Z
CONFERENCE:https://meet.google.com/abc-defg-hij
END:VEVENT
END:VCALENDAR`
	ev := ParseVEvent(ics, "/cal/ok.ics", 0, "")
	if ev == nil {
		t.Fatal("expected event, got nil")
	}
	if ev.MeetLink != "https://meet.google.com/abc-defg-hij" {
		t.Errorf("MeetLink = %q, want the https URL", ev.MeetLink)
	}
}

func TestParseVEventReadsExplicitDateTime(t *testing.T) {
	ics := "BEGIN:VEVENT\r\nUID:1\r\nDTSTART;VALUE=DATE-TIME;TZID=Europe/Oslo:20260105T090000\r\nDTEND;TZID=Europe/Oslo;VALUE=DATE-TIME:20260105T100000\r\nEND:VEVENT\r\n"
	ev := ParseVEvent(ics, "", 0, "Europe/Oslo")
	if ev == nil || ev.AllDay || ev.Start != "2026-01-05T09:00:00" || ev.End != "2026-01-05T10:00:00" {
		t.Errorf("event = %+v, want 09:00 to 10:00", ev)
	}
}

func TestParseVEventWithoutEnd(t *testing.T) {
	for _, tc := range []struct{ start, duration, end string }{
		{"DTSTART:20260105T090000", "", "2026-01-05T09:00:00"},
		{"DTSTART:20260105T090000", "DURATION:PT1H30M", "2026-01-05T10:30:00"},
		{"DTSTART;TZID=Europe/Oslo:20260328T120000", "DURATION:P1DT2H", "2026-03-29T14:00:00"},
		{"DTSTART;TZID=Europe/Oslo:20260328T120000", "DURATION:PT24H", "2026-03-29T13:00:00"},
		{"DTSTART:20270327T120000Z", "DURATION:P1D", "2027-03-28T14:00:00"},
		{"DTSTART:20260105T090000", "DURATION:nonsense", "2026-01-05T09:00:00"},
		{"DTSTART;VALUE=DATE:20260105", "", "2026-01-06"},
		{"DTSTART;VALUE=DATE:20260105", "DURATION:P1W", "2026-01-12"},
	} {
		ev := ParseVEvent("BEGIN:VEVENT\nUID:1\n"+tc.start+"\n"+tc.duration+"\nBEGIN:VALARM\nDURATION:PT5M\nEND:VALARM\nEND:VEVENT\n", "", 0, "Europe/Oslo")
		if ev == nil || ev.End != tc.end {
			t.Errorf("%s, %s: %+v, want end %s", tc.start, tc.duration, ev, tc.end)
		}
	}
}
