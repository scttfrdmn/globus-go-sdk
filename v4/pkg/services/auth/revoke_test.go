// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2025-2026 Scott Friedman and Project Contributors
package auth_test

import (
	"context"
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/scttfrdmn/globus-go-sdk/v4/pkg/authorizers"
	"github.com/scttfrdmn/globus-go-sdk/v4/pkg/core"
	"github.com/scttfrdmn/globus-go-sdk/v4/pkg/services/auth"
	"github.com/scttfrdmn/globus-go-sdk/v4/pkg/testhelpers"
)

// Wire fixtures from upstream globus-sdk-python 4.10.0
// src/globus_sdk/testing/data/auth/{oauth2_revoke_token,oauth2_token_introspect}.py,
// with fixed UUIDs in place of uuid1(). Issue #87.

const revokeFixture = `{"active": false}`

const introspectFixture = `{
  "active": true,
  "token_type": "Bearer",
  "scope": "urn:globus:auth:scope:auth.globus.org:view_identity_set profile email openid",
  "client_id": "c1b0f1a2-4f1e-11ef-9c3a-0242ac120002",
  "username": "kingfish@globus.org",
  "name": "Christone Ingram",
  "email": "kingfish@globus.org",
  "exp": 1715289767,
  "iat": 1715116967,
  "nbf": 1715116967,
  "sub": "d2c1e2b3-4f1e-11ef-9c3a-0242ac120002",
  "aud": ["auth.globus.org", "c1b0f1a2-4f1e-11ef-9c3a-0242ac120002"],
  "iss": "https://auth.globus.org"
}`

// clientOnlyConfig is a test config with no credential and no scopes; the
// constructors under test supply the authorizer.
func clientOnlyConfig(serverURL string) *core.Config {
	return &core.Config{
		BaseURL:     serverURL + "/v2",
		RetryConfig: &core.RetryConfig{MaxRetries: 0},
	}
}

// TestRevokeToken_NativeApp checks the RFC 7009 public-client form: no
// Authorization header, client_id in the body (upstream
// NativeAppAuthClient.oauth2_revoke_token).
func TestRevokeToken_NativeApp(t *testing.T) {
	server := testhelpers.NewMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/v2/oauth2/token/revoke", r.URL.Path)
		_, hasAuth := r.Header["Authorization"]
		assert.False(t, hasAuth, "native client must send no Authorization header, got %q", r.Header.Get("Authorization"))
		assert.Equal(t, "application/x-www-form-urlencoded", r.Header.Get("Content-Type"))
		require.NoError(t, r.ParseForm())
		assert.Equal(t, "native-client-id", r.PostForm.Get("client_id"))
		assert.Equal(t, "refresh-token", r.PostForm.Get("token"))
		assert.Len(t, r.PostForm, 2, "form = %v", r.PostForm)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, revokeFixture)
	})

	client, err := auth.NewNativeAppClient(context.Background(), "native-client-id", clientOnlyConfig(server.URL))
	require.NoError(t, err)
	defer client.Close()

	require.NoError(t, client.RevokeToken(context.Background(), "refresh-token"))
}

// TestRevokeToken_ConfidentialApp checks the confidential-client form: HTTP
// Basic auth and no client_id, from a Basic-auth config with no Scopes (the
// config that used to fail validation).
func TestRevokeToken_ConfidentialApp(t *testing.T) {
	server := testhelpers.NewMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v2/oauth2/token/revoke", r.URL.Path)
		id, secret, ok := r.BasicAuth()
		assert.True(t, ok, "want Basic auth, got %q", r.Header.Get("Authorization"))
		assert.Equal(t, "conf-client-id", id)
		assert.Equal(t, "conf-secret", secret)
		require.NoError(t, r.ParseForm())
		assert.Equal(t, "access-token", r.PostForm.Get("token"))
		assert.Empty(t, r.PostForm.Get("client_id"), "confidential client authenticates with Basic auth, not client_id")
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, revokeFixture)
	})

	cfg := clientOnlyConfig(server.URL)
	cfg.Authorizer = authorizers.NewBasicAuthAuthorizer("conf-client-id", "conf-secret")
	client, err := auth.NewClient(context.Background(), cfg)
	require.NoError(t, err, "Basic-auth config without Scopes must be valid")
	defer client.Close()

	require.NoError(t, client.RevokeToken(context.Background(), "access-token"))
}

// TestRevokeToken_NativeAppError checks that a revocation rejected by Auth is
// returned as an APIError.
func TestRevokeToken_NativeAppError(t *testing.T) {
	server := testhelpers.NewMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		testhelpers.RespondJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
	})
	client, err := auth.NewNativeAppClient(context.Background(), "native-client-id", clientOnlyConfig(server.URL))
	require.NoError(t, err)
	defer client.Close()

	err = client.RevokeToken(context.Background(), "tok")
	var apiErr *core.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusUnauthorized, apiErr.StatusCode)
}

// TestIntrospectToken_BasicAuthNoScopes checks that the introspection client
// globus-go-cli builds (Basic auth, no Scopes) is valid and decodes upstream's
// introspect fixture.
func TestIntrospectToken_BasicAuthNoScopes(t *testing.T) {
	server := testhelpers.NewMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v2/oauth2/token/introspect", r.URL.Path)
		id, secret, ok := r.BasicAuth()
		assert.True(t, ok)
		assert.Equal(t, "conf-client-id", id)
		assert.Equal(t, "conf-secret", secret)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, introspectFixture)
	})

	cfg := clientOnlyConfig(server.URL)
	cfg.Authorizer = authorizers.NewBasicAuthAuthorizer("conf-client-id", "conf-secret")
	client, err := auth.NewClient(context.Background(), cfg)
	require.NoError(t, err)
	defer client.Close()

	res, err := client.IntrospectToken(context.Background(), "tok", nil)
	require.NoError(t, err)
	assert.True(t, res.Active)
	assert.Equal(t, "kingfish@globus.org", res.Username)
	assert.Equal(t, []string{"auth.globus.org", "c1b0f1a2-4f1e-11ef-9c3a-0242ac120002"}, res.Aud)
}

// TestNativeAppClient_RefreshTokenSendsNoAuthorization checks that the other
// client-ID grants work from a native client too: client_id in the body and no
// Authorization header.
func TestNativeAppClient_RefreshTokenSendsNoAuthorization(t *testing.T) {
	server := testhelpers.NewMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v2/oauth2/token", r.URL.Path)
		_, hasAuth := r.Header["Authorization"]
		assert.False(t, hasAuth)
		require.NoError(t, r.ParseForm())
		assert.Equal(t, "native-client-id", r.PostForm.Get("client_id"))
		assert.Equal(t, "refresh_token", r.PostForm.Get("grant_type"))
		testhelpers.RespondJSON(w, http.StatusOK, map[string]interface{}{
			"access_token": "at", "token_type": "Bearer", "expires_in": 172800,
			"resource_server": "auth.globus.org",
		})
	})
	client, err := auth.NewNativeAppClient(context.Background(), "native-client-id", clientOnlyConfig(server.URL))
	require.NoError(t, err)
	defer client.Close()

	tok, err := client.RefreshToken(context.Background(), "rt", "native-client-id", "")
	require.NoError(t, err)
	assert.Equal(t, "at", tok.AccessToken)
}

// TestRefreshToken_InvalidGrant checks that a rejected refresh comes back as
// the token endpoint's *core.APIError, with the OAuth2 error as Code and the
// body kept verbatim, as upstream raises AuthAPIError (issue #100).
func TestRefreshToken_InvalidGrant(t *testing.T) {
	const body = `{"error": "invalid_grant"}`
	server := testhelpers.NewMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, body)
	})
	client, err := auth.NewNativeAppClient(context.Background(), "native-client-id", clientOnlyConfig(server.URL))
	require.NoError(t, err)
	defer client.Close()

	_, err = client.RefreshToken(context.Background(), "revoked", "native-client-id", "")
	var apiErr *core.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
	assert.Equal(t, "invalid_grant", apiErr.Code)
	assert.Equal(t, body, string(apiErr.RawBody))
}

func TestNewNativeAppClient_Validation(t *testing.T) {
	ctx := context.Background()

	t.Run("client ID required", func(t *testing.T) {
		_, err := auth.NewNativeAppClient(ctx, "", nil)
		var valErr *core.ValidationError
		require.ErrorAs(t, err, &valErr)
		assert.Equal(t, "clientID", valErr.Field)
	})

	t.Run("nil config uses defaults", func(t *testing.T) {
		client, err := auth.NewNativeAppClient(ctx, "native-client-id", nil)
		require.NoError(t, err)
		_ = client.Close()
	})

	t.Run("rejects an access token", func(t *testing.T) {
		_, err := auth.NewNativeAppClient(ctx, "native-client-id", &core.Config{AccessToken: "tok"})
		var valErr *core.ValidationError
		require.ErrorAs(t, err, &valErr)
		assert.Equal(t, "Authorizer", valErr.Field)
	})

	t.Run("rejects an authorizer", func(t *testing.T) {
		_, err := auth.NewNativeAppClient(ctx, "native-client-id",
			&core.Config{Authorizer: authorizers.NewBasicAuthAuthorizer("native-client-id", "")})
		var valErr *core.ValidationError
		require.ErrorAs(t, err, &valErr)
		assert.Equal(t, "Authorizer", valErr.Field)
	})

	t.Run("does not modify config", func(t *testing.T) {
		cfg := &core.Config{BaseURL: "https://auth.example.org/v2"}
		client, err := auth.NewNativeAppClient(ctx, "native-client-id", cfg)
		require.NoError(t, err)
		_ = client.Close()
		assert.Nil(t, cfg.Authorizer)
	})
}
