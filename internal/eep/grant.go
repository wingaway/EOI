package eep

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

func effectiveGrantRisk(g Grant) string {
	if g.RiskClass != "" {
		return g.RiskClass
	}
	return g.Risk
}

func scopeHasDataClass(classes []string, want string) bool {
	for _, c := range classes {
		if strings.EqualFold(strings.TrimSpace(c), strings.TrimSpace(want)) {
			return true
		}
	}
	return false
}

func grantCanonical(g Grant) ([]byte, error) {
	copy := g
	copy.Signature = ""
	copy.SignatureKeyID = ""
	copy.Used = 0
	copy.UsedAmountCents = 0
	copy.RevokedAt = nil
	// PostgreSQL timestamps round to microseconds and return UTC. Canonicalize
	// the signed view so an offset-form grant and its stored copy agree.
	if !copy.ExpiresAt.IsZero() {
		copy.ExpiresAt = copy.ExpiresAt.UTC().Truncate(time.Microsecond)
	}
	if !copy.NotBefore.IsZero() {
		copy.NotBefore = copy.NotBefore.UTC().Truncate(time.Microsecond)
	}
	raw, err := json.Marshal(copy)
	if err != nil {
		return nil, fmt.Errorf("marshal grant: %w", err)
	}
	return raw, nil
}

func (s *Service) signGrantLocked(g *Grant) error {
	if len(s.grantSecret) == 0 {
		return nil
	}
	raw, err := grantCanonical(*g)
	if err != nil {
		return err
	}
	mac := hmac.New(sha256.New, s.grantSecret)
	mac.Write(raw)
	g.Signature = base64.RawStdEncoding.EncodeToString(mac.Sum(nil))
	g.SignatureKeyID = s.grantKeyID
	return nil
}

func (s *Service) verifyGrantLocked(g Grant) error {
	if len(s.grantSecret) == 0 {
		if g.Signature != "" {
			return fmt.Errorf("%w: no key configured to verify signature", ErrSignature)
		}
		return nil
	}
	if g.Signature == "" {
		return fmt.Errorf("%w: grant has no signature", ErrSignature)
	}
	if g.SignatureKeyID != "" && g.SignatureKeyID != s.grantKeyID {
		return fmt.Errorf("%w: signature key %s is not trusted", ErrSignature, g.SignatureKeyID)
	}
	raw, err := grantCanonical(g)
	if err != nil {
		return err
	}
	mac := hmac.New(sha256.New, s.grantSecret)
	mac.Write(raw)
	want := base64.RawStdEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(want), []byte(g.Signature)) {
		return fmt.Errorf("%w: grant signature mismatch", ErrSignature)
	}
	return nil
}

// SignGrant is the exported signing helper used by the PG service and tests.
func SignGrant(g Grant, keyID string, secret []byte) (Grant, error) {
	s := &Service{grantKeyID: keyID, grantSecret: append([]byte(nil), secret...)}
	if err := s.signGrantLocked(&g); err != nil {
		return Grant{}, err
	}
	return g, nil
}

// VerifyGrant is the exported verification helper.
func VerifyGrant(g Grant, keyID string, secret []byte) error {
	s := &Service{grantKeyID: keyID, grantSecret: append([]byte(nil), secret...)}
	return s.verifyGrantLocked(g)
}
