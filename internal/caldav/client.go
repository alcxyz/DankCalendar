package caldav

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/alcxyz/DankCalendar/internal/auth"
)

type Client struct {
	BaseURL  *url.URL
	Username string
	Password string
	auth     auth.Provider
	http     *http.Client
}

func NewClient(rawURL, username, password string) (*Client, error) {
	return NewClientWithAuth(rawURL, username, password, auth.Basic{
		Username: username,
		Password: password,
	})
}

func NewClientWithAuth(rawURL, username, password string, authProvider auth.Provider) (*Client, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("invalid URL: %w", err)
	}
	if u.Scheme != "https" {
		return nil, fmt.Errorf("HTTPS required, got %q", u.Scheme)
	}
	return &Client{
		BaseURL:  u,
		Username: username,
		Password: password,
		auth:     authProvider,
		http:     &http.Client{},
	}, nil
}

func (c *Client) SetHTTPClient(httpClient *http.Client) {
	c.http = httpClient
}

func (c *Client) do(method, rawURL, body string, headers map[string]string) (*http.Response, error) {
	var bodyReader io.Reader
	if body != "" {
		bodyReader = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, rawURL, bodyReader)
	if err != nil {
		return nil, err
	}
	// Servers can answer with absolute URLs, so check every request.
	if req.URL.Scheme != "https" {
		return nil, fmt.Errorf("HTTPS required, got %q", rawURL)
	}
	if c.auth != nil {
		if err := c.auth.Authorize(req); err != nil {
			return nil, err
		}
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client := *c.http
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return fmt.Errorf("too many redirects from %s", rawURL)
		}
		_, err := safeRedirect(via[len(via)-1].URL.String(), req.URL.String())
		return err
	}
	return client.Do(req)
}

func (c *Client) Propfind(rawURL, body, depth string) ([]byte, string, error) {
	headers := map[string]string{
		"Content-Type": "application/xml; charset=utf-8",
		"Depth":        depth,
	}

	currentURL := rawURL
	for i := 0; i < 5; i++ {
		resp, err := c.do("PROPFIND", currentURL, body, headers)
		if err != nil {
			return nil, currentURL, err
		}
		defer resp.Body.Close()

		if resp.StatusCode == 301 || resp.StatusCode == 302 ||
			resp.StatusCode == 307 || resp.StatusCode == 308 {
			loc := resp.Header.Get("Location")
			if loc != "" {
				next, err := safeRedirect(currentURL, loc)
				if err != nil {
					return nil, currentURL, err
				}
				currentURL = next
				continue
			}
		}

		data, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, currentURL, err
		}

		if resp.StatusCode >= 400 {
			return nil, currentURL, fmt.Errorf("PROPFIND %s: %d", currentURL, resp.StatusCode)
		}

		return data, currentURL, nil
	}
	return nil, currentURL, fmt.Errorf("too many redirects from %s", rawURL)
}

func (c *Client) Report(calURL, body string) ([]byte, error) {
	headers := map[string]string{
		"Content-Type": "application/xml; charset=utf-8",
		"Depth":        "1",
	}
	resp, err := c.do("REPORT", calURL, body, headers)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("REPORT %s: %d", calURL, resp.StatusCode)
	}
	return data, nil
}

// Put writes an event. With the ETag of a known version, the server refuses the request
// with status 412 if the event has changed since that version.
func (c *Client) Put(rawURL string, icsData []byte, etag string) (int, error) {
	headers := ifMatch(etag)
	headers["Content-Type"] = "text/calendar; charset=utf-8"
	// Calendar files need CRLF, which gets lost when they are read from XML.
	body := strings.ReplaceAll(strings.ReplaceAll(string(icsData), "\r\n", "\n"), "\n", "\r\n")
	resp, err := c.do("PUT", rawURL, body, headers)
	if err != nil {
		return 0, err
	}
	resp.Body.Close()
	return resp.StatusCode, nil
}

// Delete deletes an event. The ETag works as in Put.
func (c *Client) Delete(rawURL, etag string) (int, error) {
	resp, err := c.do("DELETE", rawURL, "", ifMatch(etag))
	if err != nil {
		return 0, err
	}
	resp.Body.Close()
	return resp.StatusCode, nil
}

func ifMatch(etag string) map[string]string {
	headers := make(map[string]string)
	if etag != "" {
		headers["If-Match"] = etag
	}
	return headers
}

// safeRedirect resolves a redirect Location against the current URL and
// rejects any redirect that would leave HTTPS or move to a different host or port.
// This prevents the Authorization header from being forwarded to an
// attacker-controlled or cleartext endpoint.
func safeRedirect(current, location string) (string, error) {
	base, err := url.Parse(current)
	if err != nil {
		return "", fmt.Errorf("invalid redirect origin %q: %w", current, err)
	}
	ref, err := url.Parse(location)
	if err != nil {
		return "", fmt.Errorf("invalid redirect target %q: %w", location, err)
	}
	next := base.ResolveReference(ref)
	if next.Scheme != "https" {
		return "", fmt.Errorf("refusing redirect to non-HTTPS URL %q", next.String())
	}
	if !strings.EqualFold(next.Hostname(), base.Hostname()) || httpsPort(next) != httpsPort(base) {
		return "", fmt.Errorf("refusing cross-host redirect from %q to %q", base.Host, next.Host)
	}
	return next.String(), nil
}

func httpsPort(u *url.URL) string {
	if port := u.Port(); port != "" {
		return port
	}
	return "443"
}

// ResolveURL safely resolves a relative path against the base URL.
func (c *Client) ResolveURL(path string) string {
	ref, err := url.Parse(path)
	if err != nil {
		return path
	}
	return c.BaseURL.ResolveReference(ref).String()
}
