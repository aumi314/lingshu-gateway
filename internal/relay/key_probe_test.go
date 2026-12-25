package relay

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/aumi314/lingshu/internal/relay/usage"
	"github.com/aumi314/lingshu/internal/router"
	"github.com/aumi314/lingshu/internal/store"
)

func runKeyAttempt(ctx context.Context, h *Handler, routes []store.Route) *call {
	req, err := parseRequest([]byte(`{"model":"chat","stream":true}`))
	if err != nil {
		panic(err)
	}
	c := &call{proto: usage.Chat, start: time.Now()}
	r := httptest.NewRequestWithContext(ctx, http.MethodPost, "/v1/chat/completions", nil)
	h.attemptAll(httptest.NewRecorder(), r, c, req, routes)
	return c
}

func chatResponse(body io.ReadCloser) *http.Response {
	if body == nil {
		body = io.NopCloser(strings.NewReader("data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\ndata: [DONE]\n\n"))
	}
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: body}
}

func TestExpiredKeyProbeConcurrency(t *testing.T) {
	for _, tc := range []struct {
		name          string
		status        int
		backupChannel int64
	}{
		{"healthy key", 401, 1}, {"healthy channel", 403, 2}, {"streaming", 402, 0},
		{"rejected 401", 401, 0}, {"rejected 403", 403, 0}, {"rate limited", 429, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := NewHandler(nil)
				h.Keys.Fail(1, tc.status, 0, "denied")
				time.Sleep(router.KeyInvalidRecheck)
				routes := []store.Route{{ChannelID: 1, KeyID: 1, APIKey: "primary", BaseURL: "https://example.invalid"}}
				if tc.backupChannel != 0 {
					routes = append(routes, store.Route{ChannelID: tc.backupChannel, KeyID: 2, APIKey: "backup", BaseURL: routes[0].BaseURL})
				}
				var hits, backups atomic.Int32
				headers := make(chan struct{})
				reader, writer := io.Pipe()
				rejected := strings.HasPrefix(tc.name, "rejected")
				h.Client.Transport = probeAttemptTransport(func(r *http.Request) (*http.Response, error) {
					if usedKey(r) == "backup" {
						backups.Add(1)
						return chatResponse(nil), nil
					}
					n := hits.Add(1)
					if n == 1 || tc.status == 429 {
						<-headers
						if rejected {
							return &http.Response{StatusCode: tc.status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("denied"))}, nil
						}
						if n == 1 {
							return chatResponse(reader), nil
						}
					}
					return chatResponse(nil), nil
				})
				results := make(chan *call, 10)
				for range 10 {
					go func() { results <- runKeyAttempt(t.Context(), h, routes) }()
				}
				synctest.Wait()
				if tc.status == 429 {
					if hits.Load() != 10 {
						t.Fatalf("429 到期只放行了 %d 人", hits.Load())
					}
				} else if hits.Load() != 1 {
					t.Fatalf("并发复查次数 %d", hits.Load())
				}
				if tc.backupChannel != 0 && (backups.Load() != 9 || len(results) != 9) {
					t.Fatalf("健康备选 %d，已完成 %d", backups.Load(), len(results))
				}
				if tc.backupChannel == 0 && len(results) != 0 {
					t.Fatal("复查未完成就提前返回")
				}
				close(headers)
				synctest.Wait()
				if rejected {
					if hits.Load() != 1 || len(results) != 10 || h.Keys.Usable(1) {
						t.Fatalf("再次拒绝后命中 %d，返回 %d，状态 %+v", hits.Load(), len(results), h.Keys.Status(1))
					}
					return
				}
				if len(results) != 9 || hits.Load()+backups.Load() != 10 {
					t.Fatalf("长流收到响应头后仍有等待者，完成 %d", len(results))
				}
				h.Health.Record(1, router.Unhealthy)
				h.Keys.Fail(1, 401, 0, "later failure")
				io.Copy(writer, chatResponse(nil).Body)
				writer.Close()
				for range 10 {
					if c := <-results; c.log.Status != "success" || c.log.Attempts != 1 {
						t.Fatalf("请求结果 %+v", c.log)
					}
				}
				if !h.Health.Cooling(1) || h.Keys.Usable(1) {
					t.Fatal("长流结束清掉了更新的冷却")
				}
			})
		})
	}
}

func TestProbeInterrupted(t *testing.T) {
	for _, mode := range []string{"cancel", "network", "timeout"} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := NewHandler(nil)
				h.Keys.Fail(1, 401, 0, "denied")
				h.Keys.Fail(2, 403, 0, "denied")
				time.Sleep(router.KeyInvalidRecheck)
				routes := []store.Route{{ChannelID: 1, KeyID: 1, BaseURL: "https://example.invalid"}}
				var hits atomic.Int32
				h.Client.Transport = probeAttemptTransport(func(r *http.Request) (*http.Response, error) {
					if hits.Add(1) == 1 {
						if mode == "network" {
							return nil, errors.New("network error")
						}
						<-r.Context().Done()
						return nil, r.Context().Err()
					}
					return chatResponse(nil), nil
				})
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				first := make(chan *call, 1)
				go func() { first <- runKeyAttempt(ctx, h, routes) }()
				synctest.Wait()
				if mode == "cancel" {
					h.ProbeWaitTimeout = 50 * time.Millisecond
					release, _, _ := h.Keys.TryAcquireProbe(2)
					defer release(false)
					both := append(routes, store.Route{ChannelID: 2, KeyID: 2, BaseURL: routes[0].BaseURL})
					start := time.Now()
					if c := runKeyAttempt(t.Context(), h, both); c.log.HTTPStatus != 503 || time.Since(start) != h.ProbeWaitTimeout {
						t.Fatal("等待超时未及时退出")
					}
					waiting, stop := context.WithCancel(t.Context())
					done := make(chan *call, 1)
					go func() { done <- runKeyAttempt(waiting, h, routes) }()
					synctest.Wait()
					stop()
					if c := <-done; c.log.CancelReason != "retry_wait" || hits.Load() != 1 {
						t.Fatal("等待中取消仍发出请求")
					}
					cancel()
				}
				c := <-first
				if mode == "cancel" && c.log.Status != "client_cancelled" || mode != "cancel" && c.log.HTTPStatus != 502 {
					t.Fatalf("首次请求 %+v", c.log)
				}
				if h.Keys.Ready(1) || !h.Keys.Usable(1) {
					t.Fatal("中断后应允许下一次复查")
				}
				if next := runKeyAttempt(t.Context(), h, routes); next.log.Status != "success" || hits.Load() != 2 || !h.Keys.Ready(1) {
					t.Fatalf("未接手复查 %+v", next.log)
				}
			})
		})
	}
}
