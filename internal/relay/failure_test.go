package relay

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aumi314/lingshu/internal/relay/usage"
	"github.com/aumi314/lingshu/internal/router"
)

func (e *env) checkNoFailures(resp *http.Response, channel int64) {
	e.t.Helper()
	id := resp.Header.Get("X-Lingshu-Request-Id")
	e.waitLog(id)
	var channels, keys []int64
	if err := e.store.Pool.QueryRow(context.Background(), `SELECT failed_channel_ids, failed_key_ids FROM request_logs WHERE request_id=$1`, id).Scan(&channels, &keys); err != nil {
		e.t.Fatal(err)
	}
	if len(channels)+len(keys) != 0 || e.handler.Health.Cooling(channel) {
		e.t.Errorf("误记失败：渠道 %v，key %v", channels, keys)
	}
	for _, key := range e.keyIDs(channel) {
		if !e.handler.Keys.Usable(key) {
			e.t.Errorf("误停 key %d", key)
		}
	}
}

func TestRequestRejectionDoesNotFailOver(t *testing.T) {
	for _, tc := range []struct {
		name, path, body string
		status           int
		code             string
	}{
		{"native", "/v1/responses", `{"model":"std-chat","input":"hi"}`, 403, "content_policy_violation"},
		{"messages", "/v1/messages", reverseRequest, 403, "safety"},
		{"responses", "/v1/responses", streamResponses, 403, "moderation"},
		{"history", "/v1/messages", reverseRequest, 400, "history_call_conflict"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			channel := int64(1)
			if tc.body == streamResponses {
				channel = 2
			}
			for range router.FailureThreshold - 1 {
				e.handler.Health.Record(channel, router.Failure)
			}
			var calls atomic.Int32
			e.upstream = func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				status(tc.status, `{"error":{"code":"`+tc.code+`","message":"denied upstream-secret"}}`)(w, r)
			}
			resp := e.post(tc.path, tc.body, nil)
			defer resp.Body.Close()
			b, _ := io.ReadAll(resp.Body)
			if resp.StatusCode != tc.status || calls.Load() != 1 || !strings.Contains(string(b), "denied ***") {
				t.Errorf("status=%d calls=%d body=%s", resp.StatusCode, calls.Load(), b)
			}
			e.checkNoFailures(resp, channel)
		})
	}
}

func TestBridgedDownloadTimeoutRetriesBeforeRewrite(t *testing.T) {
	e := newEnv(t)
	primary, backup := e.withBackup(func(w http.ResponseWriter, r *http.Request) {
		kind := r.Header.Get("X-Test-Error-Type")
		status(400, `{"error":{"type":"`+kind+`","message":"Upstream could not download the referenced content before its timeout."}}`)(w, r)
	}, func(w http.ResponseWriter, r *http.Request) { reverseText(w, "ok") })
	// 两种原始错误转换成 Messages 后都是 invalid_request_error，只有上游类型匹配才换渠道。
	wrong := e.post("/v1/messages", reverseRequest, map[string]string{"X-Test-Error-Type": "authentication_error"})
	wrong.Body.Close()
	if wrong.StatusCode != 400 || backup.Load() != 0 {
		t.Fatalf("误重试：status=%d backup=%d", wrong.StatusCode, backup.Load())
	}
	e.checkNoFailures(wrong, 1)
	for range router.FailureThreshold {
		resp := e.post("/v1/messages", reverseRequest, map[string]string{"X-Test-Error-Type": "invalid_request_error"})
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("status=%d", resp.StatusCode)
		}
	}
	if primary.Load() != router.FailureThreshold+1 || backup.Load() != router.FailureThreshold || !e.handler.Health.Cooling(1) {
		t.Fatalf("primary=%d backup=%d", primary.Load(), backup.Load())
	}
}

func TestOpenCodeBadRequestStopsLocally(t *testing.T) {
	e := newEnv(t)
	primary, backup := e.withBackup(okUpstream, okUpstream)
	e.exec(`UPDATE channels SET template='opencode-zen' WHERE id=1; UPDATE channel_models SET upstream_name='iceman-free' WHERE channel_id=1`)
	resp := e.post("/v1/chat/completions", `{"model":"std-chat","messages":{},"tools":[]}`, nil)
	defer resp.Body.Close()
	if resp.StatusCode != 400 || primary.Load()+backup.Load() != 0 {
		t.Errorf("status=%d hits=%d/%d", resp.StatusCode, primary.Load(), backup.Load())
	}
	e.checkNoFailures(resp, 1)
}

func TestCancelDuringRetryWait(t *testing.T) {
	for _, tc := range []fakeProbeClient{{status: 503}, {status: 200, readErr: io.ErrUnexpectedEOF}} {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			e := newEnv(t)
			before := e.balance()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			// 等到第一次失败已记入渠道健康，再取消同渠道重试。
			for range router.FailureThreshold - 1 {
				e.handler.Health.Record(1, router.Failure)
			}
			e.handler.Client.Transport = fakeProbeRoundTripper{response: tc}
			req := httptest.NewRequestWithContext(ctx, "POST", "/v1/chat/completions", strings.NewReader(`{"model":"std-chat","messages":[{"role":"user","content":"hi"}]}`))
			req.Header.Set("Authorization", "Bearer "+e.key)
			w := httptest.NewRecorder()
			done := make(chan struct{})
			go func() {
				defer close(done)
				e.handler.Serve(usage.Chat)(w, req)
			}()
			for !e.handler.Health.Cooling(1) {
				select {
				case <-done:
					t.Fatal("未进入重试等待")
				case <-time.After(time.Millisecond):
				}
			}
			cancel()
			<-done
			id := w.Header().Get("X-Lingshu-Request-Id")
			l := e.logRow(id)
			if got := e.waitLog(id); got.CancelReason != "retry_wait" || got.CacheStatus != "" {
				t.Fatalf("重试时取消: %+v", got)
			}
			if l.status != "client_cancelled" || l.attempts != 1 || !l.cost.IsZero() || !e.balance().Equal(before) || !e.decimal(`SELECT reserved::text FROM users WHERE id=1`).IsZero() {
				t.Fatalf("取消后日志 %+v", l)
			}
		})
	}
}

type cancelOnRead struct{ cancel context.CancelFunc }

func (b cancelOnRead) Read([]byte) (int, error) {
	b.cancel()
	return 0, context.Canceled
}

func TestCancelReadingNonStream(t *testing.T) {
	for _, tc := range []struct {
		proto   usage.Protocol
		body    string
		channel int64
	}{
		{usage.Chat, `{"model":"std-chat"}`, 1},
		{usage.Messages, strings.Replace(reverseRequest, "true", "false", 1), 1},
		{usage.Responses, `{"model":"std-msg","input":"hi"}`, 2},
	} {
		t.Run(string(tc.proto), func(t *testing.T) {
			e := newEnv(t)
			for range router.FailureThreshold - 1 {
				e.handler.Health.Record(tc.channel, router.Failure)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			e.handler.Client.Transport = probeAttemptTransport(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Body: io.NopCloser(cancelOnRead{cancel})}, nil
			})
			req := httptest.NewRequestWithContext(ctx, "POST", entryPaths[string(tc.proto)], strings.NewReader(tc.body))
			req.Header.Set("Authorization", "Bearer "+e.key)
			w := httptest.NewRecorder()
			e.handler.Serve(tc.proto)(w, req)
			resp := w.Result()
			defer resp.Body.Close()
			l := e.logRow(resp.Header.Get("X-Lingshu-Request-Id"))
			if e.waitLog(resp.Header.Get("X-Lingshu-Request-Id")).CancelReason != "header_only" || l.status != "client_cancelled" || l.attempts != 1 {
				t.Errorf("日志 %+v", l)
			}
			e.checkNoFailures(resp, tc.channel)
		})
	}
}

func TestKeyFailureRotatesOnSameChannel(t *testing.T) {
	for _, code := range []int{401, 402, 403, 429} {
		t.Run(http.StatusText(code), func(t *testing.T) {
			e := newEnv(t)
			e.withKeys()
			e.exec(`UPDATE groups SET retry_count=0 WHERE id=1`)
			var calls atomic.Int32
			_, backup := e.withBackup(func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) == 1 {
					status(code, `{"error":{"message":"access denied"}}`)(w, r)
					return
				}
				okUpstream(w, r)
			}, okUpstream)
			resp := e.post("/v1/chat/completions", `{"model":"std-chat"}`, nil)
			defer resp.Body.Close()
			id, failed, n := e.keyLog(resp.Header.Get("X-Lingshu-Request-Id"))
			if resp.StatusCode != 200 || n != 2 || backup.Load() != 0 || len(failed) != 1 || failed[0] == id {
				t.Fatalf("status=%d attempts=%d key=%d failed=%v", resp.StatusCode, n, id, failed)
			}
			want := "invalid"
			if code == 429 {
				want = "cooling"
			}
			if got := e.handler.Keys.Status(failed[0]); got.State != want {
				t.Errorf("key state=%v", got)
			}
		})
	}
}

type flushFailureWriter struct{ *httptest.ResponseRecorder }

func (flushFailureWriter) FlushError() error { return io.ErrClosedPipe }

func TestCommittedFlushFailureStopsRetry(t *testing.T) {
	e := newEnv(t)
	primary, backup := e.withBackup(func(w http.ResponseWriter, r *http.Request) { sse(w, `{"choices":[{"delta":{"content":"hi"}}]}`) }, okUpstream)
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(streamChat))
	req.Header.Set("Authorization", "Bearer "+e.key)
	w := flushFailureWriter{httptest.NewRecorder()}
	e.handler.Serve(usage.Chat)(w, req)
	l := e.logRow(w.Header().Get("X-Lingshu-Request-Id"))
	if e.waitLog(w.Header().Get("X-Lingshu-Request-Id")).CancelReason != "downstream_write" || l.status != "client_cancelled" || primary.Load() != 1 || backup.Load() != 0 {
		t.Fatalf("日志 %+v, hits=%d/%d", l, primary.Load(), backup.Load())
	}
}
