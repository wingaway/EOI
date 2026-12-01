package device

import (
	"fmt"
	"strings"
	"time"
)

// SimulatedAttestationVerifier is a deterministic verifier for drills and
// integration tests. It checks the quote format and PCR evidence but does not
// pretend to be a TPM. Production deployments must supply a vendor verifier.
type SimulatedAttestationVerifier struct {
	RequiredPCRs []string
}

func (v SimulatedAttestationVerifier) Verify(_ Device, attestation Attestation, now time.Time) error {
	if !strings.HasPrefix(attestation.Quote, "simulated:") {
		return fmt.Errorf("simulated verifier requires quote prefix simulated:")
	}
	for _, pcr := range v.RequiredPCRs {
		if strings.TrimSpace(attestation.PCREvidence[pcr]) == "" {
			return fmt.Errorf("missing PCR evidence %s", pcr)
		}
	}
	if !attestation.VerifiedAt.IsZero() && attestation.VerifiedAt.After(now.Add(time.Minute)) {
		return fmt.Errorf("attestation verification time is in the future")
	}
	return nil
}
