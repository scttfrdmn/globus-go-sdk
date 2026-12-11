// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2025-2026 Scott Friedman and Project Contributors
package core

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// refreshingAuthorizer is a test Authorizer whose HandleMissingAuthorization
// swaps a stale token for a fresh one, as a RefreshTokenAuthorizer does.
type refreshingAuthorizer struct {
	mu         sync.Mutex
	token      string
	canRefresh bool
	headerErr  error // returned by GetAuthorizationHeader after a refresh
	handled    int
	refreshed  bool
}

func (a *refreshingAuthorizer) GetAuthorizationHeader(_ context.Context) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.refreshed && a.headerErr != nil {
		return "", a.headerErr
	}
	return "Bearer " + a.token, nil
}

func (a *refreshingAuthorizer) HandleMissingAuthorization(_ context.Context) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.handled++
	if !a.canRefresh {
		return false
	}
	a.token = "fresh"
	a.refreshed = true
	return true
}

// authServer answers 401 unless the request carries "Bearer fresh" (or always,
// with alwaysUnauthorized), recording each request's Authorization and body.
type authServer struct {
	*httptest.Server
	mu                 sync.Mutex
	alwaysUnauthorized bool
	auths              []string
	bodies             []string
}

func newAuthServer(t *testing.T, alwaysUnauthorized bool) *authServer {
	t.Helper()
	s := &authServer{alwaysUnauthorized: alwaysUnauthorized}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		s.auths = append(s.auths, r.Header.Get("Authorization"))
		s.bodies = append(s.bodies, string(b))
		s.mu.Unlock()
		if s.alwaysUnauthorized || r.Header.Get("Authorization") != "Bearer fresh" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"code":"AuthenticationFailed"}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *authServer) requests() ([]string, []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.auths...), append([]string(nil), s.bodies...)
}

func newAuthRetryClient(t *testing.T, baseURL string, authz Authorizer, maxRetries int) *Client {
	t.Helper()
	client, err := NewClient(&Config{
		Authorizer:  authz,
		Scopes:      []string{"test-scope"},
		BaseURL:     baseURL,
		RetryConfig: fastRetry(maxRetries),
	})
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}
	return client
}

func wantStatus(t *testing.T, err error, status int) {
	t.Helper()
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %v (%T), want *APIError", err, err)
	}
	if apiErr.StatusCode != status {
		t.Errorf("StatusCode = %d, want %d", apiErr.StatusCode, status)
	}
}

// TestDoRequest401RefreshesAndRetries verifies a 401 makes the Authorizer
// refresh, and the request is resent once with the new header and its body.
func TestDoRequest401RefreshesAndRetries(t *testing.T) {
	server := newAuthServer(t, false)
	authz := &refreshingAuthorizer{token: "stale", canRefresh: true}
	client := newAuthRetryClient(t, server.URL, authz, 3)

	var result struct{ OK bool }
	err := client.DoRequest(context.Background(), http.MethodPost, "/thing", nil, map[string]string{"a": "b"}, &result)
	if err != nil {
		t.Fatalf("DoRequest() error = %v", err)
	}
	if !result.OK {
		t.Error("result not decoded from the retried response")
	}
	auths, bodies := server.requests()
	if want := []string{"Bearer stale", "Bearer fresh"}; strings.Join(auths, ",") != strings.Join(want, ",") {
		t.Errorf("Authorization headers = %q, want %q", auths, want)
	}
	if len(bodies) != 2 || bodies[1] != `{"a":"b"}` {
		t.Errorf("bodies = %q, want the JSON body resent", bodies)
	}
	if authz.handled != 1 {
		t.Errorf("HandleMissingAuthorization called %d times, want 1", authz.handled)
	}
}

// TestDoRequest401HandledOnce verifies a 401 that persists after a refresh is
// returned rather than refreshing again: the check runs once per request.
func TestDoRequest401HandledOnce(t *testing.T) {
	server := newAuthServer(t, true)
	authz := &refreshingAuthorizer{token: "stale", canRefresh: true}
	client := newAuthRetryClient(t, server.URL, authz, 3)

	err := client.DoRequest(context.Background(), http.MethodGet, "/thing", nil, nil, nil)
	wantStatus(t, err, http.StatusUnauthorized)
	if auths, _ := server.requests(); len(auths) != 2 {
		t.Errorf("requests = %d, want 2", len(auths))
	}
	if authz.handled != 1 {
		t.Errorf("HandleMissingAuthorization called %d times, want 1", authz.handled)
	}
}

// TestDoRequest401NoRetry covers the cases that must return the 401 from a
// single request: the Authorizer can't refresh, there are no retries left, the
// client uses a static access token, and the request is sent unauthenticated.
func TestDoRequest401NoRetry(t *testing.T) {
	tests := []struct {
		name        string
		authz       *refreshingAuthorizer // nil: static AccessToken
		maxRetries  int
		noAuth      bool
		wantHandled int
	}{
		{name: "authorizer cannot refresh", authz: &refreshingAuthorizer{token: "stale"}, maxRetries: 3, wantHandled: 1},
		{name: "no retries left", authz: &refreshingAuthorizer{token: "stale", canRefresh: true}, maxRetries: 0},
		{name: "static access token", maxRetries: 3},
		{name: "unauthenticated request", authz: &refreshingAuthorizer{token: "stale", canRefresh: true}, maxRetries: 3, noAuth: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newAuthServer(t, false)
			cfg := &Config{Scopes: []string{"test-scope"}, BaseURL: server.URL, RetryConfig: fastRetry(tt.maxRetries)}
			if tt.authz != nil {
				cfg.Authorizer = tt.authz
			} else {
				cfg.AccessToken = "stale"
			}
			client, err := NewClient(cfg)
			if err != nil {
				t.Fatalf("NewClient() error = %v", err)
			}

			if tt.noAuth {
				err = client.DoRequestNoAuth(context.Background(), http.MethodGet, "/info", nil, nil, nil)
			} else {
				err = client.DoRequest(context.Background(), http.MethodGet, "/thing", nil, nil, nil)
			}
			wantStatus(t, err, http.StatusUnauthorized)
			if auths, _ := server.requests(); len(auths) != 1 {
				t.Errorf("requests = %d, want 1", len(auths))
			}
			if tt.authz != nil && tt.authz.handled != tt.wantHandled {
				t.Errorf("HandleMissingAuthorization called %d times, want %d", tt.authz.handled, tt.wantHandled)
			}
		})
	}
}

// TestDoRequest401HeaderErrorAfterRefresh verifies an Authorizer that fails to
// produce a header after refreshing returns its error, not the 401.
func TestDoRequest401HeaderErrorAfterRefresh(t *testing.T) {
	server := newAuthServer(t, false)
	authz := &refreshingAuthorizer{token: "stale", canRefresh: true, headerErr: errors.New("boom")}
	client := newAuthRetryClient(t, server.URL, authz, 3)

	err := client.DoRequest(context.Background(), http.MethodGet, "/thing", nil, nil, nil)
	var netErr *NetworkError
	if !errors.As(err, &netErr) || netErr.Operation != "get_auth_header" {
		t.Fatalf("error = %v, want *NetworkError with Operation get_auth_header", err)
	}
	if auths, _ := server.requests(); len(auths) != 1 {
		t.Errorf("requests = %d, want 1", len(auths))
	}
}

// TestDoRawRequest401RefreshesAndRetries verifies DoRawRequest gets the same
// refresh-and-retry, resending its body, and that NoRetry turns it off.
func TestDoRawRequest401RefreshesAndRetries(t *testing.T) {
	t.Run("retried", func(t *testing.T) {
		server := newAuthServer(t, false)
		authz := &refreshingAuthorizer{token: "stale", canRefresh: true}
		client := newAuthRetryClient(t, server.URL, authz, 3)

		resp, err := client.DoRawRequest(context.Background(), &RawRequest{
			Method: http.MethodPut,
			Path:   "/thing",
			Body:   bytes.NewReader([]byte("payload")),
		})
		if err != nil {
			t.Fatalf("DoRawRequest() error = %v", err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Errorf("StatusCode = %d, want 200", resp.StatusCode)
		}
		auths, bodies := server.requests()
		if len(auths) != 2 || auths[1] != "Bearer fresh" || bodies[1] != "payload" {
			t.Errorf("requests = %q / %q, want a second with the fresh token and the body", auths, bodies)
		}
	})

	t.Run("NoRetry", func(t *testing.T) {
		server := newAuthServer(t, false)
		authz := &refreshingAuthorizer{token: "stale", canRefresh: true}
		client := newAuthRetryClient(t, server.URL, authz, 3)

		resp, err := client.DoRawRequest(context.Background(), &RawRequest{Path: "/thing", NoRetry: true})
		wantStatus(t, err, http.StatusUnauthorized)
		if resp == nil || resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("RawResponse = %+v, want the 401", resp)
		}
		if authz.handled != 0 {
			t.Errorf("HandleMissingAuthorization called %d times, want 0", authz.handled)
		}
	})
}
