package probe

import (
	"fmt"
	"unicode/utf8"

	"github.com/tiktoken-go/tokenizer"
)

func (p *plan) buildLongOutputs() {
	for i, topic := range []string{"a lighthouse keeper preparing for a storm", "an expedition mapping a remote valley", "a small library reopening after renovation"} {
		p.add(Request{Item: "long_output", Session: i + 1, Prompt: fmt.Sprintf("Write an original English story of approximately 400 words about %s. Output only the story.", topic), MaxTokens: 4096})
	}
}

// The visible character count is independent of the supplier's usage fields.
// GPT uses public o200k_base as an independently calculated text estimate, not a provider billing oracle. Claude only exposes character counts.
func qualityOutputUsage(calls []Call, messages bool) Item {
	rows := []map[string]any{}
	var codec tokenizer.Codec
	if !messages {
		codec, _ = tokenizer.Get(tokenizer.O200kBase)
	}
	for _, c := range calls {
		if qualityCallIssue(c) != "" {
			continue
		}
		n := utf8.RuneCountInString(c.Text)
		row := map[string]any{"session": c.Session, "body_chars": n, "output_tokens": c.OutputTokens, "reasoning_tokens": c.ReasoningTokens, "reasoning_reported": c.ReasoningReported, "usage_reported": c.UsageReported}
		if codec != nil {
			if n, err := codec.Count(c.Text); err == nil {
				row["public_tokenizer"] = "o200k_base"
				row["public_text_tokens"] = n
				if c.UsageReported && c.ReasoningReported && c.OutputTokens >= c.ReasoningTokens {
					row["reported_minus_public_text"] = c.OutputTokens - c.ReasoningTokens - int64(n)
				}
			}
		}
		if c.UsageReported && c.OutputTokens > 0 {
			if c.ReasoningReported && c.OutputTokens > c.ReasoningTokens {
				row["non_reasoning_reported_tokens"] = c.OutputTokens - c.ReasoningTokens
				row["chars_per_reported_non_reasoning_token"] = float64(n) / float64(c.OutputTokens-c.ReasoningTokens)
			} else if messages && c.SignedThinking == 0 {
				row["chars_per_reported_output_token"] = float64(n) / float64(c.OutputTokens)
			}
		}
		rows = append(rows, row)
	}
	return Item{Key: "output_usage", Status: Unknown, Summary: fmt.Sprintf("%d 个长输出样本；独立正文字符与上游报数；缺同条件计量基线，差额仅观察", len(rows)), Details: map[string]any{"samples": rows}}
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
