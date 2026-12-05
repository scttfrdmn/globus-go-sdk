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

	"github.com/scttfrdmn/globus-go-sdk/v4/pkg/services/auth"
	"github.com/scttfrdmn/globus-go-sdk/v4/pkg/testhelpers"
)

// Upstream globus-sdk-python 4.10.0 has no successful userinfo fixture
// (testing/data/auth/userinfo.py registers only 401/403), so these use the two
// upstream documents that model one, with fixed UUIDs in place of uuid4().
// Issue #86.

// linkedUserinfoFixture is what globus-cli 3.45.0's
// tests/plugins/api_mockers/userinfo.py UserinfoMocker.configure() returns for
// the configure_unlinked() defaults as primary info plus one empty linked
// partial: the shape its `whoami --linked-identities` and `session update`
// tests read.
const linkedUserinfoFixture = `{
  "email": "shrek+contactme@globus.org",
  "name": "Shrek by William Steig",
  "preferred_username": "shrek@globus.org",
  "sub": "ae341a98-d274-11e5-b888-dbae3a8ba545",
  "identity_set": [
    {
      "email": "shrek+contactme@globus.org",
      "identity_provider": "c8abac57-560c-46c8-b386-f116ed8793d5",
      "identity_provider_display_name": "Globus IDP",
      "name": "Shrek by William Steig",
      "organization": "Fairytales Whose Movie Adaptations Diverge Significantly From Their Source Material",
      "status": "used",
      "sub": "ae341a98-d274-11e5-b888-dbae3a8ba545",
      "username": "shrek@globus.org"
    },
    {
      "email": "clone1+contacme@globus.org",
      "identity_provider": "c8abac57-560c-46c8-b386-f116ed8793d5",
      "identity_provider_display_name": "Globus IDP",
      "name": "Clone 1",
      "organization": "Globus Cloning Intergalactic",
      "status": "used",
      "sub": "b2f1a2c4-6c2b-4b57-9b0e-3a7f1c2d4e5f",
      "username": "clone1@globus.org"
    }
  ]
}`

// idTokenClaimsFixture is the decoded OIDC claim set from globus-sdk-python
// 4.10.0 tests/unit/tokenstorage/v2/test_validating_token_storage.py
// (_decoded_id_token), minus the JWT-only claims (at_hash, aud, exp, iat, iss)
// that userinfo does not return. It carries the top-level identity_provider
// fields and the nulls Auth sends for email and last_authentication.
const idTokenClaimsFixture = `{
  "email": null,
  "identity_provider": "41143743-f3c8-4d60-bbdb-eeecaba85bd9",
  "identity_provider_display_name": "Globus Auth",
  "identity_set": [
    {
      "email": null,
      "identity_provider": "41143743-f3c8-4d60-bbdb-eeecaba85bd9",
      "identity_provider_display_name": "Globus Auth",
      "last_authentication": null,
      "name": "Pete Sampras",
      "sub": "3f2a9f4e-1d2c-4b8a-9e7f-6a5b4c3d2e1f",
      "username": "kingoftennis@gmail.com"
    }
  ],
  "last_authentication": null,
  "name": "Pete Sampras",
  "preferred_username": "kingoftennis@gmail.com",
  "sub": "3f2a9f4e-1d2c-4b8a-9e7f-6a5b4c3d2e1f"
}`

func userinfoClient(t *testing.T, body string) *auth.Client {
	t.Helper()
	server := testhelpers.NewMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/v2/oauth2/userinfo", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, body)
	})
	client, err := auth.NewClient(context.Background(), authTestConfig(server.URL))
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func TestGetUserInfo_IdentitySet(t *testing.T) {
	info, err := userinfoClient(t, linkedUserinfoFixture).GetUserInfo(context.Background())
	require.NoError(t, err)

	assert.Equal(t, "ae341a98-d274-11e5-b888-dbae3a8ba545", info.Sub)
	assert.Equal(t, "shrek@globus.org", info.PreferredUsername)
	require.Len(t, info.IdentitySet, 2)

	primary := info.IdentitySet[0]
	assert.Equal(t, auth.UserInfoIdentity{
		Sub:                         "ae341a98-d274-11e5-b888-dbae3a8ba545",
		Username:                    "shrek@globus.org",
		Name:                        "Shrek by William Steig",
		Email:                       "shrek+contactme@globus.org",
		IdentityProvider:            "c8abac57-560c-46c8-b386-f116ed8793d5",
		IdentityProviderDisplayName: "Globus IDP",
		Organization:                "Fairytales Whose Movie Adaptations Diverge Significantly From Their Source Material",
		Status:                      "used",
	}, primary)

	linked := info.IdentitySet[1]
	assert.Equal(t, "b2f1a2c4-6c2b-4b57-9b0e-3a7f1c2d4e5f", linked.Sub)
	assert.Equal(t, "clone1@globus.org", linked.Username)
	assert.Equal(t, "Globus Cloning Intergalactic", linked.Organization)
}

func TestGetUserInfo_IdentityProviderAndNulls(t *testing.T) {
	info, err := userinfoClient(t, idTokenClaimsFixture).GetUserInfo(context.Background())
	require.NoError(t, err)

	assert.Equal(t, "41143743-f3c8-4d60-bbdb-eeecaba85bd9", info.IdentityProvider)
	assert.Equal(t, "Globus Auth", info.IdentityProviderDisplayName)
	assert.Zero(t, info.LastAuthentication, "null last_authentication decodes as 0")
	assert.Empty(t, info.Email, "null email decodes as empty")
	require.Len(t, info.IdentitySet, 1)
	assert.Equal(t, "kingoftennis@gmail.com", info.IdentitySet[0].Username)
	assert.Equal(t, "Globus Auth", info.IdentitySet[0].IdentityProviderDisplayName)
	assert.Zero(t, info.IdentitySet[0].LastAuthentication)
}

func TestGetUserInfo_LastAuthenticationTimestamp(t *testing.T) {
	// Neither upstream document has a non-null last_authentication; Auth sends
	// it as integer Unix seconds.
	body := `{"sub": "s", "last_authentication": 1712772992,
	  "identity_set": [{"sub": "s", "username": "u@globusid.org", "last_authentication": 1712772000}]}`
	info, err := userinfoClient(t, body).GetUserInfo(context.Background())
	require.NoError(t, err)
	assert.Equal(t, int64(1712772992), info.LastAuthentication)
	require.Len(t, info.IdentitySet, 1)
	assert.Equal(t, int64(1712772000), info.IdentitySet[0].LastAuthentication)
}

func TestGetUserInfo_NoIdentitySetWithoutScope(t *testing.T) {
	// Without view_identity_set, Auth omits identity_set.
	body := `{"sub": "s", "preferred_username": "u@globusid.org", "name": "U", "email": "u@example.org"}`
	info, err := userinfoClient(t, body).GetUserInfo(context.Background())
	require.NoError(t, err)
	assert.Nil(t, info.IdentitySet)
}
