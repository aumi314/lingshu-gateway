package relay

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aumi314/lingshu/internal/relay/usage"
	"github.com/aumi314/lingshu/internal/store"
)

func TestFirstContentAfterEmptyEvents(t *testing.T) {
	e := newEnv(t)
	e.upstream = func(w http.ResponseWriter, r *http.Request) {
		sse(w, `{"type":"ping"}`, `{"type":"response.created","response":{"id":"resp_a"}}`, `{"type":"response.output_text.delta","delta":""}`)
		time.Sleep(30 * time.Millisecond)
		sse(w, `{"type":"response.output_text.delta","delta":"hi"}`, `{"type":"response.completed","response":{"id":"resp_a","status":"completed","output":[]}}`)
	}
	resp := e.post("/v1/responses", `{"model":"std-chat","stream":true,"input":"hi"}`, nil)
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	l := e.waitLog(resp.Header.Get("X-Lingshu-Request-Id"))
	if l.Status != "success" || l.FirstByteMS == 0 || l.FirstContentMS <= l.FirstByteMS || l.CacheStatus != "unknown" {
		t.Fatalf("首内容时刻错误: %+v", l)
	}
}

func TestCacheStatusAndBodyTiming(t *testing.T) {
	e := newEnv(t)
	for _, tc := range []struct{ stats, cache string }{
		{`{"prompt_tokens":20,"prompt_tokens_details":{"cached_tokens":10}}`, "hit"},
		{`{"prompt_tokens":20,"prompt_tokens_details":{"cached_tokens":0}}`, "miss"},
		{`{"prompt_tokens_details":{"cache_write_tokens":3}}`, "miss"},
		{`{"prompt_tokens":20}`, "unknown"},
		{`{}`, "unknown"},
	} {
		e.upstream = status(200, `{"choices":[{"message":{"content":"hi"}}],"usage":`+tc.stats+`}`)
		resp := e.post("/v1/chat/completions", `{"model":"std-chat"}`, nil)
		resp.Body.Close()
		l := e.waitLog(resp.Header.Get("X-Lingshu-Request-Id"))
		if l.Status != "success" || l.CacheStatus != tc.cache || !l.UsageEstimated || l.FirstContentMS == 0 || l.FirstContentMS > l.FirstByteMS || l.CancelReason != "" {
			t.Fatalf("%s: %+v", tc.stats, l)
		}
	}
	e.upstream = status(400, `{"error":{"message":"invalid"}}`)
	resp := e.post("/v1/chat/completions", `{"model":"std-chat"}`, nil)
	resp.Body.Close()
	l := e.waitLog(resp.Header.Get("X-Lingshu-Request-Id"))
	if l.CacheStatus != "" || l.FirstContentMS != 0 || !strings.Contains(string(l.AttemptTrace), "return_error") {
		t.Fatalf("失败请求: %+v", l)
	}
}

func TestAttemptTraceKeyAndChannel(t *testing.T) {
	e := newEnv(t)
	keys := e.withKeys()
	var calls atomic.Int32
	e.withBackup(func(w http.ResponseWriter, r *http.Request) {
		code := 429
		if calls.Add(1) > 1 {
			code = 503
		}
		status(code, usedKey(r)+strings.Repeat("网", 100))(w, r)
	}, okUpstream)
	resp := e.post("/v1/chat/completions", `{"model":"std-chat"}`, nil)
	resp.Body.Close()
	l := e.waitLog(resp.Header.Get("X-Lingshu-Request-Id"))
	var trace []store.AttemptTrace
	if err := json.Unmarshal(l.AttemptTrace, &trace); err != nil || len(trace) != 3 {
		t.Fatalf("尝试次数 %d: %v", len(trace), err)
	}
	for key := range keys {
		if strings.Contains(string(l.AttemptTrace), key) {
			t.Fatal("尝试轨迹带出了密钥")
		}
	}
	for i, a := range trace {
		if a.Attempt != i+1 || a.StartMS < 1 || a.HeaderMS < a.StartMS || a.DurationMS < a.HeaderMS-a.StartMS || a.ChannelKeyID == 0 || a.Protocol != "chat" || a.HTTPStatus != []int{429, 503, 200}[i] || a.Outcome != []string{"retry_key", "retry_channel", "success"}[i] {
			t.Fatalf("尝试 %d 记录错误: %+v", i, a)
		}
		if i < 2 && (a.ChannelID != 1 || !strings.Contains(a.Reason, "***") || len(a.Reason) > 200 || a.FirstContentMS != 0 || a.FirstByteMS != 0) {
			t.Fatalf("重试轨迹错误: %+v", a)
		}
	}
	last := trace[2]
	if trace[0].ChannelKeyID == trace[1].ChannelKeyID || last.ChannelID != 3 || last.ChannelName != "c-backup" || last.UpstreamModel != "up-backup" || last.FirstContentMS == 0 || last.FirstContentMS != l.FirstContentMS || last.FirstByteMS != l.FirstByteMS {
		t.Fatalf("换渠道轨迹错误: %+v", trace)
	}
}

func TestCancelAtUpstreamStages(t *testing.T) {
	e := newEnv(t)
	for _, tc := range []struct{ stage, event, cache string }{
		{"before_header", "", ""},
		{"header_only", `{"choices":[{"delta":{"content":""}}]}`, "unknown"},
		{"after_usage", `{"choices":[],"usage":{"prompt_tokens":10,"prompt_tokens_details":{"cached_tokens":1}}}`, "hit"},
		{"after_content", `{"choices":[{"delta":{"reasoning_content":"hi"}}],"usage":{"prompt_tokens":10}}`, "unknown"},
	} {
		ctx, cancel := context.WithCancel(t.Context())
		e.handler.Client.Transport = probeAttemptTransport(func(*http.Request) (*http.Response, error) {
			if tc.event == "" {
				cancel()
				return nil, context.Canceled
			}
			body := io.MultiReader(strings.NewReader("data: "+tc.event+"\n\n"), cancelOnRead{cancel})
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(body)}, nil
		})
		req := httptest.NewRequestWithContext(ctx, "POST", "/v1/chat/completions", strings.NewReader(streamChat))
		req.Header.Set("Authorization", "Bearer "+e.key)
		w := httptest.NewRecorder()
		e.handler.Serve(usage.Chat)(w, req)
		cancel()
		l := e.waitLog(w.Header().Get("X-Lingshu-Request-Id"))
		if l.Status != "client_cancelled" || l.CancelReason != tc.stage || l.CacheStatus != tc.cache || (l.FirstContentMS > 0) != (tc.stage == "after_content") || !strings.Contains(string(l.AttemptTrace), "client_cancelled") {
			t.Errorf("%s: %+v", tc.stage, l)
		}
	}
}
