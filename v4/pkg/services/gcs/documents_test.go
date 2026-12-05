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

	"github.com/scttfrdmn/globus-go-sdk/v4/pkg/services/gcs"
	"github.com/scttfrdmn/globus-go-sdk/v4/pkg/testhelpers"
)

func TestDocumentsWithoutAdditionalFieldsAreUnchanged(t *testing.T) {
	public := true
	out, err := json.Marshal(&gcs.CollectionDocument{
		DataType: "collection#1.0.0", DisplayName: "x", Public: &public,
	})
	require.NoError(t, err)
	// Struct field order, as before AdditionalFields existed.
	assert.Equal(t, `{"DATA_TYPE":"collection#1.0.0","display_name":"x","public":true}`, string(out))
}

func TestDocumentAdditionalFields(t *testing.T) {
	sub := "c4c1d8a5-2a1f-4d5e-9e0b-3c7a1b2d4e5f"
	extra := map[string]interface{}{"x_extra": "v", "nullable": nil, "empty_list": []string{}}
	const wantExtra = `"x_extra":"v","nullable":null,"empty_list":[]`

	tests := []struct {
		name string
		doc  interface{}
		want string
	}{
		{"collection", gcs.CollectionDocument{DisplayName: "c", AdditionalFields: extra},
			`{"display_name":"c",` + wantExtra + `}`},
		{"endpoint", gcs.EndpointDocument{DisplayName: "e", AdditionalFields: extra},
			`{"display_name":"e",` + wantExtra + `}`},
		{"storage gateway", gcs.StorageGatewayDocument{DisplayName: "s", AdditionalFields: extra},
			`{"display_name":"s",` + wantExtra + `}`},
		{"role", gcs.GCSRoleDocument{Principal: "p", Role: "owner", AdditionalFields: extra},
			`{"principal":"p","role":"owner",` + wantExtra + `}`},
		{"user credential", gcs.UserCredentialDocument{Username: "u", AdditionalFields: extra},
			`{"username":"u",` + wantExtra + `}`},
		{"additional field replaces typed field",
			gcs.EndpointDocument{SubscriptionID: &sub, AdditionalFields: map[string]interface{}{"subscription_id": nil}},
			`{"subscription_id":null}`},
		{"explicit empty list",
			gcs.CollectionDocument{SharingUsersAllow: []string{}, AdditionalFields: map[string]interface{}{"sharing_users_allow": []string{}}},
			`{"sharing_users_allow":[]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			byValue, err := json.Marshal(tt.doc)
			require.NoError(t, err)
			assert.JSONEq(t, tt.want, string(byValue))
		})
	}

	t.Run("pointer and value encode the same", func(t *testing.T) {
		doc := gcs.UserCredentialDocument{Username: "u", AdditionalFields: extra}
		byValue, err := json.Marshal(doc)
		require.NoError(t, err)
		byPointer, err := json.Marshal(&doc)
		require.NoError(t, err)
		assert.Equal(t, string(byValue), string(byPointer))
	})

	t.Run("unencodable additional field", func(t *testing.T) {
		_, err := json.Marshal(gcs.EndpointDocument{AdditionalFields: map[string]interface{}{"bad": make(chan int)}})
		assert.ErrorContains(t, err, `"bad"`)
	})
}

// TestCollectionDocumentExplicitNullsOnTheWire ports "globus gcs collection
// update --description null --sharing-user-allow ”".
func TestCollectionDocumentExplicitNullsOnTheWire(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		body := readBody(t, r)
		assert.JSONEq(t, `null`, string(body["description"]))
		assert.JSONEq(t, `[]`, string(body["sharing_users_allow"]))
		assert.JSONEq(t, `"Renamed"`, string(body["display_name"]))
		testhelpers.RespondJSON(w, http.StatusOK, gcsEnvelope(map[string]interface{}{
			"DATA_TYPE": "collection#1.2.0", "id": "col-123", "display_name": "Renamed",
		}))
	})

	_, err := client.UpdateCollection(context.Background(), "col-123", &gcs.CollectionDocument{
		DisplayName: "Renamed",
		AdditionalFields: map[string]interface{}{
			"description":         nil,
			"sharing_users_allow": []string{},
		},
	})
	require.NoError(t, err)
}

// TestUserCredentialDocumentFromJSON ports "globus user-credential create
// from-json": the caller's object is sent as-is, including fields the struct
// does not model and explicit nulls.
func TestUserCredentialDocumentFromJSON(t *testing.T) {
	const input = `{
		"DATA_TYPE": "user_credential#1.0.0",
		"identity_id": "948847d4-ffcc-4ae0-ba3a-a4c88d480159",
		"storage_gateway_id": "82247cc9-3208-4d71-bd7f-1b8798c95e6b",
		"username": "testuser",
		"display_name": null,
		"policies": {"DATA_TYPE": "s3_user_credential_policies#1.0.0", "s3_key_id": "k", "s3_secret_key": "s"},
		"future_field": {"nested": [1, 2]}
	}`
	var fields map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(input), &fields))

	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		body := readBody(t, r)
		got, err := json.Marshal(body)
		require.NoError(t, err)
		assert.JSONEq(t, input, string(got))
		testhelpers.RespondJSON(w, http.StatusOK, json.RawMessage(createUserCredentialFixture))
	})

	uc, err := client.CreateUserCredential(context.Background(), &gcs.UserCredentialDocument{AdditionalFields: fields})
	require.NoError(t, err)
	assert.Equal(t, testCredentialID, uc.ID)
}
