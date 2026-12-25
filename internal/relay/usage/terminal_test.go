package usage

import "testing"

func TestProtocolBodies(t *testing.T) {
	for _, tc := range []struct {
		proto          Protocol
		valid, invalid string
	}{
		{Chat, `{"choices":[{"message":{"content":""}}]}`, `{"choices":[],"usage":{"completion_tokens":10}}`},
		{Chat, `{"choices":[{"message":{"tool_calls":[{"type":"function"}]}}]}`, `{"choices":[{"message":{}}],"error":{"message":"failed"}}`},
		{Messages, `{"type":"message","content":[],"stop_reason":"end_turn"}`, `{"type":"error","content":[],"stop_reason":"end_turn"}`},
		{Messages, `{"type":"message","content":[{"type":"tool_use","input":{}}]}`, `{"type":"message","content":[]}`},
		{Responses, `{"status":"incomplete","output":[]}`, `{"object":"response","status":"failed"}`},
		{Responses, `{"output":[{"type":"message"}]}`, `{"object":"response","status":"in_progress"}`},
		{Compaction, `{"object":"response.compaction","output":[{"type":"compaction","encrypted_content":"summary"}]}`, `{"status":"completed","output":[{"type":"compaction","encrypted_content":"  "}]}`},
		{SystemOne, `{"answers":{"decision":true}}`, `{"answers":{}}`},
	} {
		t.Run(string(tc.proto), func(t *testing.T) {
			tr := NewTracker(tc.proto)
			tr.ObserveBody([]byte(tc.valid))
			if !tr.Success() {
				t.Fatalf("合法响应被拒绝 %s", tc.valid)
			}
			for _, bad := range []string{"", "<html>busy</html>", "{}", "null", tc.invalid, `{"error":{"message":"busy"},` + tc.valid[1:]} {
				tr := NewTracker(tc.proto)
				tr.ObserveBody([]byte(bad))
				if tr.Success() || tr.Terminal {
					t.Errorf("误判成功 %s", bad)
				}
			}
		})
	}
}

func TestProtocolStreamTerminals(t *testing.T) {
	for _, tc := range []struct {
		proto  Protocol
		ok     bool
		events []string
	}{
		{Chat, false, []string{"[DONE]"}},
		{Chat, false, []string{`{"choices":[],"usage":{"prompt_tokens":12}}`, "[DONE]"}},
		{Chat, false, []string{`{"choices":[{"index":0,"delta":{"role":"assistant","content":""},"finish_reason":null}]}`, "[DONE]"}},
		{Chat, true, []string{`{"choices":[{"index":0,"delta":{"role":"assistant","content":""},"finish_reason":null}]}`, `{"choices":[{"index":0,"delta":{"content":"a"}}]}`, "[DONE]"}},
		{Chat, false, []string{`{"choices":[{"delta":{"content":"hi"}}]}`, `{"error":{"message":"bad"}}`, "[DONE]"}},
		{Chat, true, []string{`{"choices":[{"delta":{"tool_calls":[{}]}}]}`, "[DONE]"}},
		{Chat, true, []string{`{"choices":[{"finish_reason":"stop"}]}`, "[DONE]"}},
		{Messages, true, []string{`{"type":"ping"}`, `{"type":"message_delta","delta":{"stop_reason":"end_turn"}}`, `{"type":"message_stop"}`}},
		{Messages, false, []string{`{"type":"error"}`, `{"type":"message_stop"}`}},
		{Messages, false, []string{`{"type":"message_stop"}`}},
		{Responses, true, []string{`{"type":"response.incomplete","response":{"status":"incomplete"}}`}},
		{Responses, false, []string{`{"type":"response.completed","response":{"status":"failed"}}`}},
		{Responses, false, []string{`{"type":"error","message":"boom"}`, `{"type":"response.completed","response":{"status":"completed"}}`}},
		{Responses, false, []string{`{"type":"response.incomplete","response":{"error":{"message":"fail"},"status":"incomplete"}}`}},
		{Compaction, true, []string{`{"type":"response.completed","response":{"status":"completed","output":[{"type":"compaction","encrypted_content":"hi"}]}}`}},
		{Compaction, false, []string{`{"type":"response.completed","response":{"status":"completed","output":[]}}`}},
	} {
		tr := NewTracker(tc.proto)
		for _, event := range tc.events {
			tr.ObserveEvent([]byte(event))
		}
		if tr.Success() != tc.ok || tr.Failed == tc.ok {
			t.Errorf("%s %v => %+v", tc.proto, tc.events, tr)
		}
	}
}

func TestReportedBucketsAndBounds(t *testing.T) {
	tr := NewTracker(Chat)
	tr.ObserveEvent([]byte(`{"usage":{"prompt_tokens":8,"completion_tokens":0,"prompt_tokens_details":{"cached_tokens":6,"cache_write_tokens":5},"completion_tokens_details":{"reasoning_tokens":-9}}}`))
	tr.ObserveEvent([]byte(`{"usage":{"prompt_tokens":-1,"completion_tokens":-2,"prompt_tokens_details":{"cached_tokens":-3,"cache_write_tokens":-4}}}`))
	if raw, ok := tr.ReportedInput(); !ok || raw != 8 || !tr.OutputReported() || !tr.CacheReadReported() || !tr.CacheWriteReported() || tr.Result() != (Usage{CacheRead: 6, CacheWrite: 5}) {
		t.Fatalf("字段覆盖或越界 %+v", tr)
	}
	tr = NewTracker(Responses)
	tr.ObserveBody([]byte(`{"status":"completed","usage":{"input_tokens":2,"input_tokens_details":{"cached_tokens":10,"cache_write_tokens":80},"output_tokens":-1}}`))
	if tr.OutputReported() || tr.CacheWriteReported() || tr.Result() != (Usage{CacheRead: 10}) {
		t.Fatal(tr)
	}
	tr = NewTracker(Messages)
	tr.ObserveEvent([]byte(`{"type":"message_start","message":{"usage":{"input_tokens":0,"cache_read_input_tokens":0,"cache_creation_input_tokens":-1}}}`))
	if !tr.InputReported() || !tr.CacheReadReported() || tr.CacheWriteReported() || tr.HasProgress || tr.HasResult {
		t.Fatal(tr)
	}
}
