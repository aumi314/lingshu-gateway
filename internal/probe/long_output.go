package probe

import (
	"fmt"
	"unicode/utf8"

	"github.com/tiktoken-go/tokenizer"
)

// LongOutputRequests shares the exact prompts with the reference collector.
func LongOutputRequests() []Request {
	var requests []Request
	for i, topic := range []string{"a lighthouse keeper preparing for a storm", "an expedition mapping a remote valley", "a small library reopening after renovation"} {
		requests = append(requests, Request{Item: "long_output", Session: i + 1, Prompt: fmt.Sprintf("Write an original English story of approximately 400 words about %s. Output only the story.", topic), MaxTokens: 4096})
	}
	return requests
}

func (p *plan) buildLongOutputs() {
	for _, req := range LongOutputRequests() {
		p.add(req)
	}
}

// The visible character count is independent of the supplier's usage fields.
// GPT uses public o200k_base as an independently calculated text estimate, not a provider billing oracle. Claude only exposes character counts.
func qualityOutputUsage(calls []Call, messages bool) Item {
	rows := []map[string]any{}
	reported, inconsistent := 0, 0
	var codec tokenizer.Codec
	if !messages {
		codec, _ = tokenizer.Get(tokenizer.O200kBase)
	}
	for _, c := range calls {
		if qualityCallIssue(c) != "" {
			continue
		}
		n := utf8.RuneCountInString(c.Text)
		row := map[string]any{"session": c.Session, "prompt": c.Prompt, "body_chars": n, "output_tokens": c.OutputTokens, "reasoning_tokens": c.ReasoningTokens, "reasoning_reported": c.ReasoningReported, "usage_reported": c.UsageReported, "output_reported": c.OutputReported, "thinking_blocks": c.ThinkingBlocks, "tool_calls": len(c.ToolCalls)}
		if codec != nil {
			if n, err := codec.Count(c.Text); err == nil {
				row["public_tokenizer"] = "o200k_base"
				row["public_text_tokens"] = n
				if c.OutputReported && c.ReasoningReported && c.OutputTokens >= c.ReasoningTokens && len(c.ToolCalls) == 0 {
					row["reported_minus_public_text"] = c.OutputTokens - c.ReasoningTokens - int64(n)
				}
			}
		}
		if c.OutputReported && c.OutputTokens > 0 && len(c.ToolCalls) == 0 {
			if c.ReasoningReported && c.OutputTokens > c.ReasoningTokens {
				row["non_reasoning_reported_tokens"] = c.OutputTokens - c.ReasoningTokens
				row["chars_per_reported_non_reasoning_token"] = float64(n) / float64(c.OutputTokens-c.ReasoningTokens)
			} else if messages && c.ThinkingBlocks == 0 {
				row["chars_per_reported_output_token"] = float64(n) / float64(c.OutputTokens)
			}
		}
		if c.OutputReported {
			reported++
		}
		if c.OutputReported && (c.OutputTokens < 0 || c.OutputTokens == 0 && n > 0 ||
			c.ReasoningReported && (c.ReasoningTokens < 0 || c.ReasoningTokens > c.OutputTokens)) {
			row["inconsistent_reported_usage"] = true
			inconsistent++
		}
		rows = append(rows, row)
	}
	status := Unknown
	fact := fmt.Sprintf("输出报数未核验（%d/%d 道长题上报）", reported, len(calls))
	summary := formatOutputUsageSummary(rows, nil)
	if len(rows) > 0 {
		summary += "（缺同条件基线）"
	}
	switch {
	case inconsistent > 0:
		status = Warn
		summary = fmt.Sprintf("%d 个长输出的报数存在内部矛盾（有正文却报零输出，或推理量超过总输出）", inconsistent)
		fact = fmt.Sprintf("输出报数矛盾 %d 次", inconsistent)
	case reported > 0 && reported == len(calls):
		status = Pass
		fact = fmt.Sprintf("%d 道长题输出报数未见内部矛盾", reported)
	}
	return Item{Key: "output_usage", Status: status, Summary: summary, Details: map[string]any{"samples": rows, "summary_fact": fact}}
}

func publicTextSpeed(c Call, elapsed int) (float64, bool) {
	if elapsed <= 0 || c.VisibleEvents < 2 {
		return 0, false
	}
	codec, err := tokenizer.Get(tokenizer.O200kBase)
	if err != nil {
		return 0, false
	}
	chars := []rune(invisible.ReplaceAllString(c.Text, ""))
	if c.FirstVisibleChars <= 0 || c.FirstVisibleChars >= len(chars) {
		return 0, false
	}
	n, err := codec.Count(string(chars[c.FirstVisibleChars:]))
	if err != nil {
		return 0, false
	}
	return float64(n) * 1000 / float64(elapsed), true
}
