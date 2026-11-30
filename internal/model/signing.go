package model

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"eoi/internal/kernel"
)

// Signer signs the canonical package digest. The default HMAC signer is for
// local/dev verification; production can implement the same interface with
// KMS/HSM-backed keys without changing the compiler.
type Signer interface {
	Sign(digest []byte) (PackageSignature, error)
}

// Verifier verifies a package signature over the canonical digest.
type Verifier interface {
	Verify(digest []byte, sig PackageSignature) error
}

type HMACSigner struct {
	KeyID  string
	Secret []byte
}

func (h HMACSigner) Sign(digest []byte) (PackageSignature, error) {
	if h.KeyID == "" || len(h.Secret) == 0 {
		return PackageSignature{}, fmt.Errorf("HMAC signer key id and secret are required")
	}
	mac := hmac.New(sha256.New, h.Secret)
	mac.Write(digest)
	return PackageSignature{
		Algorithm: "HMAC-SHA256",
		KeyID:     h.KeyID,
		Value:     base64.RawStdEncoding.EncodeToString(mac.Sum(nil)),
		SignedAt:  time.Now().UTC().Format(time.RFC3339),
	}, nil
}

func (h HMACSigner) Verify(digest []byte, sig PackageSignature) error {
	if sig.Algorithm != "HMAC-SHA256" || sig.KeyID != h.KeyID {
		return fmt.Errorf("signature algorithm/key mismatch")
	}
	want, err := h.Sign(digest)
	if err != nil {
		return err
	}
	got, err := base64.RawStdEncoding.DecodeString(sig.Value)
	if err != nil {
		return fmt.Errorf("signature is not valid base64: %w", err)
	}
	wantBytes, err := base64.RawStdEncoding.DecodeString(want.Value)
	if err != nil {
		return err
	}
	if !hmac.Equal(got, wantBytes) {
		return fmt.Errorf("signature does not match package digest")
	}
	return nil
}

// CanonicalPackage returns deterministic JSON and its sha256 digest.
func CanonicalPackage(pkg kernel.Package) ([]byte, string, error) {
	canonical, err := json.Marshal(pkg)
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(canonical)
	return canonical, hex.EncodeToString(sum[:]), nil
}

// SignArtifact builds an immutable artifact and signs its canonical digest.
func SignArtifact(pkg kernel.Package, signer Signer) (*Artifact, error) {
	if signer == nil {
		return nil, fmt.Errorf("signer is required")
	}
	canonical, digest, err := CanonicalPackage(pkg)
	if err != nil {
		return nil, err
	}
	digestBytes, err := hex.DecodeString(digest)
	if err != nil {
		return nil, err
	}
	sig, err := signer.Sign(digestBytes)
	if err != nil {
		return nil, err
	}
	return &Artifact{
		MediaType: "application/vnd.eoi.model+json",
		SHA256:    digest,
		Size:      len(canonical),
		Immutable: true,
		Signature: &sig,
	}, nil
}

// VerifyArtifact rejects a package whose bytes or digest changed after signing.
// It is deliberately independent of the compiler so runtime activation can
// verify a stored package before loading it.
func VerifyArtifact(pkg kernel.Package, artifact Artifact, verifier Verifier) error {
	if verifier == nil {
		return fmt.Errorf("verifier is required")
	}
	_, digest, err := CanonicalPackage(pkg)
	if err != nil {
		return err
	}
	if artifact.SHA256 == "" || artifact.SHA256 != digest {
		return fmt.Errorf("artifact digest does not match package")
	}
	if artifact.Signature == nil {
		return fmt.Errorf("artifact has no signature")
	}
	digestBytes, err := hex.DecodeString(digest)
	if err != nil {
		return err
	}
	if err := verifier.Verify(digestBytes, *artifact.Signature); err != nil {
		return fmt.Errorf("verify artifact: %w", err)
	}
	return nil
}
