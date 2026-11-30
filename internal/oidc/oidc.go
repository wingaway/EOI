package oidc

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"eoi/internal/authn"
)

type SessionStore interface {
	CreateSession(ctx context.Context, rec authn.SessionRecord) (string, error)
	LookupSession(ctx context.Context, rawToken string) (*authn.Principal, error)
	RevokeSession(ctx context.Context, rawToken string) error
}

type PermissionResolver func(ctx context.Context, tenantID string, roles []string) ([]string, error)

type Config struct {
	Enabled            bool
	Discovery          *authn.OIDCConfiguration
	ClientID           string
	ClientSecret       string
	RedirectURL        string
	Scopes             []string
	TenantClaim        string
	DefaultTenant      string
	ActorClaim         string
	RolesClaims        []string
	PermissionsClaim   string
	DefaultRoles       []string
	SessionTTL         time.Duration
	StateSecret        []byte
	SecureCookies      bool
	Store              SessionStore
	PermissionResolver PermissionResolver
	HTTPClient         *http.Client
	Keys               authn.KeySet
	Now                func() time.Time
}

type Handler struct {
	cfg Config
	mux *http.ServeMux
}

func New(cfg Config) (*Handler, error) {
	if cfg.Enabled {
		if cfg.Discovery == nil {
			return nil, fmt.Errorf("OIDC discovery configuration is required")
		}
		if cfg.ClientID == "" || cfg.RedirectURL == "" {
			return nil, fmt.Errorf("OIDC client id and redirect URL are required")
		}
		if cfg.Keys == nil {
			return nil, fmt.Errorf("OIDC verification keys are required")
		}
		if cfg.Store == nil {
			return nil, fmt.Errorf("OIDC session store is required")
		}
		if len(cfg.StateSecret) < 32 {
			return nil, fmt.Errorf("OIDC state secret must be at least 32 bytes")
		}
	}
	if len(cfg.Scopes) == 0 {
		cfg.Scopes = []string{"openid", "profile", "email"}
	}
	if cfg.TenantClaim == "" {
		cfg.TenantClaim = "tenant_id"
	}
	if cfg.ActorClaim == "" {
		cfg.ActorClaim = "preferred_username"
	}
	if len(cfg.RolesClaims) == 0 {
		cfg.RolesClaims = []string{"roles", "groups", "realm_access.roles"}
	}
	if cfg.PermissionsClaim == "" {
		cfg.PermissionsClaim = "permissions"
	}
	if len(cfg.DefaultRoles) == 0 {
		cfg.DefaultRoles = []string{"viewer"}
	}
	if cfg.SessionTTL <= 0 {
		cfg.SessionTTL = 8 * time.Hour
	}
	if cfg.Now == nil {
		cfg.Now = func() time.Time { return time.Now().UTC() }
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 10 * time.Second}
	}
	h := &Handler{cfg: cfg, mux: http.NewServeMux()}
	h.routes()
	return h, nil
}

func (h *Handler) routes() {
	h.mux.HandleFunc("GET /auth/config", h.config)
	h.mux.HandleFunc("GET /auth/oidc/start", h.start)
	h.mux.HandleFunc("GET /auth/oidc/callback", h.callback)
	h.mux.HandleFunc("GET /auth/session", h.session)
	h.mux.HandleFunc("POST /auth/logout", h.logout)
}

func (h *Handler) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		h.mux.ServeHTTP(w, r)
	})
}

func (h *Handler) config(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled": h.cfg.Enabled, "issuer": issuerOf(h.cfg.Discovery),
		"login_url": "/auth/oidc/start", "logout_url": "/auth/logout",
	})
}

func (h *Handler) start(w http.ResponseWriter, r *http.Request) {
	if !h.cfg.Enabled {
		http.NotFound(w, r)
		return
	}
	tenant := strings.TrimSpace(r.URL.Query().Get("tenant"))
	if tenant == "" {
		tenant = h.cfg.DefaultTenant
	}
	if tenant != "" && !validTenant(tenant) {
		http.Error(w, "invalid tenant", http.StatusBadRequest)
		return
	}
	if tenant == "" {
		http.Error(w, "tenant is required", http.StatusBadRequest)
		return
	}
	state, err := authn.NewOIDCState()
	if err != nil {
		http.Error(w, "cannot start login", http.StatusInternalServerError)
		return
	}
	nonce, err := authn.NewOIDCState()
	if err != nil {
		http.Error(w, "cannot start login", http.StatusInternalServerError)
		return
	}
	verifier, err := authn.NewPKCEVerifier()
	if err != nil {
		http.Error(w, "cannot start login", http.StatusInternalServerError)
		return
	}
	ret := sanitizeReturn(r.URL.Query().Get("return"))
	payload := statePayload{State: state, Nonce: nonce, Verifier: verifier, Tenant: tenant, Return: ret, Exp: h.cfg.Now().Add(10 * time.Minute).Unix()}
	cookieValue, err := h.sealState(payload)
	if err != nil {
		http.Error(w, "cannot start login", http.StatusInternalServerError)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: "eoi_oidc_state", Value: cookieValue, Path: "/auth/", HttpOnly: true,
		Secure: h.cfg.SecureCookies, SameSite: http.SameSiteLaxMode, MaxAge: 600,
	})
	location, err := authn.AuthorizationURL(h.cfg.Discovery.AuthorizationEndpoint, h.cfg.ClientID, h.cfg.RedirectURL, state, nonce, verifier, h.cfg.Scopes)
	if err != nil {
		http.Error(w, "cannot start login", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, location, http.StatusFound)
}

func (h *Handler) callback(w http.ResponseWriter, r *http.Request) {
	if !h.cfg.Enabled {
		http.NotFound(w, r)
		return
	}
	cookie, err := r.Cookie("eoi_oidc_state")
	if err != nil {
		http.Error(w, "login state is missing", http.StatusBadRequest)
		return
	}
	payload, err := h.openState(cookie.Value)
	if err != nil || payload.Exp < h.cfg.Now().Unix() {
		http.Error(w, "login state is invalid", http.StatusBadRequest)
		return
	}
	if !hmac.Equal([]byte(payload.State), []byte(r.URL.Query().Get("state"))) {
		http.Error(w, "login state mismatch", http.StatusBadRequest)
		return
	}
	if errText := r.URL.Query().Get("error"); errText != "" {
		http.Error(w, "identity provider rejected login", http.StatusUnauthorized)
		return
	}
	code := r.URL.Query().Get("code")
	if code == "" {
		http.Error(w, "authorization code is missing", http.StatusBadRequest)
		return
	}
	tokens, err := authn.ExchangeOIDCCode(r.Context(), h.cfg.HTTPClient, h.cfg.Discovery, h.cfg.ClientID, h.cfg.ClientSecret, code, h.cfg.RedirectURL, payload.Verifier)
	if err != nil {
		log.Printf("oidc token exchange failed: %v", err)
		http.Error(w, "login failed", http.StatusBadGateway)
		return
	}
	claims, err := authn.VerifyIDToken(r.Context(), tokens.IDToken, h.cfg.Discovery, h.cfg.ClientID, payload.Nonce, h.cfg.Keys)
	if err != nil {
		log.Printf("oidc id_token verification failed: %v", err)
		http.Error(w, "login failed", http.StatusUnauthorized)
		return
	}
	tenant := authn.ClaimString(claims, h.cfg.TenantClaim)
	if tenant == "" {
		tenant = payload.Tenant
	}
	if tenant == "" || (payload.Tenant != "" && tenant != payload.Tenant) {
		http.Error(w, "identity tenant mismatch", http.StatusForbidden)
		return
	}
	if !validTenant(tenant) {
		http.Error(w, "identity tenant is invalid", http.StatusForbidden)
		return
	}
	actor := authn.ClaimString(claims, h.cfg.ActorClaim)
	if actor == "" {
		actor = authn.ClaimString(claims, "email")
	}
	subject := authn.ClaimString(claims, "sub")
	if actor == "" {
		actor = subject
	}
	roles := authn.OIDCRoleClaims(claims, h.cfg.RolesClaims)
	if len(roles) == 0 {
		roles = append([]string(nil), h.cfg.DefaultRoles...)
	}
	roles = authn.MergePermissions(nil, roles)
	permissions := authn.ClaimStrings(claims, h.cfg.PermissionsClaim)
	if h.cfg.PermissionResolver != nil {
		resolved, err := h.cfg.PermissionResolver(r.Context(), tenant, roles)
		if err != nil {
			http.Error(w, "login failed", http.StatusInternalServerError)
			return
		}
		permissions = authn.MergePermissions(permissions, resolved)
	}
	csrf, err := authn.NewOIDCState()
	if err != nil {
		http.Error(w, "login failed", http.StatusInternalServerError)
		return
	}
	now := h.cfg.Now()
	raw, err := h.cfg.Store.CreateSession(r.Context(), authn.SessionRecord{
		TenantID: tenant, ActorID: actor, ActorType: "human", Roles: roles,
		Permissions: permissions, Issuer: h.cfg.Discovery.Issuer, Subject: subject,
		CSRF: csrf, CreatedAt: now, ExpiresAt: now.Add(h.cfg.SessionTTL),
	})
	if err != nil {
		log.Printf("create session failed: %v", err)
		http.Error(w, "login failed", http.StatusInternalServerError)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: authn.SessionCookieName, Value: raw, Path: "/", HttpOnly: true,
		Secure: h.cfg.SecureCookies, SameSite: http.SameSiteLaxMode, MaxAge: int(h.cfg.SessionTTL.Seconds()),
	})
	http.SetCookie(w, &http.Cookie{Name: "eoi_oidc_state", Value: "", Path: "/auth/", HttpOnly: true, Secure: h.cfg.SecureCookies, MaxAge: -1})
	http.Redirect(w, r, payload.Return, http.StatusFound)
}

func (h *Handler) session(w http.ResponseWriter, r *http.Request) {
	if !h.cfg.Enabled || h.cfg.Store == nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}
	cookie, err := r.Cookie(authn.SessionCookieName)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}
	p, err := h.cfg.Store.LookupSession(r.Context(), cookie.Value)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id": p.TenantID, "actor_id": p.ActorID, "actor_type": p.ActorType,
		"roles": p.Roles, "permissions": p.Permissions, "method": p.Method,
		"issuer": p.Issuer, "subject": p.Subject, "expires_at": p.ExpiresAt,
		"csrf": p.CSRF,
	})
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(authn.SessionCookieName)
	if err == nil && cookie.Value != "" && h.cfg.Store != nil {
		_ = h.cfg.Store.RevokeSession(r.Context(), cookie.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: authn.SessionCookieName, Value: "", Path: "/", HttpOnly: true, Secure: h.cfg.SecureCookies, MaxAge: -1, SameSite: http.SameSiteLaxMode})
	writeJSON(w, http.StatusOK, map[string]string{"status": "logged_out"})
}

type statePayload struct {
	State    string `json:"state"`
	Nonce    string `json:"nonce"`
	Verifier string `json:"verifier"`
	Tenant   string `json:"tenant"`
	Return   string `json:"return"`
	Exp      int64  `json:"exp"`
}

func (h *Handler) sealState(payload statePayload) (string, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, h.cfg.StateSecret)
	_, _ = mac.Write(body)
	return base64.RawURLEncoding.EncodeToString(body) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

func (h *Handler) openState(value string) (statePayload, error) {
	var payload statePayload
	parts := strings.Split(value, ".")
	if len(parts) != 2 {
		return payload, errors.New("malformed state")
	}
	body, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return payload, err
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return payload, err
	}
	mac := hmac.New(sha256.New, h.cfg.StateSecret)
	_, _ = mac.Write(body)
	if !hmac.Equal(mac.Sum(nil), signature) {
		return payload, errors.New("state signature mismatch")
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return payload, err
	}
	return payload, nil
}

func sanitizeReturn(value string) string {
	if value == "" || !strings.HasPrefix(value, "/") || strings.HasPrefix(value, "//") || strings.ContainsAny(value, "\\\r\n") {
		return "/ui/"
	}
	return value
}

func validTenant(value string) bool {
	if len(value) < 3 || len(value) > 63 {
		return false
	}
	for _, ch := range value {
		if (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '_' || ch == '-' {
			continue
		}
		return false
	}
	return true
}

func issuerOf(cfg *authn.OIDCConfiguration) string {
	if cfg == nil {
		return ""
	}
	return cfg.Issuer
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
