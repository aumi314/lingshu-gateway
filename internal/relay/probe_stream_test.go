package relay

import (
	"context"
	"strings"
	"testing"

	"github.com/aumi314/lingshu/internal/probe"
	"github.com/aumi314/lingshu/internal/store"
)

func probeStreamCall(t *testing.T, protocol string, sse string, quality bool) probe.Call {
	t.Helper()
	req := probe.Request{Prompt: "hi"}
	if quality {
		req.DisguiseSet, req.FullDisguise = true, true
	}
	h := fakeProbeHandler(fakeProbeClient{contentType: "text/event-stream", body: sse})
	ch := &store.Channel{BaseURLMessages: "http://up.invalid", BaseURLResponses: "http://up.invalid", APIKey: "k"}
	if protocol == "messages" {
		return h.ProbeMessages(context.Background(), ch, "m", "s", req)
	}
	return h.ProbeResponses(context.Background(), ch, "m", "s", req)
}

func sseEvent(eventType, data string) string {
	return "event: " + eventType + "\ndata: " + data + "\n\n"
}

func TestProbeMessagesQualityProtocolStream(t *testing.T) {
	good := probeMessagesSSE
	if call := probeStreamCall(t, "messages", good, true); len(call.ProtocolIssues) != 0 {
		t.Fatalf("正常 Messages 流不应有协议问题: %v", call.ProtocolIssues)
	}
	if call := probeStreamCall(t, "messages", good, false); len(call.ProtocolIssues) != 0 {
		t.Fatalf("非质量检测不应写协议问题: %v", call.ProtocolIssues)
	}
	withThinking := sseEvent("content_block_start", `{"type":"content_block_start","index":9,"content_block":{"type":"thinking","thinking":""}}`) +
		sseEvent("content_block_delta", `{"type":"content_block_delta","index":9,"delta":{"type":"thinking_delta","thinking":""}}`) +
		sseEvent("content_block_delta", `{"type":"content_block_delta","index":9,"delta":{"type":"signature_delta","signature":"sig"}}`) +
		sseEvent("content_block_stop", `{"type":"content_block_stop","index":9}`)
	withProgress := sseEvent("message_delta", `{"type":"message_delta","delta":{"stop_reason":null},"usage":{"output_tokens":2}}`)
	thinking := strings.Replace(good, "event: content_block_start", withThinking+"event: content_block_start", 1)
	thinking = strings.Replace(thinking, "event: message_delta", withProgress+"event: message_delta", 1)
	if call := probeStreamCall(t, "messages", thinking, true); len(call.ProtocolIssues) != 0 {
		t.Fatalf("正常思考块及中间进度事件不应报异常: %v", call.ProtocolIssues)
	}

	broken := strings.Replace(good, `"id":"msg_011CgXIcPjXkQ1kNXWHg5Oqj",`, "", 1)
	broken = strings.Replace(broken, `"name":"get_weather"`, `"name":""`, 1)
	broken = strings.Replace(broken, `"type":"input_json_delta","partial_json":"{\"city\":"`, `"type":"input_json_delta"`, 1)
	broken = strings.Replace(broken, sseEvent("message_stop", `{"type":"message_stop"}`), "", 1)
	call := probeStreamCall(t, "messages", broken, true)
	joined := strings.Join(call.ProtocolIssues, "; ")
	for _, want := range []string{"message.id", "tool_use", "partial_json", "message_stop"} {
		if !strings.Contains(joined, want) {
			t.Errorf("协议问题 %q 缺少 %q", joined, want)
		}
	}

	outOfOrder := sseEvent("message_start", `{"type":"message_start","message":{"id":"msg_1","usage":{}}}`) +
		sseEvent("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"x"}}`) +
		sseEvent("content_block_stop", `{"type":"content_block_stop","index":0}`) +
		sseEvent("message_delta", `{"type":"message_delta","delta":{}}`) +
		sseEvent("message_stop", `{"type":"message_stop"}`)
	call = probeStreamCall(t, "messages", outOfOrder, true)
	joined = strings.Join(call.ProtocolIssues, "; ")
	for _, want := range []string{"之前", "content_block_stop", "stop_reason"} {
		if !strings.Contains(joined, want) {
			t.Errorf("块顺序问题 %q 缺少 %q", joined, want)
		}
	}
}

func TestProbeResponsesQualityProtocolStream(t *testing.T) {
	addMessage := sseEvent("response.output_item.added", `{"type":"response.output_item.added","output_index":1,"item":{"type":"message"}}`)
	endMessage := sseEvent("response.output_item.done", `{"type":"response.output_item.done","output_index":1,"item":{"type":"message"}}`)
	addTool := sseEvent("response.output_item.added", `{"type":"response.output_item.added","output_index":2,"item":{"type":"function_call"}}`)
	endTool := sseEvent("response.output_item.done", `{"type":"response.output_item.done","output_index":2,"item":{"type":"function_call"}}`)
	good := strings.ReplaceAll(probeResponsesSSE, `"type":"response.output_text.delta","delta"`, `"type":"response.output_text.delta","output_index":1,"delta"`)
	good = strings.Replace(good, `"type":"response.function_call_arguments.delta","delta"`, `"type":"response.function_call_arguments.delta","output_index":2,"delta"`, 1)
	good = strings.Replace(good, `"delta":"{\"city\":"`, `"delta":"{\"city\":\"Hobart\"}"`, 1)
	good = strings.Replace(good, "event: response.output_text.delta", addMessage+"event: response.output_text.delta", 1)
	good = strings.Replace(good, "event: response.function_call_arguments.delta", endMessage+addTool+"event: response.function_call_arguments.delta", 1)
	good = strings.Replace(good, "event: response.completed", endTool+"event: response.completed", 1)
	if call := probeStreamCall(t, "responses", good, true); len(call.ProtocolIssues) != 0 {
		t.Fatalf("正常 Responses 流不应有协议问题: %v", call.ProtocolIssues)
	}
	if call := probeStreamCall(t, "responses", good, false); len(call.ProtocolIssues) != 0 {
		t.Fatalf("非质量检测不应写协议问题: %v", call.ProtocolIssues)
	}

	ping := sseEvent("ping", `{}`)
	unknown := sseEvent("response.vendor_extension", `{"whatever":true}`)
	if call := probeStreamCall(t, "responses", ping+unknown+good, true); len(call.ProtocolIssues) != 0 {
		t.Fatalf("未知事件和 ping 应容忍: %v", call.ProtocolIssues)
	}
	outOfOrder := strings.Replace(good, addMessage, "", 1)
	if call := probeStreamCall(t, "responses", outOfOrder, true); !strings.Contains(strings.Join(call.ProtocolIssues, "; "), "顺序异常") {
		t.Fatalf("正文增量先于输出项开始应报异常: %v", call.ProtocolIssues)
	}

	broken := strings.Replace(good, `"id":"resp_0abc",`, "", 1)
	broken = strings.Replace(broken, `"delta":"Hello"`, `"delta":null`, 1)
	broken = strings.Replace(broken, `"arguments":"{\"city\":\"Hobart\"}"`, `"arguments":"{\"city\":\"other\"}"`, 1)
	broken = strings.Replace(broken, `"status":"completed",`, "", 1)
	call := probeStreamCall(t, "responses", broken, true)
	joined := strings.Join(call.ProtocolIssues, "; ")
	for _, want := range []string{"response.id", "output_text.delta", "流式正文与最终正文不一致", "工具参数流式分片与最终参数不一致", "response.status"} {
		if !strings.Contains(joined, want) {
			t.Errorf("协议问题 %q 缺少 %q", joined, want)
		}
	}
}

func TestProbeResponsesQualityContentSides(t *testing.T) {
	created := sseEvent("response.created", `{"type":"response.created","response":{"id":"r","status":"in_progress"}}`)
	complete := func(text string) string {
		return sseEvent("response.completed", `{"type":"response.completed","response":{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"`+text+`"}]}]}}`)
	}
	for _, c := range []struct {
		name, wire, final string
		issue             string
	}{
		{"match", "hi", "hi", ""},
		{"mismatch", "hi", "bye", "流式正文与最终正文不一致"},
		{"final-missing", "hi", "", "流式响应缺最终正文"},
	} {
		t.Run(c.name, func(t *testing.T) {
			body := created + sseEvent("response.output_text.delta", `{"type":"response.output_text.delta","delta":"`+c.wire+`"}`) + complete(c.final)
			call := probeStreamCall(t, "responses", body, true)
			got := strings.Join(call.ProtocolIssues, "; ")
			if call.FinalTextMatched != (c.issue == "") || (c.issue != "" && !strings.Contains(got, c.issue)) {
				t.Errorf("正文核对结果为 %v，协议问题为 %q，预期问题 %q", call.FinalTextMatched, got, c.issue)
			}
		})
	}

	body := created + sseEvent("response.output_text.delta", `{"type":"response.output_text.delta","delta":"hi"}`) + complete("")
	call := probeStreamCall(t, "responses", body, false)
	if len(call.ProtocolIssues) != 0 {
		t.Errorf("非质量检测不应检查正文差异: %v", call.ProtocolIssues)
	}
}
