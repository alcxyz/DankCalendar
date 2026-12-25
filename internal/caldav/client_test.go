package caldav

import (
	"fmt"
	"net/http"
	"net/http/httptest"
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

	status, err := client.Delete(srv.URL + "/event.ics")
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

	if _, err := client.Get(srv.URL + "/event.ics"); err != nil {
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
