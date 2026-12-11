// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2025-2026 Scott Friedman and Project Contributors
package core

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// RawRequest describes an HTTP request for Client.DoRawRequest. It carries the
// arguments of Python's BaseClient.request plus per-request switches for the
// retry policy and error handling, which the Python CLI's `globus api` command
// exposes as --no-retry and --allow-errors.
type RawRequest struct {
	// Method is the HTTP method, e.g. "GET" or "POST". Empty means GET.
	Method string

	// Path is joined onto the client's base URL the way DoRequest's endpoint
	// is, so a version prefix carried by the base URL (e.g. /v2) is preserved.
	Path string

	// Query holds query parameters encoded onto the URL. It may be nil.
	Query url.Values

	// Headers are extra request headers. They are applied over the client's
	// defaults (User-Agent, Accept: application/json, and ContentType), so
	// they can replace them, and a name with no values removes that default.
	// The Authorization header always comes from the client's Authorizer or
	// AccessToken, as in Python, so an Authorization entry here is ignored;
	// an Authorizer that returns "" means no Authorization header is sent.
	Headers http.Header

	// Body is the request body, sent as-is with no encoding; wrap a []byte in
	// bytes.NewReader. nil sends no body. A reader other than *bytes.Reader,
	// *bytes.Buffer or *strings.Reader is read into memory (and closed, if it
	// is an io.Closer) before sending, so the request carries a Content-Length
	// and a retry can resend it.
	Body io.Reader

	// ContentType, if set, is sent as the Content-Type header. There is no
	// default.
	ContentType string

	// NoRetry sends the request once, ignoring the client's RetryConfig.
	NoRetry bool

	// NoRedirects returns a 3xx response as-is instead of following it. By
	// default redirects are followed, as with Python's allow_redirects=True.
	NoRedirects bool

	// AllowErrors returns a response with any HTTP status with a nil error,
	// instead of an *APIError for a status outside 200-399.
	AllowErrors bool
}

// RawResponse is the result of Client.DoRawRequest, the counterpart of the
// http_status, headers and text of Python's GlobusHTTPResponse.
type RawResponse struct {
	// StatusCode is the HTTP status code of the final response.
	StatusCode int

	// Header holds the response headers.
	Header http.Header

	// Body is the complete response body, unparsed. It is empty for HEAD
	// requests and for bodiless statuses such as 204 No Content.
	Body []byte
}

// DoRawRequest sends an arbitrary HTTP request and returns the response
// uninterpreted: the body is sent as given and the response is not decoded. It
// uses the client's base URL, authorization, user agent, HTTP client and retry
// policy, like DoRequest, and mirrors Python's BaseClient.request. It backs
// passthrough tools such as the CLI's `globus api` command.
//
// A status from 200 to 399 is success, as in Python. Any other status returns
// both the RawResponse and an *APIError built the same way DoRequest builds
// one, so callers keep their error handling and can still read the raw body;
// set AllowErrors to get a nil error instead. As with DoRequest, a retryable
// status (e.g. 503) that persists through the last attempt is returned as that
// response rather than as an "attempts exhausted" *NetworkError, and a 401
// gets DoRequest's one refresh-and-retry through the Authorizer's
// HandleMissingAuthorization unless NoRetry is set. Transport and
// authorizer failures return a *NetworkError, and an unreadable Body a
// *ValidationError, each with a nil RawResponse.
func (c *Client) DoRawRequest(ctx context.Context, rr *RawRequest) (*RawResponse, error) {
	if rr == nil {
		return nil, &ValidationError{Message: "raw request cannot be nil"}
	}

	maxRetries := c.config.RetryConfig.MaxRetries
	if rr.NoRetry {
		maxRetries = 0
	}

	// http.NewRequest sets Content-Length and GetBody (for retries) only for
	// the in-memory reader types, so buffer any other reader.
	body := rr.Body
	if body != nil && !isInMemory(body) {
		data, err := io.ReadAll(body)
		if closer, ok := body.(io.Closer); ok {
			_ = closer.Close()
		}
		if err != nil {
			return nil, &ValidationError{
				Field:   "Body",
				Message: fmt.Sprintf("failed to read request body: %v", err),
			}
		}
		body = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, rr.Method, c.buildURL(rr.Path, rr.Query), body)
	if err != nil {
		return nil, &NetworkError{
			Operation: "create_request",
			Message:   "failed to create HTTP request",
			Err:       err,
		}
	}

	req.Header.Set("User-Agent", c.config.UserAgent)
	req.Header.Set("Accept", "application/json")
	if rr.ContentType != "" {
		req.Header.Set("Content-Type", rr.ContentType)
	}
	for name, values := range rr.Headers {
		req.Header.Del(name)
		for _, v := range values {
			req.Header.Add(name, v)
		}
	}
	if err := c.setAuthorization(ctx, req); err != nil {
		return nil, err
	}

	httpClient := c.config.HTTPClient
	if rr.NoRedirects {
		// A shallow copy keeps the caller's Transport, Jar and Timeout.
		noFollow := *httpClient
		noFollow.CheckRedirect = func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}
		httpClient = &noFollow
	}

	resp, err := c.send(ctx, httpClient, req, maxRetries, true)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, &NetworkError{
			Operation: "read_response",
			Message:   "failed to read response body",
			Err:       err,
		}
	}

	raw := &RawResponse{
		StatusCode: resp.StatusCode,
		Header:     resp.Header,
		Body:       data,
	}
	if rr.AllowErrors || (resp.StatusCode >= 200 && resp.StatusCode < 400) {
		return raw, nil
	}
	return raw, NewAPIError(resp, string(data))
}

// isInMemory reports whether r is one of the reader types for which
// http.NewRequest sets ContentLength and GetBody.
func isInMemory(r io.Reader) bool {
	switch r.(type) {
	case *bytes.Buffer, *bytes.Reader, *strings.Reader:
		return true
	}
	return false
}
