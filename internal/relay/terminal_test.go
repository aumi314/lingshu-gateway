package relay

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/aumi314/lingshu/internal/billing"
	"github.com/aumi314/lingshu/internal/probe"
	"github.com/aumi314/lingshu/internal/relay/usage"
	"github.com/aumi314/lingshu/internal/store"
)

func TestInvalidSuccessNotCharged(t *testing.T) {
	e := newEnv(t)
	e.exec(`UPDATE groups SET retry_count=0 WHERE id=1`)
	for _, tc := range []struct{ path, body, reply string }{
		{"/v1/chat/completions", streamChat, `{"error":{"message":"bad"},"choices":[{"message":{"content":"ok"}}],"usage":{"prompt_tokens":200}}`},
		{"/v1/messages", `{"model":"std-msg","max_tokens":50,"messages":[]}`, `{"type":"error","usage":{"input_tokens":8}}`},
		{"/v1/responses", `{"model":"std-chat","input":"hi"}`, `{"object":"response","status":"failed"}`},
		{"/v1/responses", `{"model":"std-chat","input":[{"type":"compaction_trigger"}]}`, `{"status":"completed","output":[]}`},
		{"/v1/messages", reverseRequest, `{"object":"response","status":"completed","error":{"message":"bad"},"output":[]}`},
		{"/v1/responses", streamResponses, `{"type":"message","content":[{"type":"text","text":"hi"}],"error":{"message":"bad"}}`},
	} {
		e.upstream = status(200, tc.reply)
		resp := e.post(tc.path, tc.body, nil)
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		l := e.logRow(resp.Header.Get("X-Lingshu-Request-Id"))
		if resp.StatusCode != 502 || l.status != "upstream_error" || !l.cost.IsZero() {
			t.Errorf("%s %s => %d %+v", tc.path, tc.body, resp.StatusCode, l)
		}
	}
}

func TestFalseSuccessRetriesBeforeCommit(t *testing.T) {
	e := newEnv(t)
	primary, backup := e.withBackup(status(200, "<html>busy</html>"), okUpstream)
	resp := e.post("/v1/chat/completions", streamChat, nil)
	resp.Body.Close()
	l := e.logRow(resp.Header.Get("X-Lingshu-Request-Id"))
	if primary.Load() != 1 || backup.Load() != 1 || l.status != "success" || l.channel != 3 {
		t.Fatal(l)
	}
}

func TestPerBucketSettlement(t *testing.T) {
	const body = `{"input":"你好世界"}`
	for _, tc := range []struct {
		stats     string
		want      usage.Usage
		estimated bool
	}{
		{`{"prompt_tokens":0}`, usage.Usage{Output: 2}, true},
		{`{"completion_tokens":0}`, usage.Usage{Input: 4}, true},
		{`{"completion_tokens":0,"prompt_tokens":0}`, usage.Usage{}, false},
		{`{"prompt_tokens_details":{"cached_tokens":3}}`, usage.Usage{CacheRead: 3, Output: 2}, true},
		{`{"prompt_tokens_details":{"cache_write_tokens":0}}`, usage.Usage{Output: 2}, true},
	} {
		for _, status := range []string{"success", "client_cancelled"} {
			c := call{body: []byte(body), gotResp: true, tracker: usage.NewTracker(usage.Chat)}
			c.log.Status = status
			c.tracker.ObserveEvent([]byte(`{"choices":[{"delta":{"content":"你好"}}],"usage":` + tc.stats + `}`))
			if got, est := c.settledUsage(); got != tc.want || est != tc.estimated {
				t.Errorf("%s %s => %+v %v", status, tc.stats, got, est)
			}
		}
	}
}

func TestCancellationPreservesReportedTier(t *testing.T) {
	c := call{body: []byte(`{"input":"` + strings.Repeat("中", 200001) + `"}`), tracker: usage.NewTracker(usage.Messages)}
	c.log.Status = "client_cancelled"
	c.log.UpstreamProtocol = usage.Messages
	c.tracker.ObserveEvent([]byte(`{"type":"message_start","message":{"usage":{"input_tokens":12,"cache_creation_input_tokens":3,"cache_read_input_tokens":99980,"output_tokens":0}}}`))
	c.tracker.ObserveEvent([]byte(`{"type":"content_block_delta","delta":{"text":"hi"}}`))
	if got, est := c.settledUsage(); got != (usage.Usage{}) || est {
		t.Fatal(got, est)
	}
	c.gotResp = true
	got, est := c.settledUsage()
	above := int64(200000)
	_, rule := billing.Select(billing.Prices{}, []billing.PriceRule{{Name: "长上下文", InputAbove: &above}}, got, time.Now())
	if est || rule != "" || got != (usage.Usage{Input: 12, CacheRead: 99980, CacheWrite: 3}) {
		t.Fatal(got, est, rule)
	}
}

func TestUsageObservations(t *testing.T) {
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	defer slog.SetDefault(old)
	c := call{body: []byte(`{"input":"你好"}`), gotResp: true, tracker: usage.NewTracker(usage.Messages)}
	c.log.Status = "client_cancelled"
	c.log.UpstreamProtocol = usage.Messages
	c.log.RequestID, c.log.ChannelName, c.log.Model = "req", "ch", "model"
	if got, est := c.settledUsage(); !est || got.Input != 2 || !strings.Contains(logs.String(), `"cancel_stage":"header_only"`) {
		t.Fatal(got, logs.String())
	}
	logs.Reset()
	c.log.Status = "success"
	c.tracker.ObserveBody([]byte(`{"type":"message","stop_reason":"end_turn","content":[],"usage":{"input_tokens":100,"cache_read_input_tokens":65,"cache_creation_input_tokens":10,"output_tokens":0}}`))
	if got, est := c.settledUsage(); est || got != (usage.Usage{Input: 100, CacheRead: 65, CacheWrite: 10}) {
		t.Fatal(got, est)
	}
	for _, field := range []string{"疑似上游重复计入缓存", `"level":"WARN"`, `"estimated_input":2`, `"cache_read":65`, `"cache_write":10`, `"request_id":"req"`, `"channel":"ch"`, `"model":"model"`} {
		if !strings.Contains(logs.String(), field) {
			t.Fatal(logs.String())
		}
	}
}

type failOnErrorWriter struct {
	*httptest.ResponseRecorder
	cancel context.CancelFunc
}

func (w failOnErrorWriter) Write(b []byte) (int, error) {
	if bytes.Contains(b, []byte(`"error"`)) {
		w.cancel()
		return 0, io.ErrClosedPipe
	}
	return w.ResponseRecorder.Write(b)
}

func TestStreamErrorBeatsCancellation(t *testing.T) {
	e := newEnv(t)
	e.upstream = func(w http.ResponseWriter, r *http.Request) {
		sse(w, `{"choices":[{"delta":{"content":"hello"}}],"usage":{"prompt_tokens":90}}`, `{"error":{"message":"failure"}}`, "[DONE]")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r := httptest.NewRequestWithContext(ctx, "POST", "/v1/chat/completions", strings.NewReader(streamChat))
	r.Header.Set("Authorization", "Bearer "+e.key)
	w := failOnErrorWriter{httptest.NewRecorder(), cancel}
	e.handler.Serve(usage.Chat)(w, r)
	log := e.logRow(w.Header().Get("X-Lingshu-Request-Id"))
	if ctx.Err() == nil || log.status != "upstream_error" || !log.cost.IsZero() {
		t.Fatal(log)
	}
}

func TestWSInvalidResultNeverStored(t *testing.T) {
	for _, raw := range []string{`{}`, `{"id":"bad","object":"response","status":"failed"}`, `{"id":"bad","error":{"message":"bad"}}`, `{"id":"bad","status":"in_progress"}`, `{"type":"response.completed","response":{"id":"bad","status":"failed"}}`, `{"type":"response.failed","response":{"id":"bad"}}`} {
		conn := &fakeWSConn{}
		sess := newWSTestSession(conn)
		gen := &wsGen{}
		w := newWSResponseWriter(sess, t.Context(), gen)
		if strings.Contains(raw, "response.") {
			w.Header().Set("Content-Type", "text/event-stream")
			raw = "data: " + raw + "\n\n"
		}
		_, _ = w.Write([]byte(raw))
		w.finish(false)
		if got := conn.waitEvents(t, 1)[0]; got["type"] != "error" || gen.stored || sess.previous("bad").id != "" {
			t.Fatalf("%s => %v stored=%v", raw, got, gen.stored)
		}
	}
}

func TestOpenCodeMergedUsage(t *testing.T) {
	resp := openCodeResponse(openCodeStream(
		`{"choices":[{"index":0,"delta":{"content":"hello"},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"prompt_tokens_details":{"cached_tokens":2},"completion_tokens":1}}`,
		`{"choices":[],"usage":{"prompt_tokens":null,"prompt_tokens_details":{"cached_tokens":null,"cache_write_tokens":1},"completion_tokens":0}}`, "[DONE]"))
	if err := NewHandler(nil).collectOpenCodeChat(resp, nil); err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	tr := usage.NewTracker(usage.Chat)
	tr.ObserveBody(body)
	if tr.Result() != (usage.Usage{Input: 7, CacheRead: 2, CacheWrite: 1}) || !tr.OutputReported() {
		t.Fatal(string(body))
	}
}

func TestProbeRejectsFalseSuccess(t *testing.T) {
	ch := &store.Channel{BaseURLMessages: "http://up.invalid", BaseURLChat: "http://up.invalid", BaseURLResponses: "http://up.invalid"}
	for _, proto := range []usage.Protocol{usage.Chat, usage.Messages, usage.Responses} {
		for _, response := range []fakeProbeClient{
			{contentType: "application/json", body: "{}"},
			{contentType: "application/json", body: `{"error":{"message":"bad"},"usage":{"input_tokens":9,"prompt_tokens":9}}`},
			{contentType: "text/event-stream", body: "data: {\"error\":{\"message\":\"busy\"}}\n\ndata: [DONE]\n\n"},
		} {
			h := fakeProbeHandler(response)
			if res := h.Probe(t.Context(), ch, proto, "model"); res.OK || res.Error == "" {
				t.Fatal(proto, res)
			}
			send := h.ProbeChat
			switch proto {
			case usage.Messages:
				send = h.ProbeMessages
			case usage.Responses:
				send = h.ProbeResponses
			}
			call := send(t.Context(), ch, "m", "session", probe.Request{})
			if call.Error == "" || call.Done || call.AttemptError == "" {
				t.Fatalf("%s %+v", proto, call)
			}
			if strings.Contains(response.body, "input_tokens") && call.WireUsage.Input != 9 {
				t.Fatal(call.WireUsage)
			}
		}
	}
}

func TestNativeCompactionEndpoint(t *testing.T) {
	e := newEnv(t)
	e.exec(`UPDATE groups SET retry_count=0 WHERE id=1`)
	for _, tc := range []struct {
		reply  string
		status int
	}{
		{`{"object":"response.compaction","output":[{"type":"compaction","encrypted_content":"abc"}]}`, 200},
		{`{"object":"response.compaction","output":[]}`, 502},
		{`{"status":"failed","output":[{"type":"compaction","encrypted_content":"abc"}]}`, 502},
	} {
		e.upstream = status(200, tc.reply)
		req := httptest.NewRequest("POST", "/v1/responses/compact", strings.NewReader(`{"model":"std-chat","input":"hi"}`))
		req.Header.Set("Authorization", "Bearer "+e.key)
		w := httptest.NewRecorder()
		e.handler.Serve(usage.Responses)(w, req)
		l := e.logRow(w.Header().Get("X-Lingshu-Request-Id"))
		if w.Code != tc.status || tc.status == 502 && (l.status != "upstream_error" || !l.cost.IsZero()) {
			t.Fatal(w.Code, l)
		}
	}
}

func TestStreamEmptyCompactionReturnsError(t *testing.T) {
	e := newEnv(t)
	e.upstream = func(w http.ResponseWriter, r *http.Request) {
		sse(w, `{"type":"response.created","response":{"id":"abc","status":"in_progress"}}`, `{"type":"response.completed","response":{"status":"completed","output":[],"usage":{"input_tokens":99}}}`)
	}
	resp := e.post("/v1/responses", `{"model":"std-chat","stream":true,"input":[{"type":"compaction_trigger"}]}`, nil)
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	l := e.logRow(resp.Header.Get("X-Lingshu-Request-Id"))
	if !bytes.Contains(raw, []byte(`"type":"error"`)) || bytes.Contains(raw, []byte("response.completed")) || !l.cost.IsZero() || l.status != "upstream_error" {
		t.Fatal(string(raw), l)
	}
}

func TestOpenCodePartialUsageOnCancel(t *testing.T) {
	c := call{tracker: usage.NewTracker(usage.Chat), gotResp: true, start: time.Now()}
	resp := openCodeResponse(openCodeStream(`{"choices":[{"delta":{"content":"你好"}}],"usage":{"prompt_tokens":12,"prompt_tokens_details":{"cached_tokens":10}}}`))
	if err := NewHandler(nil).collectOpenCodeChat(resp, &openCodeRequest{observe: c.observeEvent}); err == nil {
		t.Fatal("截断流被当作完整回复")
	}
	if c.log.FirstContentMS == 0 {
		t.Fatal("未记录聚合中收到的首内容")
	}
	c.log.Status = "client_cancelled"
	if u, est := c.settledUsage(); !est || u != (usage.Usage{Input: 2, CacheRead: 10, Output: 2}) {
		t.Fatal(u, est)
	}
}
