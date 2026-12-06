// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2025-2026 Scott Friedman and Project Contributors
package core

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// fastRetry is a RetryConfig that retries 503s with negligible backoff.
func fastRetry(maxRetries int) *RetryConfig {
	return &RetryConfig{
		MaxRetries:           maxRetries,
		InitialBackoff:       time.Millisecond,
		MaxBackoff:           time.Millisecond,
		BackoffMultiplier:    1,
		RetryableStatusCodes: []int{http.StatusServiceUnavailable},
	}
}

// newRawTestClient returns a client with a static token pointed at baseURL.
func newRawTestClient(t *testing.T, baseURL string, retry *RetryConfig) *Client {
	t.Helper()
	client, err := NewClient(&Config{
		AccessToken: "test-token",
		Scopes:      []string{"test-scope"},
		BaseURL:     baseURL,
		RetryConfig: retry,
	})
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}
	return client
}

// TestDoRawRequestSendsRawRequest verifies the method, joined path, query,
// headers and an unencoded body reach the server, and that status, headers and
// body come back as sent.
func TestDoRawRequestSendsRawRequest(t *testing.T) {
	var got *http.Request
	var gotBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.Header().Set("X-Reply", "yes")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, "not json at all")
	}))
	defer server.Close()

	client := newRawTestClient(t, server.URL+"/v2", fastRetry(0))
	resp, err := client.DoRawRequest(context.Background(), &RawRequest{
		Method:      http.MethodPut,
		Path:        "/things/1",
		Query:       url.Values{"a": {"1"}, "b": {"2"}},
		Headers:     http.Header{"X-Custom": {"one", "two"}},
		Body:        strings.NewReader("{raw: body"),
		ContentType: "text/plain",
	})
	if err != nil {
		t.Fatalf("DoRawRequest() error = %v", err)
	}

	if got.Method != http.MethodPut {
		t.Errorf("method = %q, want PUT", got.Method)
	}
	if got.URL.Path != "/v2/things/1" {
		t.Errorf("path = %q, want /v2/things/1", got.URL.Path)
	}
	if got.URL.RawQuery != "a=1&b=2" {
		t.Errorf("query = %q, want a=1&b=2", got.URL.RawQuery)
	}
	if vs := got.Header.Values("X-Custom"); len(vs) != 2 || vs[0] != "one" || vs[1] != "two" {
		t.Errorf("X-Custom = %q, want [one two]", vs)
	}
	if ct := got.Header.Get("Content-Type"); ct != "text/plain" {
		t.Errorf("Content-Type = %q, want text/plain", ct)
	}
	if ua := got.Header.Get("User-Agent"); ua != UserAgent() {
		t.Errorf("User-Agent = %q, want %q", ua, UserAgent())
	}
	if auth := got.Header.Get("Authorization"); auth != "Bearer test-token" {
		t.Errorf("Authorization = %q, want Bearer test-token", auth)
	}
	if gotBody != "{raw: body" {
		t.Errorf("request body = %q, want it sent verbatim", gotBody)
	}

	if resp.StatusCode != http.StatusCreated {
		t.Errorf("StatusCode = %d, want 201", resp.StatusCode)
	}
	if resp.Header.Get("X-Reply") != "yes" {
		t.Errorf("X-Reply = %q, want yes", resp.Header.Get("X-Reply"))
	}
	if string(resp.Body) != "not json at all" {
		t.Errorf("Body = %q, want the raw response body", resp.Body)
	}
}

// TestDoRawRequestHeaderPrecedence verifies caller headers replace or remove
// the defaults and ContentType, but not the client's Authorization.
func TestDoRawRequestHeaderPrecedence(t *testing.T) {
	var got http.Header
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	client := newRawTestClient(t, server.URL, fastRetry(0))
	_, err := client.DoRawRequest(context.Background(), &RawRequest{
		Method:      http.MethodPost,
		Path:        "/x",
		Body:        strings.NewReader("a=b"),
		ContentType: "application/json",
		Headers: http.Header{
			"user-agent":    {"custom-agent"},
			"Content-Type":  {"application/x-www-form-urlencoded"},
			"Accept":        {},
			"Authorization": {"Basic c3B5OnNweQ=="},
		},
	})
	if err != nil {
		t.Fatalf("DoRawRequest() error = %v", err)
	}

	if ua := got.Get("User-Agent"); ua != "custom-agent" {
		t.Errorf("User-Agent = %q, want custom-agent", ua)
	}
	if ct := got.Get("Content-Type"); ct != "application/x-www-form-urlencoded" {
		t.Errorf("Content-Type = %q, want the Headers value", ct)
	}
	if accept, ok := got["Accept"]; ok {
		t.Errorf("Accept = %q, want it removed", accept)
	}
	if auth := got.Get("Authorization"); auth != "Bearer test-token" {
		t.Errorf("Authorization = %q, want the client's Bearer test-token", auth)
	}
}

// TestDoRawRequestUsesAuthorizer verifies the Authorizer supplies the header,
// and that an Authorizer failure stops the request.
func TestDoRawRequestUsesAuthorizer(t *testing.T) {
	var gotAuth string
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	auth := &mockAuthorizer{header: "Bearer from-authorizer"}
	client, err := NewClient(&Config{
		Authorizer:  auth,
		Scopes:      []string{"test-scope"},
		BaseURL:     server.URL,
		RetryConfig: fastRetry(0),
	})
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}

	if _, err := client.DoRawRequest(context.Background(), &RawRequest{Path: "/x"}); err != nil {
		t.Fatalf("DoRawRequest() error = %v", err)
	}
	if gotAuth != "Bearer from-authorizer" {
		t.Errorf("Authorization = %q, want Bearer from-authorizer", gotAuth)
	}

	auth.err = errors.New("refresh failed")
	resp, err := client.DoRawRequest(context.Background(), &RawRequest{Path: "/x"})
	var netErr *NetworkError
	if !errors.As(err, &netErr) || netErr.Operation != "get_auth_header" {
		t.Fatalf("error = %v, want a get_auth_header *NetworkError", err)
	}
	if resp != nil {
		t.Errorf("response = %+v, want nil", resp)
	}
	if calls != 1 {
		t.Errorf("server calls = %d, want 1 (no request after authorizer failure)", calls)
	}
}

// TestDoRawRequestEmptyAuthorizerHeader verifies that an authorizer returning
// "" sends no Authorization header, even when the caller supplied one, as
// with DoRequest and upstream's NullAuthorizer.
func TestDoRawRequestEmptyAuthorizerHeader(t *testing.T) {
	present := true
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, present = r.Header["Authorization"]
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client, err := NewClient(&Config{
		Authorizer:  &mockClientAuthorizer{},
		BaseURL:     server.URL,
		RetryConfig: fastRetry(0),
	})
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}

	if _, err := client.DoRawRequest(context.Background(), &RawRequest{
		Path:    "/x",
		Headers: http.Header{"Authorization": {"Bearer caller-supplied"}},
	}); err != nil {
		t.Fatalf("DoRawRequest() error = %v", err)
	}
	if present {
		t.Error("Authorization header sent, want none for an empty authorizer header")
	}
}

// TestDoRawRequestErrorStatus verifies a 4xx returns an *APIError alongside
// the raw response, and that AllowErrors returns it with a nil error.
func TestDoRawRequestErrorStatus(t *testing.T) {
	const errBody = `{"code":"NotFound","message":"no such thing"}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Globus-Request-ID", "req-123")
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, errBody)
	}))
	defer server.Close()

	client := newRawTestClient(t, server.URL, fastRetry(0))

	t.Run("APIError with response", func(t *testing.T) {
		resp, err := client.DoRawRequest(context.Background(), &RawRequest{Path: "/missing"})
		var apiErr *APIError
		if !errors.As(err, &apiErr) {
			t.Fatalf("error = %v, want *APIError", err)
		}
		if apiErr.StatusCode != http.StatusNotFound || apiErr.Code != "NotFound" || apiErr.RequestID != "req-123" {
			t.Errorf("APIError = %+v, want 404 NotFound req-123", apiErr)
		}
		if resp == nil {
			t.Fatal("response = nil, want the raw response alongside the error")
		}
		if resp.StatusCode != http.StatusNotFound || string(resp.Body) != errBody {
			t.Errorf("response = %d %q, want 404 %q", resp.StatusCode, resp.Body, errBody)
		}
	})

	t.Run("AllowErrors", func(t *testing.T) {
		resp, err := client.DoRawRequest(context.Background(), &RawRequest{Path: "/missing", AllowErrors: true})
		if err != nil {
			t.Fatalf("DoRawRequest() error = %v, want nil with AllowErrors", err)
		}
		if resp.StatusCode != http.StatusNotFound || string(resp.Body) != errBody {
			t.Errorf("response = %d %q, want 404 %q", resp.StatusCode, resp.Body, errBody)
		}
	})
}

// onceReader is an io.Reader that http.NewRequest cannot rewind.
type onceReader struct{ r io.Reader }

func (o *onceReader) Read(p []byte) (int, error) { return o.r.Read(p) }

// TestDoRawRequestRetry covers retrying with a streamed body, NoRetry, and the
// final retryable response being returned rather than discarded.
func TestDoRawRequestRetry(t *testing.T) {
	var mu sync.Mutex
	var bodies []string
	failFirst := 0 // number of leading 503s; -1 means always 503
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, string(b))
		n, fail := len(bodies), failFirst
		mu.Unlock()
		if fail < 0 || n <= fail {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(w, "busy")
			return
		}
		_, _ = io.WriteString(w, "done")
	}))
	defer server.Close()

	reset := func(fail int) {
		mu.Lock()
		defer mu.Unlock()
		bodies = nil
		failFirst = fail
	}
	received := func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), bodies...)
	}

	client := newRawTestClient(t, server.URL, fastRetry(2))

	t.Run("retry resends a streamed body", func(t *testing.T) {
		reset(1)
		resp, err := client.DoRawRequest(context.Background(), &RawRequest{
			Method: http.MethodPost,
			Path:   "/x",
			Body:   &onceReader{r: strings.NewReader("payload")},
		})
		if err != nil {
			t.Fatalf("DoRawRequest() error = %v", err)
		}
		if string(resp.Body) != "done" {
			t.Errorf("Body = %q, want done", resp.Body)
		}
		if got := received(); len(got) != 2 || got[0] != "payload" || got[1] != "payload" {
			t.Errorf("server bodies = %q, want the payload on both attempts", got)
		}
	})

	t.Run("exhausted retries return the last response", func(t *testing.T) {
		reset(-1)
		resp, err := client.DoRawRequest(context.Background(), &RawRequest{Path: "/x"})
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("error = %v, want a 503 *APIError", err)
		}
		if resp == nil || string(resp.Body) != "busy" {
			t.Errorf("response = %+v, want the final 503 body", resp)
		}
		if got := received(); len(got) != 3 {
			t.Errorf("attempts = %d, want 3", len(got))
		}
	})

	t.Run("NoRetry sends once", func(t *testing.T) {
		reset(-1)
		resp, err := client.DoRawRequest(context.Background(), &RawRequest{
			Path:        "/x",
			NoRetry:     true,
			AllowErrors: true,
			Body:        &onceReader{r: strings.NewReader("streamed")},
		})
		if err != nil {
			t.Fatalf("DoRawRequest() error = %v", err)
		}
		if resp.StatusCode != http.StatusServiceUnavailable {
			t.Errorf("StatusCode = %d, want 503", resp.StatusCode)
		}
		if got := received(); len(got) != 1 || got[0] != "streamed" {
			t.Errorf("server bodies = %q, want one attempt with the body", got)
		}
	})
}

// closeTracker is a non-in-memory io.ReadCloser that records Close.
type closeTracker struct {
	io.Reader
	closed bool
}

func (c *closeTracker) Close() error {
	c.closed = true
	return nil
}

// TestDoRawRequestStreamedBody verifies a streamed body is buffered so it is
// sent with a Content-Length (not chunked), and that it is closed.
func TestDoRawRequestStreamedBody(t *testing.T) {
	var gotLength int64
	var gotEncoding []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotLength = r.ContentLength
		gotEncoding = r.TransferEncoding
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := newRawTestClient(t, server.URL, fastRetry(0))
	body := &closeTracker{Reader: strings.NewReader("12345678")}
	if _, err := client.DoRawRequest(context.Background(), &RawRequest{
		Method:  http.MethodPost,
		Path:    "/x",
		Body:    body,
		NoRetry: true,
	}); err != nil {
		t.Fatalf("DoRawRequest() error = %v", err)
	}
	if gotLength != 8 || len(gotEncoding) != 0 {
		t.Errorf("ContentLength = %d, TransferEncoding = %q, want 8 and none", gotLength, gotEncoding)
	}
	if !body.closed {
		t.Error("request body was not closed")
	}
}

// TestDoRawRequestRedirects verifies redirects are followed by default and
// returned as-is with NoRedirects.
func TestDoRawRequestRedirects(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/old" {
			http.Redirect(w, r, "/new", http.StatusFound)
			return
		}
		_, _ = io.WriteString(w, "moved")
	}))
	defer server.Close()

	client := newRawTestClient(t, server.URL, fastRetry(0))

	resp, err := client.DoRawRequest(context.Background(), &RawRequest{Path: "/old"})
	if err != nil {
		t.Fatalf("DoRawRequest() error = %v", err)
	}
	if resp.StatusCode != http.StatusOK || string(resp.Body) != "moved" {
		t.Errorf("followed response = %d %q, want 200 moved", resp.StatusCode, resp.Body)
	}

	resp, err = client.DoRawRequest(context.Background(), &RawRequest{Path: "/old", NoRedirects: true})
	if err != nil {
		t.Fatalf("DoRawRequest(NoRedirects) error = %v, want nil for a 3xx", err)
	}
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/new" {
		t.Errorf("unfollowed response = %d Location %q, want 302 /new", resp.StatusCode, resp.Header.Get("Location"))
	}

	// The client's own HTTP client must still follow redirects.
	resp, err = client.DoRawRequest(context.Background(), &RawRequest{Path: "/old"})
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Errorf("after NoRedirects, response = %+v, err = %v, want 200", resp, err)
	}
}

// TestDoRawRequestEmptyResponse verifies 204 and HEAD responses come back with
// an empty body and no error.
func TestDoRawRequestEmptyResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.Header().Set("Content-Length", "42")
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	client := newRawTestClient(t, server.URL, fastRetry(0))
	for _, method := range []string{http.MethodDelete, http.MethodHead} {
		resp, err := client.DoRawRequest(context.Background(), &RawRequest{Method: method, Path: "/x"})
		if err != nil {
			t.Fatalf("%s: DoRawRequest() error = %v", method, err)
		}
		if len(resp.Body) != 0 {
			t.Errorf("%s: Body = %q, want empty", method, resp.Body)
		}
	}
}

// TestDoRawRequestNil verifies a nil request is rejected.
func TestDoRawRequestNil(t *testing.T) {
	client := newRawTestClient(t, "http://127.0.0.1:1", fastRetry(0))
	var valErr *ValidationError
	if _, err := client.DoRawRequest(context.Background(), nil); !errors.As(err, &valErr) {
		t.Errorf("error = %v, want *ValidationError", err)
	}
}
