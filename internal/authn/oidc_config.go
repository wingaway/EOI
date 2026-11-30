package authn

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// OIDCConfiguration is the subset of the discovery document needed for the
// authorization-code flow plus id_token verification.
type OIDCConfiguration struct {
	Issuer                string
	AuthorizationEndpoint string
	TokenEndpoint         string
	JWKSURI               string
	UserinfoEndpoint      string
	ScopesSupported       []string
	CodeChallengeMethods  []string
	TokenEndpointAuth     []string
}

func DiscoverOIDC(ctx context.Context, issuer string, client *http.Client) (*OIDCConfiguration, error) {
	issuer = strings.TrimRight(strings.TrimSpace(issuer), "/")
	parsed, err := url.Parse(issuer)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return nil, fmt.Errorf("invalid OIDC issuer")
	}
	if parsed.Scheme != "https" && !isLoopbackHost(parsed.Hostname()) {
		return nil, fmt.Errorf("OIDC issuer must use https outside loopback")
	}
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, issuer+"/.well-known/openid-configuration", nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch OIDC discovery: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch OIDC discovery: status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("read OIDC discovery: %w", err)
	}
	var doc struct {
		Issuer                        string   `json:"issuer"`
		AuthorizationEndpoint         string   `json:"authorization_endpoint"`
		TokenEndpoint                 string   `json:"token_endpoint"`
		JWKSURI                       string   `json:"jwks_uri"`
		UserinfoEndpoint              string   `json:"userinfo_endpoint"`
		ScopesSupported               []string `json:"scopes_supported"`
		CodeChallengeMethodsSupported []string `json:"code_challenge_methods_supported"`
		TokenEndpointAuthMethods      []string `json:"token_endpoint_auth_methods_supported"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("decode OIDC discovery: %w", err)
	}
	if strings.TrimRight(doc.Issuer, "/") != issuer {
		return nil, fmt.Errorf("OIDC discovery issuer mismatch")
	}
	if doc.AuthorizationEndpoint == "" || doc.TokenEndpoint == "" || doc.JWKSURI == "" {
		return nil, fmt.Errorf("OIDC discovery is missing authorization/token/jwks endpoints")
	}
	for _, endpoint := range []string{doc.AuthorizationEndpoint, doc.TokenEndpoint, doc.JWKSURI} {
		u, err := url.Parse(endpoint)
		if err != nil || u.Scheme == "" || u.Host == "" {
			return nil, fmt.Errorf("OIDC discovery has invalid endpoint %q", endpoint)
		}
		if u.Scheme != "https" && !isLoopbackHost(u.Hostname()) {
			return nil, fmt.Errorf("OIDC endpoint must use https outside loopback")
		}
	}
	return &OIDCConfiguration{
		Issuer: doc.Issuer, AuthorizationEndpoint: doc.AuthorizationEndpoint,
		TokenEndpoint: doc.TokenEndpoint, JWKSURI: doc.JWKSURI,
		UserinfoEndpoint: doc.UserinfoEndpoint, ScopesSupported: doc.ScopesSupported,
		CodeChallengeMethods: doc.CodeChallengeMethodsSupported,
		TokenEndpointAuth:    doc.TokenEndpointAuthMethods,
	}, nil
}

func AuthorizationURL(endpoint, clientID, redirectURI, state, nonce, verifier string, scopes []string) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("response_type", "code")
	q.Set("client_id", clientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("scope", strings.Join(scopes, " "))
	q.Set("state", state)
	q.Set("nonce", nonce)
	q.Set("code_challenge", PKCEChallenge(verifier))
	q.Set("code_challenge_method", "S256")
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func PKCEChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

type OIDCTokens struct {
	IDToken      string
	AccessToken  string
	TokenType    string
	RefreshToken string
	ExpiresIn    int
}

func ExchangeOIDCCode(ctx context.Context, client *http.Client, cfg *OIDCConfiguration, clientID, clientSecret, code, redirectURI, verifier string) (*OIDCTokens, error) {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", redirectURI)
	form.Set("client_id", clientID)
	form.Set("code_verifier", verifier)
	if clientSecret != "" {
		form.Set("client_secret", clientSecret)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.TokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("OIDC token exchange: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("OIDC token exchange: status %d", resp.StatusCode)
	}
	var payload struct {
		IDToken      string `json:"id_token"`
		AccessToken  string `json:"access_token"`
		TokenType    string `json:"token_type"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("decode OIDC token response: %w", err)
	}
	if payload.IDToken == "" {
		return nil, fmt.Errorf("OIDC token response has no id_token")
	}
	return &OIDCTokens{IDToken: payload.IDToken, AccessToken: payload.AccessToken, TokenType: payload.TokenType, RefreshToken: payload.RefreshToken, ExpiresIn: payload.ExpiresIn}, nil
}

func VerifyIDToken(ctx context.Context, token string, cfg *OIDCConfiguration, clientID, nonce string, keys KeySet) (map[string]any, error) {
	claims, err := VerifyToken(ctx, token, keys, cfg.Issuer, clientID)
	if err != nil {
		return nil, err
	}
	if nonce != "" && ClaimString(claims, "nonce") != nonce {
		return nil, ErrUnauthenticated
	}
	if ClaimString(claims, "sub") == "" {
		return nil, ErrUnauthenticated
	}
	return claims, nil
}

func OIDCRoleClaims(claims map[string]any, paths []string) []string {
	var roles []string
	for _, path := range paths {
		roles = MergePermissions(roles, ClaimStrings(claims, path))
		roles = MergePermissions(roles, ClaimStringsAtPath(claims, path))
	}
	return MergePermissions(nil, roles)
}
