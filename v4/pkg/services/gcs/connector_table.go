// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2025-2026 Scott Friedman and Project Contributors
package gcs

import (
	"regexp"
	"strings"
)

// Connector describes a Globus Connect Server connector: its display name and
// connector ID (the connector_id of storage gateways, collections and user
// credentials).
type Connector struct {
	Name        string
	ConnectorID string
}

// The connectors known to globus-sdk-python 4.11.0's ConnectorTable.
var (
	ConnectorActiveScale        = Connector{Name: "ActiveScale", ConnectorID: "7251f6c8-93c9-11eb-95ba-12704e0d6a4d"}
	ConnectorAzureBlob          = Connector{Name: "Azure Blob", ConnectorID: "9436da0c-a444-11eb-af93-12704e0d6a4d"}
	ConnectorBlackPearl         = Connector{Name: "BlackPearl", ConnectorID: "7e3f3f5e-350c-4717-891a-2f451c24b0d4"}
	ConnectorBox                = Connector{Name: "Box", ConnectorID: "7c100eae-40fe-11e9-95a3-9cb6d0d9fd63"}
	ConnectorCeph               = Connector{Name: "Ceph", ConnectorID: "1b6374b0-f6a4-4cf7-a26f-f262d9c6ca72"}
	ConnectorDropbox            = Connector{Name: "Dropbox", ConnectorID: "49b00fd6-63f1-48ae-b27f-d8af4589f876"}
	ConnectorGfarm              = Connector{Name: "Gfarm", ConnectorID: "2aba8e4c-38ae-4658-a090-6278bba95a29"}
	ConnectorGoogleCloudStorage = Connector{Name: "Google Cloud Storage", ConnectorID: "56366b96-ac98-11e9-abac-9cb6d0d9fd63"}
	ConnectorGoogleDrive        = Connector{Name: "Google Drive", ConnectorID: "976cf0cf-78c3-4aab-82d2-7c16adbcc281"}
	ConnectorHPSS               = Connector{Name: "HPSS", ConnectorID: "fb656a17-0f69-4e59-95ff-d0a62ca7bdf5"}
	ConnectorIRODS              = Connector{Name: "iRODS", ConnectorID: "e47b6920-ff57-11ea-8aaa-000c297ab3c2"}
	ConnectorPOSIX              = Connector{Name: "POSIX", ConnectorID: "145812c8-decc-41f1-83cf-bb2a85a2a70b"}
	ConnectorPOSIXStaging       = Connector{Name: "POSIX Staging", ConnectorID: "052be037-7dda-4d20-b163-3077314dc3e6"}
	ConnectorOneDrive           = Connector{Name: "OneDrive", ConnectorID: "28ef55da-1f97-11eb-bdfd-12704e0d6a4d"}
	ConnectorS3                 = Connector{Name: "S3", ConnectorID: "7643e831-5f6c-4b47-a07f-8ee90f401d23"}
)

// defaultConnectors is the built-in table, in upstream order.
func defaultConnectors() []Connector {
	return []Connector{
		ConnectorActiveScale,
		ConnectorAzureBlob,
		ConnectorBlackPearl,
		ConnectorBox,
		ConnectorCeph,
		ConnectorDropbox,
		ConnectorGfarm,
		ConnectorGoogleCloudStorage,
		ConnectorGoogleDrive,
		ConnectorHPSS,
		ConnectorIRODS,
		ConnectorPOSIX,
		ConnectorPOSIXStaging,
		ConnectorOneDrive,
		ConnectorS3,
	}
}

// ConnectorTable is a list of connectors that can be looked up by name or ID,
// like globus-sdk-python's ConnectorTable. Use DefaultConnectorTable for the
// built-in connectors and Extend to add others. The zero value is an empty
// table.
type ConnectorTable struct {
	connectors []Connector
}

// DefaultConnectorTable returns a table of the built-in connectors.
func DefaultConnectorTable() *ConnectorTable {
	return &ConnectorTable{connectors: defaultConnectors()}
}

// Connectors returns a copy of the table's connectors, in order.
func (t *ConnectorTable) Connectors() []Connector {
	return append([]Connector(nil), t.connectors...)
}

// Lookup finds a connector by name or connector ID. Names are matched
// case-insensitively, and spaces, dashes and underscores are equivalent, so
// "Google Drive", "google-drive" and "gOOgle_dRiVe" all match. IDs are matched
// case-insensitively. ok is false if nothing matches.
func (t *ConnectorTable) Lookup(nameOrID string) (connector Connector, ok bool) {
	normalized := normalizeConnectorName(nameOrID)
	for _, c := range t.connectors {
		if normalized == strings.ToLower(c.ConnectorID) || normalized == normalizeConnectorName(c.Name) {
			return c, true
		}
	}
	return Connector{}, false
}

// Extend returns a new table with the given connector appended; t is not
// modified.
func (t *ConnectorTable) Extend(name, connectorID string) *ConnectorTable {
	connectors := make([]Connector, 0, len(t.connectors)+1)
	connectors = append(connectors, t.connectors...)
	connectors = append(connectors, Connector{Name: name, ConnectorID: connectorID})
	return &ConnectorTable{connectors: connectors}
}

// LookupConnector looks nameOrID up in the built-in connector table; see
// ConnectorTable.Lookup.
func LookupConnector(nameOrID string) (Connector, bool) {
	return DefaultConnectorTable().Lookup(nameOrID)
}

var connectorNameSeparators = regexp.MustCompile(`[_\- ]+`)

// normalizeConnectorName trims s, collapses runs of spaces, dashes and
// underscores into one dash, and lowercases it, like upstream _normalize_name.
func normalizeConnectorName(s string) string {
	return strings.ToLower(connectorNameSeparators.ReplaceAllString(strings.TrimSpace(s), "-"))
}
