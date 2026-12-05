// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2025-2026 Scott Friedman and Project Contributors
package transfer

import (
	"encoding/json"
	"strings"
	"time"
)

// Keywords is a list of endpoint keywords. The Transfer API returns keywords as
// either a JSON array or a single comma-separated string depending on the
// endpoint; Keywords unmarshals both into a []string.
type Keywords []string

// UnmarshalJSON accepts either ["a","b"] or "a,b".
func (k *Keywords) UnmarshalJSON(data []byte) error {
	var arr []string
	if err := json.Unmarshal(data, &arr); err == nil {
		*k = arr
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	if s == "" {
		*k = nil
		return nil
	}
	parts := strings.Split(s, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	*k = parts
	return nil
}

// Endpoint represents a Globus Transfer endpoint
type Endpoint struct {
	ID                   string    `json:"id"`
	DisplayName          string    `json:"display_name"`
	Owner                string    `json:"owner_string"`
	Activated            bool      `json:"activated"`
	Public               bool      `json:"public"`
	Description          string    `json:"description,omitempty"`
	Organization         string    `json:"organization,omitempty"`
	Department           string    `json:"department,omitempty"`
	Keywords             Keywords  `json:"keywords,omitempty"`
	MyEffectiveRoles     []string  `json:"my_effective_roles,omitempty"`
	SubscriptionID       string    `json:"subscription_id,omitempty"`
	NetworkUse           string    `json:"network_use,omitempty"`
	MaxConcurrency       int       `json:"max_concurrency,omitempty"`
	PreferredConcurrency int       `json:"preferred_concurrency,omitempty"`
	Created              time.Time `json:"creation_time"`
	LastModified         time.Time `json:"last_modified_time,omitempty"`
	// EntityType is the kind of endpoint or collection: GCSv5_endpoint,
	// GCSv5_mapped_collection, GCSv5_guest_collection, GCP_mapped_collection,
	// GCP_guest_collection, GCSv4_host or GCSv4_share.
	EntityType string `json:"entity_type,omitempty"`
	// OwnerID is the identity ID of the owner (Owner is its username). For a
	// GCSv5 collection it is the ID of the GCS endpoint that hosts it.
	OwnerID string `json:"owner_id,omitempty"`
	// HighAssurance reports whether the endpoint or collection is high
	// assurance.
	HighAssurance bool `json:"high_assurance"`
	// NonFunctional is true for an endpoint that cannot be used for transfers
	// itself, such as a GCSv5 endpoint (its collections are used instead).
	NonFunctional bool `json:"non_functional"`

	// Globus Connect Server v5 fields. Populated for GCSv5 endpoints and
	// collections; null/empty for other entity types. GCSManagerURL is the base
	// URL of the endpoint's GCS Manager API, needed to construct a
	// gcs.CollectionClient. See docs.globus.org Transfer endpoint/collection
	// fields.
	GCSManagerURL             string `json:"gcs_manager_url,omitempty"`
	GCSVersion                string `json:"gcs_version,omitempty"`
	HTTPSServer               string `json:"https_server,omitempty"`
	TLSFTPServer              string `json:"tlsftp_server,omitempty"`
	HostEndpointID            string `json:"host_endpoint_id,omitempty"`
	NonFunctionalEndpointID   string `json:"non_functional_endpoint_id,omitempty"`
	MappedCollectionID        string `json:"mapped_collection_id,omitempty"`
	AuthenticationPolicyID    string `json:"authentication_policy_id,omitempty"`
	AuthenticationTimeoutMins int    `json:"authentication_timeout_mins,omitempty"`
}

// EndpointList represents a paginated list of endpoints
type EndpointList struct {
	DATA_TYPE string     `json:"DATA_TYPE"`
	Data      []Endpoint `json:"DATA"`
	Offset    int        `json:"offset"`
	Limit     int        `json:"limit"`
	Total     int        `json:"total"`
}

// ListEndpointsOptions contains options for listing endpoints
type ListEndpointsOptions struct {
	Filter string
	Limit  int
	Offset int
}

// Transfer represents a transfer task submission
type Transfer struct {
	DATA_TYPE              string         `json:"DATA_TYPE"`
	SubmissionID           string         `json:"submission_id,omitempty"`
	SourceEndpoint         string         `json:"source_endpoint"`
	DestinationEndpoint    string         `json:"destination_endpoint"`
	Label                  string         `json:"label,omitempty"`
	SyncLevel              int            `json:"sync_level,omitempty"`
	VerifyChecksum         bool           `json:"verify_checksum,omitempty"`
	PreserveTimestamp      bool           `json:"preserve_timestamp,omitempty"`
	EncryptData            bool           `json:"encrypt_data,omitempty"`
	DeleteDestinationExtra bool           `json:"delete_destination_extra,omitempty"`
	SkipSourceErrors       bool           `json:"skip_source_errors,omitempty"`
	FailOnQuotaErrors      bool           `json:"fail_on_quota_errors,omitempty"`
	SourceLocalUser        string         `json:"source_local_user,omitempty"`
	DestinationLocalUser   string         `json:"destination_local_user,omitempty"`
	Items                  []TransferItem `json:"DATA"`
	FilterRules            []FilterRule   `json:"filter_rules,omitempty"`
	NotifyOnSucceeded      bool           `json:"notify_on_succeeded,omitempty"`
	NotifyOnFailed         bool           `json:"notify_on_failed,omitempty"`
	NotifyOnInactive       bool           `json:"notify_on_inactive,omitempty"`
	Deadline               string         `json:"deadline,omitempty"`
}

// FilterRule is a transfer filter rule (add via Transfer.FilterRules). method is
// "include" or "exclude"; type is typically "file".
type FilterRule struct {
	DATA_TYPE string `json:"DATA_TYPE"`
	Method    string `json:"method"`
	Name      string `json:"name"`
	Type      string `json:"type,omitempty"`
}

// TransferItem represents a single file/directory to transfer
type TransferItem struct {
	DATA_TYPE         string `json:"DATA_TYPE"`
	SourcePath        string `json:"source_path"`
	DestinationPath   string `json:"destination_path"`
	Recursive         bool   `json:"recursive,omitempty"`
	ExternalChecksum  string `json:"external_checksum,omitempty"`
	ChecksumAlgorithm string `json:"checksum_algorithm,omitempty"`
}

// Delete represents a delete task submission
type Delete struct {
	DATA_TYPE         string       `json:"DATA_TYPE"`
	SubmissionID      string       `json:"submission_id,omitempty"`
	Endpoint          string       `json:"endpoint"`
	Label             string       `json:"label,omitempty"`
	Recursive         bool         `json:"recursive,omitempty"`
	IgnoreMissing     bool         `json:"ignore_missing,omitempty"`
	InterpretGlob     bool         `json:"interpret_globs,omitempty"`
	LocalUser         string       `json:"local_user,omitempty"`
	Items             []DeleteItem `json:"DATA"`
	NotifyOnSucceeded bool         `json:"notify_on_succeeded,omitempty"`
	NotifyOnFailed    bool         `json:"notify_on_failed,omitempty"`
	NotifyOnInactive  bool         `json:"notify_on_inactive,omitempty"`
	Deadline          string       `json:"deadline,omitempty"`
}

// DeleteItem represents a single file/directory to delete
type DeleteItem struct {
	DATA_TYPE string `json:"DATA_TYPE"`
	Path      string `json:"path"`
}

// Task represents a transfer or delete task
type Task struct {
	DATA_TYPE                  string     `json:"DATA_TYPE"`
	TaskID                     string     `json:"task_id"`
	Type                       string     `json:"type"`
	Status                     string     `json:"status"`
	Label                      string     `json:"label,omitempty"`
	SourceEndpoint             string     `json:"source_endpoint,omitempty"`
	DestinationEndpoint        string     `json:"destination_endpoint,omitempty"`
	Endpoint                   string     `json:"endpoint,omitempty"`
	RequestTime                time.Time  `json:"request_time"`
	CompletionTime             time.Time  `json:"completion_time,omitempty"`
	DeadlineTime               time.Time  `json:"deadline,omitempty"`
	BytesTransferred           int64      `json:"bytes_transferred"`
	BytesChecksummed           int64      `json:"bytes_checksummed"`
	FilesTransferred           int        `json:"files_transferred"`
	FilesSkipped               int        `json:"files_skipped"`
	Directories                int        `json:"directories"`
	FatalError                 *TaskError `json:"fatal_error,omitempty"`
	IsOk                       bool       `json:"is_ok"`
	IsPaused                   bool       `json:"is_paused"`
	Owner                      string     `json:"owner_string,omitempty"`
	NiceStatus                 string     `json:"nice_status,omitempty"`
	NiceStatusShortDescription string     `json:"nice_status_short_description,omitempty"`
	NiceStatusDetails          string     `json:"nice_status_details,omitempty"`
}

// TaskError represents an error that occurred during a task
type TaskError struct {
	Code        string `json:"code"`
	Description string `json:"description"`
	Details     string `json:"details,omitempty"`
}

// TaskSubmitResponse represents the response from submitting a task
type TaskSubmitResponse struct {
	DATA_TYPE    string `json:"DATA_TYPE"`
	Code         string `json:"code"`
	Message      string `json:"message"`
	RequestID    string `json:"request_id"`
	Resource     string `json:"resource"`
	TaskID       string `json:"task_id"`
	SubmissionID string `json:"submission_id"`
}

// TaskCancelResponse represents the response from canceling a task
type TaskCancelResponse struct {
	DATA_TYPE string `json:"DATA_TYPE"`
	Code      string `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
	Resource  string `json:"resource"`
}

// TaskList represents a paginated list of tasks
type TaskList struct {
	DATA_TYPE string `json:"DATA_TYPE"`
	Data      []Task `json:"DATA"`
	Offset    int    `json:"offset"`
	Limit     int    `json:"limit"`
	Total     int    `json:"total"`
}

// ListTasksOptions contains options for listing tasks. FilterStatus and OrderBy
// are comma-joined into single query params.
type ListTasksOptions struct {
	Filter       string
	FilterStatus []string
	OrderBy      []string
	Limit        int
	Offset       int
}

// DirectoryEntry represents a file or directory in a listing
type DirectoryEntry struct {
	DATA_TYPE    string    `json:"DATA_TYPE"`
	Name         string    `json:"name"`
	Type         string    `json:"type"` // "file" or "dir"
	Size         int64     `json:"size"`
	LastModified time.Time `json:"last_modified"`
	Permissions  string    `json:"permissions,omitempty"`
	User         string    `json:"user,omitempty"`
	Group        string    `json:"group,omitempty"`
	LinkTarget   string    `json:"link_target,omitempty"`
}

// DirectoryListing represents the contents of a directory
type DirectoryListing struct {
	DATA_TYPE    string           `json:"DATA_TYPE"`
	Path         string           `json:"path"`
	Endpoint     string           `json:"endpoint"`
	Data         []DirectoryEntry `json:"DATA"`
	AbsolutePath string           `json:"absolute_path,omitempty"`
	Offset       int              `json:"offset"`
	Limit        int              `json:"limit"`
	Total        int              `json:"total"`
}

// ListDirectoryOptions contains options for listing directory contents.
type ListDirectoryOptions struct {
	ShowHidden bool
	Limit      int
	Offset     int
	OrderBy    []string // comma-joined into a single orderby param
	Filter     string   // e.g. "name:~*.txt"
	LocalUser  string
}

// OperationResponse represents the response from an operation (mkdir, rename, etc.)
type OperationResponse struct {
	DATA_TYPE string `json:"DATA_TYPE"`
	Code      string `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
	Resource  string `json:"resource"`
}

// Tunnel represents a Globus Streams tunnel.
// Added in Python SDK v4.3.0.
type Tunnel struct {
	ID string `json:"id"`
	// Label is attributes.label.
	Label string `json:"label,omitempty"`
	// Deprecated: DisplayName mirrors Label (the wire attribute is "label");
	// use Label.
	DisplayName string `json:"display_name,omitempty"`
	// Owner is the owning identity ID (relationships.owner).
	Owner string `json:"owner,omitempty"`
	// State is the machine-readable lifecycle state (attributes.state), e.g.
	// "AWAITING_LISTENER"; Status is its human-readable description.
	State string `json:"state,omitempty"`
	// ListenerAccessPointID / InitiatorAccessPointID are the stream access
	// points from relationships.listener / relationships.initiator.
	ListenerAccessPointID  string `json:"listener_access_point_id,omitempty"`
	InitiatorAccessPointID string `json:"initiator_access_point_id,omitempty"`
	ListenerIPAddress      string `json:"listener_ip_address,omitempty"`
	ListenerPort           *int   `json:"listener_port,omitempty"`
	InitiatorIPAddress     string `json:"initiator_ip_address,omitempty"`
	InitiatorPort          *int   `json:"initiator_port,omitempty"`
	LifetimeMins           *int   `json:"lifetime_mins,omitempty"`
	Restartable            bool   `json:"restartable,omitempty"`
	SubmissionID           string `json:"submission_id,omitempty"`
	// Relationships holds every to-one JSON:API relationship by name
	// (listener, initiator, owner, ...).
	Relationships map[string]JSONAPIRelationship `json:"relationships,omitempty"`
	// SourceEndpointID, SourcePath, UpdatedAt and ExpiresAt are not part of
	// the /v2/tunnels wire shape and are left empty by the client.
	SourceEndpointID string `json:"source_endpoint_id,omitempty"`
	SourcePath       string `json:"source_path,omitempty"`
	Status           string `json:"status,omitempty"`
	// CreatedAt is parsed from attributes.created_time (zone-less, read as UTC).
	CreatedAt *time.Time             `json:"created_at,omitempty"`
	UpdatedAt *time.Time             `json:"updated_at,omitempty"`
	ExpiresAt *time.Time             `json:"expires_at,omitempty"`
	Metadata  map[string]interface{} `json:"metadata,omitempty"`
}

// TunnelList represents a paginated list of tunnels
type TunnelList struct {
	Tunnels []Tunnel `json:"DATA"`
	Total   int      `json:"total,omitempty"`
	HasMore bool     `json:"has_next_page,omitempty"`
	Marker  string   `json:"next_marker,omitempty"`
}

// TunnelCreate holds the fields for creating a tunnel. It is a flat Go-facing
// type; CreateTunnel serializes it to the JSON:API document upstream expects
// (data.type=Tunnel, relationships.listener/initiator -> StreamAccessPoint ids,
// attributes.{label,submission_id,restartable,lifetime_mins,...}).
type TunnelCreate struct {
	ListenerStreamAccessPoint  string `json:"-"`
	InitiatorStreamAccessPoint string `json:"-"`
	Label                      string `json:"-"`
	ListenerPort               *int   `json:"-"`
	ListenerIPAddress          string `json:"-"`
	SubmissionID               string `json:"-"`
	LifetimeMins               *int   `json:"-"`
	Restartable                *bool  `json:"-"`
}

// tunnelJSONAPI is the JSON:API request document for tunnel create/update.
type tunnelJSONAPI struct {
	Data tunnelJSONAPIData `json:"data"`
}

type tunnelJSONAPIData struct {
	Type          string                 `json:"type"`
	Relationships map[string]jsonAPIRel  `json:"relationships,omitempty"`
	Attributes    map[string]interface{} `json:"attributes"`
}

type jsonAPIRel struct {
	Data jsonAPIRelData `json:"data"`
}

type jsonAPIRelData struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

// TunnelUpdate holds the mutable tunnel fields (JSON:API attributes).
type TunnelUpdate struct {
	Label             string `json:"-"`
	ListenerPort      *int   `json:"-"`
	ListenerIPAddress string `json:"-"`
	// State requests a lifecycle change, sent as attributes.state; e.g.
	// "STOPPING" stops a tunnel (what `globus streams tunnel stop` sends).
	// Omitted when empty.
	State string `json:"-"`
}

// ListTunnelsOptions contains options for listing tunnels
type ListTunnelsOptions struct {
	Limit  int
	Marker string
}

// StreamAccessPoint represents a Globus Stream Access Point.
// Added in Python SDK v4.3.0.
type StreamAccessPoint struct {
	ID              string   `json:"id"`
	DisplayName     string   `json:"display_name,omitempty"`
	AdvertisedOwner string   `json:"advertised_owner,omitempty"`
	ContactEmail    string   `json:"contact_email,omitempty"`
	ContactInfo     string   `json:"contact_info,omitempty"`
	Department      string   `json:"department,omitempty"`
	Description     string   `json:"description,omitempty"`
	InfoLink        string   `json:"info_link,omitempty"`
	Organization    string   `json:"organization,omitempty"`
	Keywords        Keywords `json:"keywords,omitempty"`
	TLSFTPServer    string   `json:"tlsftp_server,omitempty"`
	// Relationships holds every to-one JSON:API relationship by name.
	Relationships map[string]JSONAPIRelationship `json:"relationships,omitempty"`
	// EndpointID is the host endpoint (relationships.host_endpoint).
	EndpointID string `json:"endpoint_id,omitempty"`
	// TunnelID, Path, AccessURL and ExpiresAt are not part of the
	// /v2/stream_access_points wire shape and are left empty by the client.
	TunnelID  string                 `json:"tunnel_id,omitempty"`
	Path      string                 `json:"path,omitempty"`
	AccessURL string                 `json:"access_url,omitempty"`
	ExpiresAt *time.Time             `json:"expires_at,omitempty"`
	Metadata  map[string]interface{} `json:"metadata,omitempty"`
}

// TunnelEvent represents an event associated with a tunnel.
// Added in Python SDK v4.4.0.
type TunnelEvent struct {
	ID          string `json:"id"` // JSON:API id (an integer on the wire, normalised to a string)
	TunnelID    string `json:"tunnel_id"`
	Code        string `json:"code"`
	Description string `json:"description,omitempty"`
	// DetailText is the event's human-readable attributes.details string.
	DetailText string `json:"detail_text,omitempty"`
	// IsError mirrors attributes.is_error.
	IsError bool `json:"is_error,omitempty"`
	// Details holds the event's full raw JSON:API attributes map (code,
	// description, details, is_error, time, and any future keys).
	Details map[string]interface{} `json:"details,omitempty"`
	// OccurredAt is parsed from attributes.time, which Transfer sends without
	// a timezone; it is interpreted as UTC. Nil when absent or unparseable.
	OccurredAt *time.Time `json:"occurred_at,omitempty"`
}

// TunnelEventList represents a paginated list of tunnel events
type TunnelEventList struct {
	Events  []TunnelEvent `json:"DATA"`
	Total   int           `json:"total,omitempty"`
	HasMore bool          `json:"has_next_page,omitempty"`
	Marker  string        `json:"next_marker,omitempty"`
}

// ListTunnelEventsOptions contains options for listing tunnel events
type ListTunnelEventsOptions struct {
	Limit  int
	Marker string
}

// StreamAccessPointList is a list of stream access points.
type StreamAccessPointList struct {
	DATA_TYPE string              `json:"DATA_TYPE"`
	Data      []StreamAccessPoint `json:"DATA"`
}
