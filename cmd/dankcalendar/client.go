package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/alcxyz/DankCalendar/internal/auth"
	"github.com/alcxyz/DankCalendar/internal/caldav"
	"github.com/alcxyz/DankCalendar/internal/config"
	"github.com/alcxyz/DankCalendar/internal/google"
	"github.com/alcxyz/DankCalendar/internal/keyring"
)

var lookupBasicPassword = keyring.Lookup

var lookupGoogleAccessToken = func(ctx context.Context, account, clientID string) (string, error) {
	return google.NewClient(account, clientID).AccessToken(ctx)
}

// calendarID identifies a calendar for the widget. The URL is not enough,
// because two accounts can have the same shared calendar with different rights.
func calendarID(cal config.Calendar) string {
	account := cal.Account
	if account == "" {
		account = cal.Username
	}
	return cal.Auth + " " + account + " " + cal.URL
}

// selectCalendar finds the calendar to change. The widget passes the ID, because
// an index can mean another calendar after the config has changed.
func selectCalendar(cfg *config.Config, index int, id string) (config.Calendar, error) {
	if id == "" {
		if index < 0 || index >= len(cfg.Calendars) {
			return config.Calendar{}, fmt.Errorf("invalid calendar index %d (have %d)", index, len(cfg.Calendars))
		}
		return cfg.Calendars[index], nil
	}
	for _, cal := range cfg.Calendars {
		if calendarID(cal) == id {
			return cal, nil
		}
	}
	return config.Calendar{}, errors.New("this calendar is no longer in the config")
}

// passwordAccount names the keyring entry for a user's password on one server.
// Entries made before 0.7.2 have only the username. Keeping servers apart means
// that connecting to one server cannot change what is sent to another.
func passwordAccount(server, username string) string {
	if server == "" {
		return username
	}
	return username + " " + server
}

// serverID returns the server URL that a password belongs to. A query is
// refused, because it could choose between servers but is not part of the ID.
func serverID(rawURL string) (string, error) {
	if strings.ContainsAny(rawURL, "?#") {
		return "", errors.New("enter the server URL without a query or fragment (? or #)")
	}
	return canonicalURL(rawURL)
}

// canonicalURL returns a server or calendar URL in the form used to compare
// addresses: a lower-case host, no default port and no slash at the end.
func canonicalURL(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	host := strings.TrimSuffix(strings.ToLower(u.Host), ":443")
	return strings.ToLower(u.Scheme) + "://" + host + strings.TrimRight(u.EscapedPath(), "/"), nil
}

// eventURL returns the address of an event file in a calendar. It refuses a
// calendar whose address has a query, because where its events belong is not
// known and a guess could write to another calendar.
func eventURL(cal config.Calendar, filename string) (string, error) {
	if strings.ContainsAny(cal.URL, "?#") {
		return "", errors.New("changing events is not supported for a calendar with a query in its address")
	}
	base, err := url.Parse(strings.TrimSuffix(cal.URL, "/") + "/")
	if err != nil {
		return "", fmt.Errorf("invalid calendar URL: %w", err)
	}
	ref, err := url.Parse(filename)
	if err != nil || strings.ContainsAny(filename, "?#") {
		return "", fmt.Errorf("invalid event filename: %q", filename)
	}
	return base.ResolveReference(ref).String(), nil
}

func newCalendarClient(ctx context.Context, cfg *config.Config, cal config.Calendar) (*caldav.Client, error) {
	switch cal.Auth {
	case "", "basic":
		pw, err := lookupBasicPassword(passwordAccount(cal.Server, cal.Username))
		if err != nil {
			return nil, err
		}
		return caldav.NewClient(cal.URL, cal.Username, pw)
	case "google-oauth":
		account := cal.Account
		if account == "" {
			account = cal.Username
		}
		gacct, ok := cfg.GoogleAccounts[account]
		if !ok || gacct.ClientID == "" {
			return nil, fmt.Errorf("missing Google OAuth client ID for account %q", account)
		}
		token, err := lookupGoogleAccessToken(ctx, account, gacct.ClientID)
		if err != nil {
			return nil, err
		}
		return caldav.NewClientWithAuth(cal.URL, cal.Username, "", auth.Bearer{Token: token})
	default:
		return nil, fmt.Errorf("unsupported auth type %q for %s", cal.Auth, cal.Username)
	}
}
