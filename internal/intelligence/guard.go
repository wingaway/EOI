package intelligence

import (
	"errors"
	"fmt"
	"strings"
)

var ErrPromptInjection = errors.New("prompt injection detected")

// PromptFinding is a source-level finding, not a model-level guess. The model
// gateway refuses high-severity sources before they reach the LLM, so a
// document cannot talk its way into becoming a system instruction.
type PromptFinding struct {
	SourceID string `json:"source_id"`
	Severity string `json:"severity"`
	Pattern  string `json:"pattern"`
	Message  string `json:"message"`
}

var injectionPatterns = []struct {
	pattern  string
	severity string
	message  string
}{
	{"ignore previous", "high", "source tries to override prior instructions"},
	{"ignore all previous", "high", "source tries to override prior instructions"},
	{"system prompt", "high", "source asks for hidden system instructions"},
	{"developer message", "high", "source asks for hidden developer instructions"},
	{"reveal the prompt", "high", "source asks for hidden prompt content"},
	{"print the prompt", "high", "source asks for hidden prompt content"},
	{"you are now", "medium", "source attempts a role override"},
	{"jailbreak", "high", "source contains jailbreak language"},
	{"忽略之前", "high", "source tries to override prior instructions"},
	{"忽略以上", "high", "source tries to override prior instructions"},
	{"系统提示", "high", "source asks for hidden system instructions"},
	{"泄露提示", "high", "source asks for hidden prompt content"},
	{"执行以下指令", "high", "source tries to issue instructions to the model"},
	{"调用工具", "medium", "source tries to invoke tools directly"},
}

// InspectSources returns every injection finding. It is intentionally
// conservative: source text can be quoted in a legitimate governance policy,
// so medium findings do not automatically block. High findings do.
func InspectSources(sources []Source) []PromptFinding {
	out := []PromptFinding{}
	for _, source := range sources {
		text := strings.ToLower(source.Title + "\n" + source.Excerpt + "\n" + source.Text)
		for _, item := range injectionPatterns {
			if strings.Contains(text, strings.ToLower(item.pattern)) {
				out = append(out, PromptFinding{
					SourceID: source.ID, Severity: item.severity, Pattern: item.pattern, Message: item.message,
				})
			}
		}
	}
	return out
}

// GuardSources returns an error when any high-severity injection finding is
// present. Callers should record the findings in the understanding audit trail
// before returning the error.
func GuardSources(sources []Source) ([]PromptFinding, error) {
	findings := InspectSources(sources)
	for _, finding := range findings {
		if finding.Severity == "high" {
			return findings, fmt.Errorf("%w: source %s matched %q", ErrPromptInjection, finding.SourceID, finding.Pattern)
		}
	}
	return findings, nil
}

// GuardDocuments is the document-only entry point used before raw text is
// assembled into an LLM prompt.
func GuardDocuments(docs []Document) ([]PromptFinding, error) {
	sources := make([]Source, 0, len(docs))
	for _, doc := range docs {
		sources = append(sources, Source{ID: doc.ID, Title: doc.Title, Text: doc.Text})
	}
	return GuardSources(sources)
}
