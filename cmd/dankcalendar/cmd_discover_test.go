package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/alcxyz/DankCalendar/internal/config"
)

func TestApplyDiscoveryKeepsOtherAccounts(t *testing.T) {
	other := config.Calendar{URL: "https://a.example/1", Username: "other"}
	google := config.Calendar{URL: "https://g.example/1", Username: "me", Auth: "google-oauth", Account: "me"}
	otherServer := config.Calendar{URL: "https://b.example/1", Username: "me", Server: "https://b.example"}
	otherPath := config.Calendar{URL: "https://a.example/x/1", Username: "me", Server: "https://a.example/x"}
	older := config.Calendar{URL: "https://a.example/other/me/1/", Username: "me"}
	cfg := &config.Config{
		Timezone:       "Europe/Oslo",
		GoogleAccounts: map[string]config.GoogleAccount{"me": {ClientID: "id"}},
		Calendars: []config.Calendar{
			other,
			{URL: "https://a.example/elsewhere/1", Username: "me", Server: "https://a.example"},
			{URL: "https://a.example/dav/me/old/", Username: "me", Name: "Old"},
			{URL: "https://a.example/dav/me/deleted/", Username: "me"},
			{URL: "https://a.example/dav/me/principal/", Username: "me", Server: "https://a.example/dav/me"},
			{URL: "https://a.example/dav/me/old/", Username: "me", Server: "https://a.example/dav/me"},
			google, otherServer, otherPath, older,
		},
	}

	applyDiscovery(cfg, "https://a.example", "me", []string{"https://a.example/dav/me/new/", "https://a.example/dav/me/principal/", "https://a.example/dav/me/old/"})

	want := []config.Calendar{
		other,
		{URL: "https://a.example/dav/me/old/", Username: "me", Name: "Old", Server: "https://a.example"},
		{URL: "https://a.example/dav/me/principal/", Username: "me", Server: "https://a.example"},
		google, otherServer, otherPath, older,
		{URL: "https://a.example/dav/me/new/", Username: "me", Server: "https://a.example"},
	}
	if !reflect.DeepEqual(cfg.Calendars, want) {
		t.Errorf("Calendars = %+v, want %+v", cfg.Calendars, want)
	}
	if cfg.GoogleAccounts["me"].ClientID != "id" || cfg.Timezone != "Europe/Oslo" {
		t.Errorf("other settings changed: %+v", cfg)
	}
}

func TestApplyDiscoveryKeepsOlderCalendarsOnOtherHosts(t *testing.T) {
	older := config.Calendar{URL: "https://a.example/", Username: "me"}
	cfg := &config.Config{Calendars: []config.Calendar{older}}

	if n := applyDiscovery(cfg, "https://b.example", "me", []string{"https://b.example/"}); n != 1 {
		t.Errorf("older calendars = %d, want 1", n)
	}

	want := []config.Calendar{older, {URL: "https://b.example/", Username: "me", Server: "https://b.example"}}
	if !reflect.DeepEqual(cfg.Calendars, want) {
		t.Errorf("Calendars = %+v, want %+v", cfg.Calendars, want)
	}
}

func TestApplyDiscoveryIgnoresDefaultPort(t *testing.T) {
	const plain, withPort = "https://a.example/dav/me/", "https://A.example:443/dav/me/"
	for _, tc := range []struct{ old, found string }{{plain, withPort}, {withPort, plain}} {
		cfg := &config.Config{Calendars: []config.Calendar{
			{URL: tc.old + "work/", Username: "me", Name: "Work"},
			{URL: tc.old + "deleted/", Username: "me"},
		}}

		applyDiscovery(cfg, "https://a.example", "me", []string{tc.found + "home/", tc.found + "work/"})

		want := []config.Calendar{
			{URL: tc.found + "work/", Username: "me", Name: "Work", Server: "https://a.example"},
			{URL: tc.found + "home/", Username: "me", Server: "https://a.example"},
		}
		if !reflect.DeepEqual(cfg.Calendars, want) {
			t.Errorf("from %s to %s: Calendars = %+v, want %+v", tc.old, tc.found, cfg.Calendars, want)
		}
	}
}

func TestApplyDiscoveryIgnoresHowAddressesAreEscaped(t *testing.T) {
	cfg := &config.Config{Calendars: []config.Calendar{
		{URL: "https://a.example/dav/me%40example.org/work/", Username: "me", Name: "Work"},
		{URL: "https://a.example/dav/me%40example.org/deleted/", Username: "me"},
		{URL: "https://a.example/dav/me%2Fexample.org/other/", Username: "me"},
	}}

	n := applyDiscovery(cfg, "https://a.example", "me", []string{"https://a.example/dav/me@example.org/work/"})

	want := []config.Calendar{
		{URL: "https://a.example/dav/me@example.org/work/", Username: "me", Name: "Work", Server: "https://a.example"},
		{URL: "https://a.example/dav/me%2Fexample.org/other/", Username: "me"},
	}
	if n != 1 || !reflect.DeepEqual(cfg.Calendars, want) {
		t.Errorf("older = %d, Calendars = %+v, want 1, %+v", n, cfg.Calendars, want)
	}
}

func TestApplyDiscoveryKeepsPlacesWhenEscapesChange(t *testing.T) {
	const server = "https://a.example"
	for _, tc := range []struct {
		name       string
		old, found []string
		want       []string
	}{
		{"other escapes", []string{"/m%c3%b8ter/", "/shared/"}, []string{"/shared/", "/m%C3%B8ter/"}, []string{"/m%C3%B8ter/", "/shared/"}},
		{"alike except for escapes", []string{"/a;b/", "/a%3Bb/"}, []string{"/a%3Bb/", "/a;b/"}, []string{"/a;b/", "/a%3Bb/"}},
		{"one of two alike changes", []string{"/a%3bb/", "/a;b/"}, []string{"/a;b/", "/a%3Bb/"}, []string{"/a%3Bb/", "/a;b/"}},
		{"one of two alike is gone", []string{"/a;b/", "/x/", "/a%3Bb/"}, []string{"/a%3Bb/", "/x/"}, []string{"/x/", "/a%3Bb/"}},
		{"listed twice", []string{"/m%40e/a/", "/m%40e/b/", "/m%40e/a/"}, []string{"/m@e/b/", "/m@e/a/"}, []string{"/m@e/a/", "/m@e/b/"}},
		{"unchanged one listed twice", []string{"/a%3bb/", "/a;b/", "/a;b/"}, []string{"/a;b/", "/a%3Bb/"}, []string{"/a%3Bb/", "/a;b/"}},
		{"ambiguous", []string{"/a%3bb/", "/x/"}, []string{"/a%3Bb/", "/a;b/", "/x/"}, []string{"/x/", "/a%3Bb/", "/a;b/"}},
	} {
		cfg := &config.Config{}
		for _, path := range tc.old {
			cfg.Calendars = append(cfg.Calendars, config.Calendar{URL: server + path, Username: "me", Server: server})
		}
		var urls, got []string
		for _, path := range tc.found {
			urls = append(urls, server+path)
		}

		applyDiscovery(cfg, server, "me", urls)

		for _, c := range cfg.Calendars {
			got = append(got, strings.TrimPrefix(c.URL, server))
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestApplyDiscoveryKeepsServersThatDifferInEscapes(t *testing.T) {
	first := config.Calendar{URL: "https://a.example/a;b/work/", Username: "me", Server: "https://a.example/a;b"}
	cfg := &config.Config{Calendars: []config.Calendar{first}}

	applyDiscovery(cfg, "https://a.example/a%3Bb", "me", []string{"https://a.example/a%3Bb/work/"})

	want := []config.Calendar{first, {URL: "https://a.example/a%3Bb/work/", Username: "me", Server: "https://a.example/a%3Bb"}}
	if !reflect.DeepEqual(cfg.Calendars, want) {
		t.Errorf("Calendars = %+v, want %+v", cfg.Calendars, want)
	}
}

func TestApplyDiscoveryKeepsCalendarsThatDifferInQuery(t *testing.T) {
	cfg := &config.Config{Calendars: []config.Calendar{
		{URL: "https://a.example:443/dav/cal/?id=work", Username: "me"},
		{URL: "https://a.example:443/dav/cal/?id=home", Username: "me"},
	}}

	applyDiscovery(cfg, "https://a.example", "me", []string{
		"https://a.example/dav/cal/?id=new", "https://a.example/dav/cal/?id=home", "https://a.example/dav/cal/?id=work",
	})

	want := []config.Calendar{
		{URL: "https://a.example/dav/cal/?id=work", Username: "me", Server: "https://a.example"},
		{URL: "https://a.example/dav/cal/?id=home", Username: "me", Server: "https://a.example"},
		{URL: "https://a.example/dav/cal/?id=new", Username: "me", Server: "https://a.example"},
	}
	if !reflect.DeepEqual(cfg.Calendars, want) {
		t.Errorf("Calendars = %+v, want %+v", cfg.Calendars, want)
	}
}

func TestLoadConfigOrNewRejectsDamagedConfig(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if cfg, err := loadConfigOrNew(); err != nil || len(cfg.Calendars) != 0 {
		t.Fatalf("without a config: %+v, %v", cfg, err)
	}
	if err := os.MkdirAll(filepath.Dir(config.Path()), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config.Path(), []byte("{broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadConfigOrNew(); err == nil {
		t.Fatal("a damaged config was treated as missing")
	}
}
