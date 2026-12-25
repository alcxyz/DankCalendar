package main

import (
	"errors"
	"flag"
	"io"
	"net/url"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/alcxyz/DankCalendar/internal/caldav"
	"github.com/alcxyz/DankCalendar/internal/config"
	"github.com/alcxyz/DankCalendar/internal/keyring"
	"github.com/alcxyz/DankCalendar/internal/output"
)

func cmdDiscover(args []string) {
	fs := flag.NewFlagSet("discover", flag.ExitOnError)
	serverURL := fs.String("url", "", "CalDAV server URL")
	user := fs.String("username", "", "CalDAV username")
	pw := fs.String("password", "", "CalDAV password (avoid; visible in process list)")
	pwStdin := fs.Bool("password-stdin", false, "read CalDAV password from stdin instead of --password")
	appendMode := fs.Bool("append", false, "append discovered calendars to existing config instead of replacing")
	fs.Parse(args)

	password := *pw
	if *pwStdin {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			exitError("reading password from stdin: " + err.Error())
		}
		password = strings.TrimRight(string(data), "\r\n")
	}

	if *serverURL == "" || *user == "" || password == "" {
		exitError("--url, --username, and a password (--password or --password-stdin) are all required")
	}

	if !keyring.Available() {
		exitError("secret-tool is not installed — install libsecret-tools")
	}

	// Discover calendars
	client, err := caldav.NewClient(*serverURL, *user, password)
	if err != nil {
		exitError(err.Error())
	}

	server, err := serverOf(*serverURL)
	if err != nil {
		exitError(err.Error())
	}

	discovered, err := client.Discover()
	if err != nil {
		output.JSON(map[string]any{
			"success":   false,
			"error":     err.Error(),
			"calendars": []string{},
		})
		return
	}

	if len(discovered) == 0 {
		output.JSON(map[string]any{
			"success":   false,
			"error":     "no calendars found",
			"calendars": []string{},
		})
		return
	}

	cfg := &config.Config{Timezone: detectTimezone()}
	if *appendMode {
		if cfg, err = loadConfigOrNew(); err != nil {
			exitError("config: " + err.Error())
		}
	}
	urls := make([]string, len(discovered))
	for i, d := range discovered {
		urls[i] = d.URL
	}
	applyDiscovery(cfg, server, *user, urls)

	// Only now is the password known to work. Storing it earlier would replace
	// a working one after a typing mistake.
	if err := keyring.Store(passwordAccount(server, *user), password); err != nil {
		exitError("keyring: " + err.Error())
	}
	if err := config.Save(cfg); err != nil {
		exitError("save config: " + err.Error())
	}

	names := make([]string, len(discovered))
	for i, d := range discovered {
		names[i] = d.Name
	}

	output.JSON(map[string]any{
		"success":   true,
		"calendars": names,
	})
}

// loadConfigOrNew returns the existing config, or a new one if there is none.
// A config that cannot be read is an error, so that saving does not replace it.
func loadConfigOrNew() (*config.Config, error) {
	cfg, err := config.Load()
	if errors.Is(err, os.ErrNotExist) {
		return &config.Config{Timezone: detectTimezone()}, nil
	}
	return cfg, err
}

// applyDiscovery makes urls the user's calendars on one server and keeps
// everything else in cfg, including Google accounts with the same address.
// Known calendars keep their place, because the widget refers to calendars by
// their index.
func applyDiscovery(cfg *config.Config, server, user string, urls []string) {
	missing := make(map[string]bool)
	collections := make(map[string]bool)
	for _, url := range urls {
		missing[url] = true
		collections[collectionOf(url)] = true
	}
	var calendars []config.Calendar
	for _, c := range cfg.Calendars {
		if c.Username != user || c.Auth == "google-oauth" {
			calendars = append(calendars, c)
			continue
		}
		if missing[c.URL] {
			delete(missing, c.URL)
			c.Server = server
			calendars = append(calendars, c)
			continue
		}
		// Calendars from before 0.7.2 have no server. They belong to this one if
		// they are in the same collection as a discovered calendar.
		sameServer := c.Server == server || c.Server == "" && collections[collectionOf(c.URL)]
		if !sameServer && !slices.Contains(urls, c.URL) {
			calendars = append(calendars, c)
		}
	}
	for _, url := range urls {
		if missing[url] {
			calendars = append(calendars, config.Calendar{URL: url, Username: user, Server: server})
		}
	}
	cfg.Calendars = calendars
}

// collectionOf returns the URL of the collection that contains a calendar.
func collectionOf(calendarURL string) string {
	u, err := url.Parse(calendarURL)
	if err != nil {
		return calendarURL
	}
	return u.Scheme + "://" + u.Host + path.Dir(strings.TrimRight(u.EscapedPath(), "/"))
}
