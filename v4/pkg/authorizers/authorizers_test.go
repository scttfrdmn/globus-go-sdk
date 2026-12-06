// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2025-2026 Scott Friedman and Project Contributors
package authorizers_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/scttfrdmn/globus-go-sdk/v4/pkg/authorizers"
	"github.com/scttfrdmn/globus-go-sdk/v4/pkg/core"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAccessTokenAuthorizer(t *testing.T) {
	ctx := context.Background()

	t.Run("returns bearer header", func(t *testing.T) {
		a := authorizers.NewAccessTokenAuthorizer("my-token")
		header, err := a.GetAuthorizationHeader(ctx)
		require.NoError(t, err)
		assert.Equal(t, "Bearer my-token", header)
	})

	t.Run("empty token returns error", func(t *testing.T) {
		a := authorizers.NewAccessTokenAuthorizer("")
		_, err := a.GetAuthorizationHeader(ctx)
		require.Error(t, err)
		var ve *core.ValidationError
		assert.ErrorAs(t, err, &ve)
	})

	t.Run("HandleMissingAuthorization always false", func(t *testing.T) {
		a := authorizers.NewAccessTokenAuthorizer("my-token")
		assert.False(t, a.HandleMissingAuthorization(ctx))
	})
}

func TestRefreshTokenAuthorizer(t *testing.T) {
	ctx := context.Background()

	t.Run("uses initial access token when not expired", func(t *testing.T) {
		a := authorizers.NewRefreshTokenAuthorizer("refresh-tok", "client-id", "",
			authorizers.WithInitialAccessToken("access-tok", time.Now().Add(time.Hour)),
		)
		header, err := a.GetAuthorizationHeader(ctx)
		require.NoError(t, err)
		assert.Equal(t, "Bearer access-tok", header)
	})

	t.Run("refreshes when token is expired", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "/v2/oauth2/token", r.URL.Path)
			require.NoError(t, r.ParseForm())
			assert.Equal(t, "refresh_token", r.FormValue("grant_type"))
			assert.Equal(t, "my-refresh-tok", r.FormValue("refresh_token"))
			assert.Equal(t, "my-client-id", r.FormValue("client_id"))

			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]interface{}{
				"access_token": "new-access-tok",
				"expires_in":   3600,
			})
		}))
		defer server.Close()

		var refreshed bool
		a := authorizers.NewRefreshTokenAuthorizer("my-refresh-tok", "my-client-id", "",
			authorizers.WithInitialAccessToken("old-tok", time.Now().Add(-time.Minute)), // already expired
			authorizers.WithAuthBaseURL(server.URL),
			authorizers.WithHTTPClient(server.Client()),
			authorizers.WithOnRefresh(func(_, _ string, _ time.Time) { refreshed = true }),
		)

		header, err := a.GetAuthorizationHeader(ctx)
		require.NoError(t, err)
		assert.Equal(t, "Bearer new-access-tok", header)
		assert.True(t, refreshed)
	})
}

// invalidGrantServer is a token endpoint that rejects every request with an
// OAuth2 invalid_grant error.
func invalidGrantServer(t *testing.T, body string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v2/oauth2/token", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)
	return server
}

// requireInvalidGrant asserts err is, or wraps, the token endpoint's
// invalid_grant response as a *core.APIError.
func requireInvalidGrant(t *testing.T, err error, body string) {
	t.Helper()
	var apiErr *core.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
	assert.Equal(t, "invalid_grant", apiErr.Code)
	assert.Equal(t, body, string(apiErr.RawBody))
	assert.Equal(t, "invalid_grant", apiErr.Details["error"])
	require.NotNil(t, apiErr.HTTPResponse)
	assert.Equal(t, "/v2/oauth2/token", apiErr.HTTPResponse.Request.URL.Path)
	assert.Equal(t, "application/json", apiErr.HTTPResponse.Header.Get("Content-Type"))
}

// TestRefreshTokenAuthorizerInvalidGrant verifies a rejected refresh returns
// the token endpoint's response as a *core.APIError, as Python raises
// AuthAPIError, both from the authorizer and through a core.Client, which
// wraps it in a get_auth_header *core.NetworkError (issue #100).
func TestRefreshTokenAuthorizerInvalidGrant(t *testing.T) {
	const body = `{"error": "invalid_grant"}`
	authServer := invalidGrantServer(t, body)
	newAuthorizer := func() *authorizers.RefreshTokenAuthorizer {
		return authorizers.NewRefreshTokenAuthorizer("revoked-refresh-tok", "client-id", "",
			authorizers.WithAuthBaseURL(authServer.URL),
			authorizers.WithHTTPClient(authServer.Client()),
		)
	}

	t.Run("GetAuthorizationHeader", func(t *testing.T) {
		_, err := newAuthorizer().GetAuthorizationHeader(context.Background())
		requireInvalidGrant(t, err, body)
	})

	t.Run("through core.Client", func(t *testing.T) {
		resourceServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Error("resource server called despite the failed refresh")
		}))
		defer resourceServer.Close()

		client, err := core.NewClient(&core.Config{
			Authorizer: newAuthorizer(),
			Scopes:     []string{"urn:globus:auth:scope:transfer.api.globus.org:all"},
			BaseURL:    resourceServer.URL,
		})
		require.NoError(t, err)

		err = client.DoRequest(context.Background(), http.MethodGet, "/task_list", nil, nil, nil)
		var netErr *core.NetworkError
		require.ErrorAs(t, err, &netErr)
		assert.Equal(t, "get_auth_header", netErr.Operation)
		requireInvalidGrant(t, err, body)
	})
}

func TestClientCredentialsAuthorizer(t *testing.T) {
	ctx := context.Background()

	t.Run("fetches token via client credentials", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "/v2/oauth2/token", r.URL.Path)
			require.NoError(t, r.ParseForm())
			assert.Equal(t, "client_credentials", r.FormValue("grant_type"))
			assert.Equal(t, "my-client-id", r.FormValue("client_id"))
			assert.Equal(t, "my-client-secret", r.FormValue("client_secret"))
			assert.Equal(t, "scope1 scope2", r.FormValue("scope"))

			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]interface{}{
				"access_token": "cc-access-tok",
				"expires_in":   3600,
			})
		}))
		defer server.Close()

		a := authorizers.NewClientCredentialsAuthorizer(
			"my-client-id", "my-client-secret",
			[]string{"scope1", "scope2"},
			authorizers.WithClientCredentialsAuthBaseURL(server.URL),
			authorizers.WithClientCredentialsHTTPClient(server.Client()),
		)

		header, err := a.GetAuthorizationHeader(ctx)
		require.NoError(t, err)
		assert.Equal(t, "Bearer cc-access-tok", header)
	})

	t.Run("HandleMissingAuthorization refetches token", func(t *testing.T) {
		callCount := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			callCount++
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]interface{}{
				"access_token": "cc-tok",
				"expires_in":   3600,
			})
		}))
		defer server.Close()

		a := authorizers.NewClientCredentialsAuthorizer(
			"id", "secret", nil,
			authorizers.WithClientCredentialsAuthBaseURL(server.URL),
			authorizers.WithClientCredentialsHTTPClient(server.Client()),
		)

		// First call fetches
		_, err := a.GetAuthorizationHeader(ctx)
		require.NoError(t, err)
		assert.Equal(t, 1, callCount)

		// HandleMissingAuthorization forces a re-fetch
		ok := a.HandleMissingAuthorization(ctx)
		assert.True(t, ok)
		assert.Equal(t, 2, callCount)
	})

	t.Run("token endpoint error is an APIError", func(t *testing.T) {
		const body = `{"error": "invalid_grant"}`
		server := invalidGrantServer(t, body)
		a := authorizers.NewClientCredentialsAuthorizer(
			"id", "secret", nil,
			authorizers.WithClientCredentialsAuthBaseURL(server.URL),
			authorizers.WithClientCredentialsHTTPClient(server.Client()),
		)
		_, err := a.GetAuthorizationHeader(ctx)
		requireInvalidGrant(t, err, body)
	})
}

func TestAuthorizerIntegrationWithCoreConfig(t *testing.T) {
	// Verify that core.Config accepts an Authorizer instead of AccessToken
	a := authorizers.NewAccessTokenAuthorizer("my-token")
	config := &core.Config{
		Authorizer: a,
		Scopes:     []string{"openid"},
	}
	err := config.Validate()
	assert.NoError(t, err)
}
