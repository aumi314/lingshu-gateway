package relay

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/aumi314/lingshu/internal/probe"
	"github.com/aumi314/lingshu/internal/relay/usage"
	"github.com/aumi314/lingshu/internal/store"
)

// 单次检测的工具和内容块索引来自上游，限制稀疏索引能分配的空间。
const maxProbeBlocks = 1024

// probeUserAgent 是检测请求伪装成的客户端（Codex 命令行工具），避免中转认出检测流量、专门转给真模型。
const probeUserAgent = "codex-tui/0.163.0 (Ubuntu 24.4.0; x86_64) WindowsTerminal (codex-tui; 0.163.0)"

// NewProbeSession 生成一个检测会话编号（UUID 格式）；同一会话的请求像同一段 Codex 对话。
func NewProbeSession() string {
	b := make([]byte, 16)
	rand.Read(b)
	b[6] = b[6]&0x0f | 0x70
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// ProbeChat 向渠道发一次检测请求（Chat 协议、流式），直接用渠道自己的地址、key 和代理：不走路由、不计费、不写调用日志、不影响渠道健康状态。
// 上游不支持请求里的推理强度（比如不支持 none）时，去掉推理强度重试一次。
func (h *Handler) ProbeChat(ctx context.Context, ch *store.Channel, upstreamModel, session string, req probe.Request) probe.Call {
	return effortFallback(ctx, req, func(r probe.Request) probe.Call { return h.probeChatOnce(ctx, ch, upstreamModel, session, r) })
}

// effortFallback 处理上游不认推理强度的情况，Chat 和 Responses 两种检测请求共用。
// 官方 API 环境的 gpt-6.1-sol / gpt-6-astra 有时不支持 none（2026-11-08）：有的返回 400（“Unsupported value: 'none'…”，报错里没有
// reasoning 字样），有的中转什么都不回、流没有结束标记。两种都先换成最低的 low（最接近 none）重试；别的推理强度报错（或 low 也不行）去掉推理强度再试。
func effortFallback(ctx context.Context, req probe.Request, once func(probe.Request) probe.Call) probe.Call {
	c := once(req)
	if req.Effort == "" || ctx.Err() != nil || (req.Item == "needle" && req.DisguiseSet && req.FullDisguise) {
		return c
	}
	if by := noneRejected(c); req.Effort == "none" && by != "" {
		if req.BeforeRetry != nil && !req.BeforeRetry() {
			return probe.Call{NotSent: true, Error: "检测已取消"}
		}
		req.Effort = "low"
		req.RetryReason = "effort_none_rejected_" + by
		c = once(req)
		c.EffortSent, c.NoneRejectedBy = "low", by
		if c.HTTPStatus != http.StatusBadRequest {
			return c
		}
	}
	if msg := strings.ToLower(c.Error); ctx.Err() == nil && c.HTTPStatus == http.StatusBadRequest && (strings.Contains(msg, "reasoning") || strings.Contains(msg, "'"+req.Effort+"'")) {
		if req.BeforeRetry != nil && !req.BeforeRetry() {
			return probe.Call{NotSent: true, Error: "检测已取消"}
		}
		req.Effort = ""
		req.RetryReason = "effort_rejected"
		c = once(req)
		c.EffortSent = "default"
	}
	return c
}

// noneRejected 判断推理强度 none 是不是被上游拒了：400 且报错提到 none 返回 "400"；流开了却一个字没回就断了返回 "empty"
// （空流也可能是随机断流，由调用方按比例判断是不是真的不支持）；都不是返回空。
func noneRejected(c probe.Call) string {
	switch {
	case c.HTTPStatus == http.StatusBadRequest && strings.Contains(strings.ToLower(c.Error), "'none'"):
		return "400"
	case c.HTTPStatus == http.StatusOK && c.Error != "" && !c.Done && c.Text == "" && len(c.ToolCalls) == 0:
		return "empty"
	}
	return ""
}

func (h *Handler) probeChatOnce(ctx context.Context, ch *store.Channel, upstreamModel, session string, req probe.Request) (c probe.Call) {
	c.NotSent = true
	if ch.BaseURLChat == "" {
		c.Error = "这个渠道没有配置 Chat 协议的地址"
		return c
	}
	var msgs []map[string]string
	if req.System != "" {
		msgs = append(msgs, map[string]string{"role": "system", "content": req.System})
	}
	for _, t := range req.History {
		msgs = append(msgs, map[string]string{"role": "user", "content": t.User}, map[string]string{"role": "assistant", "content": t.Assistant})
	}
	msgs = append(msgs, map[string]string{"role": "user", "content": req.Prompt})
	body := map[string]any{"model": upstreamModel, "messages": msgs, "stream": true, "stream_options": map[string]any{"include_usage": true}}
	if req.Effort != "" {
		body["reasoning_effort"] = req.Effort
	}
	if req.MaxTokens > 0 {
		body["max_completion_tokens"] = req.MaxTokens
	}
	if len(req.Tools) > 0 {
		body["tools"] = req.Tools
	}
	raw, _ := json.Marshal(body)

	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(ch.BaseURLChat, "/")+upstreamPaths[usage.Chat], bytes.NewReader(raw))
	if err != nil {
		c.Error = redactKeyText(err.Error(), ch.APIKey)
		return c
	}
	hd := httpReq.Header
	hd.Set("Content-Type", "application/json")
	hd.Set("Accept", "text/event-stream")
	hd.Set("User-Agent", probeUserAgent)
	hd.Set("Originator", "codex-tui")
	hd.Set("Session-Id", session)
	hd.Set("Thread-Id", session)
	hd.Set("X-Client-Request-Id", session)
	setUpstreamAuth(hd, usage.Chat, ch.APIKey)

	start := time.Now()
	if ctx.Err() != nil {
		c.Error = "检测已取消"
		return c
	}
	c.NotSent = false
	tracker := newProbeUsage(usage.Chat)
	defer tracker.finish(&c, req, req.Effort, start)
	resp, err := h.clientFor(ch.ProxyURL).Do(httpReq)
	if err != nil {
		c.Error = "连接失败: " + redactKeyText(err.Error(), ch.APIKey)
		c.AttemptError = probeReadError(ctx, err, "connection_error")
		return c
	}
	defer resp.Body.Close()
	c.HTTPStatus = resp.StatusCode
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		captureProbeError(resp, b, tracker)
		c.Error = fmt.Sprintf("HTTP %d %s", resp.StatusCode, truncate(string(redactKey(b, ch.APIKey)), 300))
		return c
	}

	qualityReasoning := req.Item == "reasoning" && req.DisguiseSet && req.FullDisguise
	var text strings.Builder
	type partial struct{ name, args strings.Builder }
	var tools []*partial
	parse := func(data []byte) {
		var ev struct {
			ID          string `json:"id"`
			Model       string `json:"model"`
			ServiceTier string `json:"service_tier"`
			Error       *struct {
				Message string `json:"message"`
			} `json:"error"`
			Choices []struct {
				Delta        probeMessage `json:"delta"`   // 流式
				Message      probeMessage `json:"message"` // 整段 JSON
				FinishReason string       `json:"finish_reason"`
			} `json:"choices"`
		}
		if json.Unmarshal(data, &ev) != nil {
			return
		}
		if ev.Error != nil {
			c.AttemptError = "upstream_error"
			if qualityReasoning {
				c.Error = truncate(redactKeyText("上游报错: "+ev.Error.Message, ch.APIKey), 300)
			}
		}
		if ev.ID != "" {
			c.ID = ev.ID
		}
		if ev.Model != "" {
			c.Model = ev.Model
		}
		if ev.ServiceTier != "" {
			c.ServiceTier = ev.ServiceTier
		}
		for _, choice := range ev.Choices {
			for _, m := range []probeMessage{choice.Delta, choice.Message} {
				if (m.Content != "" || len(m.ToolCalls) > 0) && c.FirstTokenMS == 0 {
					c.FirstTokenMS = max(int(time.Since(start).Milliseconds()), 1)
				}
				c.RecordVisible(m.Content, time.Since(start))
				text.WriteString(m.Content)
				for _, tc := range m.ToolCalls { // 流式里工具调用按 index 分片发，名字和参数要拼起来
					if tc.Index < 0 || tc.Index >= maxProbeBlocks {
						c.Error = "上游返回的工具调用索引超出范围"
						continue
					}
					for len(tools) <= tc.Index {
						tools = append(tools, &partial{})
					}
					tools[tc.Index].name.WriteString(tc.Function.Name)
					tools[tc.Index].args.WriteString(tc.Function.Arguments)
				}
			}
			if choice.FinishReason != "" {
				c.FinishReason = choice.FinishReason
			}
		}
	}
	if strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		reader := usage.NewSSEReader(resp.Body)
		for {
			ev, err := reader.Next()
			if err != nil {
				if !c.Done && c.AttemptError == "" {
					c.AttemptError = probeReadError(ctx, err, "stream_interrupted")
				}
				if qualityReasoning && c.Error == "" && !errors.Is(err, io.EOF) {
					c.Error = "读取流失败: " + redactKeyText(err.Error(), ch.APIKey)
				}
				break
			}
			if c.FirstEventMS == 0 {
				c.FirstEventMS = max(int(time.Since(start).Milliseconds()), 1)
			}
			c.Events++
			tracker.ObserveEvent(ev.Data)
			if string(ev.Data) == "[DONE]" {
				c.Done = true
				continue
			}
			parse(ev.Data)
		}
		if qualityReasoning && !c.Done && c.Error == "" {
			c.Error = "流在正常结束前断开（没有 [DONE]）"
		}
	} else { // 要了流式却回了整段 JSON：照样解析，Done 记为 false，请求质量里会提示
		b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		c.BodyComplete = err == nil && json.Valid(b)
		if err != nil {
			c.AttemptError = probeReadError(ctx, err, "read_error")
		}
		if qualityReasoning && err != nil {
			c.Error = "读取响应失败: " + redactKeyText(err.Error(), ch.APIKey)
		}
		tracker.ObserveBody(b)
		parse(b)
	}
	c.Text = text.String()
	for _, t := range tools {
		c.ToolCalls = append(c.ToolCalls, probe.ToolCall{Name: t.name.String(), Arguments: t.args.String()})
	}
	if tracker.Seen() {
		u := tracker.Result()
		c.UsageReported = true
		c.InputTokens = u.Input + u.CacheRead + u.CacheWrite
		c.CachedTokens = u.CacheRead
		c.OutputTokens = u.Output
		c.ReasoningTokens = u.Reasoning
		c.ReasoningReported = u.ReasoningReported
	}
	if ctx.Err() != nil && c.Error == "" && !c.Done {
		c.Error = "超时或被取消"
	}
	// 流既没有 [DONE] 也没有结束原因：上游中途断开（2026-11-07 kinght 有 38 / 535 个流一个字没回、约 2 分钟后断开）。
	// 记成失败，空回答不能算进单词指纹
	if c.Error == "" && !tracker.Success() && !c.Done && c.FinishReason == "" {
		c.Error = "流没有正常结束（没有结束标记）"
	}
	return c
}

// probeMessage 是 Chat 响应里的一条消息或一个增量。
type probeMessage struct {
	Content   string `json:"content"`
	ToolCalls []struct {
		Index    int `json:"index"`
		Function struct {
			Name      string `json:"name"`
			Arguments string `json:"arguments"`
		} `json:"function"`
	} `json:"tool_calls"`
}
