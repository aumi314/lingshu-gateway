package relay

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/aumi314/lingshu/internal/probe"
	"github.com/aumi314/lingshu/internal/store"
)

type probeAttemptTransport func(*http.Request) (*http.Response, error)

func (transport probeAttemptTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return transport(req)
}

func TestProbeAttemptEffortFallback(t *testing.T) {
	for _, stop := range []bool{false, true} {
		label := "retry"
		if stop {
			label = "stop before fallback"
		}
		t.Run(label, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var wire []string
			h := &Handler{Client: &http.Client{Transport: probeAttemptTransport(func(req *http.Request) (*http.Response, error) {
				var body struct {
					Effort string `json:"reasoning_effort"`
				}
				if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
					t.Fatal(err)
				}
				wire = append(wire, body.Effort)
				response := fakeProbeClient{contentType: "text/event-stream", body: "data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\ndata: [DONE]\n\n"}
				if body.Effort == "none" {
					response = fakeProbeClient{status: 400, contentType: "application/json", body: `{"error":{"message":"Unsupported value: 'none'"},"usage":{"prompt_tokens":11,"completion_tokens":0}}`}
				}
				return (fakeProbeRoundTripper{response: response}).RoundTrip(req)
			})}}
			var attempts []probe.Call
			var reasons []string
			call := h.ProbeChat(ctx, &store.Channel{BaseURLChat: "http://up.invalid"}, "model", "session", probe.Request{
				Effort: "none", OnAttempt: func(call probe.Call, reason string) {
					attempts = append(attempts, call)
					reasons = append(reasons, reason)
					if stop {
						cancel()
					}
				},
			})
			want := []string{"none"}
			if !stop {
				want = append(want, "low")
			}
			if !reflect.DeepEqual(wire, want) || len(attempts) != len(want) {
				t.Fatalf("发送和记录应一一对应: wire=%v attempts=%+v", wire, attempts)
			}
			if first := attempts[0]; first.HTTPStatus != 400 || first.EffortSent != "none" || first.WireUsage.Input != 11 || first.WireUsage.Fields["completion_tokens"] == nil || *first.WireUsage.Fields["completion_tokens"] != 0 || first.TotalMS == 0 {
				t.Fatalf("应保留失败尝试的设置、显式零用量和耗时: %+v", first)
			}
			if !stop && (reasons[1] != "effort_none_rejected_400" || attempts[1].EffortSent != "low" || !attempts[1].Done || !call.Done) {
				t.Fatalf("应保留 low 回退和最终答卷: %+v %v", attempts, reasons)
			}
		})
	}
}

func TestProbeAttemptMessagesCacheWrite(t *testing.T) {
	body := "data: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":10,\"cache_read_input_tokens\":8,\"cache_creation_input_tokens\":20,\"cache_creation\":{\"ephemeral_5m_input_tokens\":20},\"output_tokens\":1}}}\n\n" +
		"data: {\"type\":\"message_delta\",\"usage\":{\"output_tokens\":6,\"output_tokens_details\":{\"thinking_tokens\":null}}}\n\n" +
		"data: {\"type\":\"message_stop\"}\n\n"
	h := fakeProbeHandler(fakeProbeClient{contentType: "text/event-stream", body: body})
	call := h.ProbeMessages(t.Context(), &store.Channel{BaseURLMessages: "http://up.invalid"}, "model", "session", probe.Request{})
	counts := call.WireUsage
	if !call.Done || counts.Input != 10 || counts.CacheRead != 8 || counts.CacheWrite != 20 || counts.Output != 6 || call.InputTokens != 38 {
		t.Fatalf("缓存写应独立保留，旧答卷仍显示总输入: %+v", call)
	}
	if tokens := counts.Fields["cache_creation.ephemeral_5m_input_tokens"]; tokens == nil || *tokens != 20 {
		t.Fatalf("缺少原始缓存写字段: %+v", counts.Fields)
	}
	if tokens, present := counts.Fields["output_tokens_details.thinking_tokens"]; !present || tokens != nil {
		t.Fatalf("显式 null 应和缺字段区分: %+v", counts.Fields)
	}
}

func TestProbeUntrustedIndices(t *testing.T) {
	ch := &store.Channel{BaseURLChat: "http://up.invalid", BaseURLMessages: "http://up.invalid"}
	for _, index := range []string{"-1", "100000000"} {
		chat := `data: {"choices":[{"delta":{"tool_calls":[{"index":` + index + `,"function":{"name":"bad"}},{"index":0,"function":{"name":"good"}}]}}]}

data: [DONE]

`
		messages := `data: {"type":"content_block_start","index":` + index + `,"content_block":{"type":"tool_use","name":"bad"}}

data: {"type":"content_block_delta","index":` + index + `,"delta":{"type":"input_json_delta","partial_json":"bad"}}

data: {"type":"content_block_start","index":0,"content_block":{"type":"tool_use","name":"good"}}

data: {"type":"message_stop"}

`
		h := fakeProbeHandler(fakeProbeClient{contentType: "text/event-stream", body: chat})
		c := h.ProbeChat(t.Context(), ch, "m", "s", probe.Request{})
		h = fakeProbeHandler(fakeProbeClient{contentType: "text/event-stream", body: messages})
		m := h.ProbeMessages(t.Context(), ch, "m", "s", probe.Request{})
		for _, result := range []probe.Call{c, m} {
			if len(result.ToolCalls) != 1 || result.ToolCalls[0].Name != "good" || result.ToolCalls[0].Arguments != "" {
				t.Errorf("索引 %s 影响了有效工具: %v", index, result.ToolCalls)
			}
		}
	}
}

func TestProbeAndBalanceErrorRedaction(t *testing.T) {
	ch := &store.Channel{BaseURLChat: "http://up.invalid", BaseURLMessages: "http://up.invalid", BaseURLResponses: "http://up.invalid", APIKey: "k123"}
	for _, tc := range []struct{ protocol, event string }{
		{"chat", `{"error":{"message":"bad k123"}}`},
		{"messages", `{"type":"error","error":{"message":"bad k123"}}`},
		{"responses", `{"type":"error","message":"bad k123"}`},
		{"responses", `{"type":"response.failed","response":{"error":{"message":"bad k123"}}}`},
	} {
		h := fakeProbeHandler(fakeProbeClient{contentType: "text/event-stream", body: "data: " + tc.event + "\n\n"})
		send := h.ProbeChat
		switch tc.protocol {
		case "messages":
			send = h.ProbeMessages
		case "responses":
			send = h.ProbeResponses
		}
		var recorded string
		result := send(t.Context(), ch, "m", "s", probe.Request{Item: "reasoning", DisguiseSet: true, FullDisguise: true, OnAttempt: func(c probe.Call, _ string) { recorded = c.Error }})
		if !strings.Contains(result.Error, "bad ***") || recorded != result.Error {
			t.Errorf("%s 检测报错未脱敏", tc.protocol)
		}
	}
	for _, template := range BalanceTemplates {
		h := fakeProbeHandler(fakeProbeClient{contentType: "application/json", body: `{"error":"k123","code":true,"data":{"total_available":"k123","total_credits":"k123","available_balance":"k123"},"hard_limit_usd":"k123"}`})
		_, err := h.FetchBalance(t.Context(), template, ch.BaseURLChat, ch.APIKey, "")
		if err == nil || strings.Contains(err.Error(), ch.APIKey) {
			t.Errorf("%s 余额报错未脱敏", template)
		}
	}
}
