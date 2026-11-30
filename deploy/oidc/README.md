# OIDC deployment contract

`eoi-core` implements the OIDC authorization-code flow with PKCE S256, state,
nonce and a signed state cookie. The identity provider must expose standard
discovery metadata and a JWKS endpoint.

## Required client settings

- Client type: confidential web client
- Grant: authorization code
- Redirect URI: `https://<eoi-host>/auth/oidc/callback`
- Scopes: `openid profile email`
- PKCE: S256 (the client sends the challenge; no plain method)
- Signing: RS256 with a `kid` in the JWKS
- Issuer in the ID token must exactly match `EOI_OIDC_ISSUER`

## Claims

| EOI setting | Default claim | Requirement |
| --- | --- | --- |
| `EOI_OIDC_TENANT_CLAIM` | `tenant_id` | tenant must match the tenant path/query or default tenant |
| `EOI_OIDC_ACTOR_CLAIM` | `preferred_username` | fallback to `email`, then `sub` |
| `EOI_OIDC_ROLES_CLAIMS` | `roles,realm_access.roles` | first non-empty claim wins; values may be arrays |
| `EOI_OIDC_DEFAULT_ROLES` | `viewer` | used when no role claim exists |

`eoi-core` resolves permissions from the tenant role catalog after login; a
role or permission claim cannot grant a permission the tenant did not assign.

## Keycloak example

1. Create a realm and a confidential client `eoi-core`.
2. Set the valid redirect URI and web origin.
3. Add a hardcoded or user-attribute mapper named `tenant_id` to the ID token.
4. Keep the built-in `realm_access.roles` claim; `EOI_OIDC_ROLES_CLAIMS`
   already reads it.
5. Set:

```bash
EOI_OIDC_ISSUER=https://sso.example.com/realms/eoi
EOI_OIDC_CLIENT_ID=eoi-core
EOI_OIDC_CLIENT_SECRET=...
EOI_OIDC_REDIRECT_URL=https://eoi.example.com/auth/oidc/callback
EOI_OIDC_TENANT_CLAIM=tenant_id
EOI_OIDC_DEFAULT_TENANT=demo
EOI_SESSION_SECRET=<32+ random bytes>
EOI_SECURE_COOKIES=true
```

The tenant `tenant_id` must exist and have a role catalog; otherwise login
succeeds but authorization stays empty. Provision it first with
`eoi-core provision` or the platform tenant API.

## Verification

```bash
curl -fsS "$EOI_OIDC_ISSUER/.well-known/openid-configuration" | jq '.issuer,.authorization_endpoint,.token_endpoint,.jwks_uri'
curl -fsS "https://eoi.example.com/auth/config"
curl -fsS "https://eoi.example.com/auth/session"   # 401 before login
```

Then use a browser: `/auth/oidc/start?tenant=demo&return=/ui/`. Confirm the
callback sets an HttpOnly session cookie, `/auth/session` returns the expected
tenant/roles, and `/ui/` loads the tenant workspace.

The repository's automated OIDC tests use a mock IdP and cover state/nonce,
PKCE, claim mapping and disabled-provider behavior. A real IdP still requires
the deployment-specific issuer, client registration and claim mapper above.
