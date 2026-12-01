package device

import (
	"testing"
	"time"
)

type fakeVerifier struct{ err error }

func (f fakeVerifier) Verify(Device, Attestation, time.Time) error { return f.err }

func TestAttestationBindsNonceAndExpiry(t *testing.T) {
	now := time.Now().UTC()
	device := Device{ID: "d1", TenantID: "t1", Challenge: "n1", ChallengeExpiresAt: now.Add(time.Minute)}
	attestation := Attestation{Quote: "quote", Nonce: "n1", ExpiresAt: now.Add(time.Hour)}
	if err := VerifyAttestation(device, attestation, fakeVerifier{}, now); err != nil {
		t.Fatal(err)
	}
	attestation.Nonce = "other"
	if err := VerifyAttestation(device, attestation, fakeVerifier{}, now); err == nil {
		t.Fatal("expected nonce mismatch")
	}
}

func TestTrustedTimeRejectsClockDrift(t *testing.T) {
	now := time.Now().UTC()
	attestation := TimeAttestation{DeviceTime: now.Add(-10 * time.Minute), ServerTime: now, Verified: true}
	if err := VerifyTrustedTime(attestation, 2*time.Minute, now); err == nil {
		t.Fatal("expected clock drift rejection")
	}
	attestation.DeviceTime = now.Add(-time.Second)
	if err := VerifyTrustedTime(attestation, 2*time.Minute, now); err != nil {
		t.Fatal(err)
	}
}

func TestHardwareTrustRequiresVerifiedAttestation(t *testing.T) {
	device := Device{Trusted: true, Status: "trusted", TrustLevel: "hardware"}
	if err := device.CanExecute(time.Now(), true); err == nil {
		t.Fatal("expected missing attestation rejection")
	}
}
