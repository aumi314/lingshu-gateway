package probe

import (
	"fmt"
	"sort"
	"strings"
)

// qualityBillingThreshold 从规则清单取账块阈值。
func qualityBillingThreshold(id, key string) int64 {
	return qualityRules[id].Thresholds[key]
}

func qualityMedianInt64(values []int64) int64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]int64(nil), values...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	return sorted[len(sorted)/2]
}

func qualityMedianFloat(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	return sorted[len(sorted)/2]
}

// qualityInjection 看同模板的短基准请求：上报输入比官方同模板基准多多少。
// 调用方已经把 by["tokens"] 截到前三条，或者只传 by["anchor"]；这里不再重复截断。
// 只报差额和证据，超过阈值作运营告警，不折算金额。
func qualityInjection(calls []Call, spec Spec, references ...*qualityReference) Item {
	it := Item{Key: "injection", Status: NotApplicable, Details: map[string]any{
		"template": spec.Template, "template_hash": spec.TemplateHash,
	}}
	if len(calls) == 0 {
		it.Summary = "不适用：本次没有注入基准请求"
		return it
	}

	valid := []int64{}
	groups := map[string][]int64{}
	excluded := []map[string]any{}
	for _, call := range calls {
		if call.Item != "tokens" && call.Item != "anchor" && call.Item != "mix_anchor" {
			continue
		}
		issue := qualityCallIssue(call)
		if issue == "" && call.InputReported && call.InputTokens > 0 {
			valid = append(valid, call.InputTokens)
			label := call.Model
			if label == "" {
				label = "未上报"
			}
			groups[label] = append(groups[label], call.InputTokens)
			continue
		}
		excluded = append(excluded, map[string]any{
			"item": call.Item, "session": call.Session, "input": call.InputTokens,
			"issue": issue, "input_reported": call.InputReported,
		})
	}
	it.Details["anchor_calls"] = len(calls)
	it.Details["valid_samples"] = len(valid)
	if len(excluded) > 0 {
		it.Details["excluded"] = excluded
	}
	if len(valid) == 0 {
		it.Status = Unknown
		it.Summary = "不可核验：没有成功且上报输入的同模板基准请求，无法计算注入差额"
		return it
	}

	median := qualityMedianInt64(valid)
	it.Details["anchor_tokens"] = valid
	it.Details["median_input_tokens"] = median
	sort.Slice(valid, func(i, j int) bool { return valid[i] < valid[j] })
	it.Details["input_range"] = []int64{valid[0], valid[len(valid)-1]}
	it.Details["model_groups"] = groups
	base, calibrated := templateBases[spec.TemplateHash]
	baselineSource := "docs/decisions.md · 渠道质量（完整伪装模板标定值）"
	if len(references) > 0 && references[0] != nil {
		var inputs []int64
		for _, c := range references[0].calls("anchor") {
			if c.InputReported && c.InputTokens > 0 {
				inputs = append(inputs, c.InputTokens)
			}
		}
		if len(inputs) > 0 {
			base, calibrated = int(qualityMedianInt64(inputs)), true
			baselineSource = references[0].Source
			it.Details["reference"] = references[0].provenance()
			it.Details["reference_input_tokens"] = inputs
		}
	}
	if !calibrated {
		it.Status = Unknown
		it.Summary = fmt.Sprintf("不可核验：模板 %s 的官方基准未标定；同模板基准输入中位数 %d token（%d 个有效样本），无法计算注入差额", spec.TemplateHash, median, len(valid))
		return it
	}
	it.Details["baseline_tokens"] = base
	it.Details["baseline_source"] = baselineSource
	groupStats := map[string]any{}
	for model, values := range groups {
		sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
		m := qualityMedianInt64(values)
		groupStats[model] = map[string]any{"samples": len(values), "median": m, "range": []int64{values[0], values[len(values)-1]}, "delta": m - int64(base)}
	}
	it.Details["model_group_stats"] = groupStats
	extra := median - int64(base)
	it.Details["extra_tokens"] = extra
	threshold := qualityBillingThreshold("injection", "alert_extra_tokens")
	it.Details["alert_extra_tokens"] = threshold
	diffText := fmt.Sprintf("多 %d token", extra)
	if extra < 0 {
		diffText = fmt.Sprintf("少 %d token", -extra)
	}
	if extra > threshold {
		it.Status = Warn
		it.Summary = fmt.Sprintf("实测 %d / 基线 %d token（%s，%d 个有效样本，超过 %d 告警线）", median, base, diffText, len(valid), threshold)
		return it
	}
	it.Status = Pass
	it.Summary = fmt.Sprintf("实测 %d / 基线 %d token（%s，%d 个有效样本，未超 %d 告警线）", median, base, diffText, len(valid), threshold)
	return it
}

func qualityInputUsage(calls []Call, injection, needle Item) Item {
	item := Item{Key: "input_usage", Status: Unknown, Summary: "输入报数未核验"}
	bad := 0
	for _, call := range calls {
		rawInput := call.WireUsage.Fields["input_tokens"]
		rawCached := call.WireUsage.Fields["input_tokens_details.cached_tokens"]
		if (rawInput != nil && *rawInput < 0) ||
			(rawInput != nil && rawCached != nil && (*rawCached < 0 || *rawCached > *rawInput)) ||
			(call.InputReported && (call.InputTokens < 0 || call.CachedTokens < 0 || call.CachedTokens > call.InputTokens ||
				call.InputTokens == 0 && call.Done && call.Prompt != "")) {
			bad++
		}
	}
	switch {
	case bad > 0:
		item.Status, item.Summary = Fail, fmt.Sprintf("输入报数矛盾 %d 次", bad)
	case needle.Status == Fail:
		item.Status, item.Summary = Fail, "长文"+needle.Summary
	case injection.Status == Warn:
		item.Status, item.Summary = Warn, fmt.Sprintf("短题输入比基线多 %d token，超过告警线", injection.Details["extra_tokens"])
	case needle.Status == Pass && injection.Status == Pass:
		item.Status, item.Summary = Pass, "短题和长文输入报数未见异常"
	case needle.Status == Pass:
		item.Summary = "长文输入报数达标，短题缺可用基线对照"
	case injection.Status == Pass:
		item.Summary = "短题输入报数未见异常，长文未核验"
	}
	return item
}

// qualityCache 看缓存报数能不能直接用：GPT 看 128 token 块对齐，所有协议都看同一会话四轮链的接续。
// 链内一旦有疑点，只留原始输入 / 缓存数，不再把派生命中率当可靠结果。
func qualityCache(calls []Call, isMessages bool) Item {
	it := Item{Key: "cache", Status: NotApplicable, Details: map[string]any{"is_messages": isMessages}}
	if len(calls) == 0 {
		it.Summary = "不适用：本次没有缓存相关请求"
		return it
	}
	block := qualityBillingThreshold("cache", "gpt_block_tokens")
	maxPct := qualityBillingThreshold("cache", "max_prefix_pct")
	minPct := qualityBillingThreshold("cache", "min_prefix_pct")
	highMin := qualityBillingThreshold("cache", "high_min_samples")
	highOddPct := qualityBillingThreshold("cache", "high_odd_pct")
	lowMin := qualityBillingThreshold("cache", "low_min_samples")
	lowOddPct := qualityBillingThreshold("cache", "low_odd_pct")
	it.Details["max_prefix_pct"] = maxPct
	it.Details["min_prefix_pct"] = minPct
	if !isMessages {
		it.Details["gpt_block_tokens"] = block
	}

	chain := []Call{}
	chainRows := []map[string]any{}
	for _, call := range calls {
		if call.Item != "chain" {
			continue
		}
		chain = append(chain, call)
		row := map[string]any{
			"turn": len(chain), "input": call.InputTokens, "cached": call.CachedTokens,
			"input_reported": call.InputReported, "cache_reported": call.CacheReported, "issue": qualityCallIssue(call),
		}
		if call.HTTPStatus != 0 {
			row["http_status"] = call.HTTPStatus
		}
		if call.FinishReason != "" {
			row["finish_reason"] = call.FinishReason
		}
		chainRows = append(chainRows, row)
	}
	it.Details["chain_rows"] = chainRows
	for _, c := range calls {
		if c.Item == "cache_control" {
			it.Details["fresh_session_control"] = map[string]any{"input": c.InputTokens, "cached": c.CachedTokens, "input_reported": c.InputReported, "cache_reported": c.CacheReported, "issue": qualityCallIssue(c)}
		}
	}

	cached, odd := 0, 0
	for _, call := range calls {
		if qualityCallIssue(call) != "" || !call.CacheReported || call.CachedTokens <= 0 {
			continue
		}
		cached++
		if !isMessages && call.CachedTokens%block != 0 {
			odd++
		}
	}
	it.Details["cached_calls"] = cached
	if !isMessages {
		it.Details["odd_block_calls"] = odd
	}
	cached64, odd64 := int64(cached), int64(odd)
	plannedPairs := len(chain) - 1
	if plannedPairs < 0 {
		plannedPairs = 0
	}
	if len(chain) == 0 && cached == 0 {
		it.Summary = "不适用：本次没有缓存链或缓存命中样本"
		return it
	}

	signals := []string{}
	lowContinuation := 0
	prefixRates, inputShares := []float64{}, []float64{}
	pairRows := []map[string]any{}
	validPairs := 0
	constantDeltas := map[int64]int{}
	for index := 1; index < len(chain); index++ {
		previous, current := chain[index-1], chain[index]
		if qualityCallIssue(previous) != "" || qualityCallIssue(current) != "" || !previous.InputReported || !current.InputReported || !current.CacheReported {
			continue
		}
		if previous.InputTokens <= 0 || current.InputTokens <= 0 || current.CachedTokens < 0 || current.CachedTokens > current.InputTokens {
			signals = append(signals, fmt.Sprintf("第 %d 轮缓存报数不符合输入关系", index+1))
			continue
		}
		validPairs++
		constantDeltas[current.CachedTokens-previous.InputTokens]++
		prefix := float64(current.CachedTokens) / float64(previous.InputTokens) * 100
		share := float64(current.CachedTokens) / float64(current.InputTokens) * 100
		pairRows = append(pairRows, map[string]any{
			"turn": index + 1, "prefix_pct": prefix, "input_share_pct": share,
			"previous_input": previous.InputTokens, "input": current.InputTokens, "cached": current.CachedTokens,
		})
		prefixRates = append(prefixRates, prefix)
		inputShares = append(inputShares, share)
		if prefix > float64(maxPct) {
			signals = append(signals, fmt.Sprintf("第 %d 轮缓存读 %d 超过上一轮输入的 %d%%", index+1, current.CachedTokens, maxPct))
		}
		if prefix < float64(minPct) {
			lowContinuation++
		}
		if current.InputTokens <= previous.InputTokens {
			signals = append(signals, fmt.Sprintf("第 %d 轮输入 token 没有随对话增长", index+1))
		}
	}
	it.Details["valid_pairs"] = validPairs
	if validPairs > 0 {
		it.Details["reported_median_input_share_pct"] = qualityMedianFloat(inputShares)
	}
	for delta, n := range constantDeltas {
		if delta > 0 && n >= 3 {
			signals = append(signals, fmt.Sprintf("%d 轮缓存报数恒等于上一轮输入 + %d；存在固定报数疑点", n, delta))
		}
	}
	if !isMessages {
		chainOdd := 0
		for _, row := range pairRows {
			cachedTokens, _ := row["cached"].(int64)
			if cachedTokens > 0 && cachedTokens%block != 0 {
				chainOdd++
			}
		}
		if chainOdd > 0 && len(chain) >= 2 {
			signals = append(signals, fmt.Sprintf("缓存链里有 %d 轮命中数不是 %d 的整数倍", chainOdd, block))
		}
		if cached64 >= highMin && odd64*100 >= cached64*highOddPct {
			signals = append(signals, fmt.Sprintf("%d / %d 个命中缓存的请求不是 %d 的整数倍（至少 %d%%）", odd, cached, block, highOddPct))
		} else if cached64 >= lowMin && odd64*100 >= cached64*lowOddPct {
			signals = append(signals, fmt.Sprintf("%d / %d 个命中缓存的请求不是 %d 的整数倍（至少 %d%%）", odd, cached, block, lowOddPct))
		}
	}

	if len(signals) > 0 {
		it.Status = Warn
		it.Details["suspect_signals"] = signals
		it.Details["rates_suppressed"] = true
		prefix := "缓存报数有疑点："
		if validPairs > 0 {
			prefix = fmt.Sprintf("上游自报缓存命中率 %.1f%%（报数有疑点，不可轻信）：", qualityMedianFloat(inputShares))
		}
		it.Summary = prefix + strings.Join(signals, "；")
		return it
	}
	if validPairs < plannedPairs || (validPairs == 0 && (isMessages || cached == 0 || odd > 0)) {
		it.Status = Unknown
		it.Summary = fmt.Sprintf("缓存命中率不可核验：计划 %d 组链内对照，只有 %d 组能核对", plannedPairs, validPairs)
		return it
	}

	it.Status = Pass
	it.Details["prefix_rows"] = pairRows
	if validPairs > 0 {
		it.Details["median_prefix_pct"] = qualityMedianFloat(prefixRates)
		it.Details["median_input_share_pct"] = qualityMedianFloat(inputShares)
	}
	parts := []string{}
	if validPairs > 0 {
		parts = append(parts, fmt.Sprintf("缓存命中率 %.1f%%（上轮续接 %.1f%%）", qualityMedianFloat(inputShares), qualityMedianFloat(prefixRates)))
		if lowContinuation > 0 {
			parts = append(parts, fmt.Sprintf("%d 轮续接低于 %d%%", lowContinuation, minPct))
		}
	}
	parts = append(parts, "上游报数正常")
	if !isMessages && cached > 0 {
		parts = append(parts, fmt.Sprintf("%d/%d 为 %d 整数倍", cached-odd, cached, block))
	}
	it.Summary = strings.Join(parts, "；")
	return it
}
