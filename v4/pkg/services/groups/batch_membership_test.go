// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2025-2026 Scott Friedman and Project Contributors
package groups_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/scttfrdmn/globus-go-sdk/v4/pkg/services/groups"
	"github.com/scttfrdmn/globus-go-sdk/v4/pkg/testhelpers"
)

// Batch membership response fixtures (issue #88). addMemberFixture and
// approvePendingFixture are upstream globus-sdk-python 4.10.0
// tests/functional/services/groups/fixture_data/{add_member,approve_pending}.json.
// The error documents mirror upstream globus-cli 3.45.0
// tests/functional/groups/test_group_member_commands.py (a rejected action:
// empty result list plus errors[action]) and test_group_leave.py (partial
// success: results and errors for the same action).
const (
	addMemberFixture = `{
  "add": [
    {
      "group_id": "d3974728-6458-11e4-b72d-123139141556",
      "identity_id": "ae332d86-d274-11e5-b885-b31714a110e9",
      "username": "sirosen@globusid.org",
      "role": "admin",
      "status": "active"
    }
  ]
}`
	approvePendingFixture = `{
  "approve": [
    {
      "group_id": "d3974728-6458-11e4-b72d-123139141556",
      "identity_id": "ae332d86-d274-11e5-b885-b31714a110e9",
      "username": "sirosen@globusid.org",
      "role": "member",
      "status": "active"
    }
  ]
}`
	rejectedAcceptFixture = `{
  "accept": [],
  "errors": {
    "accept": [
      {
        "code": "ERROR_ERROR_IT_IS_AN_ERROR",
        "identity_id": "ae332d86-d274-11e5-b885-b31714a110e9",
        "detail": "Domo arigato, Mr. Roboto"
      }
    ]
  }
}`
	partialLeaveFixture = `{
  "leave": [
    {
      "group_id": "d3974728-6458-11e4-b72d-123139141556",
      "identity_id": "c699d42e-d274-11e5-bf75-1fc5bf53bb24",
      "username": "sirosen@globusid.org",
      "role": "member",
      "status": "active"
    }
  ],
  "errors": {
    "leave": [
      {
        "code": "ERROR_ERROR_IT_IS_AN_ERROR",
        "identity_id": "ae332d86-d274-11e5-b885-b31714a110e9",
        "detail": "Domo arigato, Mr. Roboto"
      }
    ]
  }
}`
)

// Accept and decline responses from upstream globus-sdk-python 4.11.0
// src/globus_sdk/testing/data/groups/batch_membership_action.py, with the
// generated group and identity IDs replaced by fixed ones.
const (
	acceptInviteFixture = `{
  "accept": [
    {
      "group_id": "d3974728-6458-11e4-b72d-123139141556",
      "identity_id": "ae332d86-d274-11e5-b885-b31714a110e9",
      "username": "claptrap@globus.org",
      "role": "member",
      "status": "active",
      "status_reason": null,
      "invite_email_address": "claptrap@globus.org",
      "invite_time": "2025-01-14T18:31:12.000000+00:00",
      "updated": "2025-01-15T09:02:47.000000+00:00",
      "membership_fields": {}
    }
  ]
}`
	declineInviteFixture = `{
  "decline": [
    {
      "group_id": "d3974728-6458-11e4-b72d-123139141556",
      "identity_id": "ae332d86-d274-11e5-b885-b31714a110e9",
      "username": "claptrap@globus.org",
      "role": "member",
      "status": "declined",
      "status_reason": null,
      "invite_email_address": "claptrap@globus.org",
      "invite_time": "2025-01-14T18:31:12.000000+00:00",
      "updated": "2025-01-15T09:02:47.000000+00:00",
      "membership_fields": {}
    }
  ]
}`
)

// batchClient returns a client whose POST /v2/groups/{id} serves doc.
func batchClient(t *testing.T, doc string) *groups.Client {
	t.Helper()
	server := testhelpers.NewMockServer(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/v2/groups/d3974728-6458-11e4-b72d-123139141556", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, doc)
	})
	c, err := groups.NewClient(context.Background(), groupsTestConfig(server.URL))
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestBatchMembershipAction_Results(t *testing.T) {
	const groupID = "d3974728-6458-11e4-b72d-123139141556"

	t.Run("add", func(t *testing.T) {
		c := batchClient(t, addMemberFixture)
		res, err := c.BatchMembershipAction(context.Background(), groupID, &groups.BatchMembershipActions{
			Add: []groups.MemberWithRole{{IdentityID: "ae332d86-d274-11e5-b885-b31714a110e9", Role: groups.RoleAdmin}},
		})
		require.NoError(t, err)
		require.NoError(t, res.Err())
		require.Len(t, res.Add, 1)
		m := res.Add[0]
		assert.Equal(t, groupID, m.GroupID)
		assert.Equal(t, "ae332d86-d274-11e5-b885-b31714a110e9", m.IdentityID)
		assert.Equal(t, "sirosen@globusid.org", m.Username)
		assert.Equal(t, groups.RoleAdmin, m.Role)
		assert.Equal(t, "active", m.Status)
		assert.Equal(t, res.Add, res.Results("add"))
		assert.Empty(t, res.Errors)
	})

	t.Run("approve", func(t *testing.T) {
		c := batchClient(t, approvePendingFixture)
		res, err := c.BatchMembershipAction(context.Background(), groupID, &groups.BatchMembershipActions{
			Approve: []groups.MemberID{{IdentityID: "ae332d86-d274-11e5-b885-b31714a110e9"}},
		})
		require.NoError(t, err)
		require.NoError(t, res.Err())
		require.Len(t, res.Results("approve"), 1)
		assert.Equal(t, "active", res.Approve[0].Status)
		assert.Empty(t, res.Add)
	})

	t.Run("accept and decline invite", func(t *testing.T) {
		invited := []groups.MemberID{{IdentityID: "ae332d86-d274-11e5-b885-b31714a110e9"}}
		for _, tc := range []struct {
			action, doc, status string
			actions             *groups.BatchMembershipActions
		}{
			{"accept", acceptInviteFixture, "active", &groups.BatchMembershipActions{Accept: invited}},
			{"decline", declineInviteFixture, "declined", &groups.BatchMembershipActions{Decline: invited}},
		} {
			c := batchClient(t, tc.doc)
			res, err := c.BatchMembershipAction(context.Background(), groupID, tc.actions)
			require.NoError(t, err)
			require.NoError(t, res.Err())
			got := res.Results(tc.action)
			require.Len(t, got, 1, tc.action)
			m := got[0]
			assert.Equal(t, tc.status, m.Status)
			assert.Equal(t, groups.RoleMember, m.Role)
			assert.Empty(t, m.StatusReason)
			assert.Equal(t, "claptrap@globus.org", m.InviteEmailAddress)
			assert.Equal(t, time.Date(2025, 1, 14, 18, 31, 12, 0, time.UTC), m.InviteTime.UTC())
			assert.Equal(t, time.Date(2025, 1, 15, 9, 2, 47, 0, time.UTC), m.Updated.UTC())
			assert.NotNil(t, m.MembershipFields)
			assert.Empty(t, m.MembershipFields)
		}
	})

	t.Run("rejected action is HTTP 200 with errors", func(t *testing.T) {
		c := batchClient(t, rejectedAcceptFixture)
		res, err := c.BatchMembershipAction(context.Background(), groupID, &groups.BatchMembershipActions{
			Accept: []groups.MemberID{{IdentityID: "ae332d86-d274-11e5-b885-b31714a110e9"}},
		})
		require.NoError(t, err, "the HTTP request succeeded")
		assert.Empty(t, res.Results("accept"))
		require.Len(t, res.Errors["accept"], 1)
		assert.Equal(t, groups.MembershipActionError{
			Code:       "ERROR_ERROR_IT_IS_AN_ERROR",
			Detail:     "Domo arigato, Mr. Roboto",
			IdentityID: "ae332d86-d274-11e5-b885-b31714a110e9",
		}, res.Errors["accept"][0])

		batchErr := res.Err()
		require.Error(t, batchErr)
		var be *groups.BatchMembershipError
		require.True(t, errors.As(batchErr, &be))
		assert.Len(t, be.Errors["accept"], 1)
		assert.Equal(t, "groups batch membership action failed: accept: Domo arigato, Mr. Roboto"+
			" [ERROR_ERROR_IT_IS_AN_ERROR] (ae332d86-d274-11e5-b885-b31714a110e9)", batchErr.Error())
	})

	t.Run("partial success keeps results and errors", func(t *testing.T) {
		c := batchClient(t, partialLeaveFixture)
		res, err := c.BatchMembershipAction(context.Background(), groupID, &groups.BatchMembershipActions{
			Leave: []groups.MemberID{
				{IdentityID: "ae332d86-d274-11e5-b885-b31714a110e9"},
				{IdentityID: "c699d42e-d274-11e5-bf75-1fc5bf53bb24"},
			},
		})
		require.NoError(t, err)
		require.Len(t, res.Leave, 1)
		assert.Equal(t, "c699d42e-d274-11e5-bf75-1fc5bf53bb24", res.Leave[0].IdentityID)
		require.Error(t, res.Err())
		assert.Contains(t, res.Err().Error(), "leave: Domo arigato")
	})
}

func TestBatchMembershipResult_Helpers(t *testing.T) {
	t.Run("Results covers every action key", func(t *testing.T) {
		doc := map[string][]map[string]string{}
		keys := []string{"accept", "add", "approve", "change_role", "decline", "invite",
			"join", "leave", "reject", "remove", "request_join"}
		for _, k := range keys {
			doc[k] = []map[string]string{{"identity_id": "id-" + k}}
		}
		raw, err := json.Marshal(doc)
		require.NoError(t, err)
		var res groups.BatchMembershipResult
		require.NoError(t, json.Unmarshal(raw, &res))
		for _, k := range keys {
			got := res.Results(k)
			require.Len(t, got, 1, k)
			assert.Equal(t, "id-"+k, got[0].IdentityID)
		}
		assert.Nil(t, res.Results("bogus"))
	})

	t.Run("empty error lists are not failures", func(t *testing.T) {
		var res groups.BatchMembershipResult
		require.NoError(t, json.Unmarshal([]byte(`{"remove":[{"identity_id":"x"}],"errors":{"remove":[]}}`), &res))
		assert.NoError(t, res.Err())
	})

	t.Run("nil result", func(t *testing.T) {
		var res *groups.BatchMembershipResult
		assert.NoError(t, res.Err())
		assert.Nil(t, res.Results("add"))
	})

	t.Run("re-encodes only the keys present", func(t *testing.T) {
		var res groups.BatchMembershipResult
		require.NoError(t, json.Unmarshal([]byte(rejectedAcceptFixture), &res))
		out, err := json.Marshal(res)
		require.NoError(t, err)
		var doc map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(out, &doc))
		_, hasErrors := doc["errors"]
		assert.True(t, hasErrors)
		_, hasAdd := doc["add"]
		assert.False(t, hasAdd)
	})
}
