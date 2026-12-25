package caldav

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/alcxyz/DankCalendar/internal/auth"
)

func TestNewClientWithAuthAuthorizesRequests(t *testing.T) {
	var gotAuth string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	client, err := NewClientWithAuth(srv.URL, "user@example.com", "", auth.Bearer{Token: "token-123"})
	if err != nil {
		t.Fatal(err)
	}
	client.http = srv.Client()

	status, err := client.Delete(srv.URL+"/event.ics", "")
	if err != nil {
		t.Fatal(err)
	}
	if status != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", status, http.StatusNoContent)
	}
	if gotAuth != "Bearer token-123" {
		t.Fatalf("Authorization = %q, want bearer token", gotAuth)
	}
}

func TestNewClientPreservesBasicAuth(t *testing.T) {
	var gotAuth string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client, err := NewClient(srv.URL, "user", "pass")
	if err != nil {
		t.Fatal(err)
	}
	client.http = srv.Client()

	if _, err := client.Delete(srv.URL+"/event.ics", ""); err != nil {
		t.Fatal(err)
	}
	const want = "Basic dXNlcjpwYXNz"
	if gotAuth != want {
		t.Fatalf("Authorization = %q, want %q", gotAuth, want)
	}
}

func TestSafeRedirect(t *testing.T) {
	cases := []struct {
		name     string
		current  string
		location string
		want     string
		wantErr  bool
	}{
		{"same host absolute", "https://dav.example.com/cal/", "https://dav.example.com/principals/", "https://dav.example.com/principals/", false},
		{"relative path", "https://dav.example.com/cal/", "/principals/user/", "https://dav.example.com/principals/user/", false},
		{"cross host rejected", "https://dav.example.com/cal/", "https://attacker.example.net/steal", "", true},
		{"other port rejected", "https://dav.example.com/cal/", "https://dav.example.com:8443/cal/", "", true},
		{"default port written out", "https://dav.example.com/cal/", "https://dav.example.com:443/x", "https://dav.example.com:443/x", false},
		{"downgrade to http rejected", "https://dav.example.com/cal/", "http://dav.example.com/cal/", "", true},
		{"host case-insensitive", "https://DAV.example.com/cal/", "https://dav.example.com/x", "https://dav.example.com/x", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := safeRedirect(tc.current, tc.location)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Errorf("safeRedirect(%q, %q) = %q, want %q", tc.current, tc.location, got, tc.want)
			}
		})
	}
}

func TestDiscoverUsesOnlyTheGivenServer(t *testing.T) {
	const multistatus = `<d:multistatus xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav">%s</d:multistatus>`
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/personal/") {
			t.Errorf("signed in to %s", r.URL.Path)
		}
		var body string
		switch r.URL.Path {
		case "/personal/":
			body = `<d:response><d:propstat><d:prop><d:current-user-principal><d:href>/personal/me/</d:href></d:current-user-principal></d:prop></d:propstat></d:response>`
		case "/personal/me/":
			body = `<d:response><d:propstat><d:prop><c:calendar-home-set><d:href>/personal/me/cal/</d:href></c:calendar-home-set></d:prop></d:propstat></d:response>`
		case "/personal/me/cal/":
			body = `<d:response><d:href>/personal/me/cal/work/</d:href><d:propstat><d:prop><d:displayname>Work</d:displayname><d:resourcetype><c:calendar/></d:resourcetype></d:prop></d:propstat></d:response>`
		}
		w.WriteHeader(http.StatusMultiStatus)
		fmt.Fprintf(w, multistatus, body)
	}))
	defer srv.Close()
	client, err := NewClient(srv.URL+"/personal/", "me", "pass")
	if err != nil {
		t.Fatal(err)
	}
	client.SetHTTPClient(srv.Client())

	got, err := client.Discover()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].URL != srv.URL+"/personal/me/cal/work/" {
		t.Errorf("Discover() = %+v", got)
	}
}

func TestPasswordIsNeverSentOverHTTP(t *testing.T) {
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("%s %s over HTTP, Authorization = %q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
	}))
	defer plain.Close()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect/" {
			http.Redirect(w, r, plain.URL+"/", http.StatusTemporaryRedirect)
			return
		}
		w.WriteHeader(http.StatusMultiStatus)
		fmt.Fprintf(w, `<d:multistatus xmlns:d="DAV:"><d:response><d:propstat><d:prop><d:current-user-principal><d:href>%s/me/</d:href></d:current-user-principal></d:prop></d:propstat></d:response></d:multistatus>`, plain.URL)
	}))
	defer srv.Close()

	for _, path := range []string{"/principal/", "/redirect/"} {
		client, err := NewClient(srv.URL+path, "me", "pass")
		if err != nil {
			t.Fatal(err)
		}
		client.SetHTTPClient(srv.Client())
		if _, err := client.Discover(); err == nil {
			t.Errorf("%s: Discover() worked", path)
		}
		if _, err := client.Report(srv.URL+"/redirect/", "<x/>"); err == nil {
			t.Errorf("Report() followed a redirect to HTTP")
		}
	}
}

func TestDiscoveredURL(t *testing.T) {
	cases := []struct {
		name string
		base string
		href string
		want string // empty if refused
	}{
		{"path", "https://dav.example.com/dav/", "/me/", "https://dav.example.com/me/"},
		{"same server, port written out", "https://dav.example.com/dav/", "https://dav.example.com:443/me/", "https://dav.example.com:443/me/"},
		{"own port", "https://dav.example.com:8443/dav/", "/me/", "https://dav.example.com:8443/me/"},
		{"iCloud partition", "https://caldav.icloud.com", "https://p12-caldav.icloud.com:443/1/calendars/", "https://p12-caldav.icloud.com:443/1/calendars/"},
		{"iCloud on another port", "https://caldav.icloud.com", "https://p12-caldav.icloud.com:8443/1/", ""},
		{"another port", "https://dav.example.com/dav/", "https://dav.example.com:8443/me/", ""},
		{"another host", "https://dav.example.com/dav/", "https://other.example.com/me/", ""},
		{"HTTP", "https://dav.example.com/dav/", "http://dav.example.com/me/", ""},
		{"from elsewhere to iCloud", "https://dav.example.com/dav/", "https://p12-caldav.icloud.com/1/", ""},
		{"lookalike", "https://caldav.icloud.com", "https://caldav.icloud.com.example.net/1/", ""},
	}
	for _, tc := range cases {
		client, err := NewClient(tc.base, "me", "pass")
		if err != nil {
			t.Fatal(err)
		}
		got, err := client.discoveredURL(tc.href)
		if got != tc.want || (err != nil) != (tc.want == "") {
			t.Errorf("%s: %q, %v", tc.name, got, err)
		}
	}
}

func TestHasWritePrivilege(t *testing.T) {
	for xml, want := range map[string]bool{
		"<d:privilege><d:write/></d:privilege>":  true,
		"<d:privilege><d:write /></d:privilege>": true,
		"<d:privilege><d:bind /></d:privilege>":  true,
		"<d:privilege><d:read /></d:privilege>":  false,
	} {
		if got := hasWritePrivilege([]byte(xml)); got != want {
			t.Errorf("%s: %v, want %v", xml, got, want)
		}
	}
}

func TestChangesOnlyTheVersionThatWasRead(t *testing.T) {
	etag := `"1"`
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "REPORT" {
			body, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(body), "/a&amp;b.ics</d:href>") {
				t.Errorf("request without the event path: %s", body)
			}
			fmt.Fprintf(w, `<d:multistatus xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav"><d:response><d:href>/cal/me@b.example/a&amp;b.ics</d:href><d:propstat><d:prop><d:getetag>%s</d:getetag><c:calendar-data>data</c:calendar-data></d:prop></d:propstat></d:response></d:multistatus>`, etag)
			return
		}
		if match := r.Header.Get("If-Match"); match != "" && match != etag {
			w.WriteHeader(http.StatusPreconditionFailed)
		}
	}))
	defer srv.Close()
	client, err := NewClient(srv.URL, "user", "pass")
	if err != nil {
		t.Fatal(err)
	}
	client.SetHTTPClient(srv.Client())

	event, err := client.ReadEvent(srv.URL, srv.URL+"/cal/me%40b.example/a&b.ics")
	if err != nil || event.ICSData != "data" {
		t.Fatalf("ReadEvent = %+v, %v", event, err)
	}
	read := event.ETag
	if other, err := client.ReadEvent(srv.URL, srv.URL+"/work/a&b.ics"); err == nil {
		t.Errorf("ReadEvent accepted an event of another calendar: %+v", other)
	}
	for _, tc := range []struct {
		current string
		want    int
	}{{`"1"`, 200}, {`"2"`, 412}} {
		etag = tc.current
		if status, err := client.Put(srv.URL, []byte("x"), read); err != nil || status != tc.want {
			t.Errorf("Put of version %s, now %s: %d, %v, want %d", read, etag, status, err, tc.want)
		}
		if status, err := client.Delete(srv.URL, read); err != nil || status != tc.want {
			t.Errorf("Delete of version %s, now %s: %d, %v, want %d", read, etag, status, err, tc.want)
		}
	}
}

func TestExtractEventsCombinesPropertyGroups(t *testing.T) {
	const data = `<d:multistatus xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav">
<d:response><d:href>/1.ics</d:href>
<d:propstat><d:prop><d:getetag>"1"</d:getetag></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat>
<d:propstat><d:prop><c:calendar-data>one</c:calendar-data></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat>
</d:response>
<d:response><d:href>/2.ics</d:href>
<d:propstat><d:prop><d:getetag>"2"</d:getetag><c:calendar-data>two</c:calendar-data></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat>
</d:response>
<d:response><d:href>/</d:href>
<d:propstat><d:prop><d:getetag>"3"</d:getetag></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat>
</d:response>
</d:multistatus>`
	got, err := extractEvents([]byte(data), "")
	want := []EventResult{{Href: "/1.ics", ETag: `"1"`, ICSData: "one"}, {Href: "/2.ics", ETag: `"2"`, ICSData: "two"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v, want %+v", got, err, want)
	}
}

func TestSameResource(t *testing.T) {
	for _, tc := range []struct {
		requested, returned string
		want                bool
	}{
		{"/me%40b/a%26b.ics", "/me@b/a&b.ics", true},
		{"/work/1.ics", "https://A.example:443/work/1.ics", true},
		{"/work/1.ics", "https://b.example/work/1.ics", false},
		{"/work/1.ics", "http://a.example/work/1.ics", false},
		{"/work/1.ics", "https://a.example:8443/work/1.ics", false},
		{"/work/1.ics", "/work/1.ics?file=2.ics", false},
		{"/work/1.ics", "/personal/1.ics", false},
		{"/dav/private%2F/1.ics", "/dav/private/1.ics", false},
		{"/dav/private%2F/1.ics", "/dav/private//1.ics", false},
	} {
		requested, err := url.Parse("https://a.example" + tc.requested)
		if err != nil {
			t.Fatal(err)
		}
		returned, err := requested.Parse(tc.returned)
		if err != nil {
			t.Fatal(err)
		}
		if got := sameResource(returned, requested); got != tc.want {
			t.Errorf("requested %q, returned %q: %v, want %v", tc.requested, tc.returned, got, tc.want)
		}
	}
}

func TestPutSendsCRLF(t *testing.T) {
	var got string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = string(body)
	}))
	defer srv.Close()
	client, err := NewClient(srv.URL, "user", "pass")
	if err != nil {
		t.Fatal(err)
	}
	client.SetHTTPClient(srv.Client())
	if _, err := client.Put(srv.URL, []byte("a\nb\r\nc\n"), ""); err != nil {
		t.Fatal(err)
	}
	if want := "a\r\nb\r\nc\r\n"; got != want {
		t.Errorf("sent %q, want %q", got, want)
	}
}
