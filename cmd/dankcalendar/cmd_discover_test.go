package main

import (
	"os"
	"path/filepath"
	"reflect"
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

	applyDiscovery(cfg, "https://b.example", "me", []string{"https://b.example/"})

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
			{URL: tc.old + "work/", Username: "me", Name: "Work", Server: "https://a.example"},
			{URL: tc.found + "home/", Username: "me", Server: "https://a.example"},
		}
		if !reflect.DeepEqual(cfg.Calendars, want) {
			t.Errorf("from %s to %s: Calendars = %+v, want %+v", tc.old, tc.found, cfg.Calendars, want)
		}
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
		{URL: "https://a.example:443/dav/cal/?id=work", Username: "me", Server: "https://a.example"},
		{URL: "https://a.example:443/dav/cal/?id=home", Username: "me", Server: "https://a.example"},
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
