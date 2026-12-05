// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2025-2026 Scott Friedman and Project Contributors
package gcs_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/scttfrdmn/globus-go-sdk/v4/pkg/core"
	"github.com/scttfrdmn/globus-go-sdk/v4/pkg/services/gcs"
	"github.com/scttfrdmn/globus-go-sdk/v4/pkg/testhelpers"
)

const (
	testCredentialID = "af43d884-64a1-4414-897a-680c32374439"
	testGatewayID    = "daa09846-eb92-11e9-b89c-9cb6d0d9fd63"
)

// The following are globus-sdk 4.10.0 testing/data/globus_connect_server
// fixtures, verbatim.

// createUserCredentialFixture is create_user_credential.py "default".
const createUserCredentialFixture = `{
  "DATA_TYPE": "result#1.0.0",
  "code": "success",
  "data": [
    {
      "DATA_TYPE": "user_credential#1.0.0",
      "connector_id": "145812c8-decc-41f1-83cf-bb2a85a2a70b",
      "display_name": "updated_posix_credential",
      "id": "af43d884-64a1-4414-897a-680c32374439",
      "identity_id": "948847d4-ffcc-4ae0-ba3a-a4c88d480159",
      "invalid": false,
      "policies": {"DATA_TYPE": "posix_user_credential_policies#1.0.0"},
      "provisioned": false,
      "storage_gateway_id": "82247cc9-3208-4d71-bd7f-1b8798c95e6b",
      "username": "testuser"
    }
  ],
  "detail": "created",
  "has_next_page": false,
  "http_response_code": 201,
  "message": "Created User Credential af43d884-64a1-4414-897a-680c32374439"
}`

// updateUserCredentialFixture is update_user_credential.py "default".
const updateUserCredentialFixture = `{
  "DATA_TYPE": "result#1.0.0",
  "code": "success",
  "data": [
    {
      "DATA_TYPE": "user_credential#1.0.0",
      "connector_id": "145812c8-decc-41f1-83cf-bb2a85a2a70b",
      "display_name": "updated_posix_credential",
      "id": "af43d884-64a1-4414-897a-680c32374439",
      "identity_id": "948847d4-ffcc-4ae0-ba3a-a4c88d480159",
      "invalid": false,
      "policies": {"DATA_TYPE": "posix_user_credential_policies#1.0.0"},
      "provisioned": false,
      "storage_gateway_id": "82247cc9-3208-4d71-bd7f-1b8798c95e6b",
      "username": "testuser"
    }
  ],
  "detail": "success",
  "has_next_page": false,
  "http_response_code": 200,
  "message": "Updated User Credential af43d884-64a1-4414-897a-680c32374439"
}`

// deleteUserCredentialFixture is delete_user_credential.py "default".
const deleteUserCredentialFixture = `{
  "DATA_TYPE": "result#1.0.0",
  "code": "success",
  "data": [],
  "detail": "success",
  "has_next_page": false,
  "http_response_code": 200,
  "message": "Deleted User Credential af43d884-64a1-4414-897a-680c32374439"
}`

// deleteStorageGatewayFixture is delete_storage_gateway.py "default".
const deleteStorageGatewayFixture = `{
  "DATA_TYPE": "result#1.0.0",
  "http_response_code": 200,
  "detail": "success",
  "message": "Operation successful",
  "code": "success",
  "data": [{}]
}`

// deleteStorageGatewayForbiddenFixture is delete_storage_gateway.py
// "permission_denied_error" (HTTP 403).
const deleteStorageGatewayForbiddenFixture = `{
  "DATA_TYPE": "result#1.0.0",
  "code": "permission_denied",
  "detail": "",
  "http_response_code": 403,
  "message": null
}`

// getCollectionListFixture is get_collection_list.py "default", with fixed IDs.
const getCollectionListFixture = `{
  "DATA_TYPE": "result#1.0.0",
  "code": "success",
  "detail": "success",
  "http_response_code": 200,
  "data": [
    {
      "DATA_TYPE": "collection#1.0.0",
      "public": true,
      "id": "11111111-1111-1111-1111-111111111111",
      "display_name": "Happy Fun Collection Name 1",
      "identity_id": "33333333-3333-3333-3333-333333333333",
      "collection_type": "mapped",
      "storage_gateway_id": "44444444-4444-4444-4444-444444444444",
      "require_high_assurance": false,
      "high_assurance": false,
      "authentication_assurance_timeout": 15840,
      "authentication_timeout_mins": 15840
    }
  ]
}`

func respondFixture(fixture string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		testhelpers.RespondJSON(w, http.StatusOK, json.RawMessage(fixture))
	}
}

func TestUserCredentialWithResponseUpstreamFixtures(t *testing.T) {
	ctx := context.Background()

	t.Run("create", func(t *testing.T) {
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodPost, r.Method)
			assert.Equal(t, "/api/user_credentials", r.URL.Path)
			respondFixture(createUserCredentialFixture)(w, r)
		})
		uc, resp, err := client.CreateUserCredentialWithResponse(ctx, &gcs.UserCredentialDocument{Username: "testuser"})
		require.NoError(t, err)
		assert.Equal(t, testCredentialID, uc.ID)
		require.NotNil(t, uc.Invalid, "invalid: false must decode as non-nil")
		assert.False(t, *uc.Invalid)
		require.NotNil(t, uc.Provisioned)
		assert.False(t, *uc.Provisioned)
		assert.Equal(t, "success", resp.Code)
		assert.Equal(t, "Created User Credential "+testCredentialID, resp.Message)
		assert.Equal(t, 201, resp.HTTPResponseCode)
		assert.JSONEq(t, `"created"`, string(resp.Detail))
	})

	t.Run("update", func(t *testing.T) {
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodPatch, r.Method)
			assert.Equal(t, "/api/user_credentials/"+testCredentialID, r.URL.Path)
			respondFixture(updateUserCredentialFixture)(w, r)
		})
		uc, resp, err := client.UpdateUserCredentialWithResponse(ctx, testCredentialID, &gcs.UserCredentialDocument{DisplayName: "updated_posix_credential"})
		require.NoError(t, err)
		assert.Equal(t, "updated_posix_credential", uc.DisplayName)
		assert.Equal(t, "Updated User Credential "+testCredentialID, resp.Message)
	})

	t.Run("delete", func(t *testing.T) {
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodDelete, r.Method)
			assert.Equal(t, "/api/user_credentials/"+testCredentialID, r.URL.Path)
			respondFixture(deleteUserCredentialFixture)(w, r)
		})
		resp, err := client.DeleteUserCredentialWithResponse(ctx, testCredentialID)
		require.NoError(t, err)
		assert.Equal(t, "success", resp.Code)
		assert.Equal(t, "Deleted User Credential "+testCredentialID, resp.Message)
		assert.Equal(t, 200, resp.HTTPResponseCode)

		// The plain method ignores the body.
		assert.NoError(t, client.DeleteUserCredential(ctx, testCredentialID))
	})
}

func TestDeleteStorageGatewayWithResponseUpstreamFixtures(t *testing.T) {
	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodDelete, r.Method)
			assert.Equal(t, "/api/storage_gateways/"+testGatewayID, r.URL.Path)
			respondFixture(deleteStorageGatewayFixture)(w, r)
		})
		resp, err := client.DeleteStorageGatewayWithResponse(ctx, testGatewayID)
		require.NoError(t, err)
		assert.Equal(t, "success", resp.Code)
		assert.Equal(t, "Operation successful", resp.Message)
	})

	t.Run("permission denied", func(t *testing.T) {
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			testhelpers.RespondJSON(w, http.StatusForbidden, json.RawMessage(deleteStorageGatewayForbiddenFixture))
		})
		resp, err := client.DeleteStorageGatewayWithResponse(ctx, testGatewayID)
		assert.Nil(t, resp)
		apiErr, ok := err.(*core.APIError)
		require.True(t, ok, "expected APIError, got %T", err)
		assert.Equal(t, http.StatusForbidden, apiErr.StatusCode)
	})
}

// TestWithResponseVariants checks each Create/Update/Delete ...WithResponse
// method's route and envelope.
func TestWithResponseVariants(t *testing.T) {
	ctx := context.Background()
	envelope := func(objs ...map[string]interface{}) map[string]interface{} {
		env := gcsEnvelope(objs...)
		env["message"] = "done"
		return env
	}

	tests := []struct {
		name   string
		method string
		path   string
		data   map[string]interface{} // nil for deletes
		call   func(c *gcs.CollectionClient) (id string, resp *gcs.GCSResponse, err error)
	}{
		{"CreateCollection", http.MethodPost, "/api/collections",
			map[string]interface{}{"DATA_TYPE": "collection#1.0.0", "id": "col-1"},
			func(c *gcs.CollectionClient) (string, *gcs.GCSResponse, error) {
				obj, resp, err := c.CreateCollectionWithResponse(ctx, &gcs.CollectionDocument{})
				if obj == nil {
					return "", resp, err
				}
				return obj.ID, resp, err
			}},
		{"UpdateCollection", http.MethodPatch, "/api/collections/col-1",
			map[string]interface{}{"DATA_TYPE": "collection#1.0.0", "id": "col-1"},
			func(c *gcs.CollectionClient) (string, *gcs.GCSResponse, error) {
				obj, resp, err := c.UpdateCollectionWithResponse(ctx, "col-1", &gcs.CollectionDocument{})
				if obj == nil {
					return "", resp, err
				}
				return obj.ID, resp, err
			}},
		{"DeleteCollection", http.MethodDelete, "/api/collections/col-1", nil,
			func(c *gcs.CollectionClient) (string, *gcs.GCSResponse, error) {
				resp, err := c.DeleteCollectionWithResponse(ctx, "col-1")
				return "", resp, err
			}},
		{"CreateStorageGateway", http.MethodPost, "/api/storage_gateways",
			map[string]interface{}{"DATA_TYPE": "storage_gateway#1.0.0", "id": "sg-1"},
			func(c *gcs.CollectionClient) (string, *gcs.GCSResponse, error) {
				obj, resp, err := c.CreateStorageGatewayWithResponse(ctx, &gcs.StorageGatewayDocument{})
				if obj == nil {
					return "", resp, err
				}
				return obj.ID, resp, err
			}},
		{"CreateRole", http.MethodPost, "/api/roles",
			map[string]interface{}{"DATA_TYPE": "role#1.0.0", "id": "role-1"},
			func(c *gcs.CollectionClient) (string, *gcs.GCSResponse, error) {
				obj, resp, err := c.CreateRoleWithResponse(ctx, &gcs.GCSRoleDocument{Principal: "p", Role: "owner"})
				if obj == nil {
					return "", resp, err
				}
				return obj.ID, resp, err
			}},
		{"DeleteRole", http.MethodDelete, "/api/roles/role-1", nil,
			func(c *gcs.CollectionClient) (string, *gcs.GCSResponse, error) {
				resp, err := c.DeleteRoleWithResponse(ctx, "role-1")
				return "", resp, err
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, tt.method, r.Method)
				assert.Equal(t, tt.path, r.URL.Path)
				if tt.data == nil {
					testhelpers.RespondJSON(w, http.StatusOK, envelope())
					return
				}
				testhelpers.RespondJSON(w, http.StatusOK, envelope(tt.data))
			})
			id, resp, err := tt.call(client)
			require.NoError(t, err)
			require.NotNil(t, resp)
			assert.Equal(t, "success", resp.Code)
			assert.Equal(t, "done", resp.Message)
			assert.Equal(t, 200, resp.HTTPResponseCode)
			if tt.data != nil {
				assert.Equal(t, tt.data["id"], id)
			}
		})
	}
}

func TestWithResponseMissingObject(t *testing.T) {
	ctx := context.Background()
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		testhelpers.RespondJSON(w, http.StatusOK, map[string]interface{}{
			"DATA_TYPE": "result#1.0.0", "code": "success", "message": "accepted", "data": []interface{}{},
		})
	})

	col, resp, err := client.CreateCollectionWithResponse(ctx, &gcs.CollectionDocument{})
	require.NoError(t, err, "a missing object is not an error for ...WithResponse")
	assert.Nil(t, col)
	assert.Equal(t, "accepted", resp.Message)

	_, err = client.CreateCollection(ctx, &gcs.CollectionDocument{})
	assert.ErrorContains(t, err, `no "collection" object`)
}

func TestWithResponseValidation(t *testing.T) {
	ctx := context.Background()
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
	})

	fieldOf := func(err error) string {
		valErr, ok := err.(*core.ValidationError)
		require.True(t, ok, "expected ValidationError, got %T (%v)", err, err)
		return valErr.Field
	}

	_, _, err := client.CreateCollectionWithResponse(ctx, nil)
	assert.Equal(t, "doc", fieldOf(err))
	_, _, err = client.UpdateCollectionWithResponse(ctx, "", &gcs.CollectionDocument{})
	assert.Equal(t, "collectionID", fieldOf(err))
	_, _, err = client.UpdateCollectionWithResponse(ctx, "col-1", nil)
	assert.Equal(t, "doc", fieldOf(err))
	_, err = client.DeleteCollectionWithResponse(ctx, "")
	assert.Equal(t, "collectionID", fieldOf(err))
	_, _, err = client.CreateStorageGatewayWithResponse(ctx, nil)
	assert.Equal(t, "doc", fieldOf(err))
	_, err = client.DeleteStorageGatewayWithResponse(ctx, "")
	assert.Equal(t, "storageGatewayID", fieldOf(err))
	_, _, err = client.CreateRoleWithResponse(ctx, nil)
	assert.Equal(t, "doc", fieldOf(err))
	_, err = client.DeleteRoleWithResponse(ctx, "")
	assert.Equal(t, "roleID", fieldOf(err))
	_, _, err = client.CreateUserCredentialWithResponse(ctx, nil)
	assert.Equal(t, "doc", fieldOf(err))
	_, _, err = client.UpdateUserCredentialWithResponse(ctx, "", &gcs.UserCredentialDocument{})
	assert.Equal(t, "userCredentialID", fieldOf(err))
	_, _, err = client.UpdateUserCredentialWithResponse(ctx, testCredentialID, nil)
	assert.Equal(t, "doc", fieldOf(err))
	_, err = client.DeleteUserCredentialWithResponse(ctx, "")
	assert.Equal(t, "userCredentialID", fieldOf(err))
}

func TestCollectionBooleansAndNewFields(t *testing.T) {
	t.Run("upstream list fixture", func(t *testing.T) {
		client := newTestClient(t, respondFixture(getCollectionListFixture))
		page, err := client.ListCollections(context.Background(), nil)
		require.NoError(t, err)
		require.Len(t, page.Data, 1)
		col := page.Data[0]
		require.NotNil(t, col.PubliclyVisible)
		assert.True(t, *col.PubliclyVisible)
		require.NotNil(t, col.HighAssurance, "high_assurance: false must decode as non-nil")
		assert.False(t, *col.HighAssurance)
		assert.Nil(t, col.AllowGuests, "absent booleans stay nil")
		assert.Nil(t, col.ForceEncryption)
		assert.Equal(t, 15840, col.AuthenticationTimeoutMins)
	})

	t.Run("mapped collection with private policies", func(t *testing.T) {
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "private_policies", r.URL.Query().Get("include"))
			testhelpers.RespondJSON(w, http.StatusOK, gcsEnvelope(map[string]interface{}{
				"DATA_TYPE":                "collection#1.12.0",
				"id":                       "col-123",
				"collection_type":          "mapped",
				"display_name":             "Mapped",
				"public":                   false,
				"allow_guest_collections":  true,
				"disable_anonymous_writes": false,
				"require_mfa":              true,
				"force_encryption":         false,
				"disable_verify":           false,
				"user_message":             "Be nice",
				"user_message_link":        "https://example.org/msg",
				"sharing_users_allow":      []string{"alice", "bob"},
				"sharing_users_deny":       []string{},
			}))
		})

		col, err := client.GetCollection(context.Background(), "col-123",
			&gcs.GetCollectionOptions{QueryParams: map[string]string{"include": "private_policies"}})
		require.NoError(t, err)
		for name, b := range map[string]*bool{
			"public": col.PubliclyVisible, "force_encryption": col.ForceEncryption,
			"disable_verify": col.DisableVerify, "disable_anonymous_writes": col.DisableAnonymousWrites,
		} {
			require.NotNil(t, b, name)
			assert.False(t, *b, name)
		}
		require.NotNil(t, col.AllowGuests)
		assert.True(t, *col.AllowGuests)
		require.NotNil(t, col.RequireMFA)
		assert.True(t, *col.RequireMFA)
		assert.Nil(t, col.HighAssurance)
		assert.Equal(t, "Be nice", col.UserMessage)
		assert.Equal(t, "https://example.org/msg", col.UserMessageLink)
		assert.Equal(t, []string{"alice", "bob"}, col.SharingUsersAllow)
		assert.NotNil(t, col.SharingUsersDeny, "an empty list decodes as non-nil")
		assert.Empty(t, col.SharingUsersDeny)

		out, err := json.Marshal(col)
		require.NoError(t, err)
		assert.Contains(t, string(out), `"public":false`)
		assert.Contains(t, string(out), `"disable_anonymous_writes":false`)
		assert.NotContains(t, string(out), "high_assurance")
	})
}

func TestStorageGatewayBooleans(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		testhelpers.RespondJSON(w, http.StatusOK, gcsEnvelope(map[string]interface{}{
			"DATA_TYPE": "storage_gateway#1.2.0", "id": testGatewayID,
			"high_assurance": false, "require_mfa": false,
		}))
	})
	sg, err := client.GetStorageGateway(context.Background(), testGatewayID, nil)
	require.NoError(t, err)
	require.NotNil(t, sg.HighAssurance)
	assert.False(t, *sg.HighAssurance)
	require.NotNil(t, sg.RequireMFA)
	assert.False(t, *sg.RequireMFA)
}
