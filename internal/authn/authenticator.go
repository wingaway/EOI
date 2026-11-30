package authn

import "net/http"

// Authenticator verifies an inbound request. Implementations that also
// implement AuthenticatePrincipal return the tenant/actor principal used for
// binding checks; legacy implementations can only signal pass/fail.
type Authenticator interface {
	Authenticate(*http.Request) error
}

type PrincipalAuthenticator interface {
	Authenticate(*http.Request) error
	AuthenticatePrincipal(*http.Request) (*Principal, error)
}
