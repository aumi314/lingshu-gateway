package probe

import (
	"fmt"
)

func (p *plan) qualityReasoningMode(off, defaults []Call) Item {
	it := Item{Key: "reasoning_mode", Status: Unknown, Details: map[string]any{}}
	var rows []map[string]any
	for _, c := range defaults {
		if qualityCallIssue(c) == "" {
			rows = append(rows, map[string]any{"session": c.Session, "effort_sent": reasoningEffort(c), "reasoning_tokens": c.ReasoningTokens, "reasoning_reported": c.ReasoningReported, "thinking_blocks": c.ThinkingBlocks, "visible_first_ms": c.VisibleFirstMS})
		}
	}
	it.Details["default_samples"] = rows
	it.Details["default_baseline"] = "缺同条件官方默认行为基线；只记录现象"
	it.Details["limit"] = "仅核验明确关闭和可见证据；无法识别内部高档是否被降为中档"
	if issue := unavailableQualityCall(off); issue != "" {
		it.Summary = "关闭推理对照未测成：" + issue
		return it
	}
	c := off[0]
	it.Details["off"] = map[string]any{"effort_sent": reasoningEffort(c), "reasoning_tokens": c.ReasoningTokens, "reasoning_reported": c.ReasoningReported, "thinking_blocks": c.ThinkingBlocks, "visible_first_ms": c.VisibleFirstMS}
	if reasoningEffort(c) != "none" {
		it.Summary = "上游未接受关闭推理；实发档位不同"
		return it
	}
	if c.ThinkingBlocks > 0 || c.ReasoningReported && c.ReasoningTokens > 0 {
		it.Status, it.Summary = Fail, "明确关闭推理后仍返回推理证据"
		return it
	}
	if !c.ReasoningReported && !p.protocol {
		it.Summary = "关闭推理请求完成，但缺推理用量字段"
		return it
	}
	it.Status, it.Summary = Pass, "关闭推理请求完成，未见推理证据；默认行为缺同条件官方基线"
	return it
}

func (p *plan) qualityReasoningEffort() string {
	if p.protocol {
		return "high"
	}
	return p.suite.Math.Effort
}

func (p *plan) buildQualityReasoning() {
	p.prepareQualityReasoning()
	p.addReasoningUntil(reasoningInitial)
}

func (p *plan) qualityReasoning(calls []Call, _ *Baseline) []Item {
	targetEffort := p.qualityReasoningEffort()
	valid, recurrence, correct, unreported := 0, 0, 0, 0
	sessions := map[int]bool{}
	rows := make([]map[string]any, 0, len(calls))
	var zero, unsigned []int
	for i, c := range calls {
		problem := p.math[i]
		if c.Error != "检测已取消" {
			sessions[c.Session] = true
		}
		effort := reasoningEffort(c)
		row := map[string]any{
			"kind": problem.Kind, "question": problem.Question, "answer": problem.Answer, "session": c.Session, "effort_sent": effort,
			"reasoning_tokens": c.ReasoningTokens, "reasoning_reported": c.ReasoningReported,
		}
		rows = append(rows, row)
		if failure := qualityCallIssue(c); failure != "" {
			row["error"] = failure
			continue
		}
		if effort != targetEffort {
			row["error"] = "实发推理强度不等于 " + targetEffort
			continue
		}
		valid++
		if problem.Kind == "recurrence_hard" {
			recurrence++
		}
		text := clean(c.Text)
		got, ok := lastInt(text)
		right := ok && got == problem.Answer
		row["got"], row["correct"] = truncate(text, 40), right
		if right {
			correct++
		}
		if ref, ok := p.mathRefs[problem.Question]; ok {
			row["official_correct"] = ref.OfficialCorrect
			row["official_answer"] = ref.OfficialAnswer
			row["baseline_collected_on"] = ref.CollectedOn
			row["baseline_manifest_sha256"] = ref.ManifestSHA
		}
		if !c.ReasoningReported {
			unreported++
		} else if c.ReasoningTokens < qualityRules["reasoning_usage"].Thresholds["min_reasoning_tokens"] {
			zero = append(zero, i+1)
		}
		if p.protocol {
			row["signed_thinking"] = c.SignedThinking
			if int64(c.SignedThinking) < qualityRules["reasoning_signature"].Thresholds["min_signed_blocks"] {
				unsigned = append(unsigned, i+1)
			}
		}
	}
	coverage := Item{Key: "reasoning_coverage", Status: Pass, Summary: fmt.Sprintf("%s 强度有效 %d/%d 题，其中递推 %d 题，实发覆盖 %d 个会话", targetEffort, valid, len(p.math), recurrence, len(sessions))}
	if valid < len(p.math) || valid < reasoningInitial || p.mathExpanded && valid < reasoningExpanded {
		coverage.Status = Unknown
		coverage.Summary += "；计划题未完整测成"
	}
	usage := Item{Key: "reasoning_usage", Status: Pass, Summary: fmt.Sprintf("%d 题上报正数推理 token", valid)}
	usage.Details = map[string]any{"zero_questions": zero, "unreported": unreported, "valid": valid}
	switch {
	case len(zero) > 0:
		usage.Status, usage.Summary = Fail, fmt.Sprintf("%d 题明确上报 0 个推理 token", len(zero))
	case valid == 0:
		usage.Status, usage.Summary = Unknown, "没有可核对的完整作答"
	case unreported > 0:
		usage.Status, usage.Summary = Unknown, fmt.Sprintf("%d/%d 题未上报推理用量", unreported, valid)
	}
	if len(zero) > 0 && unreported > 0 {
		usage.Summary += fmt.Sprintf("；另有 %d 题未上报推理用量", unreported)
	}
	items := []Item{coverage, usage}
	if p.protocol {
		signature := Item{Key: "reasoning_signature", Status: Pass, Summary: fmt.Sprintf("%d 题带非空 thinking 签名", valid)}
		if len(unsigned) > 0 {
			signature.Status, signature.Summary = Fail, fmt.Sprintf("%d 题缺少非空 thinking 签名", len(unsigned))
			signature.Details = map[string]any{"unsigned_questions": unsigned}
		} else if valid == 0 {
			signature.Status, signature.Summary = Unknown, "没有可核对的完整作答"
		}
		items = append(items, signature)
	}
	summary, details := p.reasoningComparison(rows, valid, correct)
	status := Info
	if details["paired_count"] == 0 {
		status = Unknown
	}
	return append(items, Item{Key: "reasoning_answers", Status: status, Summary: summary, Details: details})
}
