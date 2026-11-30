package capability

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

var ErrContractInvalid = errors.New("invalid capability contract")

type EvidenceRequirement struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Required    bool   `json:"required"`
	Description string `json:"description,omitempty"`
}

type CostModel struct {
	Currency string `json:"currency"`
	Fixed    int64  `json:"fixed,omitempty"`
	PerCall  int64  `json:"per_call,omitempty"`
}

type QualitySLA struct {
	MinSuccessRate  float64 `json:"min_success_rate"`
	MaxP95LatencyMS int     `json:"max_p95_latency_ms"`
	Window          string  `json:"window,omitempty"`
}

// Contract is the versioned boundary of a capability. It describes the
// request/response shape, the evidence a provider must return, the cost and
// quality envelope, the service level and the capabilities this contract
// depends on, so a provider can be replaced without changing every caller.
type Contract struct {
	ID                 string                `json:"id"`
	Capability         string                `json:"capability"`
	Version            string                `json:"version"`
	InputSchema        map[string]any        `json:"input_schema"`
	OutputSchema       map[string]any        `json:"output_schema"`
	EvidenceSchema     []EvidenceRequirement `json:"evidence_schema,omitempty"`
	Cost               CostModel             `json:"cost,omitempty"`
	Quality            QualitySLA            `json:"quality,omitempty"`
	LatencyMS          int                   `json:"latency_ms"`
	Availability       float64               `json:"availability"`
	MaxRetries         int                   `json:"max_retries"`
	DependsOn          []string              `json:"depends_on,omitempty"`
	BackwardCompatible bool                  `json:"backward_compatible"`
	Status             string                `json:"status,omitempty"`
	CreatedAt          time.Time             `json:"created_at,omitempty"`
}

func (c Contract) Validate() error {
	if strings.TrimSpace(c.ID) == "" || strings.TrimSpace(c.Capability) == "" || strings.TrimSpace(c.Version) == "" {
		return fmt.Errorf("%w: id, capability and version are required", ErrContractInvalid)
	}
	if !strings.Contains(c.Version, ".") {
		return fmt.Errorf("%w: version must be semver-like", ErrContractInvalid)
	}
	if len(c.InputSchema) == 0 || len(c.OutputSchema) == 0 {
		return fmt.Errorf("%w: input_schema and output_schema are required", ErrContractInvalid)
	}
	if c.LatencyMS <= 0 {
		return fmt.Errorf("%w: latency_ms must be positive", ErrContractInvalid)
	}
	if c.Availability <= 0 || c.Availability > 1 {
		return fmt.Errorf("%w: availability must be in (0,1]", ErrContractInvalid)
	}
	if c.MaxRetries < 0 || c.MaxRetries > 10 {
		return fmt.Errorf("%w: max_retries must be 0..10", ErrContractInvalid)
	}
	for i, e := range c.EvidenceSchema {
		if strings.TrimSpace(e.ID) == "" || strings.TrimSpace(e.Kind) == "" {
			return fmt.Errorf("%w: evidence_schema[%d] id and kind are required", ErrContractInvalid, i)
		}
	}
	if c.Cost.PerCall < 0 || c.Cost.Fixed < 0 {
		return fmt.Errorf("%w: cost must be non-negative", ErrContractInvalid)
	}
	if c.Cost.Currency != "" && len(c.Cost.Currency) != 3 {
		return fmt.Errorf("%w: cost currency must be ISO-4217", ErrContractInvalid)
	}
	if c.Quality.MinSuccessRate < 0 || c.Quality.MinSuccessRate > 1 {
		return fmt.Errorf("%w: quality.min_success_rate must be 0..1", ErrContractInvalid)
	}
	if c.Quality.MaxP95LatencyMS < 0 {
		return fmt.Errorf("%w: quality.max_p95_latency_ms must be non-negative", ErrContractInvalid)
	}
	return nil
}

// RequiredFields lists the field names a JSON-object schema marks as required.
// A schema may be written either as {"name":{"type":"string","required":true}}
// or as {"name":{"required":true}}; bare values are treated as optional.
func RequiredFields(schema map[string]any) []string {
	out := []string{}
	for name, raw := range schema {
		spec, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if required, _ := spec["required"].(bool); required {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// ValidateInput rejects a request that does not carry every field the contract
// marks as required. This is the pre-call half of the contract: an incompatible
// request must never reach a provider.
func (c Contract) ValidateInput(payload any) error {
	return validateRequired(c.InputSchema, payload, "input")
}

// ValidateOutput rejects a provider result that omits a required response
// field. This is the post-call half: a successful HTTP status is not evidence
// that the capability contract was honoured.
func (c Contract) ValidateOutput(payload any) error {
	return validateRequired(c.OutputSchema, payload, "output")
}

func validateRequired(schema map[string]any, payload any, side string) error {
	required := RequiredFields(schema)
	if len(required) == 0 {
		return nil
	}
	object, ok := asObject(payload)
	if !ok {
		return fmt.Errorf("%w: %s must be a JSON object with %v", ErrContractInvalid, side, required)
	}
	missing := []string{}
	for _, field := range required {
		value, exists := object[field]
		if !exists || value == nil {
			missing = append(missing, field)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("%w: %s is missing required field(s) %v", ErrContractInvalid, side, missing)
	}
	return nil
}

func asObject(payload any) (map[string]any, bool) {
	switch value := payload.(type) {
	case nil:
		return nil, false
	case map[string]any:
		return value, true
	case json.RawMessage:
		return decodeObject(value)
	case []byte:
		return decodeObject(value)
	case string:
		return decodeObject([]byte(value))
	default:
		raw, err := json.Marshal(value)
		if err != nil {
			return nil, false
		}
		return decodeObject(raw)
	}
}

func decodeObject(raw []byte) (map[string]any, bool) {
	var object map[string]any
	if err := json.Unmarshal(raw, &object); err != nil || object == nil {
		return nil, false
	}
	return object, true
}

type ContractChange struct {
	Compatible bool     `json:"compatible"`
	From       string   `json:"from"`
	To         string   `json:"to"`
	Breaking   []string `json:"breaking,omitempty"`
}

// CheckContractCompatibility compares two versions of the same contract.
// Removing an input/output key or adding a required input is breaking. A
// breaking change is only allowed under a new major version.
func CheckContractCompatibility(old, next Contract) (ContractChange, error) {
	if old.Capability != next.Capability {
		return ContractChange{}, fmt.Errorf("%w: capability changed from %s to %s", ErrContractInvalid, old.Capability, next.Capability)
	}
	change := ContractChange{From: old.Version, To: next.Version, Compatible: true}
	for key := range old.InputSchema {
		if _, ok := next.InputSchema[key]; !ok {
			change.Breaking = append(change.Breaking, "removed input "+key)
		}
	}
	for key, value := range next.InputSchema {
		if _, ok := old.InputSchema[key]; !ok {
			if m, ok := value.(map[string]any); ok {
				if required, _ := m["required"].(bool); required {
					change.Breaking = append(change.Breaking, "new required input "+key)
				}
			}
		}
	}
	for key := range old.OutputSchema {
		if _, ok := next.OutputSchema[key]; !ok {
			change.Breaking = append(change.Breaking, "removed output "+key)
		}
	}
	if len(change.Breaking) > 0 {
		change.Compatible = false
		if major(old.Version) == major(next.Version) {
			return change, fmt.Errorf("%w: breaking change requires a major version bump", ErrContractInvalid)
		}
	}
	if !next.BackwardCompatible && major(old.Version) == major(next.Version) {
		return change, fmt.Errorf("%w: same-major contracts must be backward compatible", ErrContractInvalid)
	}
	return change, nil
}

func major(version string) string {
	if i := strings.Index(version, "."); i > 0 {
		return version[:i]
	}
	return version
}
