<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright (c) 2025 Scott Friedman and Project Contributors -->

# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added — upstream 4.11.0 parity (v4 module)

Ports Python globus-sdk 4.11.0 (#102). The GCS `DefaultConnectorTable` gains
`gcs.ConnectorGfarm` (`2aba8e4c-38ae-4658-a090-6278bba95a29`), between Dropbox
and Google Cloud Storage as upstream lists it. `groups.Member` gains
`StatusReason`, `InviteEmailAddress`, `InviteTime`, `Updated` and
`MembershipFields`, the fields in upstream's new accept/decline batch
membership fixtures. Before, they were dropped. `UserApp.GetAuthorizer` now
returns an `*app.ExpiredTokenError` when the stored access token has expired
and there is no refresh token, and `LoginRequired()` returns true for it, as
upstream's `ExpiredTokenError` does (#1463). Before, it returned an authorizer
for the expired token, so every request got a 401. A zero `ExpiresAt` is
treated as unknown, not expired. `core.Version` is `4.11.0`.

The rest of 4.11.0 is Python-only. Its security fix, which stops using
`orjson`, has no Go counterpart. Token files are already written `0600` with no
umask change, `core.Client` uses no cookie jar, and the v4 login flow has no
local server to time out.

### Fixed — a 401 refreshes the token and retries (v4 module)

`core.Client` never called `Authorizer.HandleMissingAuthorization`, so an
access token that expired or was revoked before its recorded expiry failed the
request even when a `RefreshTokenAuthorizer` or `ClientCredentialsAuthorizer`
could get a new one. Now a 401 from `DoRequest`, `DoRequestURL` or
`DoRawRequest` calls it once per request. If it returns true, the request is
resent with the new Authorization header and body, as Python's
`check_expired_authorization` retry check does. The retry counts against
`RetryConfig.MaxRetries`, so `MaxRetries` 0 or `RawRequest.NoRetry` turns it
off. `DoRequestNoAuth` and a static `AccessToken` never retry. Closes #94.

### Fixed — API errors keep the response: raw body, last retry, token refresh (v4 module)

`core.APIError` gains `RawBody []byte`, the response body exactly as the server
sent it (Python's `binary_content`; `text` and `raw_json` are read from it).
Every error built from a response sets it, for all services, including when the
document has a `"message"` and `Message` holds only that, so a caller can
re-print the server's document with its key order. `Code` falls back to an
OAuth2 `"error"` member, e.g. `invalid_grant` from the token endpoint. A
retryable status (429, 5xx) that persists through the last attempt now makes
`DoRequest` (and `DoRequestURL`/`DoRequestNoAuth`) return that response's
`*APIError`, with its status, code, request ID and body, as Python raises the
API error from the last response, instead of an "attempts exhausted"
`NetworkError`; a transport error on the last attempt is still a
`NetworkError`. A failed refresh in `RefreshTokenAuthorizer` (and a failed
grant in `ClientCredentialsAuthorizer`) returns the token endpoint's
`*APIError`, with `HTTPResponse`, `Details`, `RawBody` and `RequestID`, as
Python raises `AuthAPIError`; before, it had only the status and a generic
message. Through a `core.Client` it arrives wrapped in the existing
`get_auth_header` `NetworkError`, and `errors.As` finds it. The GCS
`Downloader`'s errors also keep `RawBody`, `HTTPResponse` and `RequestID`. No
type or signature changes. Closes #100.

### Fixed — CreateNativeAppInstance returns the new client's credential (v4 module)

`auth.Client.CreateNativeAppInstance` decoded only `client` from the
`POST /v2/api/clients` response and dropped `included.client_credential`, the
new instance's only copy of its secret, so callers could not authenticate as
the client they had just created. New
`CreateNativeAppInstanceWithCredential(ctx, templateID, name)` returns a
`*NativeAppInstance` with both: `NativeAppInstance.Client` (the
`AuthClientInfo`) and `NativeAppInstance.Credential` (a `*Credential` with the
credential ID, name, client ID and `Secret`; nil if the response has none).
`CreateNativeAppInstance` keeps its signature and now delegates to it. As with
upstream `NativeAppAuthClient.create_native_app_instance`, the call works from
an `auth.NewNativeAppClient` client, which sends no Authorization header. An
instance can then delete itself with `DeleteClient` from a client built with
`authorizers.NewBasicAuthAuthorizer(id, secret)` and no Scopes, as globus-cli
does on logout with `--delete-client`. Additive. Closes #98.

### Added — `core.Client` raw requests (v4 module)

`core.Client.DoRawRequest(ctx, *RawRequest) (*RawResponse, error)` sends an
arbitrary request with the client's base URL, authorization, user agent, HTTP
client and retry policy, and returns the status code, response headers and raw
body bytes, like Python's `BaseClient.request`. `RawRequest` takes the method,
a path joined onto the base URL, query, extra headers (which override the
defaults but never Authorization), an unencoded `io.Reader` body and an optional
content type, plus `NoRetry`, `NoRedirects` and `AllowErrors`. As in Python,
statuses 200–399 succeed. Any other status returns the `RawResponse` together
with the same `*APIError` that `DoRequest` returns, or a nil error with
`AllowErrors`. A retryable status that outlasts the retries comes back as that
response, not as an "attempts exhausted" `NetworkError`. Backs the CLI's
`globus api` passthrough. Additive. Closes #91.

### Fixed — empty 2xx bodies failed to decode; retries could resend an empty body (v4 module)

`DoRequest` (and `DoRequestURL`/`DoRequestNoAuth`) with a non-nil `result`
failed on an empty 2xx body (204 No Content, a HEAD response, or a 200 with no
content) with `failed to decode response: EOF`. An empty body now leaves
`result` untouched and returns nil; a truncated JSON body still fails. Retries
now rewind the request body with `GetBody` before each attempt; through a custom
`http.RoundTripper`, a retried POST or PUT used to send an empty body. Part
of #91.

### Fixed — RevokeToken works for native clients; Basic-auth clients need no Scopes (v4 module)

New `auth.NewNativeAppClient(ctx, clientID, cfg)` builds an Auth client for a
native (public) app, like upstream `NativeAppAuthClient`: it sends no
Authorization header, and `RevokeToken` puts `client_id` in the form body as
RFC 7009 requires of a client without a secret. Previously `RevokeToken` sent
only `token`, so a native app had to use Basic auth with an empty secret,
which Globus Auth rejects. Confidential clients still use
`authorizers.NewBasicAuthAuthorizer`, and `core.Config.Validate` no longer
demands `Scopes` for them: new `core.ClientAuthorizer` interface (implemented
by `BasicAuthAuthorizer` via a new `ClientID()` method) marks authorizers for
client-authenticated calls (introspect, revoke, token grants), which request no
scope. Core also now omits the Authorization header when an authorizer returns
an empty value, instead of sending `Authorization: `. Additive. Closes #87.

### Added — `UserInfo.IdentitySet` and identity provider fields (v4 module)

`auth.UserInfo` now decodes `identity_set`, the identities linked to the
primary one, as `[]UserInfoIdentity` (sub, username, name, email,
identity_provider, identity_provider_display_name, organization, status,
last_authentication). Auth returns it only for tokens with the
`view_identity_set` scope, now `core.Scopes.AuthViewIdentitySet`. `UserInfo`
also gains `IdentityProvider`, `IdentityProviderDisplayName` and
`LastAuthentication`; a null `last_authentication` decodes as 0. This is what
Python globus-cli's `whoami --linked-identities` reads, and unlike
introspection it works for native clients. Additive. Closes #86.

### Changed — SetSubscriptionAdminVerified and SetGroupPolicies return the response; `Endpoint.EntityType` and owner/HA/non-functional fields (v4 module)

`groups.Client.SetSubscriptionAdminVerified` and `SetGroupPolicies` discarded
the response document, so callers could not print what the service returned.
**Breaking** within the v4 line: `SetSubscriptionAdminVerified` now returns
`(*SubscriptionAdminVerified, error)` (`group_id`,
`subscription_admin_verified_id`, nil when cleared) and `SetGroupPolicies`
returns `(*GroupPolicies, error)`, both instead of `error`; callers that only
need the error can discard the first value. `transfer.Endpoint` gains
`EntityType` (`entity_type`, e.g. `GCSv5_endpoint`, `GCP_mapped_collection`),
`OwnerID` (`owner_id`), `HighAssurance` (`high_assurance`) and `NonFunctional`
(`non_functional`), so callers no longer have to infer them (additive).
Closes #90.

### Fixed — GetGroupBySubscriptionID returns the subscription lookup; Group gains session, terms and subscription fields (v4 module)

`groups.Client.GetGroupBySubscriptionID` (`GET /subscription_info/{id}`)
decoded `{group_id, subscription_id, subscription_info}` as a `Group`, so
`Group.ID` was always empty and the subscription data was lost. **Breaking**
within the v4 line: it now returns `(*GroupSubscriptionInfo, error)` instead of
`(*Group, error)`, matching Python's `get_group_by_subscription_id`.
`GroupSubscriptionInfo` has `GroupID`, `SubscriptionID` and `SubscriptionInfo`;
pass `GroupID` to `GetGroup` for the group itself. New `SubscriptionInfo`
(`name`, `subscriber_name`, `is_high_assurance`, `is_baa`, `connectors`) and
`SubscriptionConnector` (`is_ha`, `is_baa`) types. `Group` gains
`EnforceSession`, `SessionLimit`, `SessionTimeouts`, `TermsAndConditions` and
`SubscriptionInfo` (nil when null), which `globus group show` and
`get-by-subscription` display (additive). Closes #89.

### Fixed — BatchMembershipAction returns per-action results and errors (v4 module)

`groups.Client.BatchMembershipAction` decoded the `POST /groups/{id}` response
as a `Group`, dropping the per-action membership lists and the `errors` map.
Groups reports a rejected action as HTTP 200 with an empty list and
`errors[action]`, so callers could not tell success from failure. **Breaking**
within the v4 line: it now returns `(*BatchMembershipResult, error)` instead of
`(*Group, error)`; the `Group` was never populated. `BatchMembershipResult` has
one `[]Member` per action (`Accept`, `Add`, ..., `RequestJoin`; also via
`Results("add")`) and `Errors map[string][]MembershipActionError`
(`code`/`detail`/`identity_id`). `Err()` returns a `*BatchMembershipError` when
any action reported errors; a batch can partly succeed. `Member` gains
`GroupID` (`group_id`). Closes #88.

### Added — GCS endpoint subscription_id setter and missing fields (v4 module)

New `gcs.CollectionClient.SetEndpointSubscriptionID(ctx, *string)` sends
`PUT /api/endpoint/subscription_id` with an `endpoint_subscription#1.0.0`
document, as `globus gcs endpoint set-subscription-id` does. A UUID or
`gcs.DefaultSubscriptionID` (`"DEFAULT"`) is sent as given. nil or `""` sends
JSON null, which clears the subscription. It returns the `GCSResponse` envelope.
`gcs.Collection` gains `DisableAnonymousWrites`, `RequireMFA`, `UserMessage`,
`UserMessageLink`, `SharingUsersAllow` and `SharingUsersDeny`. `gcs.Endpoint`
gains `AllowUDT`, `ContactInfo`, `Department`, `EarliestLastAccess`,
`GridFTPControlChannelPort`, `InfoLink`, `MaxConcurrency`,
`PreferredConcurrency`, `MaxParallelism` and `PreferredParallelism`. All five
request documents (`CollectionDocument`, `EndpointDocument`,
`StorageGatewayDocument`, `GCSRoleDocument`, `UserCredentialDocument`) gain
`AdditionalFields map[string]interface{}`, like upstream `additional_fields`.
Its entries are merged into the JSON body and replace typed fields with the same
key. A nil value sends an explicit null (`subscription_id`,
`gridftp_control_channel_port`, `description`), and an empty slice sends `[]`
(`sharing_users_allow`). It also carries unmodeled keys, e.g. a
`user-credential create from-json` document. Documents without
`AdditionalFields` encode exactly as before. New `...WithResponse` variants
return the result envelope (`Code`, `Message`, `HTTPResponseCode`, `DataType`)
next to the unpacked object: `UpdateEndpoint`, `Create`/`Update`/`DeleteCollection`,
`Create`/`DeleteStorageGateway`, `Create`/`DeleteRole` and
`Create`/`Update`/`DeleteUserCredential`. Their object is nil, not an error,
when the response has none. That is the case for `UpdateEndpoint` unless
`Include` has `"endpoint"`. The existing methods keep their signatures. New
`gcs.ConnectorTable` (`DefaultConnectorTable`, `Lookup`, `Extend`, `Connectors`),
`gcs.LookupConnector` and `gcs.Connector*` values port upstream's
`ConnectorTable`. Lookup takes a connector ID, or a name in any case with
spaces, dashes and underscores treated as the same. Closes #92.

### Changed — GCS response booleans are `*bool` (v4 module)

**Breaking** within the v4 line, in the EXPERIMENTAL `gcs` package. A plain
`bool` decodes false and absent alike, and `omitempty` dropped false when the
model was re-encoded. These response-model fields are now `*bool`:
`Collection.PubliclyVisible`, `AllowGuests`, `HighAssurance`,
`ForceEncryption` and `DisableVerify`; `Endpoint.Public`;
`StorageGateway.HighAssurance` and `RequireMFA`; `UserCredential.Invalid` and
`Provisioned`. nil means the field was absent or null. Re-encoding a decoded
model now keeps `false`. Callers dereference after a nil check. Request
documents are unchanged. Part of #92.

### Added — `Group.GroupType` and `Group.SubscriptionID` (v4 module)

`groups.Group` now decodes `group_type` ("regular"/"plus") and
`subscription_id` (empty when null or absent), as shown by `globus group list`.
Additive. Closes #84.

### Added — `TunnelUpdate.State` (v4 module)

`transfer.TunnelUpdate` gains `State`, sent as `attributes.state` in the
JSON:API `PATCH /v2/tunnels/{id}` body and omitted when empty. Lets callers
stop a tunnel (`{"data":{"type":"Tunnel","attributes":{"state":"STOPPING"}}}`),
as `globus streams tunnel stop` does.

### Fixed — tunnel and stream access point decoding dropped fields (v4 module)

JSON:API relationships were never decoded, and `flattenTunnel`/`flattenSAP` kept
only id/label/status, so most of the wire data was reachable only through the
raw `Metadata` map. `Tunnel` now has typed `Label`, `State`,
`ListenerAccessPointID`, `InitiatorAccessPointID`, listener/initiator IP and
port, `LifetimeMins`, `Restartable`, `SubmissionID`, and `Relationships`.
`Owner` is now populated from `relationships.owner` and `CreatedAt` from
`created_time`. `DisplayName` is kept as a deprecated alias of `Label`.
`StreamAccessPoint` now has `DisplayName`, `AdvertisedOwner`, `ContactEmail`,
`ContactInfo`, `Department`, `Description`, `InfoLink`, `Organization`,
`Keywords`, `TLSFTPServer`, and `Relationships`, with `EndpointID` from
`relationships.host_endpoint`. Null and to-many relationships are tolerated.
Additive. Closes #82.

### Changed — app logout now revokes tokens (v4 module)

`UserApp.Logout`/`LogoutWithOptions` (and `ClientApp.LogoutWithOptions` with
`Sweep`) now revoke each stored access token and refresh token at Globus Auth
(`POST /v2/oauth2/token/revoke`) before removing it, matching upstream
`GlobusApp.logout`. Confidential clients authenticate with Basic auth; native
clients send `client_id`. Revocation is best-effort: tokens are always removed
locally, and revocation failures are returned as one joined error. **Behavior
change:** logout now makes network calls. New optional `AppConfig.AuthBaseURL`
(default `https://auth.globus.org`) and `AppConfig.HTTPClient`; point
`AuthBaseURL` at a mock server in tests. Closes #73.

### Fixed — Shell Script Lint workflow (CI)

Both `shell-lint.yml` jobs had failed on every run since 2026-07. ShellCheck:
`scripts/test_summary.sh` and `scripts/simple_test_summary.sh` were broken
(`echo "```"` started a command substitution; `grep -E "--- PASS"` parsed as an
option), plus warnings across 12 scripts. Shell Tests: the runner also
collected the cloned BATS libraries' own suites from `tests/bats/` (now
excluded and git-ignored), and all 13 project tests targeted an interface the
scripts never had. Rewrote them against real behavior (a stub `go` keeps the
integration-runner tests hermetic) and dropped the tests for
`update-license-headers.sh`, a one-off with a hard-coded local path.
`check-license-headers.sh` now skips `tests/bats/`. Closes #79.

### Fixed — Transfer directory listings and tunnel events failed to decode (v4 module)

`ListDirectory` failed on every non-empty listing: Transfer returns
`last_modified` as `2026-08-12 19:08:37+00:00` (space separator, not RFC 3339),
which `DirectoryEntry.LastModified time.Time` rejected. `DirectoryEntry` now
decodes RFC 3339, the space-separated form and zone-less times (field type
unchanged). `GetTunnelEvents` failed on every real response because
`/v2/tunnels/{id}/events` returns integer JSON:API ids; ids are now accepted as
string or number. `TunnelEvent` gains `DetailText` (`attributes.details`) and
`IsError`, and `OccurredAt` is now populated from `attributes.time` (zone-less,
read as UTC). `Details` still holds the raw attributes map. Closes #65, #66.

### Added — upstream 4.9.0–4.10.0 parity (v4 module) and 3.66.0 (v3 module)

- **Flows web inputs** (upstream 4.9.0): `flows.Client.ListWebInputs`
  (`GET /web_inputs`; `filter_roles`/`filter_states`/`filter_flow_ids`/
  `filter_run_ids`/`orderby` comma-joined, `per_page`, `marker`),
  `GetWebInput` (`GET /web_inputs/{id}`), `RespondToWebInput`
  (`POST /web_inputs/{id}/respond`, `{"response": {"value": ...}}`), and
  `NewWebInputsPager` (null `marker` ends pagination). Typed `WebInput`,
  `WebInputSummary`, `WebInputOption`, `WebInputRoles`.
- **Logout sweep** (upstream 4.9.0 `logout(sweep=True)`):
  `UserApp.LogoutWithOptions` / `ClientApp.LogoutWithOptions` with
  `app.LogoutOptions{Sweep: true}` remove every token in the app's storage.
  `Logout` and the `GlobusApp` interface are unchanged.
- **Authorize URL `session_required_*`** (upstream 4.9.1): already comma-joined
  and omitted when empty in Go; regression test added for
  `auth.Client.GetAuthorizationURL`.
- 4.10.0 / 3.66.0 are security-only certifi pins (Python packaging) with no Go
  equivalent.
- **Parity bumped:** v4 `ported` → v4.10.0 (`core.Version` "4.10.0"); v3
  `ported` → v3.66.0 (`core.Version`/`pkg.Version` "3.66.0"). Closes #69, #70,
  #71, #72.

### Changed — dependencies (both modules)

Added `.github/dependabot.yml` (weekly grouped version updates for the v3 and
v4 Go modules and for GitHub Actions). v4: `github.com/stretchr/testify`
v1.10.0 → v1.12.1 (test-only). v3: indirect `golang.org/x/sys` v0.8.0 → v0.30.0,
the newest release that does not raise the module's `go 1.22` floor. Closes #68.

### Fixed — upstream release check never matched an upstream tag (CI)

`check-upstream-releases.yml` filtered tags with `^v4\.`/`^v3\.`, but upstream
globus-sdk-python tags carry no `v` prefix (`4.9.0`; only release titles do), so
the job matched nothing and passed green daily while 4.9.0, 4.9.1, 4.10.0 and
3.66.0 shipped unnoticed. It now accepts an optional `v`, compares versions with
the prefix stripped, selects new releases by version order, dedupes against
closed issues too, and fails loudly when no releases are found. `seen` recorded
as v4.10.0 / v3.66.0 (issues #69–#72). Closes #67.

### Fixed — APIError.Details populated from response body (v4 module)

`core.NewAPIError` re-read `resp.Body` to parse `Details`, but the caller had
already drained it via `io.ReadAll` to build the message argument, so the second
decode always hit `io.EOF` and `Details` stayed nil (the raw JSON body leaked
into `Message` instead). This broke every consumer of `Details` — notably
globus-go-cli's `session_required_policies` retry (globus-go-cli#41), which
caught the 403 but found `Details["authorization_parameters"]` nil and never
re-authenticated. `NewAPIError` now parses the body it is passed (rather than
re-reading `resp.Body`), and also extracts `code`/`message` from `errors[0]` for
the JSON:API-style nested-error shape Globus Auth returns. Found via
globus-go-cli issue #63.

### Fixed — ProjectAdmins identities/groups decode (v4 module)

The Globus Auth Projects API returns `admins.identities` and `admins.groups` as
arrays of objects, but `auth.ProjectAdmins` typed both as `[]string`, so any
project carrying an expanded `admins` object failed to decode (`cannot
unmarshal object into Go struct field ...identities of type string`). This
blocked the entire `project` command tree in globus-go-cli right after auth.
Added `ProjectAdminIdentity` (id/username/name/email/identity_provider/
identity_type/organization/status) and `ProjectAdminGroup` (id/name), used in
`ProjectAdmins`. `Project.AdminIDs` (`admin_ids`) is unchanged — that field
genuinely is a string array. Found via globus-go-cli issue #61.

### Fixed — login flow now implements PKCE (v4 module)

The command-line login flow performed the OAuth2 authorization-code exchange
**without PKCE**, so it failed against public/native clients that require a
`code_challenge` ("PKCE code_challenge required for client") — which includes
modern Globus clients. `RunLoginFlow` now generates a `code_verifier`, sends
`code_challenge` + `code_challenge_method=S256` on the authorize URL, and sends
`code_verifier` in the token exchange (RFC 7636). This unblocks native-app login
and the consent-escalation flows (e.g. `manage_projects`) against PKCE-enforcing
clients. Found via globus-go-cli issue #32.

### Added — transfer CreateEndpoint (v4 module)

`transfer.Client.CreateEndpoint(ctx, doc)` does `POST /v0.10/endpoint` with a
passthrough endpoint document. Setting `"is_globus_connect": true` registers a
Globus Connect Personal (mapped) endpoint; the response carries a
`globus_connect_setup_key`. Verified against globus-cli's `gcp create mapped`,
which posts to the same path (upstream Python SDK has no typed `create_endpoint`
— the CLI uses a raw `.post`). Unblocks a Go CLI `gcp create mapped` command.

### Added — session enforcement params on the login flow (v4 module)

`login.AuthParams` gained `SessionRequiredIdentities`, `SessionRequiredSingleDomain`,
`SessionRequiredPolicies`, `SessionRequiredMFA`, and `SessionMessage`, and the
command-line login flow now emits the corresponding `session_required_*` /
`session_message` parameters on the authorization URL. This lets a caller force
step-up re-authentication of specific identities/domains/policies during login —
the mechanism behind a CLI `session update`. (These params already existed on
`auth.AuthorizationURLOptions`; this threads them through the login-flow manager.)
Verified against the `GetAuthorizationURL` param names.

### Added — GCS manage_collections endpoint scope helper (v4 module)

`gcs.EndpointManageCollectionsScope(endpointID)` returns the endpoint's
`urn:globus:auth:scope:<endpoint_id>:manage_collections` scope, required for GCS
Manager management operations (list/create/delete collections, storage gateways,
roles, user credentials). The existing `CollectionScopes` only covered the
collection data-plane scopes (`https`/`data_access`, URL format); management
needs this endpoint scope in URN format. Verified against globus-sdk-python
`GCSEndpointScopes`/`GCSCollectionScopes`.

### Added — GCSv5 endpoint fields + token session_info (v4 module)

Requested by the Go CLI to unblock `collection`/`gcs` and `session` commands.
Wire details verified against docs.globus.org (Transfer endpoint/collection
fields; Auth token introspection `session_info`):

- **transfer**: `Endpoint` gained the Globus Connect Server v5 fields the
  Transfer API returns — `gcs_manager_url` (the base URL of the endpoint's GCS
  Manager API, needed to construct a `gcs.CollectionClient` from an endpoint
  ID), plus `gcs_version`, `https_server`, `tlsftp_server`, `host_endpoint_id`,
  `non_functional_endpoint_id`, `mapped_collection_id`,
  `authentication_policy_id`, `authentication_timeout_mins`. Null/empty for
  non-GCSv5 entities.
- **auth**: `TokenIntrospection` gained `SessionInfo` (`session_info`),
  populated with `include=session_info` — `session_id` plus an
  `authentications` map of identity ID → `{auth_time, idp, acr, amr}`. This is
  the data behind a `session show` CLI command. (`IntrospectToken` already
  forwards the `include` option, so no client change was needed.)

### Fixed — Transfer endpoint keywords string/array (both v3 and v4 modules)

Found by dogfooding the Go CLI against live Globus: `endpoint search` failed with
`cannot unmarshal string into ... keywords of type []string`. The Transfer API
returns an endpoint's `keywords` as **either** a JSON array or a single
comma-separated string. `Endpoint.Keywords` is now a `Keywords` type that
unmarshals both forms into `[]string` (underlying type unchanged, so existing
`[]string` usage is unaffected).

### Added — Auth & Groups RBAC/introspection modeling (v4 module; issues #50–#52)

Enhancements requested by the arpeggio portal (RBAC + DUA audit trails):

- **groups #50**: `Group` gained `MyMemberships []Member` (`my_memberships`), and
  `GetMyGroupsWithOptions(ctx, *GetMyGroupsOptions)` sends `include=my_memberships`
  so the caller's **role** (member/manager/admin) is recoverable — previously the
  Group-level `IsGroupAdmin`/`IsMember` bools collapsed manager into member.
- **auth #51**: `TokenIntrospection` gained `Organization` and
  `IdentitySetDetail []Identity` (`include=identity_set_detail`, full linked-identity
  records inline — no second `GetIdentities` call); `Identity` gained
  `IdentityType` (login vs link).
- **auth #52**: added `authorizers.NewBasicAuthAuthorizer(clientID, clientSecret)`
  for HTTP Basic client authentication, and documented on `IntrospectToken`/
  `GetDependentTokens` that a confidential client must use it (those endpoints
  authenticate the client per RFC 7662, not a user Bearer token).

### Fixed (v4 module — `github.com/scttfrdmn/globus-go-sdk/v4`)

Core wire-fidelity fixes from the Phase 2 parity audit against Python
globus-sdk v4.8.1 (both bugs affected every service):

- `core.Client.buildURL` no longer overwrites the base URL's path; it joins the
  endpoint onto the base path so version prefixes (auth `/v2`, transfer
  `/v0.10`, etc.) are preserved instead of silently dropped. Auth's project
  endpoints were made relative to match.
- `core.Client.DoRequest` now sends a `url.Values` request body as
  `application/x-www-form-urlencoded` (required by the OAuth2
  token/introspect/revoke endpoints); previously it JSON-marshalled every body.

### Changed — Tokens (v3 module — `github.com/scttfrdmn/globus-go-sdk/v3`)

- `tokens.Manager.GetToken` now returns an error when a token is **expired and
  has no refresh token**, instead of returning the dead token. A token that is
  merely close to expiry (still valid) with no refresh token is still returned
  as-is. This is a behavior change for callers that relied on receiving an
  expired, non-refreshable token back.

### Fixed — Compute non-object responses (both v3 and v4 modules)

**Breaking** for two compute methods, in both modules:

- `GetEndpoints` (`GET /v2/endpoints`) returns a top-level JSON array, so it now
  returns `([]map[string]interface{}, error)` instead of
  `(map[string]interface{}, error)` — the map form could never decode the array.
- `GetVersion` (`GET /v2/version`) returns a bare JSON string with no `service`
  (and an object with one), so it now returns `(interface{}, error)`; type-assert
  to `string` or `map[string]interface{}` as needed.

### Changed (v4 module — `github.com/scttfrdmn/globus-go-sdk/v4`)

Timers client realigned to the Python globus-sdk 4.8.1 wire (Phase 2 audit).
**Breaking** within the v4 line:

- Base URL corrected to `https://timer.automate.globus.org`; paths moved to
  `/jobs/` and `POST /v2/timer` (wrapped `{"timer": ...}`); update is now
  `PATCH /jobs/{id}`.
- Create document reshaped (`timer_type`/`name`/`schedule`/`body`, `flow_id` for
  flow timers); `Schedule` now serializes upstream once/recurring shapes
  (`interval_seconds`, structured `end`). New `NewOnceSchedule`,
  `NewRecurringSchedule`, `NewTransferTimer`, `NewFlowTimer` builders.
- `CreateTimer`/`UpdateTimer` accept an `interface{}` document; `ResumeTimer`
  takes an optional `*bool` update-credentials flag; new `CreateJob` (POST /jobs/).
- Removed phantom methods with no upstream route: `RunTimer`, `ListRuns`,
  `GetRun`, `CreateOnceTimer`, `CreateRecurringTimer`, and the `Callback`,
  `TimerRun`, `TimerRunList`, `ListRunsOptions` types.

### Changed — Transfer (v4 module, Phase 2 parity audit)

**Breaking** within the v4 line:

- Base URL is the bare host; classic routes carry `/v0.10`, tunnel/stream routes
  carry `/v2`. `SubmitTransfer`/`SubmitDelete` auto-fetch `submission_id`.
- `MakeDirectory`/`Rename` gained a `localUser` argument. `ListTasks`
  `filter_status`/`orderby` are comma-joined single params; `ListDirectoryOptions`
  gained `OrderBy`/`Filter`/`LocalUser`.
- Removed `ListEndpoints` (no `/endpoint_list` route) — use `EndpointSearch` +
  `NewEndpointSearchPager`. Tunnels/stream access points now use the real
  JSON:API `/v2/tunnels` and `/v2/stream_access_points`; `TunnelCreate`/
  `TunnelUpdate` fields changed to the JSON:API attributes/relationships; removed
  `NewTunnelsPager` (not paginated upstream).

Added (classic surface): `UpdateEndpoint`, `DeleteEndpoint`, `SetSubscriptionID`,
`SetSubscriptionAdminVerified`, `EndpointSearch`, `OperationStat`, `UpdateTask`,
`TaskEventList`, `TaskPauseInfo`, `TaskSuccessfulTransfers`, `TaskSkippedErrors`,
shared-endpoint methods, endpoint role/ACL/server methods,
`MyEffectivePauseRuleList`, and the full `EndpointManager*` family (monitored
endpoints, task inspection, admin cancel/pause/resume, pause-rule CRUD). Transfer/
Delete documents gained `submission_id`, local-user, and `filter_rules` fields.

### Changed — GCS (v4 module, Phase 2 parity audit)

**Breaking** within the v4 line — the GCS client was rebuilt to parse the real
`result#1.0.0` envelope (it previously could not decode GCS responses):

- Added `GCSResponse` envelope + DATA_TYPE unpacking; every single-object method
  unwraps `data[0]`. Marker pagination replaces JSON:API paging: removed
  `CollectionPage`/`JSONAPILinks`/`JSONAPIMeta`, rebuilt `NewCollectionPager` on
  the marker paginator, and added storage-gateway/role/user-credential pagers.
- `GetCollection` takes `(ctx, id, *GetCollectionOptions)`; `UpdateCollection`
  takes a `*CollectionDocument` (was the narrow `CollectionUpdate`).
  `ListCollectionsOptions` reworked to `mapped_collection_id`/`filter`/`include`/
  `page_size`/`marker` (removed `filter_owned`/`limit`/`offset`).
- Added the full GCS Manager surface: `GetGCSInfo` (unauthenticated),
  `GetEndpoint`/`UpdateEndpoint`, `CreateCollection`, storage gateways CRUD,
  roles CRUD, user credentials CRUD, with `*Document` request builders and typed
  responses.

Added core `DoRequestNoAuth` for the unauthenticated GCS `/info` call.

### Changed — Compute (v4 module, Phase 2 parity audit)

**Breaking** within the v4 line — upstream compute has no models/pagination, so
the client now uses passthrough `map[string]interface{}` bodies and results:

- Base URL is the host root; endpoints carry `/v2` or `/v3`. V2 and V3 are folded
  into one client with `V3`-suffixed methods.
- Removed phantom methods (no upstream route): `SubmitFunction`,
  `CancelFunction`, `ListFunctions`, `UpdateFunction`, `ListTasks`, `CancelTask`,
  `RunBatch`, `NewEndpointsPager`, `NewTasksPager`, and all invented typed models.
- `ListEndpoints`→`GetEndpoints` (only `role` param), `GetTaskStatus`→`GetTask`,
  `GetBatchStatus`→`GetTaskBatch`.
- Added: `GetVersion`, `GetResultAMQPURL`, `RegisterEndpoint`,
  `GetEndpointStatus`, `DeleteEndpoint`, `LockEndpoint`, `GetTaskGroup`, `Submit`,
  and the V3 methods (`RegisterEndpointV3`, `UpdateEndpointV3`, `LockEndpointV3`,
  `GetEndpointAllowlistV3`, `RegisterFunctionV3`, `SubmitV3`).

### Changed — Flows (v4 module, Phase 2 parity audit)

**Breaking** within the v4 line:

- `RunFlow`/`ValidateRun` send input under `body` (was `input`); `FlowInput`
  gained label/tags/run_monitors/run_managers/activity_notification_policy.
- `GetRun` takes `(ctx, runID, *GetRunOptions)`. `UpdateFlow`/`UpdateRun` use
  PUT. Removed `FlowAuthenticationPolicy` (create/update take
  `authentication_policy_id` string); `FlowCreate`/`FlowUpdate` gained the full
  upstream field set; `CreateFlow` requires input_schema.
- list_flows/list_runs/get_run_logs are marker-paginated; options reworked
  (filter_roles/filter_fulltext/orderby/marker, filter_flow_id, limit/
  reverse_order/marker). `NewFlowsPager`/`NewRunsPager` are marker-based;
  `NewRunLogsPager` added. `ListRegisteredAPIsOptions.OrderBy` is now `[]string`.
- Removed action-provider methods/types (no upstream route in globus-sdk flows).

Added: `ValidateFlow`, `GetRunDefinition`, `DeleteRun`, `ResumeRun`,
`ValidateRun`.

### Changed — Search (v4 module, Phase 2 parity audit)

**Breaking** within the v4 line:

- `GetEntry`/`DeleteEntry` now take `(ctx, indexID, subject, entryID)` and hit
  `/index/{id}/entry` with subject/entry_id as query params; added `GetSubject`/
  `DeleteSubject` for `/index/{id}/subject`.
- `UpdateIndex` uses PATCH. `AddRole` takes a `*RoleCreate` ({role_name,
  principal}) and returns `*Role`. Removed `GetRole` (no upstream route).
- Ingest consolidated into `Ingest(indexID, data)` with `NewGMetaEntryIngest`/
  `NewGMetaListIngest` (the old `IngestEntry`/`IngestBatch` methods and
  `IngestBatch`/`IngestBatchResponse` types are removed). Added `DeleteByQuery`,
  `BatchDeleteBySubject`.
- `GetTaskStatus` replaced by `GetTask` (`/task/{id}`) and `GetTaskList`
  (`/task_list/{id}`); added `Task`/`TaskList` (status field is `state`).
- `SearchQuery` now sends `@version`, `facets` is `[]map`, gained
  `post_facet_filters`/`boosts`, dropped `bypass_visible_to`. Added GET
  `SearchGet`, `Scroll`, `NewSearchPager`, `NewScrollPager`; removed the
  non-upstream `NewIndexesPager` and IndexList `limit`/`offset`. `filter_roles`
  is now a single comma-joined param.

### Changed — Groups (v4 module, Phase 2 parity audit)

**Breaking** within the v4 line — removed methods that hit nonexistent routes:

- Removed the members sub-resource (`ListMembers`, `AddMember`, `RemoveMember`,
  `UpdateMemberRole`) — use `BatchMembershipAction` (`POST /groups/{id}`) and
  read memberships via `GetGroup` with `Include: ["memberships"]`.
- Removed the roles resource entirely (`ListRoles`/`GetRole`/`CreateRole`/
  `UpdateRole`/`DeleteRole` + `Role*` types); role is a string attribute.
- Removed `ListGroups`/`ListGroupsOptions` and both pagers (Groups has no list
  route and no pagination) — use `GetMyGroups`, which returns a `[]Group`.
- `GetGroup` now takes `(ctx, groupID, *GetGroupOptions)` with a comma-joined
  `include`. `GetIdentityPreferences`/`SetIdentityPreferences` drop the group/
  identity args and hit `/preferences`. `GroupPolicies` reshaped to real keys.

Added: `BatchMembershipAction`, `GetGroupBySubscriptionID`,
`SetSubscriptionAdminVerified`, and the `BatchMembershipActions` document.

### Added — Auth (v4 module, Phase 2 parity audit)

- Identities: `GetIdentities`, `GetIdentityProviders`.
- Policies CRUD: `GetPolicy`, `GetPolicies`, `CreatePolicy`, `UpdatePolicy`, `DeletePolicy`.
- Clients CRUD: `GetClient` (by ID or FQDN), `GetClients`, `CreateClient`,
  `UpdateClient`, `DeleteClient`, plus `CreateChildClient` and
  `CreateNativeAppInstance`.
- Client credentials: `GetClientCredentials`, `CreateClientCredential`, `DeleteClientCredential`.
- Scopes CRUD: `GetScope`, `GetScopes`, `CreateScope`, `UpdateScope`, `DeleteScope`.
- `GetConsents`, `UpdateProject`, `GetDependentTokens`, `ClientCredentialsTokens`.
- OIDC: `GetOpenIDConfiguration`, `GetJWK` (host-root endpoints).
- `TokenResponse` gained `other_tokens`/`id_token`/`state` and a
  `ByResourceServer()` accessor; `TokenIntrospection` gained
  `name`/`email`/`identity_set`; `Project` gained `admins`.
- `GetAuthorizationURL` gained `session_required_*` and `session_message` params.
- New core `DoRequestURL` for endpoints outside a client's base path.

### Changed — Auth (v4 module, Phase 2 parity audit)

**Breaking** within the v4 line:

- `IntrospectToken` now takes `(ctx, token, *IntrospectOptions)` and is
  form-encoded; `RevokeToken` is form-encoded.
- `GetProjects`/`GetProject`/`CreateProject` now handle the upstream response and
  request envelopes (they previously mishandled them and returned empty data).
- `ProjectCreate` trimmed to upstream's four fields (`public_contact_info`,
  `metadata`, `project_name` removed from the create body).

### Changed — Transfer (v3 module, Phase 2 parity audit vs 3.65.0)

**Breaking** within the v3 line:

- List envelopes (`EndpointList`, `TaskList`, `FileList`) now decode items under
  the uppercase `DATA` key — they previously deserialized empty. `FileList` uses
  `endpoint` (not `endpoint_id`); `TaskList`/`FileList` gained total/offset/limit.
- `TransferItem.Checksum` replaced with `ExternalChecksum` + `ChecksumAlgorithm`;
  `TransferTaskRequest.PreserveMtime` now marshals `preserve_timestamp`.
- `Mkdir`/`Rename` gained a trailing `*MkdirOptions`/`*RenameOptions` argument
  (pass `nil` for none) carrying the optional `local_user` field.
- Subscription API split into `SetSubscriptionID(collectionID, subscriptionID)`
  and `SetSubscriptionAdminVerified(collectionID string, verified bool)` on their
  correct routes.
- `ListEndpoints`/`ListTasks`/`ListFiles` realigned to 3.65.0 wire params
  (endpoint_search filters incl. `filter_non_functional`/`filter_entity_type`;
  task_list combined `filter`+`orderby`; operation_ls `offset`+`local_user`).
  `page_size`/`page_token`/individual task `filter_*`/`excluded_types`/
  `continue_from`/`marker` are retained as divergent aliases and no longer sent.
- Removed phantom Streams/tunnel methods (`streams.go`) and the `streams-tunnels`
  example — no such routes at 3.65.0.

Added: `UpdateEndpoint`, `DeleteEndpoint`, `CreateSharedEndpoint`; bookmark CRUD;
endpoint ACL/role/server families; `OperationStat`; task `TaskEventList`/
`TaskPauseInfo`/`TaskSuccessfulTransfers`/`TaskSkippedErrors`/`UpdateTask`;
`MyEffectivePauseRuleList`/`MySharedEndpointList`/`GetSharedEndpointList`; and the
full `EndpointManager*` surface (monitored/hosted endpoints, task list/get/events,
admin cancel/pause/resume, pause-rule CRUD). New top-level request fields on
`DeleteTaskRequest` (recursive/ignore_missing/interpret_globs/local_user) and
`TransferTaskRequest` (source/destination_local_user, filter_rules).

### Changed — Compute (v3 module, Phase 2 parity audit vs 3.65.0)

**Breaking** within the v3 line:

- Removed fabricated model types (`ComputeEndpoint`, `ComputeEndpointList`,
  container/environment/dependency/batch helpers) and the `ListEndpoints`/
  `ListEndpointsOptions` surface; the compute web service defines no models or
  pagination at 3.65.0. All request bodies and responses are now
  `map[string]interface{}` passthrough documents.
- Base URL moved to the host root (`https://compute.api.globus.org/`); `/v2` and
  `/v3` prefixes live in each endpoint path.

Added V3 methods alongside their V2 counterparts: `RegisterEndpointV3`,
`UpdateEndpointV3`, `LockEndpointV3`, `GetEndpointAllowlistV3`,
`RegisterFunctionV3`, `SubmitV3`.

### Changed — Auth (v3 module, Phase 2 parity audit vs 3.65.0)

**Breaking** within the v3 line:

- Removed phantom MFA REST methods `GetMFAChallenge` and
  `RespondToMFAChallenge` (no `/oauth2/mfa/*` route at 3.65.0); MFA is completed
  by resubmitting to the token endpoint. `Identity.IdentityID`→`Identity.ID`
  (JSON `id`).

Added: `GetIdentities`, `GetIdentityProviders`, projects CRUD, policies CRUD,
clients CRUD (+`CreateChildClient`/`CreateNativeAppInstance`), client-credentials
CRUD, scopes CRUD, `GetConsents`, `OAuth2GetDependentTokens`,
`OAuth2ValidateToken`, and OIDC `GetOpenIDConfiguration`/`GetJWK`/`Userinfo`.

### Changed — Flows (v3 module, Phase 2 parity audit vs 3.65.0)

**Breaking** within the v3 line:

- Base URL corrected to `https://flows.automate.globus.org/`. `RunFlow` posts to
  `/flows/{id}/run` with input under `body` (was `/runs` + `input`).
  `UpdateFlow`/`UpdateRun` use PUT; `DeleteRun` is `POST /runs/{id}/release`.
- Removed the action-provider surface (`ListActionProviders`,
  `GetActionProvider`, `ListActionRoles`, `GetActionRole`, their iterators/batch,
  and `ActionProvider*`/`ActionRole*` types) — no upstream route at 3.65.0.
- `RunResponse` timestamp keys → `start_time`/`completion_time`; `RunLogEntry`
  timestamp → `time` (removed `run_id`).
- Added `ValidateFlow`, `ValidateRun`, `GetRunDefinition`, `DeleteRun`,
  `ResumeRun`.

### Changed — Search (v3 module, Phase 2 parity audit vs 3.65.0)

**Breaking** within the v3 line:

- Ingest/search/delete now use index-scoped routes (`/index/{id}/ingest`,
  `/index/{id}/search`, `/index/{id}/batch_delete_by_subject`).
- `IndexList` decodes `index_list`; `SearchResponse` reads `gmeta` +
  `has_next_page` (offset-paginated iterator); `DeleteDocumentsResponse` reads
  top-level `task_id`; `TaskStatusResponse` gained `index_id` and dropped
  unverified counters.
- Added `GetSearch`, `Scroll`, `DeleteByQuery`, `GetSubject`/`DeleteSubject`,
  `GetEntry`/`DeleteEntry`, `GetTaskList`, and role ops (`CreateRole`,
  `GetRoleList`, `DeleteRole`).

### Changed — Timers (v3 module, Phase 2 parity audit vs 3.65.0)

**Breaking** within the v3 line:

- Base URL corrected to `https://timer.automate.globus.org/`; paths moved to
  `/jobs/` and `POST /v2/timer` (wrapped `{"timer": ...}`); update is
  `PATCH /jobs/{id}`.
- Create document reshaped (`timer_type`/`name`/`schedule`/`body`, `flow_id` for
  flow timers); `Schedule` uses once/recurring shapes (`interval_seconds`,
  structured `end`). New `NewOnceSchedule`/`NewRecurringSchedule`/
  `NewTransferTimer`/`NewFlowTimer` builders and `CreateJob`.
- `CreateTimer`/`UpdateTimer` take an `interface{}` document; `ResumeTimer` takes
  an optional `*bool`; `CreateFlowTimer`/`CreateTransferTimer` reworked.
- Removed phantom methods/types: `RunTimer`, `ListRuns`, `GetRun`,
  `GetCurrentUser`, cron timers, and `TimerRun`/`RunResult`/`Callback`/
  `CreateTimerRequest`/`UpdateTimerRequest`/`CurrentUserInfo`.

### Changed — Groups (v3 module — `github.com/scttfrdmn/globus-go-sdk/v3`, Phase 2 parity audit vs 3.65.0)

**Breaking** within the v3 line — removed methods that hit nonexistent routes:

- Removed the members sub-resource and roles resource (`ListMembers`/`AddMember`/
  `RemoveMember`/`UpdateMemberRole` + LowLevel variants; `ListRoles`/`GetRole`/
  `CreateRole`/`UpdateRole`/`DeleteRole`; the `ChangeRole(s)`/batch builder;
  `GetGroupSubscription`; and the `Role*`/`GroupSubscription` types). Use
  `BatchMembershipAction` (`POST /groups/{id}`) and read memberships via
  `GetGroup` with `include=memberships`.
- Removed `ListGroups`/`ListGroupsV2` (no list route/pagination upstream) — use
  `GetMyGroups` (`GET /groups/my_groups`, `[]Group`, comma-joined statuses).
- `GetGroup` takes `(ctx, id, *GetGroupOptions)`; `UpdateGroup` uses PUT;
  preferences hit `/preferences`; `GetGroupBySubscriptionID` hits
  `/subscription_info/{id}`; `GroupPolicies` reshaped to real keys.

### Added (v4 module — `github.com/scttfrdmn/globus-go-sdk/v4`)

Closes the wire-visible gap to upstream Python globus-sdk **v4.8.1**.

- **Flows registered APIs** (Python SDK v4.6.0; `per_page` added v4.7.0):
  - `GetRegisteredAPI(ctx, id)` — `GET /registered_apis/{id}`
  - `ListRegisteredAPIs(ctx, options)` — `GET /registered_apis`, marker
    pagination, items under the `registered_apis` key, query params
    `filter_roles` (comma-joined), `orderby`, `marker`, `per_page`
  - `NewRegisteredAPIsPager(options)` — marker-based paginator
  - New types: `RegisteredAPI`, `RegisteredAPIRoles`, `RegisteredAPIList`,
    `ListRegisteredAPIsOptions`
- **Transfer bookmark management** (Python SDK v4.6.0, amended v4.8.0):
  - `CreateBookmark`, `GetBookmark`, `ListBookmarks`, `UpdateBookmark`,
    `DeleteBookmark` — JSON:API under `/v2/bookmarks`
  - New types: `Bookmark`, `BookmarkCreate`, `BookmarkUpdate`, `BookmarkList`,
    `ListBookmarksOptions`. No `pinned` field (removed upstream in v4.8.0).
  - **Divergence:** upstream places these on the experimental
    `TransferClientV2`; the Go v4 module folds them into `transfer.Client`,
    matching the Streams/Tunnels approach. Per upstream v4.8.1 `list_bookmarks`
    is not paginated, so `ListBookmarks` does a single-page fetch. See
    [docs/divergence.md](docs/divergence.md).

### Changed
- **Upstream parity tracking overhauled.** `.github/upstream-versions.json` now
  separates `ported` (the upstream Python SDK version this module actually
  implements) from `seen` (the latest release CI has observed). The
  `check-upstream-releases` workflow now runs daily, enumerates *every* release
  in the gap (not just the newest), files one issue per release, and only bumps
  `seen` — `ported` is bumped by humans when features land. This surfaces parity
  gaps honestly instead of hiding them.
- **v4 module `ported` parity bumped to `v4.8.1`.** `core.Version` (v4) is now
  `4.8.1`. The v4.8.0/v4.8.1 upstream changes not reflected here are
  Python-internal (orjson support, representation providers,
  `get_current_transport`) and have no Go equivalent.
- **Pre-commit hook now checks both Go modules.** `scripts/install-hooks.sh`
  previously ran `go fmt`/`go vet`/`go test` only from the repo root (the v3
  module); it now iterates over both the root (v3) and `v4/` modules.

### Fixed
- **Version constants now report the true parity point.** The `core.Version`
  constant (and `pkg.Version` in the v3 module) previously read `4.4.0` in both
  modules. Corrected to `3.65.0` (v3 module, final v3 line) and, with this
  release, `4.8.1` (v4 module). `UserAgent()` now reports the correct version.

## [4.5.0-2] - 2026-04-03

### Added (v4 module — `github.com/scttfrdmn/globus-go-sdk/v4`)

Implements the Python SDK's *application framework* layer — the pieces that manage
credentials, refresh tokens, paginate results, and handle interactive login without
writing plumbing code. Mirrors `globus_sdk.authorizers`, `globus_sdk.token_storage`,
`globus_sdk.paging`, `globus_sdk.login_flows`, and `globus_sdk.globus_app`.

- **`v4/pkg/core`** — `Authorizer` interface added to `core.Config`:
  - New `Authorizer` interface: `GetAuthorizationHeader(ctx) (string, error)` + `HandleMissingAuthorization(ctx) bool`
  - `Config.Authorizer` field: when set, `DoRequest` calls it for the Authorization header instead of using the static `AccessToken`
  - `Config.Validate()` now accepts either `AccessToken` OR `Authorizer` (previously required `AccessToken`)

- **`v4/pkg/authorizers`** — BETA — mirrors `globus_sdk.authorizers`:
  - `AccessTokenAuthorizer` — static bearer token, never refreshes
  - `RefreshTokenAuthorizer` — auto-refreshes using a refresh token; options: `WithInitialAccessToken`, `WithOnRefresh`, `WithAuthBaseURL`, `WithHTTPClient`
  - `ClientCredentialsAuthorizer` — obtains tokens via OAuth2 client credentials grant; options: `WithClientCredentialsAuthBaseURL`, `WithClientCredentialsHTTPClient`
  - Internal `renewingAuthorizer` base: mutex-protected, 60-second proactive refresh threshold

- **`v4/pkg/tokenstorage`** — BETA — mirrors `globus_sdk.token_storage`:
  - `TokenData` struct with `IsExpired()` and `ExpiresIn()` helpers
  - `TokenStorage` interface: `Store`, `Get`, `Remove`, `GetAll`, `Close`
  - `MemoryTokenStorage` — thread-safe, in-process storage
  - `JSONTokenStorage` — atomic file-backed storage (write-then-rename); namespace-partitioned; format `{"version":"2.0","by_rs":{...}}`

- **`v4/pkg/paging`** — BETA — mirrors `globus_sdk.paging`:
  - Generic `Paginator[T any]` interface: `HasNext() bool` + `NextPage(ctx) ([]T, error)`
  - `LimitOffsetPaginator[T]` — auto-increments offset until `fetched >= total`
  - `MarkerPaginator[T]` — cursor-based, stops when server returns `hasMore = false`
  - `NextTokenPaginator[T]` — token-based, stops when `hasNextPage = false`
  - `JSONAPIPaginator[T]` — follows `Links.Next` absolute URLs (JSON:API spec)
  - `gcs.CollectionPager` migrated to use `JSONAPIPaginator` internally (API unchanged)
  - `NewPager()` factory methods added to service clients:
    - `transfer.Client`: `NewEndpointsPager`, `NewTasksPager`, `NewTunnelsPager`
    - `flows.Client`: `NewFlowsPager`, `NewRunsPager`
    - `search.Client`: `NewIndexesPager`
    - `groups.Client`: `NewGroupsPager`, `NewMembersPager`
    - `compute.Client`: `NewEndpointsPager`, `NewTasksPager`

- **`v4/pkg/login`** — BETA — mirrors `globus_sdk.login_flows`:
  - `LoginFlowManager` interface + `AuthParams` + `LoginResult`
  - `CommandLineLoginFlowManager` — prints authorization URL, reads auth code from stdin, exchanges for tokens; handles Globus Auth `other_tokens` extension for multi-resource-server responses; options: `WithCLIRedirectURI`, `WithCLIAuthBaseURL`, `WithCLIHTTPClient`

- **`v4/pkg/app`** — BETA — mirrors `globus_sdk.globus_app`:
  - `GlobusApp` interface: `Login`, `Logout`, `LoginRequired`, `GetAuthorizer`, `AddScopeRequirements`, `Close`
  - `AppConfig`: `TokenStorage`, `LoginFlowManager`, `RequestRefreshTokens`, `Environment`
  - `UserApp` — interactive browser login; `GetAuthorizer` returns `RefreshTokenAuthorizer` (if refresh token available) or `AccessTokenAuthorizer`; `LoginRequired()` checks all registered resource servers
  - `ClientApp` — machine-to-machine; `GetAuthorizer` returns `ClientCredentialsAuthorizer`; `Login`/`Logout` are no-ops

- **Version**: v4 module version bumped to `4.5.0-2`

## [4.5.0-1] - 2026-04-03

### Added (v4 module — `github.com/scttfrdmn/globus-go-sdk/v4`)

- **GCS package** (`v4/pkg/services/gcs`) — EXPERIMENTAL:
  - `CollectionClient` with `GetCollection`, `ListCollections`, `UpdateCollection`, `DeleteCollection`, `NewCollectionPager`
  - `Downloader` with `ReadFile`, `ReadFileAsText` for HTTPS file access without Transfer service
  - `CollectionPager` — JSON:API cursor-based paginator

- **Auth**: `GetAuthorizationURL`, `StartDeviceAuthorization`, `PollDeviceAuthorization`, `WaitForDeviceAuthorization` (RFC 8628 device flow, Python SDK v4.0.0)

- **Compute**: `RegisterFunction`, `UpdateFunction`, `DeleteFunction`, `GetTaskStatus`, `ListTasks`, `CancelTask`, `RunBatch`, `GetBatchStatus`; models: `FunctionDefinition`, `FunctionRegistration`, `FunctionUpdate`, `BatchTaskRequest`, `BatchTaskResponse`, `BatchTaskStatus`

- **Flows**: `CreateFlow`, `UpdateFlow`, `DeleteFlow`, `UpdateRun`, `GetRunLogs`, `WaitForRun`; action providers: `ListActionProviders`, `GetActionProvider`, `ListActionRoles`, `GetActionRole`; models: `ActionProvider`, `ActionProviderList`, `ActionRole`, `ActionRoleList`

- **Groups**: `UpdateMemberRole`, `GetGroupPolicies`, `SetGroupPolicies`, `GetMyGroups`, `GetRole`, `ListRoles`, `CreateRole`, `UpdateRole`, `DeleteRole`, `GetIdentityPreferences`, `SetIdentityPreferences`, `GetMembershipFields`, `SetMembershipFields`; models: `RoleCreate`, `RoleUpdate`, `RoleList`, `IdentityPreferences`, `MembershipFields`

- **Search**: `IndexList` (Python SDK v4.5.0), `GetTaskStatus`; models: `IndexList`, `ListIndexesOptions`, `IngestTaskStatus`

- **Timers**: `CreateTransferTimer`, `RunTimer`, `ListRuns`, `GetRun`; models: `TimerRun`, `TimerRunList`, `ListRunsOptions`

- **Transfer**: `GetSubmissionID`, `ListStreamAccessPoints`, `UpdateTunnel` nil-data validation

- **Test coverage**: `v4/pkg/testhelpers` shared helpers; `client_test.go` for all 7 service packages; `tunnel_test.go` covering all 8 BETA Streams/Tunnel methods

- **Version**: v4 module version bumped to `4.5.0`

### Changed (v3 module — `github.com/scttfrdmn/globus-go-sdk/v3`)

- **Version alignment**: v3 module version scheme now tracks the upstream Python SDK
  version exactly. Previous version `3.60.0-1` is superseded by `4.5.0-1` to
  reflect that this module implements the Python SDK v4.5.0 service client API
  in Go v3-module style (stable, production-ready). No functional changes.


## [4.4.0-2] - 2026-02-17

### Fixed
- **Groups `SetSubscriptionAdminVerified` endpoint** (v3 module): Regression from rebase during v4.4.0-1 reverted the correct API path
  - Endpoint corrected: `/groups/{id}/subscription_id` → `/groups/{id}/subscription`
  - `DATA_TYPE` corrected: `subscription_id_update` → `subscription_update`

### Added (v4 module — `github.com/scttfrdmn/globus-go-sdk/v4`)
- **v4 module synced from 4.2.0 to 4.4.0**
- **Search**: `ReopenIndex(ctx, indexID)` — reopen a previously deleted index (Python SDK v4.0.0b1)
- **Flows**: `FlowAuthenticationPolicy` struct; `FlowCreate` and `FlowUpdate` types with `AuthenticationPolicy` field (Python SDK v4.1.0)
- **Transfer**: Full Streams/Tunnel API (Python SDK v4.3.0–v4.4.0):
  - `CreateTunnel`, `GetTunnel`, `UpdateTunnel`, `DeleteTunnel`, `ListTunnels`
  - `GetStreamAccessPoint`
  - `GetTunnelEvents`
  - New types: `Tunnel`, `TunnelList`, `TunnelCreate`, `TunnelUpdate`, `StreamAccessPoint`, `TunnelEvent`, `TunnelEventList`, `ListTunnelsOptions`, `ListTunnelEventsOptions`
- **Version**: v4 module version constant bumped to `4.4.0`

## [4.4.0-1] - 2026-02-17

### Added
- **Python SDK v4.4.0 synchronization** (v3 module)
  - **Transfer**: `GetTunnelEvents(ctx, tunnelID, options)` - fetch events associated with a Globus Streams tunnel

## [4.3.0-1] - 2026-01-15

### Added
- **Python SDK v4.3.0 synchronization** (v3 module) — Comprehensive Globus Streams API support in `TransferClient` (`pkg/services/transfer/streams.go`):
  - `CreateTunnel(ctx, data)` - create a new Globus Streams tunnel
  - `GetTunnel(ctx, tunnelID)` - retrieve a tunnel by ID
  - `UpdateTunnel(ctx, tunnelID, data)` - update an existing tunnel
  - `DeleteTunnel(ctx, tunnelID)` - delete a tunnel
  - `ListTunnels(ctx, options)` - list tunnels owned by current user
  - `GetStreamAccessPoint(ctx, accessPointID)` - fetch a Stream Access Point
  - New types: `Tunnel`, `TunnelList`, `CreateTunnelData`, `UpdateTunnelData`, `StreamAccessPoint`, `TunnelEvent`, `TunnelEventList`

## [4.2.0-1] - 2025-12-10

### Added
- **Python SDK v4.2.0 synchronization** (v3 module)
  - **Timers**: `FlowUserScope(flowID string) string` — returns the scope string needed for a TimersClient to execute a specific flow (Python SDK equivalent: `add_app_flow_user_scope()` on GlobusApp)
  - **Timers**: `Close()` method on `Client` for releasing idle HTTP connections
- **v4 module created** (`github.com/scttfrdmn/globus-go-sdk/v4`) — clean-room v4 implementation with context-first API design, explicit scopes, and `Close()` on all service clients

## [4.1.0-1] - 2025-11-01

### Added
- **Python SDK v4.1.0 synchronization** (v3 module)
  - **Flows**: `FlowAuthenticationPolicy` struct for specifying authentication requirements on flows
  - **Flows**: `AuthenticationPolicy *FlowAuthenticationPolicy` field added to `FlowCreateRequest` and `FlowUpdateRequest`
  - Note: Service support for authentication policy may be pending as of this release

## [4.0.1-1] - 2025-10-20

### Fixed
- **Python SDK v4.0.1 synchronization** (v3 module)
  - **Transfer**: Added missing `SetSubscriptionAdminVerified(ctx, endpointID, subscriptionID)` with corrected route (Python SDK since v3.59.0, route-fixed in v4.0.1)

## [4.0.0-1] - 2025-10-15

### Added
- **Python SDK v4.0.0 synchronization** (v3 module)
  - **Search**: `ReopenIndex(ctx, indexID)` — reopen a previously deleted search index (Python SDK v4.0.0b1)
  - **Flows**: `ListRuns()` was already present in the Go SDK

### Deprecated
- The following methods remain in the codebase with deprecation warnings but are scheduled for removal in Go SDK v5.0.0:
  - `TransferClient.SetupGridFTPV4Server()` (deprecated v3.61.0)
  - `TransferClient.ConfigureGCSV4Endpoint()` (deprecated v3.61.0)
  - `TransferClient.GetGCSV4ServerList()` (deprecated v3.61.0)
  - `NewComputeClientV2()` in pkg root (deprecated v3.61.0)
  - `GroupsClient.SetSubscriptionAdminVerifiedID()` (deprecated v3.63.0)

### Technical Notes
- **Breaking changes from Python SDK v4.0.0 not yet applied to Go SDK v4.x**:
  - `GlobusAPIError.code` still defaults to `"Error"` (Python SDK changed default to `nil`)
  - Client base path handling unchanged (Python SDK removed automatic base_path prepending)
  - Scope system changes (Python SDK made Scope immutable, added ScopeParser) not yet ported
  - These breaking changes will be addressed in a future Go SDK v5.0.0 release

## [3.65.0-1] - 2025-10-02

### Added
- **Python SDK v3.65.0 synchronization**
  - **Groups**: `GetMyGroups()` now accepts `statuses []string` parameter for filtering groups by membership status (e.g., "active", "invited", "pending")
  - **Groups**: New batch role change operations:
    - `ChangeRole(ctx, groupID, identityID, roleID string) error` - single role change
    - `ChangeRoles(ctx, changes []RoleChange) (*BatchRoleChangeResult, error)` - batch role changes
    - `NewBatchMembershipActions() *BatchMembershipActions` - fluent batch builder with `ChangeRole()` and `Execute()` methods
  - **Flows**: New `FlowTimer` payload class for creating Globus Timers that execute flows:
    - `NewFlowTimer(name, flowID string, flowInput map[string]interface{}, schedule TimerSchedule) *FlowTimer`
    - Schedule types: `NewCronSchedule()`, `NewIntervalSchedule()`, `NewOnceSchedule()`
    - Builder methods: `WithCallbackURL()`, `WithFlowScope()`, `WithRunManagers()`, `WithRunMonitors()`
    - `Validate()` method for pre-submission validation

### Technical Details
- **Version**: Updated SDK version constant to 3.65.0
- **New Files**: `pkg/services/groups/batch.go`, `pkg/services/flows/timer.go`
- **Python SDK Parity**: Maintains synchronization with upstream Globus Python SDK v3.65.0
- **Backward Compatibility**: Full backward compatibility; `GetMyGroups()` `statuses` parameter is optional (nil = all statuses)

## [3.64.0-1] - 2025-09-25

### Added
- **Python SDK v3.64.0 synchronization**
  - **Search**: `UpdateIndex(ctx context.Context, indexID string, request *IndexUpdateRequest) (*Index, error)` method for updating search index metadata

### Technical Details
- **Version**: Updated SDK version constant to 3.64.0
- **Python SDK Parity**: Maintains synchronization with upstream Globus Python SDK v3.64.0

## [3.63.0-1] - 2025-09-18

### Changed
- **Python SDK v3.63.0 synchronization**
  - **Method Rename**: `SetSubscriptionAdminVerifiedID` renamed to `SetSubscriptionAdminVerified` in Groups client
  - Updated method naming to match upstream Python SDK v3.63.0 naming convention
  - Updated all tests to use new method name for consistency

### Deprecated
- **Groups Client Method**
  - `SetSubscriptionAdminVerifiedID()` method is now deprecated in favor of `SetSubscriptionAdminVerified()`
  - Deprecated method remains functional and delegates to the new method for backward compatibility
  - Will be removed in a future major version

### Technical Details
- **Version**: Updated SDK version constant to 3.63.0
- **Backward Compatibility**: Full backward compatibility maintained through deprecated method delegation
- **Testing**: All existing tests updated to use new method names while maintaining deprecated method testing
- **Python SDK Parity**: Maintains synchronization with upstream Globus Python SDK v3.63.0

This release maintains our commitment to tracking upstream Python SDK releases while ensuring backward compatibility for existing users.

## [3.62.0-3] - 2025-08-08

### Added
- **Comprehensive Testing Enhancement Infrastructure**
  - Complete Phase 1 & Phase 2 testing infrastructure following Python SDK patterns
  - **71 comprehensive tests** across unit, functional, and integration test suites
  - **Metadata-driven testing system** with JSON test scenarios for enhanced test organization
  - **Shared testing utilities** in `pkg/testhelpers/` for consistent test patterns across services
  - **Enhanced error scenario testing** with systematic HTTP error code coverage (4xx, 5xx responses)
  - **Workflow-based functional testing** for end-to-end user journey validation
  - **Python SDK parity method testing** covering all 9 parity methods with comprehensive validation

- **New Testing Infrastructure Files**
  - `pkg/testhelpers/fixtures.go` - Shared testing infrastructure and utilities
  - `pkg/services/groups/unit/*` - Comprehensive unit testing suite with 8 test files
  - `pkg/services/groups/functional/*` - Workflow-based functional tests
  - `pkg/services/groups/integration/*` - End-to-end integration testing
  - `TESTING_ENHANCEMENT_PLAN.md` - Complete testing strategy and implementation roadmap

- **Enhanced Test Coverage**
  - **Error Scenario Testing**: Systematic testing of all HTTP error conditions with JSON error response parsing
  - **Subscription Method Testing**: Complete test coverage for v3.62.0 subscription functionality
  - **Python SDK Parity Validation**: Integration tests covering all 9 Python SDK parity methods
  - **Metadata-Driven Test Scenarios**: 15+ structured test cases with variable substitution and templates
  - **Network Error Handling**: Timeout, connection failure, and network-level error scenario testing

### Changed
- **Improved Error Handling in Groups Client**
  - Enhanced `doRequestLowLevel` method to properly handle `core.Error` types
  - Fixed JSON error response parsing with proper `GlobusError` creation
  - Improved error propagation from core HTTP client to service-specific clients

- **Enhanced Test Organization**
  - Restructured groups service testing into unit, functional, and integration test suites
  - Implemented consistent test patterns following upstream Python SDK approaches
  - Added emoji-based test logging for better test output readability

### Fixed
- **Network Timeout Test Stability**
  - Fixed hanging network timeout tests by replacing infinite blocking with controlled timeouts
  - Improved test reliability and reduced CI/CD execution time

### Technical Details
- **Files Modified**: 4 files enhanced (422 lines added)
- **New Files**: 13 new test infrastructure files (4,000+ lines)
- **Test Suite Coverage**: Unit tests, functional workflows, integration scenarios, error handling, and model validation
- **Python SDK Parity**: Complete testing of all subscription management, policy configuration, identity preferences, and membership field methods
- **Infrastructure Improvements**: Mock server enhancements, variable substitution system, dependency resolution, and test case generation utilities

This release significantly enhances the SDK's testing infrastructure to ensure robust quality assurance and maintainability, following proven patterns from the upstream Python SDK while maintaining full backward compatibility.

## [3.62.0-2] - 2025-01-27

### Fixed
- **Version consistency fix**
  - Corrected Version constant in `pkg/core/version.go` from "3.60.0" to "3.62.0"
  - Ensures consistency with v3.62.0 release tags and numbering
  - Addresses oversight from v3.62.0-1 release process

## [3.62.0-1] - 2025-01-27

### Added
- **Python SDK v3.62.0 feature synchronization**
  - Maintained synchronized versioning with Python SDK v3.62.0
  - Groups service subscription_id support
  - SetSubscriptionAdminVerifiedID() method for setting group subscription IDs (admin-only)
  - GetGroupSubscription() method for retrieving group subscription information
  - GroupSubscription type for handling subscription data

### Changed
- **Version synchronization**
  - Updated SDK version to 3.62.0 to match Python SDK v3.62.0
  - All changes maintain backward compatibility with existing v3.61.x code

## [3.61.0-1] - 2025-01-27

### Added
- **Python SDK v3.61.0 feature synchronization**
  - Maintained synchronized versioning with Python SDK v3.61.0
  - Added comprehensive deprecation warnings for legacy functionality

### Deprecated
- **Globus Connect Server v4 support**
  - SetupGridFTPV4Server() method deprecated
  - ConfigureGCSV4Endpoint() method deprecated  
  - GetGCSV4ServerList() method deprecated
  - GCSV4Config, GCSV4ServerList, GCSV4Server types deprecated
  - All GCS v4 methods will emit deprecation warnings when used
- **ComputeClient alias deprecated**
  - ComputeClient type alias deprecated in favor of compute.Client
  - NewComputeClientV2() function deprecated in favor of compute.NewClient()
  - Users encouraged to use compute.Client directly

### Changed
- Updated SDK version to v3.61.0 to maintain Python SDK synchronization

## [3.60.0-1] - 2025-01-27

### Added
- **Version synchronization with Python SDK**
  - Updated versioning to hybrid format `[PYTHON_SDK_VERSION]-[GO_SDK_BUILD]` (v3.60.0-1)
  - Implemented synchronized versioning with Python SDK v3.60.0  
  - Added comprehensive versioning strategy documentation (VERSIONING_STRATEGY.md)
  - Updated module path to github.com/scttfrdmn/globus-go-sdk/v3
- **Globus Auth Requirements Error (GARE) support**
  - Added GlobusAuthRequirementsError type for handling dependent consent errors
  - Implemented recognition of `dependent_consent_required` errors from Auth API
  - Added support for authorization parameters containing dependent scopes
  - Added helper functions: IsGlobusAuthRequirementsError(), IsConsentRequired(), IsDependentConsentRequired()
- **Unified error handling system**
  - Standardized `GlobusError` type across all services
  - Added consistent error context and debugging information
  - Implemented service-specific error codes and messages
- **Consistent client initialization patterns**
  - Unified `NewClient()` functions across all services
  - Standardized configuration and options handling
  - Enhanced client lifecycle management
- **Standardized response and pagination patterns**
  - Unified `Response[T]` wrapper structures
  - Consistent `PaginatedResponse[T]` across all services
  - Enhanced metadata handling and request tracking
- **Updated API versions to match current Globus APIs**
  - Transfer API updated to latest v0.10+ endpoints
  - Auth API aligned with current OAuth2 specifications
  - Groups API updated to v2 endpoints
  - Search API updated to v1 with latest features
  - Flows API updated to v1 endpoints
  - Compute API updated to v2 endpoints
  - Timers API updated to v1 endpoints
- **Enhanced deprecation system matching Python SDK**
  - Added deprecation warnings and migration guidance
  - Implemented deprecation lifecycle management
  - Added deprecation reporting tools
- **Keep a Changelog compliance**
  - Improved changelog structure and consistency
  - Added semantic versioning compliance
  - Enhanced release documentation standards

### Changed
- **BREAKING**: Version updated from v0.9.15 to v3.60.0 to align with Python SDK
- **BREAKING**: Unified error handling - all services now use `GlobusError` type
- **BREAKING**: Standardized client initialization - all services use consistent `NewClient()` pattern
- **BREAKING**: Consistent response structures - all services use `Response[T]` wrapper
- **BREAKING**: Updated API endpoints to match current Globus APIs
- **BREAKING**: Reorganized package structure for better consistency
- Enhanced documentation structure and consistency
- Updated examples and documentation for v3.60.0

### Deprecated
- Legacy error handling patterns (will be removed in v4.0.0)
- Old client initialization methods (will be removed in v4.0.0)
- Inconsistent response structures (will be removed in v4.0.0)

### Removed
- Legacy debugging utilities (moved to proper package structure)
- Deprecated lint tools (replaced with modern alternatives)
- Inconsistent internal APIs (replaced with unified patterns)

### Fixed
- Fixed internal consistency issues across services
- Corrected API version mismatches
- Fixed package conflicts in debug files
- Resolved function redeclarations across the codebase
- Updated auth and transfer client usage patterns
- Replaced deprecated io/ioutil with io package functions
- Fixed variable naming to avoid conflicts (e.g., `err` → `tokenErr`)
- Improved error handling in contract tests
- Fixed missing imports in compute example files

### Security
- Enhanced token handling security
- Improved credential validation mechanisms  
- Updated security practices to match current standards

### Migration from v0.9.x

This release introduces **breaking changes** that require migration:

1. **Update import paths**:
   ```go
   // OLD
   import "github.com/scttfrdmn/globus-go-sdk/pkg/services/auth"
   
   // NEW  
   import "github.com/scttfrdmn/globus-go-sdk/v3/pkg/services/auth"
   ```

2. **Update go.mod**:
   ```bash
   go get github.com/scttfrdmn/globus-go-sdk/v3
   ```

3. **Version tracking**: The SDK now follows Python SDK versioning with format `[PYTHON_SDK_VERSION]-[GO_SDK_BUILD]`

4. **GARE support**: New error handling for dependent consent scenarios - see auth package documentation

For detailed migration guidance, see [VERSIONING_STRATEGY.md](VERSIONING_STRATEGY.md).

## [0.9.15] - 2025-05-08

### Fixed
- Properly tagged release for the connection pool functions fix (issue #13)
  - Ensured correct Git tag pointing to the fixed code
  - Verified build works with downstream dependencies
  - Fixed tagging issues from previous release attempts

## [0.9.15] - 2025-05-08

### Fixed
- Properly tagged release for the connection pool functions fix (issue #13)
  - Ensured correct Git tag pointing to the fixed code
  - Verified build works with downstream dependencies
  - Fixed tagging issues from previous release attempts

## [0.9.14] - 2025-05-07

### Fixed
- Verified and reinforced fix for missing connection pool functions (issue #13)
  - Added comprehensive test suite to validate connection pool functions
  - Added verification script to confirm proper implementation
  - Ensured all required functions are properly defined and exported

### Added
- Comprehensive test coverage for connection pool functions
  - Added unit tests in pkg/core/connection_pool_test.go
  - Added verification script in scripts/verify_connection_pool_functions.go
  - Added test harness to simulate downstream project usage

## [0.9.13] - 2025-05-07

### Fixed
- Restored missing connection pool functions that were referenced in transport_init.go
  - Added missing SetConnectionPoolManager and EnableDefaultConnectionPool functions
  - Added GetConnectionPool and GetHTTPClientForService helper functions
  - Fixed breaking changes introduced in v0.9.11 that caused downstream projects to fail compilation

## [0.9.11] - 2025-05-07

### Fixed
- Fixed string formatting issues in example files
- Added missing ExpiresAt() method to TokenResponse in auth package
- Fixed client initialization patterns with proper error handling
- Fixed GitHub Actions workflow for API compatibility testing
- Updated API compatibility workflow to properly handle GitHub token authentication
- Fixed type references in integration tests

## [0.9.10] - 2025-05-07

### Fixed
- Fixed build error with undefined `httppool.NewHttpConnectionPoolManager` function
- Updated connection pool initialization to use the global pool manager

## [0.9.9] - 2025-05-07

### Added
- Comprehensive API compatibility testing suite
- Interface implementation verification tests
- Dependent project build test script
- Compiler-enforced API contracts using interfaces
- GitHub Actions workflow for API compatibility checks

### Changed
- Updated version to 0.9.9

## [0.9.8] - 2025-05-07

### Fixed
- Added GetVersionCheck() and SetVersionCheck() methods to Config in pkg/core/config/config.go
- Updated api_version.go to use GetVersionCheck() and SetVersionCheck() instead of direct field access
- Added SyncChecksum alias for SyncLevelChecksum in transfer package for backward compatibility
- Updated version to 0.9.8

## [0.9.7] - 2025-05-07

### Fixed
- Fixed mfaErr variable detection in auth/mfa.go
- Ensured VersionCheck field in Config struct is properly exported

## [0.9.6] - 2025-05-07

### Fixed
- Fixed duplicate tokenRequest method in auth/mfa.go
- Fixed type naming consistency with ClientConfig in transfer package
- Fixed incorrect DeleteItem structure in test and debug files
- Removed redundant Recursive field from DeleteItem that's unsupported by the API
- Fixed JSON marshaling issues with function fields in ResumableTransferOptions
- Added proper DataType setting for TransferItems in resumable transfers
- Fixed duplicate setupMockServer functions in transfer tests

## [0.9.5] - 2025-05-07

### Fixed
- Resolved import cycle issues between packages
- Restructured connection pool management to use interfaces
- Added additional pool configuration capabilities
- Created improved pool manager implementation

## [0.9.4] - 2025-05-07

### Fixed
- Added missing ClientInterface methods to Client type
- Fixed unused imports in client_with_pool.go
- Resolved interface implementation issues causing compilation errors in consuming applications

## [0.9.3] - 2025-05-07

### Fixed
- Added missing logging.go file in transport package that caused compilation errors
- Fixed "undefined: logRequest and logResponse" errors when using the SDK

## [0.9.2] - 2025-05-07

### Added
- Versioned documentation with Hugo-book theme
- GitHub Pages deployment workflows for documentation
- Comprehensive documentation for all API surfaces
- Enhanced GitHub Actions workflows with better CI/CD integration

### Fixed
- Documentation deployment issues
- Version compatibility checking in service clients
- GitHub Pages configuration
- Minor documentation formatting issues

## [0.9.1] - 2025-05-02

### Fixed
- Added missing interfaces package required by SDK consumers
- Fixed dependency issues when importing the SDK
- Added interface definitions for authorization, client operations, connection pools, and transport

## [0.9.0] - 2025-05-02

### Added
- Enhanced Compute service with workflow and task group capabilities
- Workflow management (creation, execution, status tracking)
- Dependency graph support for complex compute workflows
- Task group functionality for parallel execution
- Expanded container management capabilities
- Environment and secret management
- Improved API version compatibility checking
- Enhanced HTTP debugging with detailed request/response logging
- New example for Compute workflows and task groups

### Fixed
- Improved error handling in transport layer
- Enhanced connection pool management for better stability
- Fixed integration tests for all service clients
- Standardized error reporting formats across services
- Improved thread safety in concurrent operations

## [0.8.0] - 2025-03-15

### Added
- Compute service implementation
  - Batch job support
  - Container management
  - Dependency handling
  - Environment configuration
- Enhanced Auth package with options pattern
- Added Transport layer interfaces

### Changed
- Updated client implementation with connection pooling
- Improved error handling
- Enhanced logging with context-based logging

### Fixed
- Token refresh handling
- Race conditions in transport layer
- Authentication error handling

## [0.7.0] - 2025-01-30

### Added
- Flows service implementation
  - Flow management
  - Execution control
  - Status monitoring
- Search service implementation
  - Advanced query capabilities
  - Indexing operations
  - Result pagination
- Timers service implementation

### Changed
- Refactored Transfer service for better performance
- Improved error types and handling
- Enhanced documentation

### Fixed
- Memory leaks in Transfer operations
- Authentication token handling bugs

## [0.6.0] - 2024-12-05

### Added
- Groups service implementation
  - Group management (create, list, update, delete)
  - Membership management (add, remove, update roles)
  - Role management operations
- Transfer service implementation
  - File and directory operations
  - Task management
  - Status monitoring
- Auth service implementation
  - OAuth flow implementations
  - Token management

### Changed
- Improved SDK configuration options
- Enhanced error handling

### Fixed
- Connection handling in HTTP client
- Error propagation issues

## [0.5.0] - 2024-10-15

### Added
- Initial SDK framework
- Core client implementation
- Configuration management
- HTTP transport layer
- Basic authorization mechanisms

[Unreleased]: https://github.com/scttfrdmn/globus-go-sdk/compare/v3.60.0...HEAD
[3.60.0]: https://github.com/scttfrdmn/globus-go-sdk/compare/v0.9.15...v3.60.0
[0.9.15]: https://github.com/scttfrdmn/globus-go-sdk/compare/v0.9.14...v0.9.15
[0.9.14]: https://github.com/scttfrdmn/globus-go-sdk/compare/v0.9.13...v0.9.14
[0.9.13]: https://github.com/scttfrdmn/globus-go-sdk/compare/v0.9.12...v0.9.13
[0.9.12]: https://github.com/scttfrdmn/globus-go-sdk/compare/v0.9.11...v0.9.12
[0.9.11]: https://github.com/scttfrdmn/globus-go-sdk/compare/v0.9.10...v0.9.11
[0.9.10]: https://github.com/scttfrdmn/globus-go-sdk/compare/v0.9.9...v0.9.10
[0.9.9]: https://github.com/scttfrdmn/globus-go-sdk/compare/v0.9.8...v0.9.9
[0.9.8]: https://github.com/scttfrdmn/globus-go-sdk/compare/v0.9.7...v0.9.8
[0.9.7]: https://github.com/scttfrdmn/globus-go-sdk/compare/v0.9.6...v0.9.7
[0.9.6]: https://github.com/scttfrdmn/globus-go-sdk/compare/v0.9.5...v0.9.6
[0.9.5]: https://github.com/scttfrdmn/globus-go-sdk/compare/v0.9.4...v0.9.5
[0.9.4]: https://github.com/scttfrdmn/globus-go-sdk/compare/v0.9.3...v0.9.4
[0.9.3]: https://github.com/scttfrdmn/globus-go-sdk/compare/v0.9.2...v0.9.3
[0.9.2]: https://github.com/scttfrdmn/globus-go-sdk/compare/v0.9.1...v0.9.2
[0.9.1]: https://github.com/scttfrdmn/globus-go-sdk/compare/v0.9.0...v0.9.1
[0.9.0]: https://github.com/scttfrdmn/globus-go-sdk/compare/v0.8.0...v0.9.0
[0.8.0]: https://github.com/scttfrdmn/globus-go-sdk/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/scttfrdmn/globus-go-sdk/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/scttfrdmn/globus-go-sdk/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/scttfrdmn/globus-go-sdk/releases/tag/v0.5.0