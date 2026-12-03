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

func TestElevenCheckStatusAndSummaries(t *testing.T) {
	blocks := []ReportBlock{
		{Key: capabilityBlock, Items: []Item{
			{Key: "model_mix", Status: Unknown, Summary: "没有已上报型号可核对"},
			{Key: "reasoning_answers", Status: Info, Summary: "难递推答对 15/20"},
			{Key: "reasoning_coverage", Status: Pass, Summary: "覆盖 20/20"},
		}},
	}
	checks := elevenChecks(blocks)
	if checks[1].Status != Unknown {
		t.Fatalf("unreported model_mix should be Unknown, got %s", checks[1].Status)
	}
	if checks[5].Status != Info {
		t.Fatalf("reasoning check should not be green Pass from coverage alone, got %s", checks[5].Status)
	}
	ttft := formatTTFTSummary(map[string]any{"first_token_ms": 1800, "long_first_token_ms": 2400}, map[string]any{"first_token_ms": 3800, "long_first_token_ms": 4000})
	if ttft != "短题 1.8s（参考 3.8s） · 长题 2.4s（参考 4.0s）" {
		t.Fatalf("unexpected ttft summary: %s", ttft)
	}
	spd := formatSpeedSummary(map[string]any{"chars_per_sec": 86.4, "public_tokens_per_sec": 21.3}, map[string]any{"chars_per_sec": 98.1, "public_tokens_per_sec": 24.1}, false)
	if spd != "86.4 char/s（参考 98.1） · 21.3 tok/s（参考 24.1）" {
		t.Fatalf("unexpected speed summary: %s", spd)
	}
}

func TestQualityTimingPairsRequireBothMeasurements(t *testing.T) {
	ref := &qualityReference{}
	for _, prompt := range []string{"first", "second"} {
		ref.Samples = append(ref.Samples, qualityReferenceSample{CollectedOn: "2026-11-24", ResultSHA: "hash",
			Call: Call{Item: "long_output", Prompt: prompt, Done: true, Text: "test"}})
	}
	ref.Samples[0].Call.VisibleFirstMS = 5000
	ref.Samples[1].Call.VisibleFirstMS = 2000
	actual := []Call{
		{Item: "long_output", Prompt: "first", Done: true, Text: "test"},
		{Item: "long_output", Prompt: "second", Done: true, Text: "test", VisibleFirstMS: 1000},
	}
	comparison, _ := compareQualityReference(ref, nil, actual, nil, false)
	got := comparison["actual"].(map[string]any)
	baseline := comparison["baseline"].(map[string]any)
	if got["long_first_token_ms"] != 1000 || baseline["long_first_token_ms"] != 2000 || baseline["long_ttft_samples"] != 1 {
		t.Fatalf("unpaired reference contributed to timing: %v / %v", got, baseline)
	}
}
