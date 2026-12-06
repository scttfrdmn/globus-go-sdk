// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2025-2026 Scott Friedman and Project Contributors
package auth_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/scttfrdmn/globus-go-sdk/v4/pkg/authorizers"
	"github.com/scttfrdmn/globus-go-sdk/v4/pkg/core"
	"github.com/scttfrdmn/globus-go-sdk/v4/pkg/services/auth"
	"github.com/scttfrdmn/globus-go-sdk/v4/pkg/testhelpers"
)

// Wire fixtures from upstream globus-sdk-python 4.10.0
// src/globus_sdk/testing/data/auth/{create_native_app_instance,delete_client}.py,
// with fixed values in place of uuid1(). Upstream registers the
// create_native_app_instance body nested under a second "client" key, but its
// metadata["response"] (what its tests check) and globus-cli's reads of
// res["client"] and res["included"]["client_credential"] use the top-level
// shape below, which is what Auth returns. Issue #98.

const (
	instanceTemplateID   = "6c2f8a3e-4f1e-11ef-9c3a-0242ac120002"
	instanceName         = "6c2f8b9c4f1e11ef9c3a0242ac120002"
	instanceClientID     = "e634cc2a-d528-494e-8dda-92ec54a883c9"
	instanceCredentialID = "b4840855-2de8-4035-b1b4-4e7c8f518943"
	instanceSecret       = "cgK1HG9Y0DcZw79YlQEJpZCF4CMxIbaFf5sohWxjcfY="
)

var createNativeAppInstanceFixture = `{
  "client": {
    "fqdns": [],
    "name": "` + instanceName + `",
    "id": "` + instanceClientID + `",
    "public_client": false,
    "scopes": [],
    "required_idp": null,
    "grant_types": ["authorization_code", "client_credentials", "refresh_token"],
    "userinfo_from_effective_identity": true,
    "client_type": "confidential_client",
    "prompt_for_named_grant": false,
    "links": {"privacy_policy": null, "terms_and_conditions": null},
    "visibility": "private",
    "preselect_idp": null,
    "parent_client": "` + instanceTemplateID + `",
    "project": null,
    "redirect_uris": []
  },
  "included": {
    "client_credential": {
      "name": "Auto-created at client creation",
      "id": "` + instanceCredentialID + `",
      "client": "` + instanceClientID + `",
      "secret": "` + instanceSecret + `"
    }
  }
}`

var deleteClientFixture = `{
  "client": {
    "required_idp": null,
    "name": "Great client of FOO",
    "redirect_uris": [],
    "links": {"privacy_policy": null, "terms_and_conditions": null},
    "scopes": [],
    "grant_types": ["authorization_code", "client_credentials", "refresh_token"],
    "id": "` + instanceClientID + `",
    "prompt_for_named_grant": false,
    "fqdns": ["globus.org"],
    "project": "da84e531-1afb-43cb-8c87-135ab580516a",
    "client_type": "client_identity",
    "visibility": "private",
    "parent_client": null,
    "userinfo_from_effective_identity": true,
    "preselect_idp": null,
    "public_client": false
  }
}`

// assertCreateInstanceRequest checks the request upstream
// NativeAppAuthClient.create_native_app_instance sends: POST /v2/api/clients,
// no Authorization header, no query, and exactly
// {"client": {"name": ..., "template_id": ...}} as JSON.
func assertCreateInstanceRequest(t *testing.T, r *http.Request) {
	t.Helper()
	assert.Equal(t, http.MethodPost, r.Method)
	assert.Equal(t, "/v2/api/clients", r.URL.Path)
	assert.Empty(t, r.URL.RawQuery)
	_, hasAuth := r.Header["Authorization"]
	assert.False(t, hasAuth, "native client must send no Authorization header, got %q", r.Header.Get("Authorization"))
	assert.Equal(t, "application/json", r.Header.Get("Content-Type"))

	var body map[string]map[string]string
	require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
	assert.Equal(t, map[string]map[string]string{
		"client": {"name": instanceName, "template_id": instanceTemplateID},
	}, body)
}

func newNativeInstanceClient(t *testing.T, serverURL string) *auth.Client {
	t.Helper()
	client, err := auth.NewNativeAppClient(context.Background(), instanceTemplateID, clientOnlyConfig(serverURL))
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	return client
}

// TestCreateNativeAppInstanceWithCredential_NativeApp checks the call from a
// NewNativeAppClient client and that the credential, which carries the new
// instance's secret, is decoded.
func TestCreateNativeAppInstanceWithCredential_NativeApp(t *testing.T) {
	server := testhelpers.NewMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertCreateInstanceRequest(t, r)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, createNativeAppInstanceFixture)
	})
	client := newNativeInstanceClient(t, server.URL)

	inst, err := client.CreateNativeAppInstanceWithCredential(context.Background(), instanceTemplateID, instanceName)
	require.NoError(t, err)

	assert.Equal(t, instanceClientID, inst.Client.ID)
	assert.Equal(t, instanceName, inst.Client.Name)
	assert.Equal(t, "confidential_client", inst.Client.ClientType)
	assert.False(t, inst.Client.PublicClient)
	require.NotNil(t, inst.Client.ParentClient)
	assert.Equal(t, instanceTemplateID, *inst.Client.ParentClient)
	assert.Equal(t, []string{"authorization_code", "client_credentials", "refresh_token"}, inst.Client.GrantTypes)

	require.NotNil(t, inst.Credential, "included.client_credential must be decoded")
	assert.Equal(t, instanceCredentialID, inst.Credential.ID)
	assert.Equal(t, "Auto-created at client creation", inst.Credential.Name)
	assert.Equal(t, instanceClientID, inst.Credential.Client)
	assert.True(t, inst.Credential.Created.IsZero(), "the fixture has no created timestamp")
	require.NotNil(t, inst.Credential.Secret)
	assert.Equal(t, instanceSecret, *inst.Credential.Secret)
}

// TestCreateNativeAppInstance_ReturnsClient checks that the original method
// keeps its signature and result, now by way of the credential-returning one.
func TestCreateNativeAppInstance_ReturnsClient(t *testing.T) {
	server := testhelpers.NewMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertCreateInstanceRequest(t, r)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, createNativeAppInstanceFixture)
	})
	client := newNativeInstanceClient(t, server.URL)

	info, err := client.CreateNativeAppInstance(context.Background(), instanceTemplateID, instanceName)
	require.NoError(t, err)
	assert.Equal(t, instanceClientID, info.ID)
	assert.Equal(t, "confidential_client", info.ClientType)
}

// TestCreateNativeAppInstanceWithCredential_NoIncluded checks that a response
// without included.client_credential yields a nil Credential, not an error.
func TestCreateNativeAppInstanceWithCredential_NoIncluded(t *testing.T) {
	server := testhelpers.NewMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"client": {"id": "`+instanceClientID+`"}}`)
	})
	client := newNativeInstanceClient(t, server.URL)

	inst, err := client.CreateNativeAppInstanceWithCredential(context.Background(), instanceTemplateID, instanceName)
	require.NoError(t, err)
	assert.Equal(t, instanceClientID, inst.Client.ID)
	assert.Nil(t, inst.Credential)
}

// TestCreateNativeAppInstanceWithCredential_Errors checks argument validation
// (no request is sent) and that a rejection by Auth is an APIError.
func TestCreateNativeAppInstanceWithCredential_Errors(t *testing.T) {
	var requests atomic.Int32
	server := testhelpers.NewMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		testhelpers.RespondJSON(w, http.StatusForbidden, map[string]interface{}{
			"errors": []map[string]string{{"code": "FORBIDDEN", "detail": "not a template"}},
		})
	})
	client := newNativeInstanceClient(t, server.URL)

	_, err := client.CreateNativeAppInstanceWithCredential(context.Background(), "", instanceName)
	var valErr *core.ValidationError
	require.ErrorAs(t, err, &valErr)
	assert.Equal(t, "templateID", valErr.Field)
	_, err = client.CreateNativeAppInstance(context.Background(), "", instanceName)
	require.ErrorAs(t, err, &valErr)
	assert.Equal(t, int32(0), requests.Load(), "validation errors must not send a request")

	_, err = client.CreateNativeAppInstanceWithCredential(context.Background(), instanceTemplateID, instanceName)
	var apiErr *core.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusForbidden, apiErr.StatusCode)
	assert.Equal(t, int32(1), requests.Load())
}

// TestDeleteClient_AsNativeAppInstance creates an instance with a native
// client, then deletes it authenticated as the instance itself (Basic auth
// with its own ID and secret, no Scopes), as globus-cli's
// delete_templated_client does.
func TestDeleteClient_AsNativeAppInstance(t *testing.T) {
	var deleted atomic.Bool
	server := testhelpers.NewMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodPost:
			assertCreateInstanceRequest(t, r)
			_, _ = io.WriteString(w, createNativeAppInstanceFixture)
		case http.MethodDelete:
			assert.Equal(t, "/v2/api/clients/"+instanceClientID, r.URL.Path)
			id, secret, ok := r.BasicAuth()
			assert.True(t, ok, "want Basic auth, got %q", r.Header.Get("Authorization"))
			assert.Equal(t, instanceClientID, id)
			assert.Equal(t, instanceSecret, secret)
			deleted.Store(true)
			_, _ = io.WriteString(w, deleteClientFixture)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	})

	inst, err := newNativeInstanceClient(t, server.URL).
		CreateNativeAppInstanceWithCredential(context.Background(), instanceTemplateID, instanceName)
	require.NoError(t, err)
	require.NotNil(t, inst.Credential)
	require.NotNil(t, inst.Credential.Secret)

	cfg := clientOnlyConfig(server.URL)
	cfg.Authorizer = authorizers.NewBasicAuthAuthorizer(inst.Credential.Client, *inst.Credential.Secret)
	self, err := auth.NewClient(context.Background(), cfg)
	require.NoError(t, err, "Basic-auth config without Scopes must be valid")
	defer self.Close()

	require.NoError(t, self.DeleteClient(context.Background(), inst.Client.ID))
	assert.True(t, deleted.Load())
}
