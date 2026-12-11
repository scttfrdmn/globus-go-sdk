// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2025-2026 Scott Friedman and Project Contributors
package gcs_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/scttfrdmn/globus-go-sdk/v4/pkg/services/gcs"
)

func TestDefaultConnectorTable(t *testing.T) {
	all := gcs.DefaultConnectorTable().Connectors()
	require.Len(t, all, 15)
	assert.Equal(t, gcs.ConnectorActiveScale, all[0])
	assert.Equal(t, gcs.ConnectorGfarm, all[6]) // added in upstream 4.11.0
	assert.Equal(t, gcs.ConnectorS3, all[14])

	seenNames := map[string]bool{}
	seenIDs := map[string]bool{}
	for _, c := range all {
		assert.False(t, seenNames[c.Name], "duplicate name %s", c.Name)
		assert.False(t, seenIDs[c.ConnectorID], "duplicate id %s", c.ConnectorID)
		seenNames[c.Name], seenIDs[c.ConnectorID] = true, true

		got, ok := gcs.LookupConnector(c.ConnectorID)
		assert.True(t, ok, c.Name)
		assert.Equal(t, c, got)
	}

	// Connectors returns a copy.
	all[0].Name = "changed"
	assert.Equal(t, "ActiveScale", gcs.DefaultConnectorTable().Connectors()[0].Name)
}

// TestLookupConnector follows the upstream ConnectorTable doctests.
func TestLookupConnector(t *testing.T) {
	azure := gcs.Connector{Name: "Azure Blob", ConnectorID: "9436da0c-a444-11eb-af93-12704e0d6a4d"}
	assert.Equal(t, azure, gcs.ConnectorAzureBlob)

	for _, in := range []string{
		"Azure Blob", "azure-blob", "AZURE_BLOB", "  azure _- blob  ",
		"9436da0c-a444-11eb-af93-12704e0d6a4d", "9436DA0C-A444-11EB-AF93-12704E0D6A4D",
	} {
		got, ok := gcs.LookupConnector(in)
		assert.True(t, ok, in)
		assert.Equal(t, azure, got, in)
	}

	for _, in := range []string{"Google Drive", "google-drive", "gOOgle_dRiVe"} {
		got, ok := gcs.LookupConnector(in)
		assert.True(t, ok, in)
		assert.Equal(t, gcs.ConnectorGoogleDrive, got, in)
	}

	for _, in := range []string{"", "nope", "Google", "00000000-0000-0000-0000-000000000000"} {
		_, ok := gcs.LookupConnector(in)
		assert.False(t, ok, in)
	}
}

func TestConnectorTableExtend(t *testing.T) {
	base := gcs.DefaultConnectorTable()
	ext := base.Extend("Star Trek Transporter", "0b19772d-729a-4c8f-93e1-59d5778cecf3")

	got, ok := ext.Lookup("star-trek-transporter")
	require.True(t, ok)
	assert.Equal(t, "Star Trek Transporter", got.Name)
	assert.Equal(t, "0b19772d-729a-4c8f-93e1-59d5778cecf3", got.ConnectorID)

	got, ok = ext.Lookup("0b19772d-729a-4c8f-93e1-59d5778cecf3")
	require.True(t, ok)
	assert.Equal(t, "Star Trek Transporter", got.Name)

	_, ok = ext.Lookup("POSIX")
	assert.True(t, ok, "extended table keeps the built-in connectors")
	assert.Len(t, ext.Connectors(), 16)

	_, ok = base.Lookup("Star Trek Transporter")
	assert.False(t, ok, "Extend does not modify the receiver")
	assert.Len(t, base.Connectors(), 15)

	var empty gcs.ConnectorTable
	_, ok = empty.Lookup("POSIX")
	assert.False(t, ok)
	assert.Len(t, empty.Extend("X", "x-id").Connectors(), 1)
}
