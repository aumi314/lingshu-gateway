package relay

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/aumi314/lingshu/internal/relay/usage"
)

func checkReleased(t *testing.T, gate *bodyGate) {
	t.Helper()
	gate.mu.Lock()
	defer gate.mu.Unlock()
	if gate.used != 0 || gate.queue.Len() != 0 {
		t.Fatal("请求结束后配额没有归零")
	}
}

func TestBodyGateConcurrency(t *testing.T) {
	gate := newBodyGate(4 * bodyChunkSize)
	var wg sync.WaitGroup
	var active, peak atomic.Int32
	for range 100 {
		wg.Go(func() {
			lease := bodyLease{gate: gate, wait: 2 * time.Second}
			defer lease.release()
			req := httptest.NewRequest("POST", "/", strings.NewReader("{}"))
			if _, err := lease.read(httptest.NewRecorder(), req, time.Minute); err != nil {
				t.Error(err)
				return
			}
			n := active.Add(1)
			defer active.Add(-1)
			for old := peak.Load(); n > old; old = peak.Load() {
				if peak.CompareAndSwap(old, n) {
					break
				}
			}
			time.Sleep(time.Millisecond)
		})
	}
	wg.Wait()
	if peak.Load() > 4 || peak.Load() < 2 {
		t.Fatalf("小请求并发峰值 %d", peak.Load())
	}
	checkReleased(t, gate)
	lease := bodyLease{gate: gate, wait: time.Second}
	if err := lease.reserve(t.Context(), 2*gate.budget); err != nil {
		t.Fatal(err)
	}
	if lease.held != gate.budget {
		t.Fatal("超预算的大包没有独占")
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		pending := bodyLease{gate: gate, wait: time.Second}
		defer pending.release()
		done <- pending.reserve(ctx, 1)
	}()
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	lease.release()
	checkReleased(t, gate)
}

func TestChunkedBodyAdmission(t *testing.T) {
	gate := newBodyGate(2 * bodyChunkSize)
	occupied := bodyLease{gate: gate}
	if err := occupied.reserve(t.Context(), bodyChunkSize); err != nil {
		t.Fatal(err)
	}
	source := bytes.NewReader(make([]byte, 2*bodyChunkSize))
	req := httptest.NewRequest("POST", "/", source)
	req.ContentLength = -1
	lease := bodyLease{gate: gate, wait: 20 * time.Millisecond}
	_, err := lease.read(httptest.NewRecorder(), req, time.Minute)
	if !errors.Is(err, errBodyBusy) || source.Len() != bodyChunkSize {
		t.Fatalf("读取第二块前应等配额，剩余 %d 错误 %v", source.Len(), err)
	}
	lease.release()
	occupied.release()
	checkReleased(t, gate)
}

const uploadJSON = "{\"model\":\"std-chat\",\"messages\":[]}"

func TestUploadBoundaryAndAbort(t *testing.T) {
	e := newEnv(t)
	e.handler.bodies = newBodyGate(32 << 20)
	var calls atomic.Int32
	e.upstream = func(w http.ResponseWriter, r *http.Request) { calls.Add(1); okUpstream(w, r) }
	body := bytes.Repeat([]byte(" "), maxRequestBody+1)
	copy(body, uploadJSON)
	for _, tc := range []struct {
		length, status int
		chunked        bool
	}{{maxRequestBody, 200, false}, {maxRequestBody + 1, 413, false}, {maxRequestBody + 1, 413, true}} {
		req := httptest.NewRequest("POST", "/", bytes.NewReader(body[:tc.length]))
		if tc.chunked {
			req.ContentLength = -1
		}
		req.Header.Set("Authorization", "Bearer "+e.key)
		w := httptest.NewRecorder()
		e.handler.Serve(usage.Chat)(w, req)
		if w.Code != tc.status {
			t.Fatalf("%d chunked=%v: %d %s", tc.length, tc.chunked, w.Code, w.Body)
		}
		checkReleased(t, e.handler.bodies)
	}
	req := httptest.NewRequest("POST", "/", strings.NewReader("partial"))
	req.ContentLength = 1000
	req.Header.Set("Authorization", "Bearer "+e.key)
	w := httptest.NewRecorder()
	e.handler.Serve(usage.Chat)(w, req)
	l := e.waitLog(w.Header().Get("X-Lingshu-Request-Id"))
	if l.Status != "client_cancelled" || l.CancelReason != "before_upstream" || l.HTTPStatus == 413 || w.Body.Len() != 0 || calls.Load() != 1 {
		t.Fatalf("上传中止后日志或响应错误 %+v, calls=%d", l, calls.Load())
	}
	checkReleased(t, e.handler.bodies)
}

func TestUploadDeadlineAndGateResponse(t *testing.T) {
	e := newEnv(t)
	e.handler.bodies = newBodyGate(1 << 20)
	e.handler.uploadIdle = 150 * time.Millisecond
	e.handler.bodyWait = 50 * time.Millisecond
	e.upstream = okUpstream
	for _, status := range []int{408, 503, 200} {
		conn, err := net.DialTimeout("tcp", e.gateway.Listener.Addr().String(), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(3 * time.Second))
		occupied := bodyLease{gate: e.handler.bodies}
		path := "/v1/chat/completions"
		if status == 503 {
			path = "/v1/messages"
			if err := occupied.reserve(t.Context(), 1<<20); err != nil {
				t.Fatal(err)
			}
		}
		fmt.Fprintf(conn, "POST %s HTTP/1.1\r\nHost: local\r\nAuthorization: Bearer %s\r\nContent-Length: %d\r\n\r\n", path, e.key, len(uploadJSON))
		if status == 200 {
			for i := 0; i < len(uploadJSON); i += 6 {
				io.WriteString(conn, uploadJSON[i:min(i+6, len(uploadJSON))])
				time.Sleep(45 * time.Millisecond)
			}
		}
		resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
		if err != nil {
			t.Fatalf("期望 %d，等待响应失败 %v", status, err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != status || (status != 200 && !resp.Close) {
			t.Fatalf("期望 %d，实际 %d %s", status, resp.StatusCode, raw)
		}
		if status == 503 {
			if !bytes.Contains(raw, []byte("\"type\":\"error\"")) {
				t.Fatalf("Messages 错误格式不对 %s", raw)
			}
			occupied.release()
		}
		checkReleased(t, e.handler.bodies)
	}
}

func TestBodyGateWaitingLargeRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gate := newBodyGate(2 * bodyChunkSize)
		current := bodyLease{gate: gate, wait: time.Second}
		if err := current.reserve(t.Context(), bodyChunkSize); err != nil {
			t.Fatal(err)
		}
		defer current.release()
		done := make(chan error, 1)
		go func() {
			large := bodyLease{gate: gate, wait: 2 * time.Second}
			defer large.release()
			done <- large.reserve(t.Context(), gate.budget)
		}()
		synctest.Wait()
		select {
		case <-done:
			t.Fatal("大请求应该排队")
		default:
		}
		if err := current.reserve(t.Context(), 2*bodyChunkSize); err != nil {
			t.Fatalf("等待独占的大请求阻塞了先到的分块上传 %v", err)
		}
		current.release()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		checkReleased(t, gate)
	})
}
