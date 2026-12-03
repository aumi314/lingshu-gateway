package probe

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Performance references keep source and date per sample and match model,
// full client template, protocol, actual effort and long-output prompt.
type qualityReferenceSample struct {
	Call        Call   `json:"call"`
	CollectedOn string `json:"collected_on"`
	ResultSHA   string `json:"result_sha256"`
}
type qualityReference struct {
	Model        string                   `json:"model"`
	TemplateHash string                   `json:"template_hash"`
	Protocol     string                   `json:"protocol"`
	Source       string                   `json:"source"`
	Samples      []qualityReferenceSample `json:"samples"`
}

func findQualityReference(spec Spec) *qualityReference {
	if !spec.Disguise || spec.TemplateHash == "" {
		return nil
	}
	raw, err := dataFS.ReadFile("data/quality-reference.json")
	if err != nil {
		return nil
	}
	var groups []qualityReference
	if json.Unmarshal(raw, &groups) != nil {
		return nil
	}
	protocol := "responses"
	if IsProtocolModel(spec.Baseline) {
		protocol = "messages"
	}
	for _, g := range groups {
		if g.Model == spec.Baseline && g.TemplateHash == spec.TemplateHash && g.Protocol == protocol && g.Source != "" {
			return &g
		}
	}
	return nil
}

func (r *qualityReference) calls(item string) []Call {
	if r == nil {
		return nil
	}
	var calls []Call
	for _, s := range r.Samples {
		c := s.Call
		if c.Item == item && s.CollectedOn != "" && s.ResultSHA != "" && c.Done && qualityCallIssue(c) == "" && defaultEffort(c) {
			calls = append(calls, c)
		}
	}
	return calls
}

func defaultEffort(c Call) bool { e := reasoningEffort(c); return e == "" || e == "default" }

func (r *qualityReference) provenance() map[string]any {
	if r == nil {
		return nil
	}
	dates := map[string]bool{}
	hashes := map[string]bool{}
	for _, s := range r.Samples {
		dates[s.CollectedOn] = true
		hashes[s.ResultSHA] = true
	}
	return map[string]any{"model": r.Model, "template_hash": r.TemplateHash, "protocol": r.Protocol, "source": r.Source, "dates": dates, "result_hashes": hashes}
}

func compareQualityReference(ref *qualityReference, anchors, long []Call, attempts []Attempt, messages bool) (map[string]any, map[string]any) {
	if ref == nil {
		return nil, nil
	}
	// Only same class default-effort short controls and exact long prompts.
	// Retries are reported separately; they never enter the reference latency comparison.
	short := ref.calls("anchor")
	longRef := ref.calls("long_output")
	var retryRows []map[string]any
	for _, a := range attempts {
		if a.Item == "long_output" || a.Item == "anchor" || a.Item == "tokens" {
			if a.Number > 1 {
				retryRows = append(retryRows, map[string]any{"question": a.Question, "attempt": a.Number, "item": a.Item, "first_ms": a.FirstTokenMS})
			}
		}
	}
	var actualShort, actualLong, matchedLong []Call
	for _, c := range anchors {
		if defaultEffort(c) && c.AttemptCount <= 1 && qualityCallIssue(c) == "" {
			actualShort = append(actualShort, c)
		}
	}
	for _, c := range long {
		if !defaultEffort(c) || c.AttemptCount > 1 || qualityCallIssue(c) != "" {
			continue
		}
		for _, r := range longRef {
			if c.Prompt == r.Prompt {
				actualLong = append(actualLong, c)
				matchedLong = append(matchedLong, r)
				break
			}
		}
	}
	am, _ := qualityMetrics(actualShort, messages)
	bm, _ := qualityMetrics(short, messages)
	longFirst, baselineLongFirst := []int{}, []int{}
	speeds, baselineSpeeds, tokenSpeeds, baselineTokenSpeeds := []float64{}, []float64{}, []float64{}, []float64{}
	for i, actual := range actualLong {
		a, _ := qualityMetrics([]Call{actual}, messages)
		b, _ := qualityMetrics([]Call{matchedLong[i]}, messages)
		if a["long_first_token_ms"] != nil && b["long_first_token_ms"] != nil {
			longFirst = append(longFirst, a["long_first_token_ms"].(int))
			baselineLongFirst = append(baselineLongFirst, b["long_first_token_ms"].(int))
		}
		if a["chars_per_sec"] != nil && b["chars_per_sec"] != nil {
			speeds = append(speeds, a["chars_per_sec"].(float64))
			baselineSpeeds = append(baselineSpeeds, b["chars_per_sec"].(float64))
		}
		if a["public_tokens_per_sec"] != nil && b["public_tokens_per_sec"] != nil {
			tokenSpeeds = append(tokenSpeeds, a["public_tokens_per_sec"].(float64))
			baselineTokenSpeeds = append(baselineTokenSpeeds, b["public_tokens_per_sec"].(float64))
		}
	}
	am["long_ttft_samples"], bm["long_ttft_samples"] = len(longFirst), len(longFirst)
	am["output_cps_samples"], bm["output_cps_samples"] = len(speeds), len(speeds)
	am["public_tps_samples"], bm["public_tps_samples"] = len(tokenSpeeds), len(tokenSpeeds)
	if len(longFirst) > 0 {
		am["long_first_token_ms"], bm["long_first_token_ms"] = median(longFirst), median(baselineLongFirst)
		am["long_ttft_min_ms"], am["long_ttft_max_ms"] = minmax(longFirst)
		bm["long_ttft_min_ms"], bm["long_ttft_max_ms"] = minmax(baselineLongFirst)
	}
	if len(speeds) > 0 {
		am["chars_per_sec"], bm["chars_per_sec"] = qualityMedianFloat(speeds), qualityMedianFloat(baselineSpeeds)
	}
	if len(tokenSpeeds) > 0 {
		am["public_tokens_per_sec"], bm["public_tokens_per_sec"] = qualityMedianFloat(tokenSpeeds), qualityMedianFloat(baselineTokenSpeeds)
	}
	timing := map[string]any{"reference": ref.provenance(), "actual": am, "baseline": bm, "retry_attempts": retryRows, "long_prompt_pairs": len(matchedLong), "note": "仅默认档位、首次完成；短题同题型，长题同题面；延迟受网络、排队、缓存和并发影响"}
	comparableUsage := 0
	for i, c := range actualLong {
		r := matchedLong[i]
		if c.OutputReported && r.OutputReported && c.ReasoningReported && r.ReasoningReported && len(c.ToolCalls) == 0 && len(r.ToolCalls) == 0 {
			comparableUsage++
		}
	}
	usage := map[string]any{"comparable_usage_pairs": comparableUsage, "reference": ref.provenance(), "actual": qualityOutputUsage(actualLong, messages).Details["samples"], "baseline": qualityOutputUsage(matchedLong, messages).Details["samples"], "long_prompt_pairs": len(matchedLong)}
	return timing, usage
}

func (p *plan) applyDefaultReference(item Item, ref *qualityReference, anchors []Call) Item {
	if ref == nil {
		return item
	}
	samples := ref.calls("anchor")
	if len(samples) == 0 {
		return item
	}
	var values []int64
	for _, c := range samples {
		if c.ReasoningReported {
			values = append(values, c.ReasoningTokens)
		}
	}
	item.Summary = strings.ReplaceAll(item.Summary, "默认行为缺同条件官方基线", "默认行为已附参考组")
	item.Details["default_baseline"] = map[string]any{"source": ref.provenance(), "samples": len(samples), "reasoning_tokens": values}
	if len(values) == 0 {
		return item
	}
	upper := values[0]
	for _, v := range values {
		upper = max(upper, v)
	}
	n, above := 0, 0
	for _, c := range anchors {
		if qualityCallIssue(c) == "" && defaultEffort(c) && c.ReasoningReported {
			n++
			if c.ReasoningTokens > upper {
				above++
			}
		}
	}
	item.Details["default_above_reference"] = above
	item.Details["default_comparable_samples"] = n
	if above > 0 && item.Status != Fail {
		item.Status = Warn
		item.Summary = fmt.Sprintf("默认推理 %d/%d 个样本超过参考组观测上限 %d token；", above, n, upper) + item.Summary
	}
	return item
}
