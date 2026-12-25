package caldav

import (
	"encoding/xml"
	"fmt"
	"net/url"
	"strings"
)

type DiscoveredCalendar struct {
	URL  string `json:"url"`
	Name string `json:"name"`
}

// Discover finds all calendars on a CalDAV server by following the
// principal -> calendar-home-set -> calendar listing chain.
func (c *Client) Discover() ([]DiscoveredCalendar, error) {
	base := strings.TrimRight(c.BaseURL.String(), "/")

	// The host's /.well-known/caldav is not asked, because it may belong to
	// another server than the given URL.

	// Step 1: Find current-user-principal at the provided URL.
	data, _, err := c.Propfind(base+"/", propfindPrincipal, "0")
	if err != nil {
		return nil, fmt.Errorf("principal lookup: %w", err)
	}

	// If current-user-principal is not reported (e.g. Google Calendar returns
	// <unauthenticated/> or omits it), treat the provided URL as the principal.
	principalURL := base + "/"
	if principalHref, err := extractPrincipalHref(data); err == nil {
		if principalURL, err = c.discoveredURL(principalHref); err != nil {
			return nil, err
		}
	}

	// Step 2: Find calendar-home-set
	data, _, err = c.Propfind(principalURL, propfindHomeSet, "0")
	if err != nil {
		return nil, fmt.Errorf("home-set lookup: %w", err)
	}

	homeSetHref, err := extractHomeSetHref(data)
	if err != nil {
		return nil, err
	}

	homeSetURL, err := c.discoveredURL(homeSetHref)
	if err != nil {
		return nil, err
	}

	// Step 3: List calendars in home-set
	data, _, err = c.Propfind(homeSetURL, propfindCalendars, "1")
	if err != nil {
		return nil, fmt.Errorf("calendar listing: %w", err)
	}

	calendars, err := extractCalendars(data, c.BaseURL.String())
	if err != nil {
		return nil, err
	}
	for _, cal := range calendars {
		if _, err := c.discoveredURL(cal.URL); err != nil {
			return nil, err
		}
	}
	return calendars, nil
}

// discoveredURL resolves an address that the server returned. It accepts only
// the server the user entered, because the password is sent there next.
func (c *Client) discoveredURL(href string) (string, error) {
	target, err := c.BaseURL.Parse(href)
	if err != nil {
		return "", fmt.Errorf("server returned an invalid address %q: %w", href, err)
	}
	sameServer := strings.EqualFold(target.Hostname(), c.BaseURL.Hostname()) && httpsPort(target) == httpsPort(c.BaseURL)
	if target.Scheme != "https" {
		return "", fmt.Errorf("the server refers to %s://%s, but HTTPS is required", target.Scheme, target.Host)
	}
	if !sameServer && !(isICloud(c.BaseURL) && isICloud(target)) {
		return "", fmt.Errorf("the server refers to %s://%s, which does not get the password. If that is your calendar server, enter its address", target.Scheme, target.Host)
	}
	return target.String(), nil
}

// isICloud reports whether u is one of the hosts that iCloud spreads accounts
// over. caldav.icloud.com answers with one of the others.
func isICloud(u *url.URL) bool {
	return strings.HasSuffix(strings.ToLower(u.Hostname()), ".icloud.com") && httpsPort(u) == "443"
}

func resolveHref(base, href string) string {
	b, err := url.Parse(base)
	if err != nil {
		return base + href
	}
	ref, err := url.Parse(href)
	if err != nil {
		return base + href
	}
	return b.ResolveReference(ref).String()
}

// XML parsing for multistatus responses

const propfindPrincipal = `<?xml version="1.0"?>
<d:propfind xmlns:d="DAV:">
  <d:prop>
    <d:current-user-principal/>
  </d:prop>
</d:propfind>`

const propfindHomeSet = `<?xml version="1.0"?>
<d:propfind xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav">
  <d:prop>
    <c:calendar-home-set/>
  </d:prop>
</d:propfind>`

const propfindCalendars = `<?xml version="1.0"?>
<d:propfind xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav"
  xmlns:ic="http://apple.com/ns/ical/">
  <d:prop>
    <d:displayname/>
    <d:resourcetype/>
    <ic:calendar-color/>
  </d:prop>
</d:propfind>`

// We use a lenient XML approach: unmarshal into generic structures
// and walk them, since CalDAV servers vary in namespace handling.

type multistatus struct {
	XMLName   xml.Name   `xml:"multistatus"`
	Responses []response `xml:"response"`
}

type response struct {
	Href     string    `xml:"href"`
	Propstat []propstat `xml:"propstat"`
}

type propstat struct {
	Prop   prop   `xml:"prop"`
	Status string `xml:"status"`
}

type prop struct {
	DisplayName  string       `xml:"displayname"`
	ResourceType resourceType `xml:"resourcetype"`
	Principal    principal    `xml:"current-user-principal"`
	HomeSet      homeSet      `xml:"calendar-home-set"`
}

type resourceType struct {
	Calendar *struct{} `xml:"calendar"`
}

type principal struct {
	Href string `xml:"href"`
}

type homeSet struct {
	Href string `xml:"href"`
}

func extractPrincipalHref(data []byte) (string, error) {
	var ms multistatus
	if err := xml.Unmarshal(data, &ms); err != nil {
		return "", fmt.Errorf("parse principal response: %w", err)
	}
	for _, r := range ms.Responses {
		for _, ps := range r.Propstat {
			if ps.Prop.Principal.Href != "" {
				return ps.Prop.Principal.Href, nil
			}
		}
	}
	return "", fmt.Errorf("could not find current-user-principal")
}

func extractHomeSetHref(data []byte) (string, error) {
	var ms multistatus
	if err := xml.Unmarshal(data, &ms); err != nil {
		return "", fmt.Errorf("parse home-set response: %w", err)
	}
	for _, r := range ms.Responses {
		for _, ps := range r.Propstat {
			if ps.Prop.HomeSet.Href != "" {
				return ps.Prop.HomeSet.Href, nil
			}
		}
	}
	return "", fmt.Errorf("could not find calendar-home-set")
}

func extractCalendars(data []byte, base string) ([]DiscoveredCalendar, error) {
	var ms multistatus
	if err := xml.Unmarshal(data, &ms); err != nil {
		return nil, fmt.Errorf("parse calendar list: %w", err)
	}

	var cals []DiscoveredCalendar
	for _, r := range ms.Responses {
		for _, ps := range r.Propstat {
			if ps.Prop.ResourceType.Calendar == nil {
				continue
			}
			name := ps.Prop.DisplayName
			if name == "" {
				parts := strings.Split(strings.TrimRight(r.Href, "/"), "/")
				name = parts[len(parts)-1]
			}
			fullURL := resolveHref(base, r.Href)
			cals = append(cals, DiscoveredCalendar{URL: fullURL, Name: name})
		}
	}
	return cals, nil
}
