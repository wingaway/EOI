package device

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrSignature = errors.New("device signature invalid")

// NewChallenge returns a single-use nonce for a device to sign. It is 256 bits
// of randomness, so a challenge cannot be guessed or reused across devices.
func NewChallenge() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// ParsePublicKey accepts the encodings real provisioners emit: base64 (std or
// URL, padded or raw) of a 32-byte Ed25519 key, or a PEM PKIX public key.
func ParsePublicKey(value string) (ed25519.PublicKey, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, fmt.Errorf("%w: device has no public key", ErrSignature)
	}
	if strings.Contains(value, "BEGIN PUBLIC KEY") {
		block, _ := pem.Decode([]byte(value))
		if block == nil {
			return nil, fmt.Errorf("%w: bad PEM block", ErrSignature)
		}
		parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrSignature, err)
		}
		key, ok := parsed.(ed25519.PublicKey)
		if !ok {
			return nil, fmt.Errorf("%w: PEM key is not Ed25519", ErrSignature)
		}
		return key, nil
	}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if raw, err := enc.DecodeString(value); err == nil {
			if len(raw) != ed25519.PublicKeySize {
				return nil, fmt.Errorf("%w: key is %d bytes, want %d", ErrSignature, len(raw), ed25519.PublicKeySize)
			}
			return ed25519.PublicKey(raw), nil
		}
	}
	return nil, fmt.Errorf("%w: public key is not base64 or PEM", ErrSignature)
}

// ActionMessage is the canonical byte string a device signs. Every field that
// changes what the action does is included, so a signature cannot be replayed
// for a different grant, capability, command, entity or moment in time.
func ActionMessage(deviceID, challenge string, a LocalAction) []byte {
	at := a.At.UTC()
	if at.IsZero() {
		at = time.Time{}
	}
	lines := []string{
		"eoi-device-v1",
		"device=" + deviceID,
		"challenge=" + challenge,
		"action=" + a.ID,
		"grant=" + a.GrantID,
		"operator=" + a.OperatorID,
		"capability=" + a.Capability,
		"command=" + a.Command,
		"entity=" + a.EntityID,
		"at=" + at.Format(time.RFC3339Nano),
	}
	return []byte(strings.Join(lines, "\n"))
}

// VerifyAction checks the device's signature over ActionMessage. The caller
// must also consume the challenge exactly once; signature validity alone does
// not prevent replay.
func VerifyAction(publicKey ed25519.PublicKey, deviceID, challenge string, a LocalAction, signature string) error {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(signature))
	if err != nil {
		raw, err = base64.RawStdEncoding.DecodeString(strings.TrimSpace(signature))
	}
	if err != nil || len(raw) != ed25519.SignatureSize {
		return fmt.Errorf("%w: signature is not base64 Ed25519", ErrSignature)
	}
	if !ed25519.Verify(publicKey, ActionMessage(deviceID, challenge, a), raw) {
		return fmt.Errorf("%w: signature does not cover this action", ErrSignature)
	}
	return nil
}
