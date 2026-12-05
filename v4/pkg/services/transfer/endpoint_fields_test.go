// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2025-2026 Scott Friedman and Project Contributors
package transfer_test

import (
	"context"
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/scttfrdmn/globus-go-sdk/v4/pkg/services/transfer"
	"github.com/scttfrdmn/globus-go-sdk/v4/pkg/testhelpers"
)

// Endpoint documents for issue #90 (entity_type, owner_id, high_assurance,
// non_functional).
const (
	// gcsv4HostFixture is upstream globus-sdk-python 4.10.0
	// src/globus_sdk/testing/data/transfer/get_endpoint.py ENDPOINT_DOC.
	gcsv4HostFixture = `{
  "DATA_TYPE": "endpoint",
  "id": "ep-v4",
  "display_name": "myserver",
  "organization": "My Org",
  "username": "auser",
  "description": "Example gridftp endpoint.",
  "entity_type": "GCSv4_host",
  "public": false,
  "french_english_bilingual": false,
  "is_globus_connect": false,
  "globus_connect_setup_key": null,
  "gcp_connected": null,
  "gcp_paused": null,
  "s3_url": null,
  "s3_owner_activated": false,
  "host_endpoint_id": null,
  "host_path": null,
  "disable_verify": false,
  "disable_anonymous_writes": false,
  "force_verify": false,
  "force_encryption": false,
  "mfa_required": false,
  "myproxy_server": null,
  "myproxy_dn": null,
  "non_functional": false,
  "non_functional_endpoint_display_name": null,
  "non_functional_endpoint_id": null,
  "oauth_server": null,
  "default_directory": null,
  "activated": false,
  "expires_in": 0,
  "expire_time": "2000-01-02 03:45:06+00:00",
  "shareable": true,
  "acl_available": false,
  "acl_editable": false,
  "in_use": false,
  "DATA": [
    {
      "DATA_TYPE": "server",
      "hostname": "gridftp.example.org",
      "uri": "gsiftp://gridftp.example.org:2811",
      "port": 2811,
      "scheme": "gsiftp",
      "id": 985,
      "subject": "/O=Grid/OU=Example/CN=host/gridftp.example.org"
    }
  ]
}`

	// gcpMappedFixture is trimmed from upstream globus-cli 3.45.0
	// tests/files/api_fixtures/gcp_set_subscription_admin_verified.yaml.
	gcpMappedFixture = `{
  "DATA_TYPE": "endpoint",
  "activated": false,
  "authentication_timeout_mins": null,
  "display_name": "GCP Standard Mapped Collection on MacOS",
  "entity_type": "GCP_mapped_collection",
  "gcs_manager_url": null,
  "high_assurance": false,
  "host_endpoint_id": null,
  "id": "11111111-1111-1111-1111-111111111111",
  "keywords": null,
  "last_accessed_time": null,
  "max_concurrency": 4,
  "my_effective_roles": ["administrator", "activity_manager", "activity_monitor"],
  "network_use": "normal",
  "non_functional": false,
  "non_functional_endpoint_id": null,
  "owner_id": "22222222-2222-2222-2222-222222222222",
  "owner_string": "nobody@example.com",
  "preferred_concurrency": 2,
  "public": true,
  "subscription_admin_verified": true,
  "subscription_id": "33333333-3333-3333-3333-333333333333"
}`
)

func getEndpointFixture(t *testing.T, doc string) *transfer.Endpoint {
	t.Helper()
	server := testhelpers.NewMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, doc)
	})
	client, err := transfer.NewClient(context.Background(), testhelpers.NewTestConfig(server.URL))
	require.NoError(t, err)
	defer client.Close()
	ep, err := client.GetEndpoint(context.Background(), "ep")
	require.NoError(t, err)
	return ep
}

func TestGetEndpoint_EntityFields(t *testing.T) {
	t.Run("GCSv4 host", func(t *testing.T) {
		ep := getEndpointFixture(t, gcsv4HostFixture)
		assert.Equal(t, "GCSv4_host", ep.EntityType)
		assert.False(t, ep.NonFunctional)
		assert.Empty(t, ep.OwnerID)
	})

	t.Run("GCP mapped collection", func(t *testing.T) {
		ep := getEndpointFixture(t, gcpMappedFixture)
		assert.Equal(t, "GCP_mapped_collection", ep.EntityType)
		assert.Equal(t, "22222222-2222-2222-2222-222222222222", ep.OwnerID)
		assert.Equal(t, "nobody@example.com", ep.Owner)
		assert.False(t, ep.HighAssurance)
		assert.False(t, ep.NonFunctional)
		assert.Equal(t, "33333333-3333-3333-3333-333333333333", ep.SubscriptionID)
	})

	t.Run("GCSv5 endpoint and high-assurance collection", func(t *testing.T) {
		ep := getEndpointFixture(t, `{"id": "gcs-ep", "entity_type": "GCSv5_endpoint",
			"non_functional": true, "high_assurance": false, "owner_id": "gcs-ep-client"}`)
		assert.Equal(t, "GCSv5_endpoint", ep.EntityType)
		assert.True(t, ep.NonFunctional)

		col := getEndpointFixture(t, `{"id": "mapped", "entity_type": "GCSv5_mapped_collection",
			"non_functional": false, "high_assurance": true, "owner_id": "gcs-ep",
			"non_functional_endpoint_id": "gcs-ep"}`)
		assert.Equal(t, "GCSv5_mapped_collection", col.EntityType)
		assert.True(t, col.HighAssurance)
		assert.Equal(t, "gcs-ep", col.OwnerID)
		assert.Equal(t, "gcs-ep", col.NonFunctionalEndpointID)
	})
}
