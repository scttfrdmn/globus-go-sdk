// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2025-2026 Scott Friedman and Project Contributors
package gcs_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/scttfrdmn/globus-go-sdk/v4/pkg/core"
	"github.com/scttfrdmn/globus-go-sdk/v4/pkg/services/gcs"
	"github.com/scttfrdmn/globus-go-sdk/v4/pkg/testhelpers"
)

const testEndpointID = "6c4a43c8-3e2f-4c5c-a1bb-1c5b1b6ba8c1"

// getEndpointFixture is globus-sdk 4.10.0's
// testing/data/globus_connect_server/get_endpoint.py "default" response, with
// a fixed endpoint ID.
const getEndpointFixture = `{
  "DATA_TYPE": "result#1.0.0",
  "code": "success",
  "data": [
    {
      "DATA_TYPE": "endpoint#1.2.0",
      "allow_udt": false,
      "contact_email": "user@globus.org",
      "display_name": "Happy Fun Endpoint",
      "gcs_manager_url": "https://abc.xyz.data.globus.org",
      "gridftp_control_channel_port": 443,
      "id": "6c4a43c8-3e2f-4c5c-a1bb-1c5b1b6ba8c1",
      "network_use": "normal",
      "organization": "Globus",
      "public": true,
      "subscription_id": null
    }
  ],
  "detail": "success",
  "has_next_page": false,
  "http_response_code": 200
}`

// updateEndpointFixture is update_endpoint.py "default": without
// include=endpoint the PATCH response carries no endpoint document.
const updateEndpointFixture = `{
  "DATA_TYPE": "result#1.0.0",
  "code": "success",
  "data": [],
  "detail": "success",
  "has_next_page": false,
  "http_response_code": 200,
  "message": "Updated endpoint 6c4a43c8-3e2f-4c5c-a1bb-1c5b1b6ba8c1"
}`

// updateEndpointIncludeFixture is update_endpoint.py "include_endpoint".
const updateEndpointIncludeFixture = `{
  "DATA_TYPE": "result#1.0.0",
  "code": "success",
  "data": [
    {
      "DATA_TYPE": "endpoint#1.2.0",
      "allow_udt": false,
      "contact_email": "user@globus.org",
      "display_name": "Happy Fun Endpoint",
      "gcs_manager_url": "https://abc.xyz.data.globus.org",
      "gridftp_control_channel_port": 443,
      "id": "6c4a43c8-3e2f-4c5c-a1bb-1c5b1b6ba8c1",
      "network_use": "normal",
      "organization": "Globus",
      "public": true,
      "subscription_id": null
    }
  ],
  "detail": "success",
  "has_next_page": false,
  "http_response_code": 200,
  "message": "Updated endpoint 6c4a43c8-3e2f-4c5c-a1bb-1c5b1b6ba8c1"
}`

// readBody decodes a JSON request body into raw fields so tests can tell an
// explicit null from an omitted key.
func readBody(t *testing.T, r *http.Request) map[string]json.RawMessage {
	t.Helper()
	b, err := io.ReadAll(r.Body)
	require.NoError(t, err)
	var fields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(b, &fields), "body: %s", b)
	return fields
}

func intPtr(i int) *int { return &i }

func TestGetEndpointUpstreamFixture(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/api/endpoint", r.URL.Path)
		testhelpers.RespondJSON(w, http.StatusOK, json.RawMessage(getEndpointFixture))
	})

	ep, err := client.GetEndpoint(context.Background())
	require.NoError(t, err)
	assert.Equal(t, testEndpointID, ep.ID)
	assert.Equal(t, "Happy Fun Endpoint", ep.DisplayName)
	require.NotNil(t, ep.AllowUDT, "allow_udt: false must decode as non-nil")
	assert.False(t, *ep.AllowUDT)
	require.NotNil(t, ep.Public)
	assert.True(t, *ep.Public)
	assert.Equal(t, intPtr(443), ep.GridFTPControlChannelPort)
	assert.Empty(t, ep.SubscriptionID)
	assert.Nil(t, ep.MaxConcurrency, "absent fields stay nil")
	assert.Nil(t, ep.PreferredParallelism)

	// Re-encoding keeps false and drops what was absent.
	out, err := json.Marshal(ep)
	require.NoError(t, err)
	assert.Contains(t, string(out), `"allow_udt":false`)
	assert.NotContains(t, string(out), "max_concurrency")
}

func TestEndpointDecodesAllFields(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		testhelpers.RespondJSON(w, http.StatusOK, gcsEnvelope(map[string]interface{}{
			"DATA_TYPE":                    "endpoint#1.2.0",
			"id":                           testEndpointID,
			"allow_udt":                    true,
			"contact_info":                 "555-1234",
			"department":                   "Research Computing",
			"earliest_last_access":         "2026-01-02T03:04:05",
			"gridftp_control_channel_port": nil,
			"info_link":                    "https://example.org/info",
			"network_use":                  "custom",
			"max_concurrency":              8,
			"preferred_concurrency":        4,
			"max_parallelism":              6,
			"preferred_parallelism":        2,
			"public":                       false,
			"subscription_id":              "sub-1",
		}))
	})

	ep, err := client.GetEndpoint(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "555-1234", ep.ContactInfo)
	assert.Equal(t, "Research Computing", ep.Department)
	assert.Equal(t, "2026-01-02T03:04:05", ep.EarliestLastAccess)
	assert.Equal(t, "https://example.org/info", ep.InfoLink)
	assert.Nil(t, ep.GridFTPControlChannelPort, "null port decodes as nil")
	assert.Equal(t, intPtr(8), ep.MaxConcurrency)
	assert.Equal(t, intPtr(4), ep.PreferredConcurrency)
	assert.Equal(t, intPtr(6), ep.MaxParallelism)
	assert.Equal(t, intPtr(2), ep.PreferredParallelism)
	require.NotNil(t, ep.AllowUDT)
	assert.True(t, *ep.AllowUDT)
	require.NotNil(t, ep.Public, "public: false must decode as non-nil")
	assert.False(t, *ep.Public)
	assert.Equal(t, "sub-1", ep.SubscriptionID)
}

func TestSetEndpointSubscriptionID(t *testing.T) {
	str := func(s string) *string { return &s }
	tests := []struct {
		name string
		in   *string
		want string // raw JSON of subscription_id
	}{
		{"uuid", str("c4c1d8a5-2a1f-4d5e-9e0b-3c7a1b2d4e5f"), `"c4c1d8a5-2a1f-4d5e-9e0b-3c7a1b2d4e5f"`},
		{"DEFAULT is sent as given", str(gcs.DefaultSubscriptionID), `"DEFAULT"`},
		{"nil sends null", nil, `null`},
		{"empty sends null", str(""), `null`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodPut, r.Method)
				assert.Equal(t, "/api/endpoint/subscription_id", r.URL.Path)
				body := readBody(t, r)
				assert.Len(t, body, 2)
				assert.JSONEq(t, `"endpoint_subscription#1.0.0"`, string(body["DATA_TYPE"]))
				raw, ok := body["subscription_id"]
				require.True(t, ok, "subscription_id must always be sent")
				assert.JSONEq(t, tt.want, string(raw))
				testhelpers.RespondJSON(w, http.StatusOK, map[string]interface{}{
					"DATA_TYPE":          "result#1.0.0",
					"code":               "success",
					"detail":             "success",
					"http_response_code": 200,
					"message":            "Updated endpoint subscription",
					"data":               []interface{}{},
				})
			})

			resp, err := client.SetEndpointSubscriptionID(context.Background(), tt.in)
			require.NoError(t, err)
			assert.Equal(t, "success", resp.Code)
			assert.Equal(t, "Updated endpoint subscription", resp.Message)
			assert.Equal(t, 200, resp.HTTPResponseCode)
		})
	}

	t.Run("permission denied returns APIError", func(t *testing.T) {
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			testhelpers.RespondJSON(w, http.StatusForbidden, map[string]interface{}{
				"DATA_TYPE": "result#1.0.0", "code": "permission_denied",
				"http_response_code": 403, "message": "not a subscription manager",
			})
		})
		_, err := client.SetEndpointSubscriptionID(context.Background(), nil)
		require.Error(t, err)
		apiErr, ok := err.(*core.APIError)
		require.True(t, ok, "expected APIError, got %T", err)
		assert.Equal(t, http.StatusForbidden, apiErr.StatusCode)
	})
}

func TestUpdateEndpointWithResponse(t *testing.T) {
	t.Run("without include: envelope only", func(t *testing.T) {
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodPatch, r.Method)
			assert.Equal(t, "/api/endpoint", r.URL.Path)
			assert.Empty(t, r.URL.Query().Get("include"))
			testhelpers.RespondJSON(w, http.StatusOK, json.RawMessage(updateEndpointFixture))
		})

		ep, resp, err := client.UpdateEndpointWithResponse(context.Background(),
			&gcs.EndpointDocument{DisplayName: "Happy Fun Endpoint"}, nil)
		require.NoError(t, err)
		assert.Nil(t, ep)
		require.NotNil(t, resp)
		assert.Equal(t, "result#1.0.0", resp.DataType)
		assert.Equal(t, "success", resp.Code)
		assert.Equal(t, "Updated endpoint "+testEndpointID, resp.Message)
		assert.Equal(t, 200, resp.HTTPResponseCode)

		// The plain method still requires the endpoint document.
		_, err = client.UpdateEndpoint(context.Background(), &gcs.EndpointDocument{DisplayName: "x"}, nil)
		assert.ErrorContains(t, err, `no "endpoint" object`)
	})

	t.Run("include endpoint: object and envelope", func(t *testing.T) {
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "endpoint", r.URL.Query().Get("include"))
			testhelpers.RespondJSON(w, http.StatusOK, json.RawMessage(updateEndpointIncludeFixture))
		})

		opts := &gcs.UpdateEndpointOptions{Include: []string{"endpoint"}}
		ep, resp, err := client.UpdateEndpointWithResponse(context.Background(), &gcs.EndpointDocument{}, opts)
		require.NoError(t, err)
		require.NotNil(t, ep)
		assert.Equal(t, testEndpointID, ep.ID)
		assert.Equal(t, "Updated endpoint "+testEndpointID, resp.Message)

		ep2, err := client.UpdateEndpoint(context.Background(), &gcs.EndpointDocument{}, opts)
		require.NoError(t, err)
		assert.Equal(t, ep, ep2)
	})

	t.Run("nil document", func(t *testing.T) {
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {})
		_, _, err := client.UpdateEndpointWithResponse(context.Background(), nil, nil)
		valErr, ok := err.(*core.ValidationError)
		require.True(t, ok, "expected ValidationError, got %T", err)
		assert.Equal(t, "doc", valErr.Field)
	})
}

// TestUpdateEndpointExplicitNulls ports "globus gcs endpoint update
// --subscription-id null --gridftp-control-channel-port null".
func TestUpdateEndpointExplicitNulls(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		body := readBody(t, r)
		assert.JSONEq(t, `"endpoint#1.1.0"`, string(body["DATA_TYPE"]))
		assert.JSONEq(t, `"Renamed"`, string(body["display_name"]))
		assert.JSONEq(t, `null`, string(body["subscription_id"]))
		assert.JSONEq(t, `null`, string(body["gridftp_control_channel_port"]))
		assert.NotContains(t, body, "public")
		testhelpers.RespondJSON(w, http.StatusOK, json.RawMessage(updateEndpointIncludeFixture))
	})

	doc := &gcs.EndpointDocument{
		DataType:    "endpoint#1.1.0",
		DisplayName: "Renamed",
		AdditionalFields: map[string]interface{}{
			"subscription_id":              nil,
			"gridftp_control_channel_port": nil,
		},
	}
	_, err := client.UpdateEndpoint(context.Background(), doc, &gcs.UpdateEndpointOptions{Include: []string{"endpoint"}})
	require.NoError(t, err)
}
