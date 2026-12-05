// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2025-2026 Scott Friedman and Project Contributors
package groups_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/scttfrdmn/globus-go-sdk/v4/pkg/services/groups"
)

// Response fixtures from upstream globus-sdk-python 4.10.0
// src/globus_sdk/testing/data/groups/{set_subscription_admin_verified,
// set_group_policies}.py (issue #90), with fixed IDs for upstream's uuid1().
const (
	setGroupID = "d3974728-6458-11e4-b72d-123139141556"

	setSubscriptionAdminVerifiedFixture = `{
  "group_id": "` + setGroupID + `",
  "subscription_admin_verified_id": "` + subID + `"
}`

	setGroupPoliciesFixture = `{
  "is_high_assurance": false,
  "authentication_assurance_timeout": 28800,
  "group_visibility": "private",
  "group_members_visibility": "managers",
  "join_requests": false,
  "signup_fields": ["address1"]
}`
)

func TestSetSubscriptionAdminVerified_ReturnsResponse(t *testing.T) {
	c := serveJSON(t, setSubscriptionAdminVerifiedFixture, func(r *http.Request) {
		assert.Equal(t, http.MethodPut, r.Method)
		assert.Equal(t, "/v2/groups/"+setGroupID+"/subscription_admin_verified", r.URL.Path)
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		assert.JSONEq(t, `{"subscription_admin_verified_id": "`+subID+`"}`, string(body))
	})

	id := subID
	res, err := c.SetSubscriptionAdminVerified(context.Background(), setGroupID, &id)
	require.NoError(t, err)
	assert.Equal(t, setGroupID, res.GroupID)
	require.NotNil(t, res.SubscriptionAdminVerifiedID)
	assert.Equal(t, subID, *res.SubscriptionAdminVerifiedID)

	// A cleared verification re-encodes as JSON null, as the service sent it.
	out, err := json.Marshal(&groups.SubscriptionAdminVerified{GroupID: setGroupID})
	require.NoError(t, err)
	assert.JSONEq(t, `{"group_id": "`+setGroupID+`", "subscription_admin_verified_id": null}`, string(out))
}

func TestSetGroupPolicies(t *testing.T) {
	t.Run("validation", func(t *testing.T) {
		c := serveJSON(t, "{}", func(r *http.Request) { t.Error("unexpected request") })
		_, err := c.SetGroupPolicies(context.Background(), "", &groups.GroupPolicies{})
		require.Error(t, err)
		_, err = c.SetGroupPolicies(context.Background(), setGroupID, nil)
		require.Error(t, err)
	})

	t.Run("returns the stored policies", func(t *testing.T) {
		c := serveJSON(t, setGroupPoliciesFixture, func(r *http.Request) {
			assert.Equal(t, http.MethodPut, r.Method)
			assert.Equal(t, "/v2/groups/"+setGroupID+"/policies", r.URL.Path)
		})
		timeout := 28800
		res, err := c.SetGroupPolicies(context.Background(), setGroupID, &groups.GroupPolicies{
			GroupVisibility:                "private",
			GroupMembersVisibility:         "managers",
			SignupFields:                   []string{"address1"},
			AuthenticationAssuranceTimeout: &timeout,
		})
		require.NoError(t, err)
		assert.False(t, res.IsHighAssurance)
		require.NotNil(t, res.AuthenticationAssuranceTimeout)
		assert.Equal(t, 28800, *res.AuthenticationAssuranceTimeout)
		assert.Equal(t, "private", res.GroupVisibility)
		assert.Equal(t, "managers", res.GroupMembersVisibility)
		assert.False(t, res.JoinRequests)
		assert.Equal(t, []string{"address1"}, res.SignupFields)
	})
}
