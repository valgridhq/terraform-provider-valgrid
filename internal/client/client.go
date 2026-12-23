// Package client is a small client for the Valgrid /v1 API, written for the
// Terraform provider.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// DefaultEndpoint is the production API.
const DefaultEndpoint = "https://api.valgrid.io"

// maxAttempts is how often a read is sent while the API is briefly
// unavailable. Waiting for the rate limit does not count.
const maxAttempts = 5

// maxRateLimitWait is how long one request waits in total for the API's rate
// limit. The limit starts again every minute, but other clients behind the
// same IP address can use it up first.
const maxRateLimitWait = 10 * time.Minute

// defaultRetryAfter is the wait after a 429 without a usable Retry-After.
const defaultRetryAfter = 15 * time.Second

// Client sends authenticated requests to the Valgrid API.
type Client struct {
	base      *url.URL
	apiKey    string
	userAgent string
	http      *http.Client
	// backoff returns how long to wait before attempt n (1-based retry count).
	backoff func(n int) time.Duration
	// sleep waits for d or until ctx is done.
	sleep func(ctx context.Context, d time.Duration) error
}

// New returns a client for endpoint, such as https://api.valgrid.io, that
// authenticates with apiKey.
func New(endpoint, apiKey, userAgent string) (*Client, error) {
	base, err := url.Parse(strings.TrimRight(endpoint, "/"))
	if err != nil {
		return nil, fmt.Errorf("invalid endpoint %q: %w", endpoint, err)
	}
	if base.Scheme != "https" && base.Scheme != "http" || base.Host == "" {
		return nil, fmt.Errorf("invalid endpoint %q: use an http or https URL such as %s", endpoint, DefaultEndpoint)
	}
	if apiKey == "" {
		return nil, errors.New("an API key is required")
	}
	return &Client{
		base:      base,
		apiKey:    apiKey,
		userAgent: userAgent,
		http:      &http.Client{Timeout: 60 * time.Second},
		backoff: func(n int) time.Duration {
			return time.Duration(n*n) * 500 * time.Millisecond
		},
		sleep: sleep,
	}, nil
}

// Error is an error response from the API.
type Error struct {
	StatusCode int
	Code       string
	Message    string
	RequestID  string
	Details    map[string]any
}

func (e *Error) Error() string {
	var b strings.Builder
	if e.Code != "" {
		fmt.Fprintf(&b, "%s: %s", e.Code, e.Message)
	} else {
		fmt.Fprintf(&b, "HTTP %d %s", e.StatusCode, http.StatusText(e.StatusCode))
	}
	for _, key := range slices.Sorted(mapsKeys(e.Details)) {
		fmt.Fprintf(&b, "; %s: %v", key, e.Details[key])
	}
	if e.RequestID != "" {
		fmt.Fprintf(&b, " (request ID %s)", e.RequestID)
	}
	return b.String()
}

func mapsKeys(m map[string]any) func(func(string) bool) {
	return func(yield func(string) bool) {
		for key := range m {
			if !yield(key) {
				return
			}
		}
	}
}

// IsNotFound reports whether err is a 404 response from the API.
func IsNotFound(err error) bool {
	var apiErr *Error
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound
}

// do sends a request to path (relative to /v1) with an optional JSON body and
// decodes a JSON response into out when out is not nil. It returns the
// response headers.
func (c *Client) do(ctx context.Context, method, path string, query url.Values, body, out any) (http.Header, error) {
	target := c.base.JoinPath("v1", path)
	target.RawQuery = query.Encode()
	return c.send(ctx, method, target.String(), body, out)
}

func (c *Client) send(ctx context.Context, method, target string, body, out any) (http.Header, error) {
	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("encode request: %w", err)
		}
	}
	attempt := 1
	var rateLimitWait time.Duration
	for {
		var reader io.Reader
		if payload != nil {
			reader = bytes.NewReader(payload)
		}
		req, err := http.NewRequestWithContext(ctx, method, target, reader)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
		req.Header.Set("Accept", "application/json")
		if c.userAgent != "" {
			req.Header.Set("User-Agent", c.userAgent)
		}
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := c.http.Do(req)
		if err != nil {
			if method == http.MethodGet && attempt < maxAttempts && ctx.Err() == nil {
				if waitErr := c.sleep(ctx, c.backoff(attempt)); waitErr != nil {
					return nil, err
				}
				attempt++
				continue
			}
			return nil, fmt.Errorf("%s %s: %w", method, req.URL.Path, err)
		}
		responseBody, readErr := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		_ = resp.Body.Close()
		if readErr != nil {
			return nil, fmt.Errorf("%s %s: read response: %w", method, req.URL.Path, readErr)
		}
		// A 429 was refused before any change was made, so every method can
		// be sent again.
		if resp.StatusCode == http.StatusTooManyRequests {
			delay := retryAfter(resp.Header, time.Now())
			if rateLimitWait+delay <= maxRateLimitWait {
				tflog.Info(ctx, "Waiting for the Valgrid API's rate limit", map[string]any{
					"method": method, "path": req.URL.Path, "seconds": delay.Seconds(),
				})
				if err := c.sleep(ctx, delay); err != nil {
					return nil, fmt.Errorf("%s %s: waiting for the rate limit: %w", method, req.URL.Path, err)
				}
				rateLimitWait += delay
				continue
			}
		}
		if method == http.MethodGet && unavailable(resp.StatusCode) && attempt < maxAttempts {
			if err := c.sleep(ctx, c.backoff(attempt)); err != nil {
				return nil, err
			}
			attempt++
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode > 299 {
			return resp.Header, decodeError(resp.StatusCode, responseBody)
		}
		if out != nil && len(responseBody) > 0 {
			if err := json.Unmarshal(responseBody, out); err != nil {
				return nil, fmt.Errorf("%s %s: decode response: %w", method, req.URL.Path, err)
			}
		}
		return resp.Header, nil
	}
}

// unavailable reports whether status means the API is briefly unavailable.
func unavailable(status int) bool {
	switch status {
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

// retryAfter returns how long a 429 response asks the client to wait: a
// number of seconds or an HTTP date. It is at least a second, so a request is
// never repeated in a tight loop.
func retryAfter(header http.Header, now time.Time) time.Duration {
	value := header.Get("Retry-After")
	if seconds, err := strconv.ParseInt(value, 10, 32); err == nil && seconds >= 0 {
		return max(time.Duration(seconds)*time.Second, time.Second)
	}
	if date, err := http.ParseTime(value); err == nil {
		return max(date.Sub(now), time.Second)
	}
	return defaultRetryAfter
}

func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func decodeError(status int, body []byte) error {
	var envelope struct {
		Error struct {
			Code      string         `json:"code"`
			Message   string         `json:"message"`
			RequestID string         `json:"request_id"`
			Details   map[string]any `json:"details"`
		} `json:"error"`
	}
	apiErr := &Error{StatusCode: status}
	if json.Unmarshal(body, &envelope) == nil {
		apiErr.Code = envelope.Error.Code
		apiErr.Message = envelope.Error.Message
		apiErr.RequestID = envelope.Error.RequestID
		apiErr.Details = envelope.Error.Details
	}
	return apiErr
}

// listAll fetches every page of a list endpoint, following the Link
// rel="next" header. Links to another host are refused so the API key is
// never sent elsewhere.
func listAll[T any](ctx context.Context, c *Client, path string, query url.Values) ([]T, error) {
	if query == nil {
		query = url.Values{}
	}
	query.Set("limit", "100")
	target := c.base.JoinPath("v1", path)
	target.RawQuery = query.Encode()
	next := target.String()
	var all []T
	for next != "" {
		var page []T
		header, err := c.send(ctx, http.MethodGet, next, nil, &page)
		if err != nil {
			return nil, err
		}
		all = append(all, page...)
		next, err = c.nextLink(header.Get("Link"))
		if err != nil {
			return nil, err
		}
	}
	return all, nil
}

func (c *Client) nextLink(header string) (string, error) {
	for part := range strings.SplitSeq(header, ",") {
		target, params, ok := strings.Cut(strings.TrimSpace(part), ";")
		target = strings.TrimSpace(target)
		if !ok || !strings.HasPrefix(target, "<") || !strings.HasSuffix(target, ">") {
			continue
		}
		isNext := false
		for param := range strings.SplitSeq(params, ";") {
			key, value, _ := strings.Cut(strings.TrimSpace(param), "=")
			if strings.EqualFold(key, "rel") && slices.Contains(strings.Fields(strings.Trim(value, `"`)), "next") {
				isNext = true
			}
		}
		if !isNext {
			continue
		}
		ref, err := url.Parse(target[1 : len(target)-1])
		if err != nil {
			return "", fmt.Errorf("invalid next page link: %w", err)
		}
		resolved := c.base.ResolveReference(ref)
		if resolved.Scheme != c.base.Scheme || resolved.Host != c.base.Host {
			return "", fmt.Errorf("next page link points to another host: %s", resolved.Host)
		}
		return resolved.String(), nil
	}
	return "", nil
}
