// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2025-2026 Scott Friedman and Project Contributors
package groups

import (
	"sort"
	"strings"
	"time"
)

// Group represents a Globus group
type Group struct {
	ID                    string                 `json:"id"`
	Name                  string                 `json:"name"`
	Description           string                 `json:"description"`
	ParentID              string                 `json:"parent_id,omitempty"`
	IdentityID            string                 `json:"identity_id"`
	MemberCount           int                    `json:"member_count"`
	IsGroupAdmin          bool                   `json:"is_group_admin"`
	IsMember              bool                   `json:"is_member"`
	Created               time.Time              `json:"created"`
	LastUpdated           time.Time              `json:"last_updated"`
	PublicGroup           bool                   `json:"public_group"`
	RequiresSignAgreement bool                   `json:"requires_sign_agreement"`
	SignAgreementMessage  string                 `json:"sign_agreement_message,omitempty"`
	Policies              map[string]interface{} `json:"policies,omitempty"`
	EnforceProvisionRules bool                   `json:"enforce_provision_rules,omitempty"`
	// GroupType is "regular" or "plus" (a subscription-associated group).
	GroupType string `json:"group_type,omitempty"`
	// SubscriptionID is set for groups tied to a Globus subscription; null
	// (empty) otherwise.
	SubscriptionID string `json:"subscription_id,omitempty"`
	// SubscriptionInfo describes the subscription for a group with a
	// SubscriptionID; nil when subscription_info is null or absent.
	SubscriptionInfo *SubscriptionInfo `json:"subscription_info,omitempty"`
	// EnforceSession reports strict session enforcement (Python CLI's
	// "Session Enforcement: strict").
	EnforceSession bool `json:"enforce_session"`
	// SessionLimit is the group's session limit in seconds.
	SessionLimit int `json:"session_limit,omitempty"`
	// SessionTimeouts is the session_timeouts document, passed through as
	// returned (often empty).
	SessionTimeouts map[string]interface{} `json:"session_timeouts,omitempty"`
	// TermsAndConditions is the group's terms and conditions text; empty when
	// it has none.
	TermsAndConditions string `json:"terms_and_conditions,omitempty"`
	// Memberships is populated only when a group is fetched with
	// include=memberships; the Groups API has no separate members endpoint.
	Memberships []Member `json:"memberships,omitempty"`
	// MyMemberships holds the caller's own membership(s) in the group, populated
	// only with include=my_memberships. Each entry carries the caller's Role
	// (member/manager/admin) — the only way to distinguish manager from member,
	// since the Group-level IsGroupAdmin/IsMember bools cannot.
	MyMemberships []Member `json:"my_memberships,omitempty"`
}

// SubscriptionInfo is a group's subscription_info document. A group fetched
// with GetGroup carries every field; GetGroupBySubscriptionID returns only
// IsHighAssurance, IsBAA and Connectors.
type SubscriptionInfo struct {
	Name            string `json:"name,omitempty"`
	SubscriberName  string `json:"subscriber_name,omitempty"`
	IsHighAssurance bool   `json:"is_high_assurance"`
	IsBAA           bool   `json:"is_baa"`
	// Connectors maps a connector ID to its flags under this subscription.
	Connectors map[string]SubscriptionConnector `json:"connectors,omitempty"`
}

// SubscriptionConnector is one entry of SubscriptionInfo.Connectors.
type SubscriptionConnector struct {
	IsHA  bool `json:"is_ha"`
	IsBAA bool `json:"is_baa"`
}

// GroupSubscriptionInfo is the response to GetGroupBySubscriptionID
// (GET /subscription_info/{subscription_id}): the ID of the group that
// provides the subscription and the subscription's (restricted) info. Fetch
// the group itself with GetGroup(GroupID).
type GroupSubscriptionInfo struct {
	GroupID          string            `json:"group_id"`
	SubscriptionID   string            `json:"subscription_id"`
	SubscriptionInfo *SubscriptionInfo `json:"subscription_info,omitempty"`
}

// GroupCreate represents the data needed to create a new group
type GroupCreate struct {
	Name                  string                 `json:"name"`
	Description           string                 `json:"description,omitempty"`
	ParentID              string                 `json:"parent_id,omitempty"`
	PublicGroup           bool                   `json:"public_group,omitempty"`
	RequiresSignAgreement bool                   `json:"requires_sign_agreement,omitempty"`
	SignAgreementMessage  string                 `json:"sign_agreement_message,omitempty"`
	EnforceProvisionRules bool                   `json:"enforce_provision_rules,omitempty"`
	Policies              map[string]interface{} `json:"policies,omitempty"`
}

// GroupUpdate represents the data to update in a group
type GroupUpdate struct {
	Name                  string                 `json:"name,omitempty"`
	Description           string                 `json:"description,omitempty"`
	ParentID              string                 `json:"parent_id,omitempty"`
	PublicGroup           *bool                  `json:"public_group,omitempty"`
	RequiresSignAgreement *bool                  `json:"requires_sign_agreement,omitempty"`
	SignAgreementMessage  string                 `json:"sign_agreement_message,omitempty"`
	EnforceProvisionRules *bool                  `json:"enforce_provision_rules,omitempty"`
	Policies              map[string]interface{} `json:"policies,omitempty"`
}

// GetGroupOptions controls GetGroup. Include is comma-joined into a single
// `include` query param (allowed: memberships, my_memberships, policies,
// allowed_actions, child_ids).
type GetGroupOptions struct {
	Include []string
}

// GetMyGroupsOptions controls GetMyGroupsWithOptions. Statuses filters by
// membership status; Include is comma-joined into the `include` query param.
// Use include=my_memberships to populate each group's MyMemberships (and thus
// the caller's role).
type GetMyGroupsOptions struct {
	Statuses []string
	Include  []string
}

// Member represents a group membership entry, as embedded in a group document
// fetched with include=memberships or my_memberships, and as returned for each
// action by BatchMembershipAction. The Groups API has no standalone member
// resource; role is a string (member/manager/admin), not a role ID.
type Member struct {
	// GroupID is the group the membership belongs to.
	GroupID        string    `json:"group_id,omitempty"`
	IdentityID     string    `json:"identity_id"`
	Username       string    `json:"username"`
	Email          string    `json:"email"`
	Status         string    `json:"status"`
	Role           string    `json:"role"`
	Name           string    `json:"name,omitempty"`
	Organization   string    `json:"organization,omitempty"`
	JoinedDate     time.Time `json:"joined_date,omitempty"`
	LastUpdateDate time.Time `json:"last_update_date,omitempty"`

	// StatusReason is the reason given for the membership's status, if any.
	StatusReason string `json:"status_reason,omitempty"`
	// InviteEmailAddress is the address an invitation was sent to.
	InviteEmailAddress string `json:"invite_email_address,omitempty"`
	// InviteTime is when the member was invited; zero if never invited.
	InviteTime time.Time `json:"invite_time,omitempty"`
	// Updated is when the membership last changed.
	Updated time.Time `json:"updated,omitempty"`
	// MembershipFields holds the custom fields the group's policy requires
	// of members, keyed by field name.
	MembershipFields map[string]interface{} `json:"membership_fields,omitempty"`
}

// Group role constants. Role is a string attribute on a membership.
const (
	RoleMember  = "member"
	RoleManager = "manager"
	RoleAdmin   = "admin"
)

// MemberID identifies a member by identity for batch actions that need no role.
type MemberID struct {
	IdentityID string `json:"identity_id"`
}

// MemberWithRole identifies a member and a role for add/invite/change_role
// batch actions.
type MemberWithRole struct {
	IdentityID string `json:"identity_id"`
	Role       string `json:"role"`
}

// BatchMembershipActions is the request body for BatchMembershipAction. Each
// non-empty key names a membership action to apply in a single POST.
type BatchMembershipActions struct {
	Accept      []MemberID       `json:"accept,omitempty"`
	Add         []MemberWithRole `json:"add,omitempty"`
	Approve     []MemberID       `json:"approve,omitempty"`
	ChangeRole  []MemberWithRole `json:"change_role,omitempty"`
	Decline     []MemberID       `json:"decline,omitempty"`
	Invite      []MemberWithRole `json:"invite,omitempty"`
	Join        []MemberID       `json:"join,omitempty"`
	Leave       []MemberID       `json:"leave,omitempty"`
	Reject      []MemberID       `json:"reject,omitempty"`
	Remove      []MemberID       `json:"remove,omitempty"`
	RequestJoin []MemberID       `json:"request_join,omitempty"`
}

// BatchMembershipResult is the response to BatchMembershipAction
// (POST /groups/{id}). Each action key holds the membership records the action
// produced. Groups reports a rejected action as HTTP 200 with an empty or
// absent result list and per-identity entries under Errors[action], so check
// Err (or Errors) as well as the error returned by BatchMembershipAction. A
// batch can partly succeed: some identities appear in an action's result list
// and others under Errors for the same action.
type BatchMembershipResult struct {
	Accept      []Member `json:"accept,omitempty"`
	Add         []Member `json:"add,omitempty"`
	Approve     []Member `json:"approve,omitempty"`
	ChangeRole  []Member `json:"change_role,omitempty"`
	Decline     []Member `json:"decline,omitempty"`
	Invite      []Member `json:"invite,omitempty"`
	Join        []Member `json:"join,omitempty"`
	Leave       []Member `json:"leave,omitempty"`
	Reject      []Member `json:"reject,omitempty"`
	Remove      []Member `json:"remove,omitempty"`
	RequestJoin []Member `json:"request_join,omitempty"`
	// Errors maps an action key (e.g. "add") to the identities the action
	// could not be applied to.
	Errors map[string][]MembershipActionError `json:"errors,omitempty"`
}

// MembershipActionError is one entry of BatchMembershipResult.Errors: an
// identity a batch membership action failed for.
type MembershipActionError struct {
	Code       string `json:"code"`
	Detail     string `json:"detail"`
	IdentityID string `json:"identity_id"`
}

// Results returns the membership records for an action key as sent in
// BatchMembershipActions ("accept", "add", "approve", "change_role",
// "decline", "invite", "join", "leave", "reject", "remove", "request_join"),
// or nil for an unknown key.
func (r *BatchMembershipResult) Results(action string) []Member {
	if r == nil {
		return nil
	}
	switch action {
	case "accept":
		return r.Accept
	case "add":
		return r.Add
	case "approve":
		return r.Approve
	case "change_role":
		return r.ChangeRole
	case "decline":
		return r.Decline
	case "invite":
		return r.Invite
	case "join":
		return r.Join
	case "leave":
		return r.Leave
	case "reject":
		return r.Reject
	case "remove":
		return r.Remove
	case "request_join":
		return r.RequestJoin
	}
	return nil
}

// Err returns a *BatchMembershipError holding the actions that reported
// errors, or nil if Errors has no entries. The result lists may still hold
// the memberships the batch did apply.
func (r *BatchMembershipResult) Err() error {
	if r == nil {
		return nil
	}
	failed := make(map[string][]MembershipActionError)
	for action, errs := range r.Errors {
		if len(errs) > 0 {
			failed[action] = errs
		}
	}
	if len(failed) == 0 {
		return nil
	}
	return &BatchMembershipError{Errors: failed}
}

// BatchMembershipError is the error BatchMembershipResult.Err returns when
// Groups reported per-identity failures for one or more actions.
type BatchMembershipError struct {
	// Errors maps each failed action key to its non-empty error list.
	Errors map[string][]MembershipActionError
}

// Error lists each failure as "action: detail [code] (identity_id)", sorted
// by action.
func (e *BatchMembershipError) Error() string {
	actions := make([]string, 0, len(e.Errors))
	for action := range e.Errors {
		actions = append(actions, action)
	}
	sort.Strings(actions)

	var parts []string
	for _, action := range actions {
		for _, f := range e.Errors[action] {
			msg := action + ":"
			if f.Detail != "" {
				msg += " " + f.Detail
			}
			if f.Code != "" {
				msg += " [" + f.Code + "]"
			}
			if f.IdentityID != "" {
				msg += " (" + f.IdentityID + ")"
			}
			parts = append(parts, msg)
		}
	}
	return "groups batch membership action failed: " + strings.Join(parts, "; ")
}

// GroupPolicies represents the policy settings for a group (GET/PUT
// /groups/{id}/policies). Fields match the Groups API exactly.
type GroupPolicies struct {
	IsHighAssurance                bool     `json:"is_high_assurance"`
	GroupVisibility                string   `json:"group_visibility"`         // authenticated | private
	GroupMembersVisibility         string   `json:"group_members_visibility"` // members | managers
	JoinRequests                   bool     `json:"join_requests"`
	SignupFields                   []string `json:"signup_fields"`
	AuthenticationAssuranceTimeout *int     `json:"authentication_assurance_timeout,omitempty"`
}

// SubscriptionAdminVerified is the response to SetSubscriptionAdminVerified
// (PUT /groups/{id}/subscription_admin_verified). SubscriptionAdminVerifiedID
// is nil (JSON null) when the verification was cleared.
type SubscriptionAdminVerified struct {
	GroupID                     string  `json:"group_id"`
	SubscriptionAdminVerifiedID *string `json:"subscription_admin_verified_id"`
}
