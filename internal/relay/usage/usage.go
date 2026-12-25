// Package usage 从各协议的响应里提取 token 用量，并换算成统一口径。
//
// 统一口径：Input 不含缓存部分；CacheRead、CacheWrite 单独计；Output 含推理 token。
// 流式响应里每个字段取最后出现的值（不累加）：StepFun 每块都带累计值，
// 阿里 messages 的 message_start 里 input_tokens 不准，以 message_delta 为准。
package usage

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
)

type Protocol string

const (
	Chat       Protocol = "chat"
	Messages   Protocol = "messages"
	Responses  Protocol = "responses"
	Compaction Protocol = "compaction"
	SystemOne  Protocol = "systemone"
)

// Usage 是统一口径的用量。
type Usage struct {
	Input      int64
	CacheRead  int64
	CacheWrite int64
	Output     int64
	Reasoning  int64 // 仅供展示，已包含在 Output 里
	// ReasoningReported 表示上游明确给了推理 token 字段（null 不算）；0 和正值都算报告了。
	ReasoningReported bool
}

// Tracker 逐个观察响应体或 SSE 事件，记录各字段最后出现的值。
type Tracker struct {
	proto      Protocol
	fields     map[string]int64
	ResponseID string // responses 协议的响应 id，用于 previous_response_id 粘渠道
	// ServiceTier 是 OpenAI 响应里实际处理用的档位（chat / responses 的 service_tier），取最后出现的值；
	// Fast 请求被上游降回标准时是 "default"，此时按标准价计费
	ServiceTier     string
	HasResult       bool  // 包含工具调用和合法空结果
	HasProgress     bool  // 已收到实际生成内容
	Terminal        bool  // 是否看到了正常结束的标志
	Failed          bool  // 上游在流里报告了失败
	InvalidTerminal bool  // 看似正常结束，实际没有可交付的结果
	estOutput       int64 // 已收到的生成内容粗估的 token 数，上游没给 usage 时兜底
}

// EstimatedOutput 返回按已收到内容粗估的输出 token 数。
func (t *Tracker) EstimatedOutput() int64 { return t.estOutput }

func NewTracker(p Protocol) *Tracker {
	return &Tracker{proto: p, fields: map[string]int64{}}
}

// Success 要求有效结果和协议终态同时成立，错误不可被后续结束标志覆盖。
func (t *Tracker) Success() bool { return t.HasResult && t.Terminal && !t.Failed }

func (t *Tracker) Seen() bool { return len(t.fields) > 0 }

// ReportedInput 返回上游原始总数，供模型检测核对缓存口径。
func (t *Tracker) ReportedInput() (int64, bool) {
	input, ok := t.fields["input"]
	return input, ok
}

func (t *Tracker) InputReported() bool {
	_, reported := t.ReportedInput()
	return reported || t.CacheReadReported() || t.CacheWriteReported()
}

func (t *Tracker) OutputReported() bool {
	_, reported := t.fields["output"]
	return reported
}

func (t *Tracker) CacheReadReported() bool {
	_, reported := t.fields["cache_read"]
	return reported
}

func (t *Tracker) CacheWriteReported() bool {
	_, reported := t.fields["cache_write"]
	return reported
}

func (t *Tracker) set(name string, v *int64) {
	if v != nil && *v >= 0 {
		t.fields[name] = *v
	}
}

// 各协议 usage 对象里我们关心的字段，用指针区分"没给"和"给了 0"。
type rawUsage struct {
	// chat
	PromptTokens     *int64 `json:"prompt_tokens"`
	CompletionTokens *int64 `json:"completion_tokens"`
	PromptDetails    *struct {
		CachedTokens     *int64 `json:"cached_tokens"`
		CacheWriteTokens *int64 `json:"cache_write_tokens"`
	} `json:"prompt_tokens_details"`
	CompletionDetails *struct {
		ReasoningTokens *int64 `json:"reasoning_tokens"`
	} `json:"completion_tokens_details"`

	// messages 和 responses
	InputTokens  *int64 `json:"input_tokens"`
	OutputTokens *int64 `json:"output_tokens"`

	// messages
	CacheReadInputTokens     *int64 `json:"cache_read_input_tokens"`
	CacheCreationInputTokens *int64 `json:"cache_creation_input_tokens"`

	// responses
	InputDetails *struct {
		CachedTokens *int64 `json:"cached_tokens"`
	} `json:"input_tokens_details"`
	OutputDetails *struct {
		ThinkingTokens  *int64 `json:"thinking_tokens"`
		ReasoningTokens *int64 `json:"reasoning_tokens"`
	} `json:"output_tokens_details"`
}

func (t *Tracker) observeUsage(u *rawUsage) {
	if u == nil {
		return
	}
	switch t.proto {
	case Chat:
		t.set("input", u.PromptTokens)
		t.set("output", u.CompletionTokens)
		if u.PromptDetails != nil {
			t.set("cache_read", u.PromptDetails.CachedTokens)
			t.set("cache_write", u.PromptDetails.CacheWriteTokens)
		}
		if u.CompletionDetails != nil {
			t.set("reasoning", u.CompletionDetails.ReasoningTokens)
		}
	case Messages:
		t.set("input", u.InputTokens)
		t.set("output", u.OutputTokens)
		t.set("cache_read", u.CacheReadInputTokens)
		t.set("cache_write", u.CacheCreationInputTokens)
		if u.OutputDetails != nil {
			t.set("reasoning", u.OutputDetails.ThinkingTokens)
		}
	case SystemOne:
		t.set("input", u.InputTokens)
		t.set("output", u.OutputTokens)
	case Responses, Compaction:
		t.set("input", u.InputTokens)
		t.set("output", u.OutputTokens)
		if u.InputDetails != nil {
			t.set("cache_read", u.InputDetails.CachedTokens)
		}
		if u.OutputDetails != nil {
			t.set("reasoning", u.OutputDetails.ReasoningTokens)
		}
	}
}

// observeTier 只记 OpenAI 协议的档位；messages 的 service_tier 是 Anthropic 的另一套含义，不看。
func (t *Tracker) observeTier(tier string) {
	if tier != "" && (t.proto == Chat || t.proto == Responses || t.proto == Compaction) {
		t.ServiceTier = tier
	}
}

type response struct {
	ID          string          `json:"id"`
	Object      string          `json:"object"`
	Status      string          `json:"status"`
	Error       json.RawMessage `json:"error"`
	Usage       *rawUsage       `json:"usage"`
	ServiceTier string          `json:"service_tier"`
	Output      []struct {
		Type      string `json:"type"`
		Status    string `json:"status"`
		Encrypted string `json:"encrypted_content"`
	} `json:"output"`
}

func hasError(raw json.RawMessage) bool {
	return len(raw) != 0 && string(raw) != "null" && string(raw) != `""`
}

func (t *Tracker) observeResponse(r *response) {
	if r.ID != "" {
		t.ResponseID = r.ID
	}
	t.observeUsage(r.Usage)
	t.observeTier(r.ServiceTier)
	if r.Status == "failed" || hasError(r.Error) {
		t.Failed = true
	}
}

func (r *response) validEvent(kind string, compact bool) bool {
	if r == nil || r.Status != "" && kind != "response."+r.Status {
		return false
	}
	if compact || r.Object == "response.compaction" {
		return kind == "response.completed" && r.valid(true)
	}
	// 部分中转在终态只返回 id 和用量。
	return r.valid(false) || r.Status == "" && r.ID != "" && (r.Usage != nil || r.Output != nil)
}

func (r *response) valid(compact bool) bool {
	if r.Status != "" && r.Status != "completed" && r.Status != "incomplete" {
		return false
	}
	if compact || r.Object == "response.compaction" {
		for _, item := range r.Output {
			if item.Type == "compaction" && strings.TrimSpace(item.Encrypted) != "" && (item.Status == "" || item.Status == "completed") {
				return r.Status != "incomplete"
			}
		}
		return false
	}
	return r.Object == "response" || r.Status != "" || len(r.Output) > 0 && r.Output[0].Type != ""
}

type choiceContent struct {
	ToolCalls []json.RawMessage `json:"tool_calls"`
}

type choice struct {
	Delta        *choiceContent `json:"delta"`
	Message      *choiceContent `json:"message"`
	FinishReason string         `json:"finish_reason"`
}

func (t *Tracker) choices(choices []choice) {
	for _, c := range choices {
		if c.Message != nil || c.Delta != nil || c.FinishReason != "" {
			t.HasResult = true
		}
		if c.Message != nil && len(c.Message.ToolCalls) > 0 || c.Delta != nil && len(c.Delta.ToolCalls) > 0 {
			t.HasProgress = true
		}
	}
}

// ObserveBody 处理非流式响应的完整 JSON。
func (t *Tracker) ObserveBody(body []byte) {
	var v struct {
		response
		Type    string   `json:"type"`
		Choices []choice `json:"choices"`
		Content []struct {
			Type string `json:"type"`
		} `json:"content"`
		StopReason string                     `json:"stop_reason"`
		Answers    map[string]json.RawMessage `json:"answers"`
	}
	if json.Unmarshal(body, &v) != nil {
		t.Failed = v.Type == "error" || hasError(v.Error) || v.Status == "failed"
		return
	}
	if t.proto == Responses || t.proto == Compaction {
		t.observeResponse(&v.response)
	} else {
		t.observeUsage(v.Usage)
		t.observeTier(v.ServiceTier)
	}
	if v.Type == "error" || hasError(v.Error) {
		t.Failed = true
	}
	if t.Failed {
		return
	}
	t.estOutput = estimateOutput(body)
	switch t.proto {
	case Chat:
		t.choices(v.Choices)
	case Messages:
		message := v.Type == "message" || v.Type == "" && v.StopReason != "" && v.Content != nil
		t.HasResult = message && (len(v.Content) > 0 && v.Content[0].Type != "" || v.StopReason != "")
		for _, block := range v.Content {
			if block.Type == "tool_use" {
				t.HasProgress = true
			}
		}
	case Responses, Compaction:
		t.HasResult = v.valid(t.proto == Compaction)
		for _, item := range v.Output {
			if item.Type == "function_call" || item.Type == "custom_tool_call" {
				t.HasProgress = true
			}
		}
	case SystemOne:
		t.HasResult = len(v.Answers) > 0
		if t.HasResult {
			answers, _ := json.Marshal(v.Answers)
			t.estOutput = EstimateText(string(answers))
		}
	}
	t.HasProgress = t.HasProgress || t.estOutput > 0
	t.Terminal = t.HasResult
}

// ObserveEvent 处理一个 SSE 事件的 data 内容。
func (t *Tracker) ObserveEvent(data []byte) {
	if t.proto == Chat && !t.Failed && bytes.Equal(bytes.TrimSpace(data), []byte("[DONE]")) {
		t.Terminal = t.HasResult
		t.InvalidTerminal = !t.HasResult
		t.Failed = t.InvalidTerminal
		return
	}
	var v struct {
		Type         string          `json:"type"`
		Error        json.RawMessage `json:"error"`
		Choices      []choice        `json:"choices"`
		Usage        *rawUsage       `json:"usage"`
		ServiceTier  string          `json:"service_tier"`
		Message      json.RawMessage `json:"message"`
		ContentBlock struct {
			Type string `json:"type"`
		} `json:"content_block"`
		Item struct {
			Type string `json:"type"`
		} `json:"item"`
		Response *response `json:"response"`
	}
	err := json.Unmarshal(data, &v)
	// 其余字段格式错误也不能掩盖上游的显式报错。
	t.Failed = t.Failed || v.Type == "error" || hasError(v.Error)
	if err != nil {
		if t.Failed {
			t.Terminal = false
		}
		return
	}
	switch t.proto {
	case Chat:
		t.observeUsage(v.Usage)
		t.observeTier(v.ServiceTier)
		t.choices(v.Choices)
		if len(v.Choices) > 0 {
			t.estOutput += estimateOutput(data)
		}
	case Messages:
		if v.Message != nil {
			var msg struct {
				Usage *rawUsage `json:"usage"`
			}
			if json.Unmarshal(v.Message, &msg) == nil {
				t.observeUsage(msg.Usage)
			}
		}
		t.observeUsage(v.Usage)
		switch v.Type {
		case "content_block_start", "content_block_delta":
			t.estOutput += estimateOutput(data)
			if v.ContentBlock.Type == "tool_use" {
				t.HasProgress = true
			}
		case "message_delta":
			var delta struct {
				Delta struct {
					StopReason string `json:"stop_reason"`
				} `json:"delta"`
			}
			_ = json.Unmarshal(data, &delta)
			// 兼容仅有最终用量、没有 stop_reason 的空回答。
			t.HasResult = t.HasResult || delta.Delta.StopReason != "" || v.Usage != nil && t.OutputReported()
		case "message_stop":
			t.Terminal = t.HasResult
			t.InvalidTerminal = !t.HasResult
			t.Failed = t.Failed || t.InvalidTerminal
		}
	case Responses, Compaction:
		if v.Response != nil {
			t.observeResponse(v.Response)
		}
		switch v.Type {
		case "response.completed", "response.incomplete":
			t.InvalidTerminal = !v.Response.validEvent(v.Type, t.proto == Compaction) || t.Failed
			t.Failed = t.InvalidTerminal
			t.Terminal = !t.Failed
			t.HasResult = t.HasResult || t.Terminal
			if t.Terminal && t.estOutput == 0 {
				t.estOutput = estimateOutput(data)
			}
		case "response.failed":
			t.Failed = true
		case "response.output_item.added":
			if v.Item.Type == "function_call" || v.Item.Type == "custom_tool_call" {
				t.HasProgress = true
			}
		default:
			if strings.HasSuffix(v.Type, ".delta") {
				t.estOutput += estimateOutput(data)
			}
		}
	}
	t.HasProgress = t.HasProgress || t.estOutput > 0
	t.HasResult = t.HasResult || t.HasProgress
	if t.Failed {
		t.Terminal = false
	}
}

// Result 换算成统一口径。
func (t *Tracker) Result() Usage {
	f := t.fields
	u := Usage{Input: f["input"], CacheRead: f["cache_read"], CacheWrite: f["cache_write"], Output: f["output"]}
	u.Reasoning, u.ReasoningReported = f["reasoning"]
	if t.proto == Chat || t.proto == Responses || t.proto == Compaction {
		// 分步扣除，避免两个缓存字段相加溢出。
		remaining := u.Input - u.CacheRead
		if _, reported := t.ReportedInput(); reported && remaining < u.CacheWrite {
			slog.Warn("上游缓存超过总输入", "protocol", t.proto, "input", u.Input, "cache_read", u.CacheRead, "cache_write", u.CacheWrite)
		}
		u.Input = max(max(remaining, 0)-u.CacheWrite, 0)
	}
	return u
}

// IsUsageOnlyChatChunk 判断 chat 流里只带 usage、choices 为空的那一块。
// 网关替客户端加了 include_usage 时，要把这一块去掉再转发。
func IsUsageOnlyChatChunk(data []byte) bool {
	var v struct {
		Choices *[]json.RawMessage `json:"choices"`
		Usage   json.RawMessage    `json:"usage"`
	}
	if json.Unmarshal(data, &v) != nil {
		return false
	}
	return v.Choices != nil && len(*v.Choices) == 0 && len(v.Usage) > 0 && string(v.Usage) != "null"
}
