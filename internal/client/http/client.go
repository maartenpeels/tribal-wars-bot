package http

import (
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

var (
	reCSRF   = regexp.MustCompile(`<meta content="(.+?)" name="csrf-token"`)
	reHParam = regexp.MustCompile(`[&?]h=(\w+)`)
)

// Client wraps net/http with cookie persistence, CSRF, h-param tracking, and request rate limiting.
type Client struct {
	inner       *http.Client
	baseURL     string
	lastH       string
	csrfToken   string
	mu          sync.Mutex
	lastRequest time.Time
	minDelay    time.Duration
}

func New(baseURL string, minDelay time.Duration) (*Client, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	return &Client{
		inner: &http.Client{
			Jar:     jar,
			Timeout: 30 * time.Second,
		},
		baseURL:  strings.TrimRight(baseURL, "/"),
		minDelay: minDelay,
	}, nil
}

// throttle enforces minDelay + up to 50% jitter between requests, serializing concurrent callers.
func (c *Client) throttle() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.minDelay <= 0 {
		return
	}
	jitter := time.Duration(rand.Int64N(int64(c.minDelay / 2)))
	wait := c.minDelay + jitter - time.Since(c.lastRequest)
	if wait > 0 {
		time.Sleep(wait)
	}
	c.lastRequest = time.Now()
}

// SetCookie injects a raw cookie string (e.g. from the browser) into the jar.
func (c *Client) SetCookie(rawCookie string) error {
	u, err := url.Parse(c.baseURL)
	if err != nil {
		return err
	}
	var cookies []*http.Cookie
	for part := range strings.SplitSeq(rawCookie, ";") {
		part = strings.TrimSpace(part)
		kv := strings.SplitN(part, "=", 2)
		if len(kv) != 2 {
			continue
		}
		cookies = append(cookies, &http.Cookie{
			Name:  strings.TrimSpace(kv[0]),
			Value: strings.TrimSpace(kv[1]),
		})
	}
	c.inner.Jar.SetCookies(u, cookies)
	return nil
}

// Get performs a GET request and returns the response body as a string.
func (c *Client) Get(path string) (string, error) {
	c.throttle()
	resp, err := c.inner.Get(c.baseURL + path)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("HTTP %d %s", resp.StatusCode, resp.Status)
	}
	s := string(body)
	c.updateTokens(s)
	return s, nil
}

// Post performs a form POST and returns the response body.
func (c *Client) Post(path string, data url.Values) (string, error) {
	return c.post(path, data, false)
}

// PostAjax performs an AJAX form POST with the headers Tribal Wars expects for ajaxaction endpoints.
func (c *Client) PostAjax(path string, data url.Values) (string, error) {
	return c.post(path, data, true)
}

func (c *Client) post(path string, data url.Values, ajax bool) (string, error) {
	c.throttle()
	req, err := http.NewRequest(http.MethodPost, c.baseURL+path, strings.NewReader(data.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if ajax {
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
		req.Header.Set("TribalWars-Ajax", "1")
	}
	if c.csrfToken != "" {
		req.Header.Set("x-csrf-token", c.csrfToken)
	}
	resp, err := c.inner.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("HTTP %d %s", resp.StatusCode, resp.Status)
	}
	s := string(body)
	c.updateTokens(s)
	return s, nil
}

// LastH returns the most recently seen h-parameter value.
func (c *Client) LastH() string { return c.lastH }

func (c *Client) updateTokens(body string) {
	if m := reCSRF.FindStringSubmatch(body); len(m) == 2 {
		c.csrfToken = m[1]
	}
	if m := reHParam.FindStringSubmatch(body); len(m) == 2 {
		c.lastH = m[1]
	}
}
