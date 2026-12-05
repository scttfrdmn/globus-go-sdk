// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2025-2026 Scott Friedman and Project Contributors
package groups_test

import (
	"context"
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/scttfrdmn/globus-go-sdk/v4/pkg/services/groups"
	"github.com/scttfrdmn/globus-go-sdk/v4/pkg/testhelpers"
)

// Fixtures from upstream globus-sdk-python 4.10.0
// src/globus_sdk/testing/data/groups/{_common,get_group_by_subscription_id}.py
// (issue #89). Upstream generates the IDs with uuid1() at import time; fixed
// IDs stand in for them here.
const (
	subGroupID = "5e8f6a3a-9b1d-11ee-8c90-0242ac120002"
	subID      = "6a1c2e4e-9b1d-11ee-8c90-0242ac120002"

	// getGroupBySubscriptionIDFixture is the restricted subscription_info
	// that GET /v2/subscription_info/{id} returns.
	getGroupBySubscriptionIDFixture = `{
  "group_id": "` + subGroupID + `",
  "subscription_id": "` + subID + `",
  "subscription_info": {
    "is_high_assurance": true,
    "is_baa": false,
    "connectors": {
      "052be037-7dda-4d20-b163-3077314dc3e6": {"is_ha": true, "is_baa": false},
      "1b6374b0-f6a4-4cf7-a26f-f262d9c6ca72": {"is_ha": true, "is_baa": false},
      "28ef55da-1f97-11eb-bdfd-12704e0d6a4d": {"is_ha": true, "is_baa": false},
      "49b00fd6-63f1-48ae-b27f-d8af4589f876": {"is_ha": true, "is_baa": false},
      "56366b96-ac98-11e9-abac-9cb6d0d9fd63": {"is_ha": true, "is_baa": false},
      "7251f6c8-93c9-11eb-95ba-12704e0d6a4d": {"is_ha": true, "is_baa": false},
      "7643e831-5f6c-4b47-a07f-8ee90f401d23": {"is_ha": true, "is_baa": false},
      "7c100eae-40fe-11e9-95a3-9cb6d0d9fd63": {"is_ha": true, "is_baa": false},
      "7e3f3f5e-350c-4717-891a-2f451c24b0d4": {"is_ha": true, "is_baa": false},
      "9436da0c-a444-11eb-af93-12704e0d6a4d": {"is_ha": true, "is_baa": false},
      "976cf0cf-78c3-4aab-82d2-7c16adbcc281": {"is_ha": true, "is_baa": false},
      "e47b6920-ff57-11ea-8aaa-000c297ab3c2": {"is_ha": true, "is_baa": false},
      "fb656a17-0f69-4e59-95ff-d0a62ca7bdf5": {"is_ha": true, "is_baa": false}
    }
  }
}`

	// subscriptionGroupFixture is SUBSCRIPTION_GROUP_DOC (get_group.py's
	// "subscription" case), with SUBSCRIPTION_INFO trimmed to two connectors.
	subscriptionGroupFixture = `{
  "name": "University of Chicago, Department of Magical Automata",
  "description": "The finest in machines that go 'ping!' and 'whomp!' and 'bzzt!'",
  "parent_id": null,
  "id": "` + subGroupID + `",
  "group_type": "plus",
  "enforce_session": true,
  "session_limit": 1800,
  "session_timeouts": {},
  "my_memberships": [
    {
      "group_id": "` + subGroupID + `",
      "identity_id": "ae332d86-d274-11e5-b885-b31714a110e9",
      "username": "claptrap@globus.org",
      "role": "member",
      "status": "active"
    }
  ],
  "policies": {"group_visibility": "private", "group_members_visibility": "managers"},
  "subscription_id": "` + subID + `",
  "subscription_info": {
    "name": "Golems R Us",
    "subscriber_name": "University of Chicago Golem Lab",
    "is_high_assurance": true,
    "is_baa": false,
    "connectors": {
      "052be037-7dda-4d20-b163-3077314dc3e6": {"is_ha": true, "is_baa": false},
      "1b6374b0-f6a4-4cf7-a26f-f262d9c6ca72": {"is_ha": true, "is_baa": false}
    }
  }
}`

	// baseGroupFixture is BASE_GROUP_DOC (get_group.py's default case).
	baseGroupFixture = `{
  "name": "Claptrap's Rough Riders",
  "description": "No stairs allowed.",
  "parent_id": null,
  "id": "d3974728-6458-11e4-b72d-123139141556",
  "group_type": "regular",
  "enforce_session": false,
  "session_limit": 28800,
  "session_timeouts": {},
  "my_memberships": [],
  "policies": {"group_visibility": "private", "group_members_visibility": "managers"},
  "subscription_id": null,
  "subscription_info": null
}`
)

// serveJSON returns a client whose every request is answered with doc after
// checkReq inspects the request.
func serveJSON(t *testing.T, doc string, checkReq func(r *http.Request)) *groups.Client {
	t.Helper()
	server := testhelpers.NewMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		checkReq(r)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, doc)
	})
	c, err := groups.NewClient(context.Background(), groupsTestConfig(server.URL))
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestGetGroupBySubscriptionID(t *testing.T) {
	t.Run("empty subscription ID returns validation error", func(t *testing.T) {
		c := serveJSON(t, "{}", func(r *http.Request) { t.Error("unexpected request") })
		_, err := c.GetGroupBySubscriptionID(context.Background(), "")
		require.Error(t, err)
	})

	t.Run("decodes group_id and restricted subscription_info", func(t *testing.T) {
		c := serveJSON(t, getGroupBySubscriptionIDFixture, func(r *http.Request) {
			assert.Equal(t, http.MethodGet, r.Method)
			assert.Equal(t, "/v2/subscription_info/"+subID, r.URL.Path)
		})
		info, err := c.GetGroupBySubscriptionID(context.Background(), subID)
		require.NoError(t, err)
		assert.Equal(t, subGroupID, info.GroupID)
		assert.Equal(t, subID, info.SubscriptionID)
		require.NotNil(t, info.SubscriptionInfo)
		assert.True(t, info.SubscriptionInfo.IsHighAssurance)
		assert.False(t, info.SubscriptionInfo.IsBAA)
		assert.Empty(t, info.SubscriptionInfo.Name, "restricted info has no name")
		require.Len(t, info.SubscriptionInfo.Connectors, 13)
		assert.Equal(t, groups.SubscriptionConnector{IsHA: true, IsBAA: false},
			info.SubscriptionInfo.Connectors["fb656a17-0f69-4e59-95ff-d0a62ca7bdf5"])
	})
}

func TestGetGroup_SessionAndSubscriptionFields(t *testing.T) {
	t.Run("subscription group", func(t *testing.T) {
		c := serveJSON(t, subscriptionGroupFixture, func(r *http.Request) {
			assert.Equal(t, "/v2/groups/"+subGroupID, r.URL.Path)
		})
		g, err := c.GetGroup(context.Background(), subGroupID, &groups.GetGroupOptions{Include: []string{"my_memberships"}})
		require.NoError(t, err)
		assert.Equal(t, "plus", g.GroupType)
		assert.True(t, g.EnforceSession)
		assert.Equal(t, 1800, g.SessionLimit)
		assert.NotNil(t, g.SessionTimeouts)
		assert.Empty(t, g.SessionTimeouts)
		assert.Empty(t, g.TermsAndConditions)
		assert.Equal(t, subID, g.SubscriptionID)
		require.NotNil(t, g.SubscriptionInfo)
		assert.Equal(t, "Golems R Us", g.SubscriptionInfo.Name)
		assert.Equal(t, "University of Chicago Golem Lab", g.SubscriptionInfo.SubscriberName)
		assert.True(t, g.SubscriptionInfo.IsHighAssurance)
		assert.False(t, g.SubscriptionInfo.IsBAA)
		assert.Len(t, g.SubscriptionInfo.Connectors, 2)
		require.Len(t, g.MyMemberships, 1)
		assert.Equal(t, subGroupID, g.MyMemberships[0].GroupID)
	})

	t.Run("regular group with null subscription_info", func(t *testing.T) {
		c := serveJSON(t, baseGroupFixture, func(r *http.Request) {})
		g, err := c.GetGroup(context.Background(), "d3974728-6458-11e4-b72d-123139141556", nil)
		require.NoError(t, err)
		assert.False(t, g.EnforceSession)
		assert.Equal(t, 28800, g.SessionLimit)
		assert.Nil(t, g.SubscriptionInfo)
		assert.Empty(t, g.SubscriptionID)
	})

	t.Run("terms and conditions", func(t *testing.T) {
		c := serveJSON(t, `{"id": "g1", "terms_and_conditions": "Be excellent to each other."}`, func(r *http.Request) {})
		g, err := c.GetGroup(context.Background(), "g1", nil)
		require.NoError(t, err)
		assert.Equal(t, "Be excellent to each other.", g.TermsAndConditions)
	})
}
