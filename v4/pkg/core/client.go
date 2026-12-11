// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2025-2026 Scott Friedman and Project Contributors
package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client is the base client for all Globus SDK v4 service clients
// It implements context-first design and enhanced error handling
type Client struct {
	config            *Config
	httpClientCreated bool // tracks if we created the HTTP client internally
}

// NewClient creates a new base client with the given configuration
func NewClient(config *Config) (*Client, error) {
	if config == nil {
		return nil, &ValidationError{
			Message: "config cannot be nil",
		}
	}

	// Track if we'll create the HTTP client
	httpClientCreated := config.HTTPClient == nil

	// Apply defaults
	config = config.WithDefaults()

	// Validate configuration
	if err := config.Validate(); err != nil {
		return nil, err
	}

	return &Client{
		config:            config,
		httpClientCreated: httpClientCreated,
	}, nil
}

// DoRequest performs an HTTP request with context, retry logic, and error handling
// This is the core method used by all service clients. The endpoint is joined onto
// the configured base URL.
//
// A status outside 200-299 returns an *APIError built from the response, with
// the body in RawBody. That includes a retryable status (e.g. 503) that
// persists through the last attempt: the error is the last response's, as in
// Python. A transport failure on the last attempt returns a *NetworkError, and
// an authorizer failure a *NetworkError with Operation "get_auth_header" that
// wraps the authorizer's error.
//
// A 401 response gives the Authorizer one chance to fix its credential through
// HandleMissingAuthorization (a RefreshTokenAuthorizer or
// ClientCredentialsAuthorizer gets a new access token); if it does, the request
// is retried with the new Authorization header, as Python's
// check_expired_authorization retry check does.
func (c *Client) DoRequest(ctx context.Context, method, endpoint string, query url.Values, body interface{}, result interface{}) error {
	return c.DoRequestURL(ctx, method, c.buildURL(endpoint, query), body, result)
}

// DoRequestNoAuth is like DoRequest but omits the Authorization header. It is
// used for the few endpoints that must be called unauthenticated (e.g. the GCS
// manager's GET /info).
func (c *Client) DoRequestNoAuth(ctx context.Context, method, endpoint string, query url.Values, body interface{}, result interface{}) error {
	return c.doRequestURL(ctx, method, c.buildURL(endpoint, query), body, result, true)
}

// DoRequestURL performs an HTTP request against a fully-formed URL, bypassing the
// base-URL join. It is used for the handful of endpoints that live outside a
// client's base path (e.g. Auth's host-root OIDC discovery / JWKS URIs). The
// retry, auth, and decoding behavior matches DoRequest.
func (c *Client) DoRequestURL(ctx context.Context, method, reqURL string, body interface{}, result interface{}) error {
	return c.doRequestURL(ctx, method, reqURL, body, result, false)
}

func (c *Client) doRequestURL(ctx context.Context, method, reqURL string, body interface{}, result interface{}, skipAuth bool) error {
	// Marshal request body if provided.
	// A url.Values body is sent as application/x-www-form-urlencoded (required
	// by the OAuth2 token/introspect/revoke endpoints); anything else is JSON.
	var bodyReader io.Reader
	contentType := ""
	if body != nil {
		if form, ok := body.(url.Values); ok {
			bodyReader = strings.NewReader(form.Encode())
			contentType = "application/x-www-form-urlencoded"
		} else {
			bodyBytes, err := json.Marshal(body)
			if err != nil {
				return &ValidationError{
					Message: fmt.Sprintf("failed to marshal request body: %v", err),
					Value:   body,
				}
			}
			bodyReader = bytes.NewReader(bodyBytes)
			contentType = "application/json"
		}
	}

	// Create HTTP request
	req, err := http.NewRequestWithContext(ctx, method, reqURL, bodyReader)
	if err != nil {
		return &NetworkError{
			Operation: "create_request",
			Message:   "failed to create HTTP request",
			Err:       err,
		}
	}

	// Set headers
	req.Header.Set("User-Agent", c.config.UserAgent)
	if !skipAuth {
		if err := c.setAuthorization(ctx, req); err != nil {
			return err
		}
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Accept", "application/json")

	// Perform request with retry logic
	resp, err := c.doWithRetry(ctx, req, !skipAuth)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	// Check for HTTP errors
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return NewAPIError(resp, string(bodyBytes))
	}

	// Decode response if result is provided. An empty body (204 No Content,
	// a HEAD response, or a 200 with no content) leaves result untouched: the
	// decoder reports io.EOF only when there is no JSON value at all, while a
	// truncated document is io.ErrUnexpectedEOF and still fails.
	if result != nil {
		if err := json.NewDecoder(resp.Body).Decode(result); err != nil && !errors.Is(err, io.EOF) {
			return &ValidationError{
				Message: fmt.Sprintf("failed to decode response: %v", err),
			}
		}
	}

	return nil
}

// setAuthorization sets req's Authorization header from the configured
// Authorizer, or from the static AccessToken when there is no Authorizer. An
// Authorizer that returns "" (e.g. a native client's) leaves req with no
// Authorization header, removing any already set, rather than an empty one.
func (c *Client) setAuthorization(ctx context.Context, req *http.Request) error {
	if c.config.Authorizer == nil {
		req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.config.AccessToken))
		return nil
	}
	authHeader, err := c.config.Authorizer.GetAuthorizationHeader(ctx)
	if err != nil {
		return &NetworkError{
			Operation: "get_auth_header",
			Message:   "authorizer failed to provide authorization header",
			Err:       err,
		}
	}
	if authHeader == "" {
		req.Header.Del("Authorization")
		return nil
	}
	req.Header.Set("Authorization", authHeader)
	return nil
}

// doWithRetry performs an HTTP request with the client's HTTP client and retry
// policy. A retryable status that persists through the last attempt is returned
// as that response, so the caller reports it as an *APIError, as Python does.
// authed reports whether req carries the client's authorization.
func (c *Client) doWithRetry(ctx context.Context, req *http.Request, authed bool) (*http.Response, error) {
	return c.send(ctx, c.config.HTTPClient, req, c.config.RetryConfig.MaxRetries, authed)
}

// send performs req with httpClient, retrying up to maxRetries times on
// transport errors and on the configured retryable status codes, with
// exponential backoff. Each retry rewinds the request body with req.GetBody,
// since the previous attempt consumed it. As in Python's RequestsTransport, the
// final attempt's response is returned whatever its status; only a transport
// error on the final attempt becomes an "attempts exhausted" NetworkError.
//
// When authed is true and a response is 401 Unauthorized, send calls the
// Authorizer's HandleMissingAuthorization once per request, as Python's
// check_expired_authorization does. If it returns true (e.g. a
// RefreshTokenAuthorizer got a new access token), the Authorization header is
// set again and the request is retried. That retry counts against maxRetries,
// so it never happens on the last attempt or with maxRetries 0. A static
// AccessToken (no Authorizer) is never retried.
func (c *Client) send(ctx context.Context, httpClient *http.Client, req *http.Request, maxRetries int, authed bool) (*http.Response, error) {
	retryConfig := c.config.RetryConfig
	var lastErr error
	authRetried := false

	for attempt := 0; attempt <= maxRetries; attempt++ {
		// Check context before making request
		if err := ctx.Err(); err != nil {
			return nil, &NetworkError{
				Operation: "check_context",
				Message:   "context cancelled or expired",
				Err:       err,
			}
		}

		// Rewind the body consumed by the previous attempt.
		if attempt > 0 && req.GetBody != nil {
			body, err := req.GetBody()
			if err != nil {
				return nil, &NetworkError{
					Operation: "rewind_body",
					Message:   "failed to rewind request body for retry",
					Err:       err,
				}
			}
			req.Body = body
		}

		// Make the request
		resp, err := httpClient.Do(req)

		// If no error and status is not retryable, or this is the last
		// attempt, return the response.
		if err == nil {
			shouldRetry := false
			for _, code := range retryConfig.RetryableStatusCodes {
				if resp.StatusCode == code {
					shouldRetry = true
					break
				}
			}
			if !shouldRetry && attempt < maxRetries && !authRetried && authed &&
				resp.StatusCode == http.StatusUnauthorized && c.config.Authorizer != nil {
				authRetried = true
				if c.config.Authorizer.HandleMissingAuthorization(ctx) {
					if err := c.setAuthorization(ctx, req); err != nil {
						resp.Body.Close()
						return nil, err
					}
					shouldRetry = true
				}
			}
			if !shouldRetry || attempt == maxRetries {
				return resp, nil
			}
			// Close the body of a response that will be retried.
			resp.Body.Close()
		} else {
			lastErr = err
		}

		// Don't sleep after the last attempt
		if attempt < maxRetries {
			backoff := c.calculateBackoff(attempt, retryConfig)
			select {
			case <-time.After(backoff):
				// Continue to next attempt
			case <-ctx.Done():
				return nil, &NetworkError{
					Operation: "retry_backoff",
					Message:   "context cancelled during retry backoff",
					Err:       ctx.Err(),
				}
			}
		}
	}

	// All retries exhausted, the last with a transport error.
	return nil, &NetworkError{
		Operation: "http_request",
		Message:   fmt.Sprintf("all %d retry attempts exhausted", maxRetries),
		Err:       lastErr,
	}
}

// calculateBackoff calculates the backoff duration for a given attempt
func (c *Client) calculateBackoff(attempt int, config *RetryConfig) time.Duration {
	backoff := float64(config.InitialBackoff)
	for i := 0; i < attempt; i++ {
		backoff *= config.BackoffMultiplier
	}

	duration := time.Duration(backoff)
	if duration > config.MaxBackoff {
		duration = config.MaxBackoff
	}

	return duration
}

// buildURL builds a complete URL from the base URL, endpoint, and query parameters
func (c *Client) buildURL(endpoint string, query url.Values) string {
	baseURL := c.config.BaseURL
	if baseURL == "" {
		// This will be overridden by service-specific clients
		baseURL = "https://api.globus.org"
	}

	u, _ := url.Parse(baseURL)
	// Join the endpoint onto the base URL's path rather than overwriting it, so
	// a base URL carrying a version prefix (e.g. .../v2, .../v0.10) is preserved.
	// Endpoints are written as absolute-looking paths ("/oauth2/token"); trim the
	// leading slash so JoinPath appends instead of treating it as already-joined.
	u = u.JoinPath(strings.TrimPrefix(endpoint, "/"))
	if query != nil {
		u.RawQuery = query.Encode()
	}

	return u.String()
}

// GetConfig returns the client configuration (read-only)
func (c *Client) GetConfig() *Config {
	return c.config
}

// Close closes the client and releases resources
// This implements the v4.2.0 context manager pattern from Python SDK
// It's safe to call Close multiple times
func (c *Client) Close() error {
	// Only close the HTTP client if we created it internally
	// If the user provided their own HTTP client, they're responsible for closing it
	if c.httpClientCreated && c.config.HTTPClient != nil {
		c.config.HTTPClient.CloseIdleConnections()
	}
	return nil
}
