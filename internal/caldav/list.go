package caldav

import (
	"encoding/xml"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
)

// ListEvents fetches events from a calendar URL within the given time range.
// Returns raw ICS strings for each event found.
func (c *Client) ListEvents(calURL string, start, end time.Time) ([]EventResult, error) {
	startFmt := start.UTC().Format("20060102T150405Z")
	endFmt := end.UTC().Format("20060102T150405Z")
	body := fmt.Sprintf(`<?xml version="1.0"?>
<c:calendar-query xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav">
  <d:prop>
    <d:getetag/>
    <c:calendar-data>
      <c:expand start="%s" end="%s"/>
    </c:calendar-data>
  </d:prop>
  <c:filter>
    <c:comp-filter name="VCALENDAR">
      <c:comp-filter name="VEVENT">
        <c:time-range start="%s" end="%s"/>
      </c:comp-filter>
    </c:comp-filter>
  </c:filter>
</c:calendar-query>`, startFmt, endFmt, startFmt, endFmt)

	data, err := c.Report(calURL, body)
	if err != nil {
		return nil, err
	}

	return extractEvents(data, calURL)
}

// ReadEvent returns an event file with its ETag. Both come from one answer, so
// they belong to the same version. A GET is not enough, because some servers
// send no ETag with it.
func (c *Client) ReadEvent(calURL, eventURL string) (EventResult, error) {
	u, err := url.Parse(eventURL)
	if err != nil {
		return EventResult{}, err
	}
	var href strings.Builder
	if err := xml.EscapeText(&href, []byte(u.EscapedPath())); err != nil {
		return EventResult{}, err
	}
	data, err := c.Report(calURL, `<?xml version="1.0"?>
<c:calendar-multiget xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav">
  <d:prop>
    <d:getetag/>
    <c:calendar-data/>
  </d:prop>
  <d:href>`+href.String()+`</d:href>
</c:calendar-multiget>`)
	if err != nil {
		return EventResult{}, err
	}
	results, err := extractEvents(data, calURL)
	if err != nil {
		return EventResult{}, err
	}
	if len(results) != 1 {
		return EventResult{}, errors.New("event not found")
	}
	if got, err := u.Parse(results[0].Href); err != nil || results[0].Href == "" || !sameResource(got, u) {
		return EventResult{}, errors.New("the server returned another event")
	}
	return results[0], nil
}

// sameResource reports whether two addresses are the same. Servers may
// escape other characters than the client does, but an escaped slash is not a
// separator.
func sameResource(a, b *url.URL) bool {
	if a.Scheme != b.Scheme || !strings.EqualFold(a.Hostname(), b.Hostname()) || httpsPort(a) != httpsPort(b) || a.RawQuery != b.RawQuery {
		return false
	}
	return slices.EqualFunc(strings.Split(a.EscapedPath(), "/"), strings.Split(b.EscapedPath(), "/"), func(x, y string) bool {
		x, errX := url.PathUnescape(x)
		y, errY := url.PathUnescape(y)
		return errX == nil && errY == nil && x == y
	})
}

type EventResult struct {
	Href     string
	ETag     string
	ICSData  string
}

type reportMultistatus struct {
	XMLName   xml.Name         `xml:"multistatus"`
	Responses []reportResponse `xml:"response"`
}

type reportResponse struct {
	Href     string           `xml:"href"`
	Propstat []reportPropstat `xml:"propstat"`
}

type reportPropstat struct {
	Prop   reportProp `xml:"prop"`
	Status string     `xml:"status"`
}

type reportProp struct {
	ETag         string `xml:"getetag"`
	CalendarData string `xml:"calendar-data"`
}

func extractEvents(data []byte, calURL string) ([]EventResult, error) {
	var ms reportMultistatus
	if err := xml.Unmarshal(data, &ms); err != nil {
		return nil, fmt.Errorf("parse REPORT response: %w", err)
	}

	var results []EventResult
	for _, r := range ms.Responses {
		result := EventResult{Href: r.Href}
		// A server may put each property in a group of its own.
		for _, ps := range r.Propstat {
			if ps.Prop.CalendarData != "" {
				result.ICSData = ps.Prop.CalendarData
			}
			if ps.Prop.ETag != "" {
				result.ETag = ps.Prop.ETag
			}
		}
		if result.ICSData != "" {
			results = append(results, result)
		}
	}
	return results, nil
}
