package probe

import "testing"

func TestReferenceMatchingAndComparison(t *testing.T) {
	spec := Spec{Baseline: "gpt-6.2-astra", Disguise: true, TemplateHash: "4468e298e601"}
	ref := findQualityReference(spec)
	if ref == nil || len(ref.calls("anchor")) != 3 || len(ref.calls("long_output")) != 3 {
		t.Fatalf("missing live reference: %+v", ref)
	}
	spec.TemplateHash = "different"
	if findQualityReference(spec) != nil {
		t.Fatal("matched different template")
	}
	anchors := ref.calls("anchor")
	long := ref.calls("long_output")
	long[0].AttemptCount = 2
	long[1].EffortSent = "low"
	timing, usage := compareQualityReference(ref, anchors, long, nil, false)
	if timing["long_prompt_pairs"] != 1 || usage["comparable_usage_pairs"] != 1 {
		t.Fatalf("unmatched conditions included: %+v", usage)
	}
	inj := qualityInjection(anchors, Spec{TemplateHash: "4468e298e601"}, ref)
	if inj.Details["baseline_tokens"] != 9997 || inj.Details["extra_tokens"] != int64(0) {
		t.Fatalf("reference input not used: %+v", inj)
	}
	item := Item{Key: "reasoning_mode", Status: Pass, Details: map[string]any{}}
	anchors[0].ReasoningTokens = 100
	if got := (&plan{}).applyDefaultReference(item, ref, anchors); got.Status != Warn {
		t.Fatalf("default reasoning observation: %+v", got)
	}
}

func TestOutputUsageMissingVersusZero(t *testing.T) {
	c := Call{Item: "long_output", Text: "A visible response.", Done: true, UsageReported: true}
	if got := qualityOutputUsage([]Call{c}, false); got.Status != Unknown {
		t.Fatalf("missing usage: %+v", got)
	}
	c.OutputReported = true
	if got := qualityOutputUsage([]Call{c}, false); got.Status != Warn {
		t.Fatalf("explicit zero: %+v", got)
	}
}
