package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/alcxyz/DankCalendar/internal/config"
)

func TestNewCalendarClientUsesBasicPasswordLookup(t *testing.T) {
	oldLookup := lookupBasicPassword
	t.Cleanup(func() { lookupBasicPassword = oldLookup })

	var gotUsername string
	lookupBasicPassword = func(username string) (string, error) {
		gotUsername = username
		return "pass", nil
	}

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Basic dXNlcjpwYXNz" {
			t.Fatalf("Authorization = %q, want Basic auth", got)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client, err := newCalendarClient(context.Background(), &config.Config{}, config.Calendar{
		URL:      srv.URL,
		Username: "user",
	})
	if err != nil {
		t.Fatal(err)
	}
	client.SetHTTPClient(srv.Client())
	if _, err := client.Delete(srv.URL, ""); err != nil {
		t.Fatal(err)
	}
	if gotUsername != "user" {
		t.Fatalf("lookup username = %q, want user", gotUsername)
	}
}

func TestNewCalendarClientUsesGoogleBearerToken(t *testing.T) {
	oldLookup := lookupGoogleAccessToken
	t.Cleanup(func() { lookupGoogleAccessToken = oldLookup })

	var gotAccount, gotClientID string
	lookupGoogleAccessToken = func(ctx context.Context, account, clientID string) (string, error) {
		gotAccount = account
		gotClientID = clientID
		return "token-123", nil
	}

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer token-123" {
			t.Fatalf("Authorization = %q, want Bearer token", got)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	cfg := &config.Config{
		GoogleAccounts: map[string]config.GoogleAccount{
			"user@example.com": {ClientID: "client-id"},
		},
	}
	client, err := newCalendarClient(context.Background(), cfg, config.Calendar{
		URL:      srv.URL,
		Username: "user@example.com",
		Auth:     "google-oauth",
		Account:  "user@example.com",
	})
	if err != nil {
		t.Fatal(err)
	}
	client.SetHTTPClient(srv.Client())
	if _, err := client.Delete(srv.URL, ""); err != nil {
		t.Fatal(err)
	}
	if gotAccount != "user@example.com" || gotClientID != "client-id" {
		t.Fatalf("google lookup = (%q, %q), want account and client ID", gotAccount, gotClientID)
	}
}

func TestNewCalendarClientRejectsMissingGoogleClientID(t *testing.T) {
	_, err := newCalendarClient(context.Background(), &config.Config{}, config.Calendar{
		URL:      "https://example.com/calendar",
		Username: "user@example.com",
		Auth:     "google-oauth",
	})
	if err == nil {
		t.Fatal("expected missing Google client ID error")
	}
}

func TestNewCalendarClientPropagatesTokenError(t *testing.T) {
	oldLookup := lookupGoogleAccessToken
	t.Cleanup(func() { lookupGoogleAccessToken = oldLookup })

	lookupGoogleAccessToken = func(ctx context.Context, account, clientID string) (string, error) {
		return "", errors.New("token failed")
	}

	cfg := &config.Config{
		GoogleAccounts: map[string]config.GoogleAccount{
			"user@example.com": {ClientID: "client-id"},
		},
	}
	_, err := newCalendarClient(context.Background(), cfg, config.Calendar{
		URL:      "https://example.com/calendar",
		Username: "user@example.com",
		Auth:     "google-oauth",
	})
	if err == nil || err.Error() != "token failed" {
		t.Fatalf("error = %v, want token failed", err)
	}
}

// Connecting to another server with the same username must not change the
// password that is sent to the first one, whether or not saving the config
// works and whether or not a refresh is running.
func TestPasswordsAreKeptPerServer(t *testing.T) {
	entries := map[string]string{"me": "before-0.7.2"}
	for rawURL, password := range map[string]string{
		"https://A.example:443/work/": "for-work",
		"https://a.example/personal":  "for-personal",
		"https://b.example:8443":      "for-b",
		"https://d.example/a;b":       "for-plain",
		"https://d.example/a%3Bb":     "for-escaped",
	} {
		server, err := serverID(rawURL)
		if err != nil {
			t.Fatal(err)
		}
		entries[passwordAccount(server, "me")] = password
	}
	if server, err := serverID("https://a.example/dav?path=/blue/"); err == nil {
		t.Errorf("a server URL with a query was accepted as %q", server)
	}
	oldLookup := lookupBasicPassword
	t.Cleanup(func() { lookupBasicPassword = oldLookup })
	var got string
	lookupBasicPassword = func(account string) (string, error) {
		got = entries[account]
		return got, nil
	}

	for _, tc := range []struct{ server, want string }{
		{"", "before-0.7.2"},
		{"https://a.example/work", "for-work"},
		{"https://a.example/personal", "for-personal"},
		{"https://b.example:8443", "for-b"},
		{"https://c.example", ""},
		{"https://d.example/a;b", "for-plain"},
		{"https://d.example/a%3Bb", "for-escaped"},
	} {
		cal := config.Calendar{URL: "https://cal.example/1", Username: "me", Server: tc.server}
		if _, err := newCalendarClient(context.Background(), &config.Config{}, cal); err != nil {
			t.Fatal(err)
		}
		if got != tc.want {
			t.Errorf("server %q: password %q, want %q", tc.server, got, tc.want)
		}
	}
}

func TestSelectCalendar(t *testing.T) {
	const shared = "https://a.example/shared/"
	reader := config.Calendar{URL: shared, Username: "reader", Auth: "google-oauth", Account: "reader", ReadOnly: true}
	writer := config.Calendar{URL: shared, Username: "writer", Auth: "google-oauth", Account: "writer"}
	private := config.Calendar{URL: "https://a.example/private/", Username: "me"}
	cfg := &config.Config{Calendars: []config.Calendar{reader, writer, private}}

	for _, tc := range []struct {
		name  string
		index int
		id    string
		want  config.Calendar
		fails bool
	}{
		{name: "index", index: 1, want: writer},
		{name: "ID wins over a stale index", index: 1, id: calendarID(private), want: private},
		{name: "same calendar in two accounts", id: calendarID(writer), want: writer},
		{name: "removed calendar", id: calendarID(config.Calendar{URL: "https://a.example/removed/", Username: "me"}), fails: true},
		{name: "index too high", index: 3, fails: true},
		{name: "negative index", index: -1, fails: true},
	} {
		got, err := selectCalendar(cfg, tc.index, tc.id)
		if (err != nil) != tc.fails || got != tc.want {
			t.Errorf("%s: %+v, %v", tc.name, got, err)
		}
	}
}

func TestEventURL(t *testing.T) {
	for calendar, want := range map[string]string{
		"https://a.example/dav/cal/":            "https://a.example/dav/cal/1.ics",
		"https://a.example/dav/cal":             "https://a.example/dav/cal/1.ics",
		"https://a.example":                     "https://a.example/1.ics",
		"https://a.example/dav/me%40b.example/": "https://a.example/dav/me%40b.example/1.ics",
		"https://a.example/dav/private%2F":      "https://a.example/dav/private%2F/1.ics",
		"https://a.example/dav/private%2F/":     "https://a.example/dav/private%2F/1.ics",
		"https://a.example/dav/cal/?id=private": "",
		"https://a.example/dav/cal?id=private":  "",
	} {
		got, err := eventURL(config.Calendar{URL: calendar}, "1.ics")
		if got != want || (err != nil) != (want == "") {
			t.Errorf("eventURL(%q) = %q, %v, want %q", calendar, got, err, want)
		}
	}
	for _, filename := range []string{"1.ics?file=2.ics", "1.ics#2.ics"} {
		if got, err := eventURL(config.Calendar{URL: "https://a.example/"}, filename); err == nil {
			t.Errorf("eventURL with filename %q = %q, want an error", filename, got)
		}
	}
}
