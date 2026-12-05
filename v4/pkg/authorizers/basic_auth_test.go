// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2025-2026 Scott Friedman and Project Contributors
package authorizers_test

import (
	"context"
	"encoding/base64"
	"testing"

	"github.com/scttfrdmn/globus-go-sdk/v4/pkg/authorizers"
	"github.com/scttfrdmn/globus-go-sdk/v4/pkg/core"
)

func TestBasicAuthAuthorizer(t *testing.T) {
	a := authorizers.NewBasicAuthAuthorizer("client-id", "secret")
	got, err := a.GetAuthorizationHeader(context.Background())
	if err != nil {
		t.Fatalf("GetAuthorizationHeader: %v", err)
	}
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte("client-id:secret"))
	if got != want {
		t.Errorf("header = %q, want %q", got, want)
	}
	if a.HandleMissingAuthorization(context.Background()) {
		t.Error("HandleMissingAuthorization should be false for static client credentials")
	}
}

func TestBasicAuthAuthorizer_EmptyClientID(t *testing.T) {
	a := authorizers.NewBasicAuthAuthorizer("", "secret")
	if _, err := a.GetAuthorizationHeader(context.Background()); err == nil {
		t.Error("expected error for empty client ID")
	}
}

// TestBasicAuthAuthorizer_IsClientAuthorizer covers issue #87: a Basic-auth
// config is for client-authenticated calls (introspect, revoke) that request no
// scope, so it must validate without Scopes. Token authorizers still need them.
func TestBasicAuthAuthorizer_IsClientAuthorizer(t *testing.T) {
	a := authorizers.NewBasicAuthAuthorizer("client-id", "secret")
	ca, ok := a.(core.ClientAuthorizer)
	if !ok {
		t.Fatal("BasicAuthAuthorizer does not implement core.ClientAuthorizer")
	}
	if got := ca.ClientID(); got != "client-id" {
		t.Errorf("ClientID() = %q, want client-id", got)
	}
	if err := (&core.Config{Authorizer: a}).Validate(); err != nil {
		t.Errorf("Validate() with Basic auth and no Scopes: %v", err)
	}
	if err := (&core.Config{Authorizer: authorizers.NewAccessTokenAuthorizer("tok")}).Validate(); err == nil {
		t.Error("Validate() with a token authorizer and no Scopes should fail")
	}
}
