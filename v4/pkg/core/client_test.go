// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2025-2026 Scott Friedman and Project Contributors
package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// TestClientClose tests the Close method
func TestClientClose(t *testing.T) {
	tests := []struct {
		name              string
		provideHTTPClient bool
		wantErr           bool
	}{
		{
			name:              "Close with internally created HTTP client",
			provideHTTPClient: false,
			wantErr:           false,
		},
		{
			name:              "Close with user-provided HTTP client",
			provideHTTPClient: true,
			wantErr:           false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := &Config{
				AccessToken: "test-token",
				Scopes:      []string{"test-scope"},
			}

			if tt.provideHTTPClient {
				config.HTTPClient = &http.Client{}
			}

			client, err := NewClient(config)
			if err != nil {
				t.Fatalf("NewClient() error = %v", err)
			}

			// Close should not error
			err = client.Close()
			if (err != nil) != tt.wantErr {
				t.Errorf("Close() error = %v, wantErr %v", err, tt.wantErr)
			}

			// Calling Close multiple times should be safe
			err = client.Close()
			if (err != nil) != tt.wantErr {
				t.Errorf("Close() second call error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// TestBuildURLPreservesBasePath verifies that buildURL joins the endpoint onto
// the base URL's path instead of overwriting it, so a version prefix carried by
// the base URL (e.g. /v2, /v0.10) survives.
func TestBuildURLPreservesBasePath(t *testing.T) {
	tests := []struct {
		name     string
		baseURL  string
		endpoint string
		want     string
	}{
		{
			name:     "auth base keeps /v2 prefix",
			baseURL:  "https://auth.globus.org/v2",
			endpoint: "/oauth2/token",
			want:     "https://auth.globus.org/v2/oauth2/token",
		},
		{
			name:     "transfer base keeps /v0.10 prefix",
			baseURL:  "https://transfer.api.globus.org/v0.10",
			endpoint: "/task_list",
			want:     "https://transfer.api.globus.org/v0.10/task_list",
		},
		{
			name:     "path-less base joins cleanly",
			baseURL:  "http://127.0.0.1:8080",
			endpoint: "/endpoint/abc",
			want:     "http://127.0.0.1:8080/endpoint/abc",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &Client{config: &Config{BaseURL: tt.baseURL}}
			got := c.buildURL(tt.endpoint, nil)
			if got != tt.want {
				t.Errorf("buildURL(%q) = %q, want %q", tt.endpoint, got, tt.want)
			}
		})
	}
}

// TestDoRequestFormEncoding verifies that a url.Values body is sent as
// application/x-www-form-urlencoded with a flat form body (not JSON), while a
// struct body is still sent as JSON.
func TestDoRequestFormEncoding(t *testing.T) {
	var gotContentType, gotBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotContentType = r.Header.Get("Content-Type")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client, err := NewClient(&Config{
		AccessToken: "test-token",
		Scopes:      []string{"test-scope"},
		BaseURL:     server.URL,
		RetryConfig: &RetryConfig{MaxRetries: 0},
	})
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}

	t.Run("url.Values sends form encoding", func(t *testing.T) {
		form := url.Values{}
		form.Set("grant_type", "authorization_code")
		form.Set("code", "abc")
		if err := client.DoRequest(context.Background(), http.MethodPost, "/oauth2/token", nil, form, nil); err != nil {
			t.Fatalf("DoRequest() error = %v", err)
		}
		if gotContentType != "application/x-www-form-urlencoded" {
			t.Errorf("Content-Type = %q, want application/x-www-form-urlencoded", gotContentType)
		}
		if gotBody != "code=abc&grant_type=authorization_code" {
			t.Errorf("body = %q, want form-encoded flat body", gotBody)
		}
	})

	t.Run("struct sends JSON encoding", func(t *testing.T) {
		if err := client.DoRequest(context.Background(), http.MethodPost, "/thing", nil, map[string]string{"a": "b"}, nil); err != nil {
			t.Fatalf("DoRequest() error = %v", err)
		}
		if gotContentType != "application/json" {
			t.Errorf("Content-Type = %q, want application/json", gotContentType)
		}
		if gotBody != `{"a":"b"}` {
			t.Errorf("body = %q, want JSON body", gotBody)
		}
	})
}

// TestDoRequestNoAuth verifies that DoRequestNoAuth omits the Authorization
// header while DoRequest sets it.
func TestDoRequestNoAuth(t *testing.T) {
	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client, err := NewClient(&Config{
		AccessToken: "test-token",
		Scopes:      []string{"test-scope"},
		BaseURL:     server.URL,
		RetryConfig: &RetryConfig{MaxRetries: 0},
	})
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}

	if err := client.DoRequestNoAuth(context.Background(), http.MethodGet, "/info", nil, nil, nil); err != nil {
		t.Fatalf("DoRequestNoAuth() error = %v", err)
	}
	if gotAuth != "" {
		t.Errorf("Authorization header = %q, want empty", gotAuth)
	}

	if err := client.DoRequest(context.Background(), http.MethodGet, "/info", nil, nil, nil); err != nil {
		t.Fatalf("DoRequest() error = %v", err)
	}
	if gotAuth != "Bearer test-token" {
		t.Errorf("Authorization header = %q, want Bearer test-token", gotAuth)
	}
}

// TestEmptyAuthorizerHeaderOmitted verifies that an authorizer returning ""
// (a native client's, like upstream NullAuthorizer) sends no Authorization
// header rather than an empty one.
func TestEmptyAuthorizerHeaderOmitted(t *testing.T) {
	present := true
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, present = r.Header["Authorization"]
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client, err := NewClient(&Config{
		Authorizer:  &mockClientAuthorizer{},
		BaseURL:     server.URL,
		RetryConfig: &RetryConfig{MaxRetries: 0},
	})
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}
	if err := client.DoRequest(context.Background(), http.MethodGet, "/x", nil, nil, nil); err != nil {
		t.Fatalf("DoRequest() error = %v", err)
	}
	if present {
		t.Error("Authorization header sent, want none for an empty authorizer header")
	}
}

// TestDoRequestEmptyBody verifies an empty 2xx body leaves result untouched
// and returns nil, while a truncated JSON body still fails to decode.
func TestDoRequestEmptyBody(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    string
		wantErr bool
	}{
		{name: "204 No Content", status: http.StatusNoContent},
		{name: "200 empty body", status: http.StatusOK},
		{name: "200 whitespace body", status: http.StatusOK, body: " \n"},
		{name: "200 truncated JSON", status: http.StatusOK, body: `{"a":`, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			}))
			defer server.Close()

			client, err := NewClient(&Config{
				AccessToken: "test-token",
				Scopes:      []string{"test-scope"},
				BaseURL:     server.URL,
				RetryConfig: &RetryConfig{MaxRetries: 0},
			})
			if err != nil {
				t.Fatalf("NewClient() error = %v", err)
			}

			result := map[string]string{"kept": "yes"}
			err = client.DoRequest(context.Background(), http.MethodDelete, "/thing", nil, nil, &result)
			if tt.wantErr {
				var valErr *ValidationError
				if !errors.As(err, &valErr) {
					t.Fatalf("DoRequest() error = %v, want *ValidationError", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("DoRequest() error = %v, want nil", err)
			}
			if len(result) != 1 || result["kept"] != "yes" {
				t.Errorf("result = %v, want it untouched", result)
			}
		})
	}
}

// roundTripFunc adapts a function to http.RoundTripper.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestDoRequestRetryRewindsBody verifies a retry resends the full request body
// through a custom transport, which (unlike http.Transport) does not rewind it.
func TestDoRequestRetryRewindsBody(t *testing.T) {
	var bodies []string
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		_ = r.Body.Close()
		bodies = append(bodies, string(b))
		status := http.StatusOK
		if len(bodies) == 1 {
			status = http.StatusServiceUnavailable
		}
		return &http.Response{
			StatusCode: status,
			Header:     http.Header{},
			Body:       io.NopCloser(strings.NewReader("")),
			Request:    r,
		}, nil
	})

	client, err := NewClient(&Config{
		AccessToken: "test-token",
		Scopes:      []string{"test-scope"},
		BaseURL:     "https://example.invalid",
		HTTPClient:  &http.Client{Transport: transport},
		RetryConfig: fastRetry(1),
	})
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}

	if err := client.DoRequest(context.Background(), http.MethodPost, "/thing", nil, map[string]string{"a": "b"}, nil); err != nil {
		t.Fatalf("DoRequest() error = %v", err)
	}
	if len(bodies) != 2 || bodies[0] != `{"a":"b"}` || bodies[1] != `{"a":"b"}` {
		t.Errorf("bodies = %q, want the JSON body on both attempts", bodies)
	}
}

// TestAPIErrorKeepsRawBody verifies an error response whose document has a
// "message" keeps its body byte for byte in RawBody, so the server's key order
// and formatting survive, through both DoRequest and DoRawRequest (issue #100).
func TestAPIErrorKeepsRawBody(t *testing.T) {
	// Keys deliberately out of alphabetical order, with the server's spacing.
	const body = `{"resource": "/endpoint/abc", "message": "No such endpoint", "code": "ClientError.NotFound", "request_id": "r1"}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Globus-Request-ID", "r1")
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, body)
	}))
	defer server.Close()

	client := newRawTestClient(t, server.URL, fastRetry(0))
	check := func(t *testing.T, err error) {
		t.Helper()
		var apiErr *APIError
		if !errors.As(err, &apiErr) {
			t.Fatalf("error = %v, want *APIError", err)
		}
		if string(apiErr.RawBody) != body {
			t.Errorf("RawBody = %q, want the body as sent", apiErr.RawBody)
		}
		if apiErr.Message != "No such endpoint" || apiErr.Code != "ClientError.NotFound" {
			t.Errorf("Message, Code = %q, %q, want the parsed fields", apiErr.Message, apiErr.Code)
		}
		if apiErr.Details["resource"] != "/endpoint/abc" {
			t.Errorf("Details = %v, want the parsed document", apiErr.Details)
		}
	}

	t.Run("DoRequest", func(t *testing.T) {
		var result map[string]interface{}
		check(t, client.DoRequest(context.Background(), http.MethodGet, "/endpoint/abc", nil, nil, &result))
	})
	t.Run("DoRawRequest", func(t *testing.T) {
		_, err := client.DoRawRequest(context.Background(), &RawRequest{Path: "/endpoint/abc"})
		check(t, err)
	})
}

// TestDoRequestExhaustedRetriesReturnAPIError verifies a retryable status that
// persists through every attempt comes back as the *APIError of the last
// response, with its status, code and request ID, as Python raises the API
// error from the last response (issue #100).
func TestDoRequestExhaustedRetriesReturnAPIError(t *testing.T) {
	statuses := []int{http.StatusServiceUnavailable, http.StatusBadGateway, http.StatusInternalServerError}
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		status := statuses[attempts%len(statuses)]
		attempts++
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Globus-Request-ID", fmt.Sprintf("req-%d", attempts))
		w.WriteHeader(status)
		fmt.Fprintf(w, `{"code": "ServerError.%d", "message": "attempt %d"}`, status, attempts)
	}))
	defer server.Close()

	retry := fastRetry(2)
	retry.RetryableStatusCodes = statuses
	client := newRawTestClient(t, server.URL, retry)

	err := client.DoRequest(context.Background(), http.MethodGet, "/thing", nil, nil, nil)
	if attempts != 3 {
		t.Errorf("attempts = %d, want 3 (1 + 2 retries)", attempts)
	}
	var netErr *NetworkError
	if errors.As(err, &netErr) {
		t.Fatalf("error = %v, want an *APIError, not a *NetworkError", err)
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %v, want *APIError", err)
	}
	if apiErr.StatusCode != http.StatusInternalServerError {
		t.Errorf("StatusCode = %d, want 500 from the last attempt", apiErr.StatusCode)
	}
	if apiErr.RequestID != "req-3" {
		t.Errorf("RequestID = %q, want req-3", apiErr.RequestID)
	}
	if apiErr.Code != "ServerError.500" || apiErr.Message != "attempt 3" {
		t.Errorf("Code, Message = %q, %q, want the last response's", apiErr.Code, apiErr.Message)
	}
	if want := `{"code": "ServerError.500", "message": "attempt 3"}`; string(apiErr.RawBody) != want {
		t.Errorf("RawBody = %q, want %q", apiErr.RawBody, want)
	}
}

// TestDoRequestTransportFailureIsNetworkError verifies a transport error that
// persists through every attempt is still an "attempts exhausted"
// *NetworkError wrapping that error.
func TestDoRequestTransportFailureIsNetworkError(t *testing.T) {
	dialErr := errors.New("connection refused")
	attempts := 0
	transport := roundTripFunc(func(*http.Request) (*http.Response, error) {
		attempts++
		return nil, dialErr
	})
	client, err := NewClient(&Config{
		AccessToken: "test-token",
		Scopes:      []string{"test-scope"},
		BaseURL:     "https://example.invalid",
		HTTPClient:  &http.Client{Transport: transport},
		RetryConfig: fastRetry(1),
	})
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}

	err = client.DoRequest(context.Background(), http.MethodGet, "/thing", nil, nil, nil)
	var netErr *NetworkError
	if !errors.As(err, &netErr) || netErr.Operation != "http_request" {
		t.Fatalf("error = %v, want an http_request *NetworkError", err)
	}
	if !errors.Is(err, dialErr) {
		t.Errorf("error = %v, want it to wrap the transport error", err)
	}
	if attempts != 2 {
		t.Errorf("attempts = %d, want 2", attempts)
	}
}

// TestClientCloseNilConfig tests Close with nil config edge case
func TestClientCloseNilConfig(t *testing.T) {
	// This test ensures Close handles edge cases gracefully
	client := &Client{
		config:            &Config{},
		httpClientCreated: true,
	}

	err := client.Close()
	if err != nil {
		t.Errorf("Close() with nil HTTPClient error = %v, want nil", err)
	}
}
