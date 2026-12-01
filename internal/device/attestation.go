package device

import (
	"fmt"
	"strings"
	"time"
)

// Attestation is the evidence a device presents before it may execute local
// actions. Quote is a TPM/secure-enclave quote over Nonce; PCREvidence pins the
// boot state. Verification is a separate policy decision, not a boolean the
// device can set for itself.
type Attestation struct {
	Quote       string            `json:"quote"`
	Nonce       string            `json:"nonce"`
	PCREvidence map[string]string `json:"pcr_evidence,omitempty"`
	Verified    bool              `json:"verified"`
	VerifiedAt  time.Time         `json:"verified_at,omitempty"`
	ExpiresAt   time.Time         `json:"expires_at,omitempty"`
	TrustLevel  string            `json:"trust_level,omitempty"`
}

type TimeAttestation struct {
	DeviceTime time.Time `json:"device_time"`
	ServerTime time.Time `json:"server_time"`
	Signature  string    `json:"signature,omitempty"`
	Verified   bool      `json:"verified"`
}

// AttestationVerifier is the hardware boundary. A real deployment supplies a
// TPM/secure-enclave verifier; tests can supply a deterministic verifier
// without weakening the production type.
type AttestationVerifier interface {
	Verify(device Device, attestation Attestation, now time.Time) error
}

// VerifyAttestation checks freshness, nonce binding and expiry. It then calls
// the hardware verifier; a device cannot mark itself trusted.
func VerifyAttestation(device Device, attestation Attestation, verifier AttestationVerifier, now time.Time) error {
	if strings.TrimSpace(attestation.Quote) == "" {
		return fmt.Errorf("%w: attestation quote is required", ErrDevice)
	}
	if device.Challenge == "" || attestation.Nonce != device.Challenge {
		return fmt.Errorf("%w: attestation nonce does not match the device challenge", ErrDevice)
	}
	if !device.ChallengeExpiresAt.IsZero() && now.After(device.ChallengeExpiresAt) {
		return fmt.Errorf("%w: device challenge expired", ErrDevice)
	}
	if !attestation.ExpiresAt.IsZero() && now.After(attestation.ExpiresAt) {
		return fmt.Errorf("%w: attestation expired", ErrDevice)
	}
	if verifier == nil {
		return fmt.Errorf("%w: hardware attestation verifier is not configured", ErrDevice)
	}
	if err := verifier.Verify(device, attestation, now); err != nil {
		return fmt.Errorf("%w: %v", ErrDevice, err)
	}
	return nil
}

// VerifyTrustedTime rejects a device clock that drifts beyond the allowed skew.
// Offline execution must not be able to backdate a grant indefinitely.
func VerifyTrustedTime(attestation TimeAttestation, maxSkew time.Duration, now time.Time) error {
	if !attestation.Verified {
		return fmt.Errorf("%w: trusted time is not verified", ErrDevice)
	}
	if maxSkew <= 0 {
		maxSkew = 2 * time.Minute
	}
	if attestation.ServerTime.IsZero() {
		return fmt.Errorf("%w: server time is required", ErrDevice)
	}
	drift := attestation.DeviceTime.Sub(attestation.ServerTime)
	if drift < 0 {
		drift = -drift
	}
	if drift > maxSkew {
		return fmt.Errorf("%w: device clock drift %s exceeds %s", ErrDevice, drift, maxSkew)
	}
	if !now.IsZero() {
		serverDrift := now.Sub(attestation.ServerTime)
		if serverDrift < 0 {
			serverDrift = -serverDrift
		}
		if serverDrift > maxSkew {
			return fmt.Errorf("%w: trusted time is stale by %s", ErrDevice, serverDrift)
		}
	}
	return nil
}

// CanExecute is the single gate used by local action dispatch. A trusted flag
// alone is insufficient: hardware-level trust needs a live attestation, while
// software-level trust is allowed only when the tenant policy says so.
func (d Device) CanExecute(now time.Time, allowSoftwareTrust bool) error {
	if !d.Trusted || d.Status != "trusted" {
		return fmt.Errorf("%w: device is not trusted", ErrDevice)
	}
	switch d.TrustLevel {
	case "hardware":
		if d.Attestation == nil || !d.Attestation.Verified {
			return fmt.Errorf("%w: hardware trust requires verified attestation", ErrDevice)
		}
		if !d.Attestation.ExpiresAt.IsZero() && now.After(d.Attestation.ExpiresAt) {
			return fmt.Errorf("%w: hardware attestation expired", ErrDevice)
		}
	case "software", "":
		if !allowSoftwareTrust {
			return fmt.Errorf("%w: software trust is disabled by policy", ErrDevice)
		}
	default:
		return fmt.Errorf("%w: unknown trust level %q", ErrDevice, d.TrustLevel)
	}
	return nil
}
