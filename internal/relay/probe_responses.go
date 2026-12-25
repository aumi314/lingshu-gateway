package relay

import (
	"bytes"
	"context"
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

// ProbeResponses 向渠道发一次 GPT 检测请求，走 Responses 协议（真实 Codex 只走这个接口；走 Chat 再挂 Codex 的 UA 一眼就能认出是检测）。
// 和 ProbeChat 一样直接用渠道自己的地址、key 和代理：不走路由、不计费、不写调用日志、不影响渠道健康状态。
// 有伪装配置时请求和真实 Codex 0.160 同形：input 前缀是工具、开发者说明和环境，会话元数据进请求头和 client_metadata，
// 完整伪装通常不传 temperature、max_output_tokens；指令题单独设置输出上限。
func (h *Handler) ProbeResponses(ctx context.Context, ch *store.Channel, upstreamModel, session string, req probe.Request) probe.Call {
	if req.Item == "needle" && req.DisguiseSet && req.FullDisguise {
		return h.probeResponsesOnce(ctx, ch, upstreamModel, session, req)
	}
	return effortFallback(ctx, req, func(r probe.Request) probe.Call { return h.probeResponsesOnce(ctx, ch, upstreamModel, session, r) })
}

func (h *Handler) probeResponsesOnce(ctx context.Context, ch *store.Channel, upstreamModel, session string, req probe.Request) (c probe.Call) {
	c.NotSent = true
	if ch.BaseURLResponses == "" {
		c.Error = "这个渠道没有配置 Responses 协议的地址"
		return c
	}
	d := h.Disguise
	if req.DisguiseSet && !req.FullDisguise {
		d = nil
	}
	now := time.Now()
	body := map[string]any{"model": upstreamModel, "stream": true, "store": false, "include": []string{"reasoning.encrypted_content"}, "prompt_cache_key": session}
	reasoning := map[string]any{}
	if req.Effort != "" {
		reasoning["effort"] = req.Effort
	}
	text := map[string]any{}
	var turnMeta string
	if d.hasCodex() {
		for k, v := range d.Codex.Body {
			body[k] = v
		}
		if v, ok := d.Codex.Body["text"].(map[string]any); ok {
			for k, x := range v {
				text[k] = x
			}
		}
		if d.Codex.ReasoningContext != "" {
			reasoning["context"] = d.Codex.ReasoningContext
		}
		var history []probe.Turn
		for _, t := range req.History { // 前面几轮的用户消息和当时发出去的一样，前缀才对得上
			history = append(history, probe.Turn{User: d.directPrompt(t.User, len(req.Tools) > 0, true), Assistant: t.Assistant})
		}
		body["input"] = d.codexInput(req.System, history, d.directPrompt(req.Prompt, len(req.Tools) > 0, true), now)
		var clientMeta map[string]any
		turnMeta, clientMeta = d.codexSessionMeta(session, upstreamModel, req.Effort, now)
		body["client_metadata"] = clientMeta
	} else {
		var input []any
		if req.System != "" {
			input = append(input, map[string]any{"type": "message", "role": "developer", "content": []map[string]any{{"type": "input_text", "text": req.System}}})
		}
		body["input"] = append(append(input, responsesTurns(req.History)...), map[string]any{"type": "message", "role": "user", "content": []map[string]any{{"type": "input_text", "text": req.Prompt}}})
		if req.MaxTokens > 0 {
			body["max_output_tokens"] = max(req.MaxTokens, 16) // Responses 协议下限 16
		}
	}
	if (req.Item == "instruction" || req.Item == "long_output" || req.Item == "reasoning_off") && req.MaxTokens > 0 {
		body["max_output_tokens"] = req.MaxTokens
	}
	if len(reasoning) > 0 {
		body["reasoning"] = reasoning
	}
	if len(text) > 0 {
		body["text"] = text
	}
	// 检测题的工具（Chat 格式）换成 Responses 的 function 工具
	var tools []any
	for _, t := range req.Tools {
		if f, ok := t["function"].(map[string]any); ok {
			tools = append(tools, map[string]any{"type": "function", "name": f["name"], "description": f["description"], "parameters": f["parameters"]})
		}
	}
	if len(tools) > 0 {
		body["tools"] = tools
	}
	raw, _ := json.Marshal(body)

	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(ch.BaseURLResponses, "/")+upstreamPaths[usage.Responses], bytes.NewReader(raw))
	if err != nil {
		c.Error = redactKeyText(err.Error(), ch.APIKey)
		return c
	}
	hd := httpReq.Header
	hd.Set("Content-Type", "application/json")
	hd.Set("Accept", "text/event-stream")
	if d.hasCodex() {
		for k, v := range d.Codex.Headers {
			hd.Set(k, v)
		}
		hd.Set("X-Codex-Turn-Metadata", turnMeta)
		hd.Set("X-Codex-Window-Id", session+":0")
	} else {
		hd.Set("User-Agent", probeUserAgent)
		hd.Set("Originator", "codex-tui")
	}
	hd.Set("Session-Id", session)
	hd.Set("Thread-Id", session)
	hd.Set("X-Client-Request-Id", session)
	setUpstreamAuth(hd, usage.Responses, ch.APIKey)

	start := time.Now()
	if ctx.Err() != nil {
		c.Error = "检测已取消"
		return c
	}
	c.NotSent = false
	tracker := newProbeUsage(usage.Responses)
	effort, _ := reasoning["effort"].(string)
	if actual, ok := body["reasoning"].(map[string]any); ok {
		effort, _ = actual["effort"].(string)
	}
	defer tracker.finish(&c, req, effort, start)
	resp, err := h.clientFor(ch.ProxyURL).Do(httpReq)
	if err != nil {
		c.Error = "连接失败: " + redactKeyText(err.Error(), ch.APIKey)
		c.AttemptError = probeReadError(ctx, err, "connection_error")
		return c
	}
	defer resp.Body.Close()
	c.HTTPStatus = resp.StatusCode
	c.RetryAfter = probeRetryAfter(resp.Header)
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		captureProbeError(resp, b, tracker)
		c.Error = fmt.Sprintf("HTTP %d %s", resp.StatusCode, truncate(string(redactKey(b, ch.APIKey)), 300))
		return c
	}

	quality := req.DisguiseSet && req.FullDisguise
	var stream *probeResponsesStream
	if quality {
		stream = newProbeResponsesStream()
	}
	var out strings.Builder
	type item struct {
		Type      string `json:"type"`
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
		Input     string `json:"input"` // custom_tool_call（Codex 的 exec 等自定义工具）的参数
		Content   []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	argDeltas := map[int]string{}
	var final []item // response.completed 里的完整输出：工具调用以它为准，正文没收到增量时也从这里取
	parse := func(data []byte) {
		var ev struct {
			Type        string `json:"type"`
			Delta       string `json:"delta"`
			OutputIndex int    `json:"output_index"`
			Response    struct {
				ID          string `json:"id"`
				Model       string `json:"model"`
				Status      string `json:"status"`
				ServiceTier string `json:"service_tier"`
				Output      []item `json:"output"`
				Error       *struct {
					Message string `json:"message"`
				} `json:"error"`
			} `json:"response"`
			Message string `json:"message"`
		}
		if json.Unmarshal(data, &ev) != nil {
			return
		}
		if stream != nil {
			stream.observe(ev.Type, data)
		}
		if ev.Type != "" {
			if n := len(c.EventTypes); n == 0 || c.EventTypes[n-1] != ev.Type {
				c.EventTypes = append(c.EventTypes, ev.Type)
			}
		}
		if ev.Response.ID != "" {
			c.ID = ev.Response.ID
		}
		if ev.Response.Model != "" {
			c.Model = ev.Response.Model
		}
		if ev.Response.ServiceTier != "" {
			c.ServiceTier = ev.Response.ServiceTier
		}
		switch ev.Type {
		case "response.output_text.delta":
			if ev.Delta != "" && c.FirstTokenMS == 0 {
				c.FirstTokenMS = max(int(time.Since(start).Milliseconds()), 1)
			}
			c.RecordVisible(ev.Delta, time.Since(start))
			out.WriteString(ev.Delta)
		case "response.function_call_arguments.delta":
			argDeltas[ev.OutputIndex] += ev.Delta
			if c.FirstTokenMS == 0 {
				c.FirstTokenMS = max(int(time.Since(start).Milliseconds()), 1)
			}
		case "response.completed", "response.incomplete":
			c.Done = ev.Type == "response.completed"
			c.FinishReason = ev.Response.Status
			if quality && !c.Done {
				c.FinishReason = "incomplete"
			}
			final = ev.Response.Output
		case "response.failed":
			c.AttemptError = "upstream_error"
			msg := "上游报告失败"
			if ev.Response.Error != nil {
				msg += ": " + ev.Response.Error.Message
			}
			c.Error = truncate(redactKeyText(msg, ch.APIKey), 300)
		case "error":
			c.AttemptError = "upstream_error"
			c.Error = truncate(redactKeyText("上游在流中报错: "+ev.Message, ch.APIKey), 300)
		}
	}
	if strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		reader := usage.NewSSEReader(resp.Body)
		for {
			ev, err := reader.Next()
			if err != nil {
				if c.AttemptError == "" && !c.Done && (ctx.Err() != nil || !errors.Is(err, io.EOF)) {
					c.AttemptError = probeReadError(ctx, err, "stream_interrupted")
				}
				if quality && c.Error == "" && !c.Done && !errors.Is(err, io.EOF) {
					c.Error = "读取流失败: " + redactKeyText(err.Error(), ch.APIKey)
				}
				break
			}
			if c.FirstEventMS == 0 {
				c.FirstEventMS = max(int(time.Since(start).Milliseconds()), 1)
			}
			c.Events++
			tracker.ObserveEvent(ev.Data)
			parse(ev.Data)
		}
	} else { // 要了流式却回了整段 JSON：按 response 对象解析，Done 记为 false，请求质量里会提示
		b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		c.BodyComplete = err == nil && json.Valid(b)
		if err != nil {
			c.AttemptError = probeReadError(ctx, err, "read_error")
		}
		if quality && err != nil {
			c.Error = "读取响应失败: " + redactKeyText(err.Error(), ch.APIKey)
		}
		tracker.ObserveBody(b)
		var r struct {
			ID     string `json:"id"`
			Model  string `json:"model"`
			Status string `json:"status"`
			Output []item `json:"output"`
		}
		if json.Unmarshal(b, &r) == nil {
			c.ID, c.Model, c.FinishReason, final = r.ID, r.Model, r.Status, r.Output
		}
	}
	c.Text = out.String()
	var finalText strings.Builder
	for _, it := range final {
		if it.Type == "message" {
			for _, part := range it.Content {
				if part.Type == "output_text" {
					finalText.WriteString(part.Text)
				}
			}
		}
	}
	if quality && c.Done && c.Text != "" {
		switch {
		case finalText.Len() == 0:
			c.ProtocolIssues = append(c.ProtocolIssues, "流式响应缺最终正文")
		case c.Text != finalText.String():
			c.ProtocolIssues = append(c.ProtocolIssues, "流式正文与最终正文不一致")
		default:
			c.FinalTextMatched = true
		}
	}
	for i, it := range final {
		switch it.Type {
		case "function_call":
			if delta, ok := argDeltas[i]; ok && c.Done && delta != it.Arguments {
				if quality {
					c.ProtocolIssues = append(c.ProtocolIssues, "工具参数流式分片与最终参数不一致")
				}
			}
			c.ToolCalls = append(c.ToolCalls, probe.ToolCall{Name: it.Name, Arguments: it.Arguments})
		case "custom_tool_call":
			c.ToolCalls = append(c.ToolCalls, probe.ToolCall{Name: it.Name, Arguments: it.Input})
		case "message":
			for _, part := range it.Content {
				if part.Type == "refusal" {
					c.AttemptError = "refused"
					c.Error = "上游拒绝作答"
				}
			}
			if c.Text == "" {
				for _, part := range it.Content {
					c.Text += part.Text
				}
			}
		}
	}
	if stream != nil {
		c.ProtocolIssues = append(c.ProtocolIssues, stream.finish()...)
	}
	if tracker.Seen() {
		u := tracker.Result()
		c.UsageReported = true
		reportedInput, inputReported := tracker.ReportedInput()
		c.InputReported, c.CacheReported = inputReported, tracker.CacheReadReported()
		c.InputTokens = u.Input + u.CacheRead
		if quality && inputReported {
			c.InputTokens = reportedInput
		}
		c.CachedTokens = u.CacheRead
		c.OutputTokens = u.Output
		c.ReasoningTokens = u.Reasoning
		c.ReasoningReported = u.ReasoningReported
	}
	if ctx.Err() != nil && c.Error == "" && !c.Done {
		c.Error = "超时或被取消"
	}
	if c.Error == "" && !tracker.Success() && !c.Done && c.FinishReason == "" { // 同 ProbeChat：上游中途断开记成失败
		c.Error = "流没有正常结束（没有 response.completed）"
	}
	return c
}
