package probe

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

func reportBaselineID(spec Spec, baselines map[string]*Baseline) string {
	base := baselines[spec.Baseline]
	if spec.Mode == ModeFingerprint {
		family := map[string]*Baseline{}
		for model, sample := range baselines {
			if Family(model) == Family(spec.Baseline) {
				family[model] = sample
			}
		}
		raw, _ := json.Marshal(family)
		hash := sha256.Sum256(raw)
		return fmt.Sprintf("%s@%x", spec.Baseline, hash[:6])
	}
	if base == nil && spec.Mode != ModeQuality {
		return "protocol:" + spec.Baseline
	}
	var raw []byte
	if spec.Mode == ModeQuality {
		data, _ := loadReasoningBank()
		effort := "medium"
		if IsProtocolModel(spec.Baseline) {
			effort = "high"
		}
		raw, _ = json.Marshal([]any{base, data.selectBank(spec, effort), findQualityReference(spec)})
	} else {
		raw, _ = json.Marshal(base)
	}
	hash := sha256.Sum256(raw)
	return fmt.Sprintf("%s@%x", spec.Baseline, hash[:6])
}

func (p *plan) reportQuality(calls []Call, base *Baseline, availability Item, attempts []Attempt) *Report {
	by := map[string][]Call{}
	for _, call := range calls {
		by[call.Item] = append(by[call.Item], call)
	}
	r := &Report{Baseline: p.spec.Baseline, SuiteVersion: p.suite.Version, RuleVersion: qualityRuleVersion, Calls: calls,
		Blocks: []ReportBlock{{Key: capabilityBlock, Title: "能力"}, {Key: billingBlock, Title: "账"}, {Key: experienceBlock, Title: "体验与兼容"}}}
	if base == nil && p.protocol {
		r.Mode = "protocol"
	}
	add := func(item Item) {
		rule := qualityRules[item.Key]
		rule.ID, rule.Version = item.Key, qualityRuleVersion
		item.RuleID, item.Title = rule.ID, rule.Title
		for index := range r.Blocks {
			if block := &r.Blocks[index]; block.Key == rule.Block {
				block.Items = append(block.Items, item)
				break
			}
		}
		r.Rules = append(r.Rules, rule)
	}
	add(availability)
	anchors := by["anchor"]
	mixAnchors := by["mix_anchor"]
	if len(p.tokenNames) > 0 {
		anchors = by["tokens"][:min(3, len(by["tokens"]))]
		mixAnchors = append(mixAnchors, anchors[:min(2, len(anchors))]...)
	} else {
		mixAnchors = append(mixAnchors, anchors...)
	}
	add(p.qualityModelMix(calls, mixAnchors))
	if len(p.tokenNames) > 0 {
		add(p.judgeTokens(by["tokens"], base))
	}
	for _, item := range p.qualityReasoning(by["reasoning"], base) {
		add(item)
	}
	ref := findQualityReference(p.spec)
	add(p.applyDefaultReference(p.qualityReasoningMode(by["reasoning_off"], anchors), ref, anchors))
	add(p.qualityInstruction(by["instruction"]))
	answer, usage := p.qualityNeedle(by["needle"])
	add(answer)
	add(usage)
	r.Blocks[0].Verdict = qualityVerdict(r.Blocks[0].Items)
	r.Verdict = r.Blocks[0].Verdict
	add(qualityCache(calls, p.protocol))
	injection := qualityInjection(append(append([]Call{}, anchors...), by["mix_anchor"]...), p.spec, ref)
	if len(p.tokenNames) > 0 {
		delta := p.judgeTokens(by["tokens"], base)
		injection.Details["known_text_delta"] = delta.Details
		injection.Details["known_text_delta_summary"] = delta.Summary
	}
	add(injection)
	add(qualityInputUsage(calls, injection, usage))
	timingRef, usageRef := compareQualityReference(ref, anchors, by["long_output"], attempts, p.protocol)
	outputUsage := qualityOutputUsage(by["long_output"], p.protocol)
	if usageRef != nil {
		outputUsage.Details["comparison"] = usageRef
		if outputUsage.Status != Warn && usageRef["comparable_usage_pairs"].(int) > 0 {
			outputUsage.Summary = formatOutputUsageSummary(outputUsage.Details["samples"], usageRef["baseline"])
		}
	}
	add(outputUsage)
	add(p.qualityTool(by["tool"]))
	add(p.qualityProtocol(calls))
	for _, item := range observe(qualityCompleted(calls), nil, nil, nil, nil) {
		if item.Key == "invisible" || item.Key == "search" {
			add(item)
		}
	}
	var speed Item
	r.Metrics, speed = qualityMetrics(calls, p.protocol)
	var baseMetrics map[string]any
	actualMetrics := r.Metrics
	if timingRef != nil {
		speed.Details["comparison"] = timingRef
		baseMetrics, _ = timingRef["baseline"].(map[string]any)
		matched, _ := timingRef["actual"].(map[string]any)
		actualMetrics, baseMetrics = pairedQualityMetrics(r.Metrics, matched, baseMetrics)
	}
	speed.Summary = formatSpeedSummary(actualMetrics, baseMetrics, p.protocol)
	add(speed)
	ttftStatus := Info
	if r.Metrics["ttft_samples"] == 0 || r.Metrics["long_ttft_samples"] == 0 {
		ttftStatus = Unknown
	}
	add(Item{Key: "first_token", Status: ttftStatus, Summary: formatTTFTSummary(actualMetrics, baseMetrics), Details: map[string]any{"short_median_ms": r.Metrics["first_token_ms"], "short_min_ms": r.Metrics["short_ttft_min_ms"], "short_max_ms": r.Metrics["short_ttft_max_ms"], "long_median_ms": r.Metrics["long_first_token_ms"], "long_min_ms": r.Metrics["long_ttft_min_ms"], "long_max_ms": r.Metrics["long_ttft_max_ms"], "short_samples": speed.Details["short_samples"], "long_samples": speed.Details["long_outputs"], "comparison": timingRef}})
	r.QualityChecks = elevenChecks(r.Blocks)
	return r
}

func qualityCallIssue(c Call) string {
	if c.Error != "" {
		return c.Error
	}
	if c.HTTPStatus >= http.StatusBadRequest {
		return fmt.Sprintf("HTTP %d", c.HTTPStatus)
	}
	switch c.FinishReason {
	case "incomplete", "length", "max_tokens", "model_context_window_exceeded", "content_filter", "refusal", "failed", "error", "in_progress", "queued", "cancelled":
		return c.FinishReason
	}
	switch c.Item {
	case "reasoning", "instruction", "needle", "tool", "long_output", "cache_control", "reasoning_off":
		if clean(c.Text) == "" && len(c.ToolCalls) == 0 {
			return "上游未返回作答内容"
		}
	case "anchor", "tokens", "chain", "mix_anchor":
		if !c.InputReported && clean(c.Text) == "" {
			return "上游未返回作答内容或输入用量"
		}
	}
	return ""
}

func qualityCompleted(calls []Call) []Call {
	var completed []Call
	for _, call := range calls {
		if qualityCallIssue(call) == "" {
			completed = append(completed, call)
		}
	}
	return completed
}

func unavailableQualityCall(calls []Call) string {
	if len(calls) == 0 {
		return "没有样本"
	}
	c := calls[0]
	if qualityCallIssue(c) == "" {
		return ""
	}
	switch attemptError(c, clean(c.Text) == "" && len(c.ToolCalls) == 0) {
	case "blocked":
		return "请求被拦截"
	case "refused":
		return "请求被拒绝，原因不明"
	case "quota":
		return "余额不足"
	case "rate_limit":
		return "上游限流"
	case "overloaded":
		return "上游过载"
	case "timeout":
		return "请求超时"
	case "connection_error":
		return "连接失败"
	case "stream_interrupted":
		return "响应流中断"
	case "incomplete":
		return "响应未正常完成"
	case "missing_content":
		return "上游未返回作答内容"
	default:
		if c.Error == "检测已取消" || c.AttemptError == "cancelled" {
			return "检测已取消"
		}
		if c.HTTPStatus >= http.StatusBadRequest {
			return fmt.Sprintf("上游返回 HTTP %d", c.HTTPStatus)
		}
		return "上游请求失败"
	}
}

func checkQualityAnswer(key string, calls []Call, passed, failed string, valid func(Call) bool) Item {
	it := Item{Key: key}
	if reason := unavailableQualityCall(calls); reason != "" {
		it.Status, it.Summary = Unknown, "没测成："+reason
	} else if c := calls[0]; valid(c) {
		it.Status, it.Summary = Pass, passed
	} else {
		it.Status, it.Summary = Fail, failed
		it.Details = map[string]any{"answer": truncate(clean(c.Text), 200), "tool_calls": c.ToolCalls}
	}
	return it
}

func (p *plan) qualityNeedle(calls []Call) (Item, Item) {
	answer := Item{Key: "needle_answer", Status: Unknown}
	usage := Item{Key: "needle_usage", Status: Unknown}
	if issue := unavailableQualityCall(calls); issue != "" {
		answer.Summary = issue
		if len(calls) == 0 || !calls[0].InputReported {
			usage.Summary = "未取得长文输入用量"
			return answer, usage
		}
	}
	c := calls[0]
	if answer.Summary == "" {
		positions := []string{"开头", "中间", "末尾"}
		var found, missing []string
		text := strings.ToUpper(c.Text)
		for index, code := range p.needleCodes {
			if strings.Contains(text, code) {
				found = append(found, positions[index])
			} else {
				missing = append(missing, positions[index])
			}
		}
		answer.Details = map[string]any{"codes": p.needleCodes, "answer": truncate(clean(c.Text), 200), "missing": missing, "limit": "单次样本无法区分截断、压缩与模型漏看"}
		if len(missing) == 0 {
			answer.Status, answer.Summary = Pass, "开头、中间、末尾的三个编号均已找回"
		} else {
			answer.Status, answer.Summary = Fail, "漏掉 "+strings.Join(missing, "、")
			if len(found) > 0 {
				answer.Summary = "找回 " + strings.Join(found, "、") + " · " + answer.Summary
			}
		}
	}
	threshold := qualityRules["needle_usage"].Thresholds["min_input_tokens"]
	if !c.InputReported {
		usage.Summary = "上游未上报输入用量"
	} else {
		usage.Details = map[string]any{"input_tokens": c.InputTokens}
		switch {
		case answer.Status == Unknown:
			usage.Summary = fmt.Sprintf("响应未完成，上报输入 %d token", c.InputTokens)
		case c.InputTokens < threshold:
			usage.Status, usage.Summary = Fail, fmt.Sprintf("输入报数 %d token，低于 %d token 下限", c.InputTokens, threshold)
		default:
			usage.Status, usage.Summary = Pass, fmt.Sprintf("输入报数 %d token，达到 %d token 下限", c.InputTokens, threshold)
		}
	}
	return answer, usage
}

var weatherCountries = map[string]string{
	"Reykjavik": "Iceland", "Montevideo": "Uruguay", "Ljubljana": "Slovenia", "Windhoek": "Namibia",
	"Valparaiso": "Chile", "Hobart": "Australia", "Tromso": "Norway", "Cusco": "Peru",
}

func validWeatherTool(call ToolCall, name, city string) bool {
	var args map[string]json.RawMessage
	var reportedCity string
	if call.Name != name || json.Unmarshal([]byte(call.Arguments), &args) != nil {
		return false
	}
	if json.Unmarshal(args["city"], &reportedCity) != nil || reportedCity == "" {
		return false
	}
	normalize := func(text string) string { return Fold(strings.ToLower(strings.Join(strings.Fields(text), " "))) }
	gotCity, country, hasCountry := strings.Cut(strings.ReplaceAll(reportedCity, "，", ","), ",")
	expectedCountry := weatherCountries[city]
	return normalize(gotCity) == normalize(city) && (!hasCountry || expectedCountry != "" && normalize(country) == normalize(expectedCountry))
}

func (p *plan) qualityTool(calls []Call) Item {
	return checkQualityAnswer("tool", calls, "工具名和城市参数符合要求", "工具名或城市参数未匹配预期城市 "+p.city, func(c Call) bool {
		return len(c.ToolCalls) == 1 && validWeatherTool(c.ToolCalls[0], p.toolName, p.city)
	})
}

func (p *plan) qualityProtocol(calls []Call) Item {
	item := Item{Key: "protocol_format", Status: Unknown}
	completed, incomplete, missingFields, segmented, whole := 0, 0, 0, 0, 0
	var issues []map[string]any
	finalMatched, finalMismatch, finalMissing := 0, 0, 0
	for _, call := range calls {
		if call.FinalTextMatched {
			finalMatched++
		}
		if len(call.ProtocolIssues) > 0 {
			issues = append(issues, map[string]any{"item": call.Item, "session": call.Session, "issues": call.ProtocolIssues})
			for _, issue := range call.ProtocolIssues {
				switch issue {
				case "流式正文与最终正文不一致":
					finalMismatch++
				case "流式响应缺最终正文":
					finalMissing++
				}
			}
		}
		if !call.Done && (call.Events > 0 || call.BodyComplete) {
			incomplete++
		}
		if !call.Done {
			continue
		}
		completed++
		if call.ID == "" || p.protocol && !strings.HasPrefix(call.ID, "msg_") ||
			call.Model == "" || call.FinishReason == "" || !call.InputReported || !call.OutputReported {
			missingFields++
		}
		if call.Item == "long_output" && qualityCallIssue(call) == "" && clean(call.Text) != "" {
			if call.VisibleEvents > 1 {
				segmented++
			} else {
				whole++
			}
		}
	}
	var facts []string
	if len(issues) > 0 {
		facts = append(facts, fmt.Sprintf("%d 个响应存在流事件或字段异常", len(issues)))
	}
	if finalMismatch > 0 {
		facts = append(facts, fmt.Sprintf("%d 个响应的流式正文与最终正文不一致", finalMismatch))
	} else if finalMatched > 0 {
		facts = append(facts, fmt.Sprintf("%d 个响应的流式正文与最终正文一致", finalMatched))
	}
	if finalMissing > 0 {
		facts = append(facts, fmt.Sprintf("%d 个响应缺最终正文", finalMissing))
	}
	if missingFields > 0 {
		facts = append(facts, fmt.Sprintf("%d 个响应缺必需字段或编号格式异常", missingFields))
	}
	if incomplete > 0 {
		facts = append(facts, fmt.Sprintf("%d 个响应无正常结束标记", incomplete))
	}
	switch {
	case whole > 0:
		facts = append(facts, fmt.Sprintf("%d 道长题正文未分段到达", whole))
	case segmented > 0:
		facts = append(facts, fmt.Sprintf("%d 道长题正文分段到达", segmented))
	default:
		facts = append(facts, "正文分段未核验")
	}
	switch {
	case len(issues)+missingFields+incomplete+whole > 0:
		item.Status = Warn
	case completed > 0:
		facts = append([]string{"流事件、结束标记和必需字段未见异常"}, facts...)
		if segmented > 0 {
			item.Status = Pass
		}
	default:
		facts = append([]string{"无完整流式响应"}, facts...)
	}
	item.Summary = strings.Join(facts, " · ")
	item.Details = map[string]any{"issues": issues, "completed": completed, "missing_fields": missingFields, "incomplete": incomplete, "segmented": segmented, "whole": whole}
	return item
}

func qualityMetrics(calls []Call, messages bool) (map[string]any, Item) {
	var input, output, cached int64
	var first, longFirst []int
	var speed, publicSpeed []float64
	var rows, shortRows []map[string]any
	short, long, failures, tokensSeen, buffered := 0, 0, 0, 0, 0
	for _, c := range calls {
		if c.Item == "tokens" {
			tokensSeen++
		}
		if qualityCallIssue(c) != "" {
			failures++
			continue
		}
		input, output, cached = input+c.InputTokens, output+c.OutputTokens, cached+c.CachedTokens
		switch c.Item {
		case "tokens":
			if tokensSeen > 3 {
				continue
			}
			fallthrough
		case "anchor", "instruction":
			short++
			shortRows = append(shortRows, map[string]any{"session": c.Session, "first_event_ms": c.FirstEventMS, "attempt_count": c.AttemptCount, "visible_first_ms": c.VisibleFirstMS, "effort_sent": reasoningEffort(c), "reasoning_tokens": c.ReasoningTokens, "reasoning_reported": c.ReasoningReported})
			if c.VisibleFirstMS > 0 {
				first = append(first, c.VisibleFirstMS)
			}
		case "long_output":
			long++
			row := map[string]any{"session": c.Session, "first_event_ms": c.FirstEventMS, "attempt_count": c.AttemptCount, "visible_first_ms": c.VisibleFirstMS, "visible_last_ms": c.VisibleLastMS, "visible_events": c.VisibleEvents, "visible_chars": c.VisibleChars, "first_chunk_chars": c.FirstVisibleChars, "effort_sent": c.EffortSent}
			if c.VisibleFirstMS > 0 {
				longFirst = append(longFirst, c.VisibleFirstMS)
			}
			if c.VisibleChars > 0 {
				row["first_chunk_share"] = float64(c.FirstVisibleChars) / float64(c.VisibleChars)
			}
			elapsed := c.VisibleLastMS - c.VisibleFirstMS
			if c.VisibleEvents >= 2 && elapsed >= 300 && c.VisibleChars > c.FirstVisibleChars {
				rate := float64(c.VisibleChars-c.FirstVisibleChars) * 1000 / float64(elapsed)
				speed = append(speed, rate)
				row["chars_per_sec"] = rate
				if !messages {
					if v, ok := publicTextSpeed(c, elapsed); ok {
						row["public_tokens_per_sec"] = v
						row["public_tokenizer"] = "o200k_base"
						publicSpeed = append(publicSpeed, v)
					}
				}
			} else {
				buffered++
				row["speed_missing"] = "未观察到足够长的逐步正文输出"
			}
			rows = append(rows, row)
		}
	}
	m := map[string]any{"requests": len(calls), "errors": failures, "input_tokens": input, "output_tokens": output, "cached_tokens": cached, "ttft_samples": len(first), "output_cps_samples": len(speed), "eligible_short_samples": short, "long_ttft_samples": len(longFirst)}
	if len(first) > 0 {
		m["first_token_ms"] = median(first)
		m["short_ttft_min_ms"], m["short_ttft_max_ms"] = minmax(first)
	} else {
		m["ttft_missing_reason"] = "没有短题可见正文样本"
	}
	if len(longFirst) > 0 {
		m["long_first_token_ms"] = median(longFirst)
		m["long_ttft_min_ms"], m["long_ttft_max_ms"] = minmax(longFirst)
	}
	if len(speed) > 0 {
		m["chars_per_sec"] = qualityMedianFloat(speed)
		if len(publicSpeed) > 0 {
			m["public_tokens_per_sec"] = qualityMedianFloat(publicSpeed)
			m["public_tps_samples"] = len(publicSpeed)
		}
	} else {
		m["output_cps_missing_reason"] = "长输出未观察到足够长的逐步正文输出"
	}
	status := Info
	if len(speed) == 0 {
		status = Unknown
	}
	return m, Item{Key: "speed", Status: status, Summary: fmt.Sprintf("短题首字 %d/%d；长题首字 %d/%d，速度 %d/%d；%d 个未观察到足够逐步输出", len(first), short, len(longFirst), long, len(speed), long, buffered), Details: map[string]any{"long_outputs": rows, "short_samples": shortRows, "baseline": "缺同条件官方测速基线"}}
}

func minmax(v []int) (int, int) {
	lo, hi := v[0], v[0]
	for _, x := range v {
		lo = min(lo, x)
		hi = max(hi, x)
	}
	return lo, hi
}

func formatMS(v any) (string, bool) {
	switch x := v.(type) {
	case int:
		return fmt.Sprintf("%.1fs", float64(x)/1000), true
	case int64:
		return fmt.Sprintf("%.1fs", float64(x)/1000), true
	case float64:
		return fmt.Sprintf("%.1fs", x/1000), true
	default:
		return "", false
	}
}

func formatFloat1(v any) (string, bool) {
	if x, ok := v.(float64); ok && x > 0 {
		return fmt.Sprintf("%.1f", x), true
	}
	return "", false
}

func pairedQualityMetrics(all, matched, baseline map[string]any) (map[string]any, map[string]any) {
	actual, reference := map[string]any{}, map[string]any{}
	for _, key := range []string{"first_token_ms", "long_first_token_ms", "chars_per_sec", "public_tokens_per_sec"} {
		if matched[key] != nil && baseline[key] != nil {
			actual[key], reference[key] = matched[key], baseline[key]
		} else if all[key] != nil {
			actual[key] = all[key]
		}
	}
	return actual, reference
}

func formatTTFTSummary(actual, base map[string]any) string {
	part := func(label, key string) string {
		cur, ok := formatMS(actual[key])
		if !ok {
			return label + "未测到"
		}
		if base != nil {
			if ref, ok := formatMS(base[key]); ok {
				return fmt.Sprintf("%s %s（参考 %s）", label, cur, ref)
			}
		}
		return fmt.Sprintf("%s %s", label, cur)
	}
	s := part("短题", "first_token_ms") + " · " + part("长题", "long_first_token_ms")
	if base == nil {
		s += "（缺同条件基线）"
	}
	return s
}

func formatSpeedSummary(actual, base map[string]any, messages bool) string {
	var parts []string
	if cur, ok := formatFloat1(actual["chars_per_sec"]); ok {
		if base != nil {
			if ref, ok := formatFloat1(base["chars_per_sec"]); ok {
				parts = append(parts, fmt.Sprintf("%s char/s（参考 %s）", cur, ref))
			} else {
				parts = append(parts, cur+" char/s")
			}
		} else {
			parts = append(parts, cur+" char/s")
		}
	}
	if !messages {
		if cur, ok := formatFloat1(actual["public_tokens_per_sec"]); ok {
			if base != nil {
				if ref, ok := formatFloat1(base["public_tokens_per_sec"]); ok {
					parts = append(parts, fmt.Sprintf("%s tok/s（参考 %s）", cur, ref))
				} else {
					parts = append(parts, cur+" tok/s")
				}
			} else {
				parts = append(parts, cur+" tok/s")
			}
		}
	}
	if len(parts) == 0 {
		return "未测到逐步输出速度"
	}
	s := strings.Join(parts, " · ")
	if base == nil {
		s += "（缺同条件基线）"
	}
	return s
}

func formatOutputUsageSummary(actualAny, baseAny any) string {
	extractGaps := func(v any) (gaps []int64, ratios []float64, count int) {
		rows, _ := v.([]map[string]any)
		count = len(rows)
		for _, r := range rows {
			if g, ok := r["reported_minus_public_text"].(int64); ok {
				gaps = append(gaps, g)
			}
			if c, ok := r["chars_per_reported_non_reasoning_token"].(float64); ok && c > 0 {
				ratios = append(ratios, c)
			} else if c, ok := r["chars_per_reported_output_token"].(float64); ok && c > 0 {
				ratios = append(ratios, c)
			}
		}
		return
	}
	aGaps, aRatios, n := extractGaps(actualAny)
	bGaps, bRatios, _ := extractGaps(baseAny)
	if len(aGaps) > 0 {
		lo, hi := aGaps[0], aGaps[0]
		for _, g := range aGaps {
			lo, hi = min(lo, g), max(hi, g)
		}
		s := fmt.Sprintf("%d 道长输出：报数与公开分词差 %+d ~ %+d token", n, lo, hi)
		if len(bGaps) > 0 {
			blo, bhi := bGaps[0], bGaps[0]
			for _, g := range bGaps {
				blo, bhi = min(blo, g), max(bhi, g)
			}
			s += fmt.Sprintf("（参考 %+d ~ %+d）", blo, bhi)
		}
		return s
	}
	if len(aRatios) > 0 {
		cur := qualityMedianFloat(aRatios)
		s := fmt.Sprintf("%d 道长输出：约 %.2f 字符/token", n, cur)
		if len(bRatios) > 0 {
			s += fmt.Sprintf("（参考 %.2f）", qualityMedianFloat(bRatios))
		}
		return s
	}
	return fmt.Sprintf("%d 道长输出样本；缺可核对的输出用量", n)
}
