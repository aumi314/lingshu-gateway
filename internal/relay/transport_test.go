package relay

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/aumi314/lingshu/internal/store"
)

func TestUploadStallDropsHTTP2Connection(t *testing.T) {
	// 大于 Go HTTP/2 单次读取上限（512 KiB），即使已协商大帧也要分批读。
	body := bytes.Repeat([]byte("a"), 1<<20)
	var hits atomic.Int32
	first := make(chan string, 1)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ProtoMajor != 2 {
			t.Errorf("协议 %s", r.Proto)
		}
		if hits.Add(1) == 1 {
			first <- r.RemoteAddr
			<-r.Context().Done() // 不读正文，耗尽流控窗口
			return
		}
		if r.RemoteAddr == <-first {
			t.Error("卡死后复用了同一连接")
		}
		got, err := io.ReadAll(r.Body)
		if err != nil || !bytes.Equal(got, body) {
			t.Errorf("重试正文 %d 字节，%v", len(got), err)
		}
		w.WriteHeader(200)
	}))
	server.EnableHTTP2 = true
	server.Config.HTTP2 = &http.HTTP2Config{MaxReceiveBufferPerStream: 64 << 10}
	server.StartTLS()
	defer server.Close()
	h := NewHandler(nil)
	h.uploadStallTimeout = 250 * time.Millisecond
	req, _ := http.NewRequestWithContext(t.Context(), "POST", server.URL, nil)
	resp, _, err := h.sendUpstream(server.Client(), req, body, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if hits.Load() != 2 {
		t.Fatalf("发送 %d 次", hits.Load())
	}
}

func TestUploadStallRetryLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := NewHandler(nil)
		hits := 0
		h.Client.Transport = probeAttemptTransport(func(r *http.Request) (*http.Response, error) {
			hits++
			conn, peer := net.Pipe()
			defer peer.Close()
			httptrace.ContextClientTrace(r.Context()).GotConn(httptrace.GotConnInfo{Conn: conn})
			r.Body.Read(make([]byte, 1))
			<-r.Context().Done()
			if _, err := peer.Read(make([]byte, 1)); err != io.EOF {
				t.Errorf("卡死连接未关闭 %v", err)
			}
			if n, _ := r.Body.Read(make([]byte, 1)); n != 0 {
				t.Error("已取消的尝试还能继续读正文")
			}
			return nil, r.Context().Err()
		})
		req, _ := http.NewRequestWithContext(t.Context(), "POST", "https://example.invalid", nil)
		_, _, err := h.sendUpstream(h.Client, req, []byte("{}"), h.StreamHeaderTimeout)
		if !errors.Is(err, errUploadStalled) || hits != 2 {
			t.Fatalf("卡死 %v，发送 %d 次", err, hits)
		}
	})
}

func TestUploadStallSingleSettlement(t *testing.T) {
	e := newEnv(t)
	e.upstream = okUpstream
	e.handler.uploadStallTimeout = 50 * time.Millisecond
	base := e.handler.Client.Transport
	var sends atomic.Int32
	e.handler.Client.Transport = probeAttemptTransport(func(r *http.Request) (*http.Response, error) {
		if sends.Add(1) == 1 {
			conn, peer := net.Pipe()
			defer peer.Close()
			httptrace.ContextClientTrace(r.Context()).GotConn(httptrace.GotConnInfo{Conn: conn})
			r.Body.Read(make([]byte, 1))
			<-r.Context().Done()
			return nil, r.Context().Err()
		}
		return base.RoundTrip(r)
	})
	resp := e.post("/v1/chat/completions", `{"model":"std-chat"}`, nil)
	resp.Body.Close()
	row := e.logRow(resp.Header.Get("X-Lingshu-Request-Id"))
	if sends.Load() != 2 || row.attempts != 1 || row.status != "success" || row.cost.String() != "0.00182" || e.balance().String() != "9.99818" {
		t.Fatalf("发送 %d 次，结算 %+v，余额 %s", sends.Load(), row, e.balance())
	}
}

// 复用 HTTP/1 连接，服务端收完 POST 后不回响应直接断开。
func TestUploadEOFNeverReplays(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			return
		}
		if got, err := io.ReadAll(r.Body); err != nil || string(got) != "{}" {
			t.Errorf("正文不完整 %q %v", got, err)
		}
		hits.Add(1)
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		conn.Close()
	}))
	defer server.Close()
	h := NewHandler(nil)
	for i := range 2 {
		warm, err := h.Client.Get(server.URL)
		if err != nil {
			t.Fatal(err)
		}
		warm.Body.Close()
		req, _ := http.NewRequestWithContext(t.Context(), "POST", server.URL, nil)
		if i == 1 {
			req.Header.Set("Idempotency-Key", "client-value")
		}
		_, _, err = h.sendUpstream(h.Client, req, []byte("{}"), time.Second)
		if !errors.Is(err, io.EOF) || hits.Load() != int32(i+1) {
			t.Fatalf("断连 %v，收到 %d 次 POST", err, hits.Load())
		}
	}
}

type failWriteConn struct {
	net.Conn
	fail *atomic.Bool
}

func (c failWriteConn) Write(p []byte) (int, error) {
	if c.fail.Swap(false) {
		return 0, io.ErrClosedPipe
	}
	return c.Conn.Write(p)
}

func TestUploadNativeZeroWriteRetry(t *testing.T) {
	var hits, dials atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			hits.Add(1)
			if got, err := io.ReadAll(r.Body); err != nil || string(got) != "{}" {
				t.Errorf("正文 %q %v", got, err)
			}
		}
	}))
	defer server.Close()
	h := NewHandler(nil)
	var fail atomic.Bool
	h.Client.Transport.(*http.Transport).DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		dials.Add(1)
		conn, err := new(net.Dialer).DialContext(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		return failWriteConn{conn, &fail}, nil
	}
	warm, err := h.Client.Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	warm.Body.Close()
	fail.Store(true)
	req, _ := http.NewRequestWithContext(t.Context(), "POST", server.URL, nil)
	resp, _, err := h.sendUpstream(h.Client, req, []byte("{}"), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if hits.Load() != 1 || dials.Load() != 2 {
		t.Fatalf("拨号 %d，收到 %d 次 POST", dials.Load(), hits.Load())
	}
}

func TestSlowUploadTransport(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := NewHandler(nil)
		body := make([]byte, largeUpload)
		normal, slow := 0, 0
		lost := errors.New("http2: client connection lost")
		check := func(r *http.Request) {
			if _, ok := r.Header["X-Idempotency-Key"]; ok {
				t.Error("出站请求带有额外的幂等标记")
			}
		}
		h.Client.Transport = probeAttemptTransport(func(r *http.Request) (*http.Response, error) {
			check(r)
			normal++
			if normal == 1 {
				r.Body.Read(make([]byte, 1))
				return nil, lost
			}
			return chatResponse(nil), nil
		})
		upload := &http.Client{Transport: probeAttemptTransport(func(r *http.Request) (*http.Response, error) {
			check(r)
			slow++
			if got, err := io.ReadAll(r.Body); err != nil || !bytes.Equal(got, body) {
				t.Error("重发的正文不完整")
			}
			return chatResponse(nil), nil
		})}
		h.proxies.uploads = map[*http.Client]*http.Client{h.Client: upload}
		send := func(host string, data []byte) {
			req, _ := http.NewRequestWithContext(t.Context(), "POST", "https://"+host, nil)
			resp, _, err := h.sendUpstream(h.Client, req, data, time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
		}
		send("example.invalid", body)
		send("example.invalid", body)
		send("example.invalid", body[:largeUpload-1])
		send("other.invalid", body)
		time.Sleep(slowUploadTTL)
		send("example.invalid", body)
		if normal != 4 || slow != 2 {
			t.Fatalf("普通 %d，慢上传 %d", normal, slow)
		}
	})
}

func TestSlowUploadProxyAndPing(t *testing.T) {
	h := NewHandler(nil)
	for _, proxy := range []string{"", "http://proxy.invalid:8080"} {
		base := h.clientFor(proxy)
		slow := h.proxies.uploadClient(base, "example.invalid", true)
		if slow == base || slow != h.proxies.uploadClient(base, "example.invalid", false) {
			t.Fatal("慢上传连接池未独立复用")
		}
		tr := slow.Transport.(*http.Transport)
		if tr.HTTP2.SendPingTimeout != 0 || tr.HTTP2.WriteByteTimeout != time.Minute || base.Transport.(*http.Transport).HTTP2.SendPingTimeout == 0 {
			t.Fatal("心跳或写超时配置错误")
		}
		if proxy != "" {
			u, err := tr.Proxy(nil)
			if err != nil || u.String() != proxy {
				t.Fatalf("代理 %v %v", u, err)
			}
		}
	}
}

func TestUploadLostAfterBodyOrHeaders(t *testing.T) {
	for _, mode := range []string{"complete", "response", "small", "reset"} {
		t.Run(mode, func(t *testing.T) {
			h := NewHandler(nil)
			hits := 0
			h.Client.Transport = probeAttemptTransport(func(r *http.Request) (*http.Response, error) {
				hits++
				switch mode {
				case "complete":
					r.Body.Read(make([]byte, r.ContentLength))
				case "response":
					httptrace.ContextClientTrace(r.Context()).GotFirstResponseByte()
				case "reset":
					return nil, errors.New("connection reset by peer")
				}
				return nil, errors.New("http2: client connection lost")
			})
			req, _ := http.NewRequestWithContext(t.Context(), "POST", "https://example.invalid", nil)
			body := make([]byte, largeUpload)
			if mode == "small" {
				body = body[:largeUpload-1]
			}
			_, _, err := h.sendUpstream(h.Client, req, body, time.Second)
			if err == nil || hits != 1 || len(h.proxies.slowUntil) != 0 {
				t.Fatalf("错误 %v，发送 %d 次", err, hits)
			}
		})
	}
}

type regionTransport struct {
	probeAttemptTransport
	closed int
}

func (tr *regionTransport) CloseIdleConnections() { tr.closed++ }

func TestRegionFresh(t *testing.T) {
	for _, tc := range []struct {
		code   int
		msg    string
		closed int
	}{
		{403, "UNSUPPORTED_COUNTRY_REGION_TERRITORY", 1}, {400, "Not available in your country", 1},
		{400, "not available in your region", 1}, {403, "region not supported", 1},
		{403, "Country, Region, or Territory Not Supported", 1}, {403, "invalid key", 0}, {400, "invalid parameter", 0},
	} {
		t.Run(tc.msg, func(t *testing.T) {
			h := NewHandler(nil)
			tr := &regionTransport{probeAttemptTransport: func(r *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: tc.code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(tc.msg))}, nil
			}}
			h.Client.Transport = tr
			c := runKeyAttempt(t.Context(), h, []store.Route{{ChannelID: 1, KeyID: 1, BaseURL: "https://example.invalid"}})
			if tr.closed != tc.closed || c.log.HTTPStatus != tc.code || h.Keys.Usable(1) != (tc.code == 400) {
				t.Fatalf("清理 %d 次，响应 %d，key %+v", tr.closed, c.log.HTTPStatus, h.Keys.Status(1))
			}
		})
	}
}
