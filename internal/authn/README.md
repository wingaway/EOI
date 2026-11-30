# authn · Authentication

The P2 authentication layer. It exposes only `Principal` and `Authenticator`/`PrincipalAuthenticator`; HTTP handlers obtain tenant, actor and roles/permissions through `authn.FromRequest` or `AuthenticatePrincipal`.

## Principal

| Field | Meaning |
|---|---|
| `TenantID` | Tenant; every business object must match |
| `ActorType/ActorID` | `human`/`ai_agent`/`business_software`/`external_service`/`physical_device` plus subject ID |
| `Roles` | Role directory input, merged into permissions by `authz.Apply` |
| `Permissions` | JWT `permissions` + `scope`, or static configuration |
| `Issuer/Subject/Audience` | JWT identity source |
| `Method` | `jwt` or `static` |
| `AssuranceLevel` | For example `mfa`, `service_token` |
| `ExpiresAt` | JWT expiry |

## Authenticators

- `StaticAuthenticator`: local/test token with `Token`, `TenantID`, `ActorType/ActorID`, `Roles`, `Permissions`. An empty token returns the principal; the CLI does not attach authentication when the token is empty.
- `JWTAuthenticator`: hand-written HS256/RS256 validation for `iss/aud/exp/nbf/iat`, `sub`, tenant claim, actor claim, roles/permissions/scope. Rejects `none`, unknown algorithms and oversized tokens.
- `JWTConfig`: `Issuer`, `Audience`, `ExpectedTenant`, `Keys`, `ClockSkew`, `TenantClaim`, `ActorClaim`, `ActorTypeClaim`, `RolesClaim`, `PermissionsClaim`, `RequireActor`, `AllowedActorTypes`.
- `KeySet`: `NewHMACKeySet`, `NewRSAKeySet`, `NewRemoteJWKSet`, `ResolveOIDCJWKSURL`. Remote JWKS is cached for 5 minutes, limited to 1 MiB and accepts only RSA `sig` keys.
- `ServerTLSConfig`: `--tls-cert/--tls-key` enables HTTPS; `--client-ca` enables `RequireAndVerifyClientCert` with TLS 1.2 minimum.

## Tenant binding

- The JWT tenant claim must be non-empty. When `X-Tenant-ID` is present it must equal the token tenant; `ExpectedTenant` can pin an additional tenant.
- For static tokens, `X-Tenant-ID` must equal `TenantID` when present; otherwise the token tenant is used.
- The HTTP layer also validates `tenant_id` in the body; both the authentication layer and handlers fail closed.

## Tests

`go test ./internal/authn -count=1 -v`

Covers HS256, tenant mismatch, expired/wrong audience, RS256 static keys, remote JWKS, OIDC discovery with a fixed issuer, and mTLS requiring a client certificate.

## Boundaries

- HS256/RS256 only; ES256/PS256 are not supported.
- mTLS is transport-level verification only; it does not map certificates to tenants/actors.
- Static tokens are single-token, single-tenant and intended for local integration, not production IdP.
