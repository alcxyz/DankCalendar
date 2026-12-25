package main

import (
	"errors"
	"flag"
	"io"
	"net/url"
	"os"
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

	server, err := serverID(*serverURL)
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

	// Only now is the password known to work. Storing it earlier would replace
	// a working one after a typing mistake.
	if err := keyring.Store(passwordAccount(server, *user), password); err != nil {
		exitError("keyring: " + err.Error())
	}

	// Load the config last. Unlocking the keyring can take a while, and another
	// account may have been connected meanwhile.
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
	older := applyDiscovery(cfg, server, *user, urls)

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
		"older":     older,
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
// Known calendars keep their place, because --calendar refers to them by index.
// It returns how many of the user's calendars from before 0.7.2 it kept because
// they can belong to another server. They still use the password stored under the
// username alone.
func applyDiscovery(cfg *config.Config, server, user string, urls []string) (older int) {
	missing := make(map[string]string)
	found := make(map[string]bool)
	collections := make(map[string]bool)
	for _, url := range urls {
		missing[calendarKey(url)] = url
		found[calendarKey(url)] = true
		collections[collectionOf(url)] = true
	}

	// Calendars of other users stay as they are, and those of other servers too
	// unless this server has the same address. The same calendar listed twice is
	// kept once, so that it cannot be matched twice below.
	mine := func(c config.Calendar) bool {
		return c.Username == user && c.Auth != "google-oauth" &&
			(found[calendarKey(c.URL)] || belongsTo(c, server, collections))
	}
	seen := make(map[string]bool)
	var old []config.Calendar
	for _, c := range cfg.Calendars {
		if mine(c) {
			if seen[calendarKey(c.URL)] {
				continue
			}
			seen[calendarKey(c.URL)] = true
		}
		old = append(old, c)
	}

	// First match the calendars whose address is the same as before.
	matches := make(map[int]string)
	for i, c := range old {
		if url := missing[calendarKey(c.URL)]; url != "" && mine(c) {
			matches[i] = url
			delete(missing, calendarKey(url))
		}
	}

	// The server may now escape other characters in its addresses. Match the rest
	// without regard to that, but only if there is one candidate on each side.
	oldByPlainKey := make(map[string][]int)
	for i, c := range old {
		if matches[i] == "" && mine(c) {
			oldByPlainKey[plainKey(c.URL)] = append(oldByPlainKey[plainKey(c.URL)], i)
		}
	}
	newByPlainKey := make(map[string][]string)
	for _, url := range missing {
		newByPlainKey[plainKey(url)] = append(newByPlainKey[plainKey(url)], url)
	}
	for key, candidates := range oldByPlainKey {
		if len(candidates) == 1 && len(newByPlainKey[key]) == 1 {
			matches[candidates[0]] = newByPlainKey[key][0]
			delete(missing, calendarKey(newByPlainKey[key][0]))
		}
	}

	var calendars []config.Calendar
	for i, c := range old {
		if matches[i] != "" {
			c.URL = matches[i]
			c.Server = server
		} else if mine(c) {
			continue // No longer on the server.
		} else if c.Username == user && c.Auth != "google-oauth" && c.Server == "" {
			older++
		}
		calendars = append(calendars, c)
	}
	for _, url := range urls {
		if missing[calendarKey(url)] != "" {
			delete(missing, calendarKey(url))
			calendars = append(calendars, config.Calendar{URL: url, Username: user, Server: server})
		}
	}
	cfg.Calendars = calendars
	return older
}

// belongsTo reports whether a calendar is on the server that was discovered.
// Calendars from before 0.7.2 have no server. They belong to this one if they
// are in the same collection as a discovered calendar.
func belongsTo(c config.Calendar, server string, collections map[string]bool) bool {
	return c.Server == server || c.Server == "" && collections[collectionOf(c.URL)]
}

// calendarKey returns a calendar URL in the form used to compare calendars. The
// query is part of it, because it can be all that tells two calendars apart.
func calendarKey(calendarURL string) string {
	key, err := canonicalURL(calendarURL)
	if err != nil {
		return calendarURL
	}
	if _, query, ok := strings.Cut(calendarURL, "?"); ok {
		key += "?" + query
	}
	return key
}

// plainKey is calendarKey without regard to which characters are escaped. An
// escaped slash still does not separate parts of the path.
func plainKey(calendarURL string) string {
	path, query, hasQuery := strings.Cut(calendarKey(calendarURL), "?")
	segments := strings.Split(path, "/")
	for i, segment := range segments {
		if plain, err := url.PathUnescape(segment); err == nil {
			segments[i] = url.PathEscape(plain)
		}
	}
	key := strings.Join(segments, "/")
	if hasQuery {
		key += "?" + query
	}
	return key
}

// collectionOf returns the plain key of the collection that contains a calendar.
func collectionOf(calendarURL string) string {
	key, _, _ := strings.Cut(plainKey(calendarURL), "?")
	host := strings.Index(key, "://") + len("://")
	if i := strings.LastIndex(key, "/"); i >= host {
		return key[:i]
	}
	return key
}
