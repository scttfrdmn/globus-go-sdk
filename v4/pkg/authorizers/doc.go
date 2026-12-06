// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2025-2026 Scott Friedman and Project Contributors

// Package authorizers provides implementations of the core.Authorizer interface,
// mirroring the Python SDK's globus_sdk.authorizers module.
//
// # Available Authorizers
//
//   - AccessTokenAuthorizer: static bearer token, never refreshes
//   - RefreshTokenAuthorizer: automatically refreshes using a refresh token
//   - ClientCredentialsAuthorizer: obtains tokens via client credentials grant
//
// # Errors
//
// When the token endpoint answers a refresh or client credentials request
// with an error status (e.g. 400 invalid_grant for a revoked refresh token),
// GetAuthorizationHeader returns a *core.APIError built from that response, as
// Python raises AuthAPIError: StatusCode, Code (the OAuth2 "error"), Details,
// RawBody and HTTPResponse are set. A core.Client wraps an authorizer's error
// in a *core.NetworkError with Operation "get_auth_header"; errors.As finds the
// *core.APIError through it.
//
// # Stability: BETA
//
// The API of this package may have minor changes in minor releases.
package authorizers
