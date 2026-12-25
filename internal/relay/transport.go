package relay

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	largeUpload   = 64 << 10
	slowUploadTTL = 30 * time.Minute
)

// 每个代理各建全新的 Transport，避免克隆用过的 Transport 时带上已协商的 HTTP/2 设置。
func newTransport(proxy func(*http.Request) (*url.URL, error)) *http.Transport {
	return &http.Transport{
		Proxy:               proxy,
		IdleConnTimeout:     90 * time.Second,
		MaxIdleConnsPerHost: 32,
		HTTP2: &http.HTTP2Config{
			WriteByteTimeout: 60 * time.Second,
			SendPingTimeout:  60 * time.Second,
			PingTimeout:      20 * time.Second,
		},
	}
}

var errUploadStalled = errors.New("上游请求体发送停滞")

// 交出最后一批字节与判定卡死必须互斥。即使传输层没有再调用一次 Read，
// 也不能把已交完的正文误判成可以重发。
type stallGuard struct {
	mu                          sync.Mutex
	remaining                   []byte
	uploading, bodyDone         bool
	gotResponse, stopped        bool
	conn                        net.Conn
	reusedHTTP1, rewound        bool
	cancel                      context.CancelCauseFunc
	timer                       *time.Timer
	deadline                    time.Time
	stallTimeout, headerTimeout time.Duration
}

func (g *stallGuard) gotConn(info httptrace.GotConnInfo) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.stopped {
		return
	}
	g.conn = info.Conn
	g.reusedHTTP1 = info.Reused
	if conn, ok := info.Conn.(*tls.Conn); ok && conn.ConnectionState().NegotiatedProtocol == "h2" {
		g.reusedHTTP1 = false
	}
	g.startUpload()
}

func (g *stallGuard) startUpload() {
	g.deadline = time.Now().Add(g.stallTimeout)
	if !g.uploading {
		g.uploading = true
		g.timer.Reset(g.stallTimeout)
	}
}

func (g *stallGuard) firstByte() {
	g.mu.Lock()
	g.gotResponse = true
	g.mu.Unlock()
}

func (g *stallGuard) Read(p []byte) (int, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.stopped {
		return 0, io.ErrClosedPipe
	}
	n := copy(p, g.remaining)
	g.remaining = g.remaining[n:]
	if len(g.remaining) == 0 {
		g.bodyDone = true
		g.deadline = time.Now().Add(g.headerTimeout)
		g.timer.Reset(g.headerTimeout)
		return n, io.EOF
	}
	g.startUpload()
	return n, nil
}

// 拨号和等响应头沿用原时限，上传中按最后一次进展计时。
func (g *stallGuard) expire() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.stopped {
		return
	}
	if left := time.Until(g.deadline); left > 0 {
		g.timer.Reset(left)
		return
	}
	g.stopped = true
	if g.uploading && !g.bodyDone && !g.gotResponse {
		g.cancel(errUploadStalled)
		// 关完再允许重试，否则 HTTP/2 连接池可能再次选中这条坏连接。
		if g.conn != nil {
			g.conn.Close()
		}
		return
	}
	g.cancel(context.DeadlineExceeded)
}

// 对没有幂等头的 POST，Go 只在复用的 HTTP/1 连接零字节写出时自动回卷。
// 不为读响应失败、重定向或 HTTP/2 的隐式重发提供第二份正文。
func (g *stallGuard) rewind(body []byte) (io.ReadCloser, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.reusedHTTP1 || g.gotResponse || g.stopped || g.rewound {
		return nil, errors.New("上游请求不可重发")
	}
	g.rewound = true
	g.remaining, g.bodyDone = body, false
	g.conn, g.uploading = nil, false
	g.deadline = time.Now().Add(g.headerTimeout)
	return io.NopCloser(g), nil
}

// 关闭连接后，HTTP/2 读循环可能还没从池中移除它。卡死后的唯一一次补发独立拨号。
func freshUploadClient(base *http.Client) *http.Client {
	tr, ok := base.Transport.(*http.Transport)
	if !ok {
		base.CloseIdleConnections()
		return base
	}
	fresh := newTransport(tr.Proxy)
	fresh.DialContext = tr.DialContext
	fresh.TLSClientConfig = tr.TLSClientConfig.Clone()
	fresh.ForceAttemptHTTP2 = true
	fresh.HTTP2 = tr.HTTP2
	fresh.DisableKeepAlives = true
	return &http.Client{Transport: fresh, Timeout: base.Timeout, CheckRedirect: base.CheckRedirect, Jar: base.Jar}
}

func (h *Handler) sendUpstream(base *http.Client, req *http.Request, body []byte, timeout time.Duration) (*http.Response, *http.Client, error) {
	client := base
	host := strings.ToLower(req.URL.Host)
	if len(body) >= largeUpload {
		client = h.proxies.uploadClient(base, host, false)
	}
	for retry := false; ; retry = true {
		g := &stallGuard{remaining: body, stallTimeout: h.uploadStallTimeout, headerTimeout: timeout}
		ctx, cancel := context.WithCancelCause(req.Context())
		g.cancel = cancel
		trace := &httptrace.ClientTrace{GotConn: g.gotConn, GotFirstResponseByte: g.firstByte}
		out := req.WithContext(httptrace.WithClientTrace(ctx, trace))
		out.Body, out.ContentLength = io.NopCloser(g), int64(len(body))
		out.GetBody = nil
		_, idem := out.Header["Idempotency-Key"]
		_, xidem := out.Header["X-Idempotency-Key"]
		if !retry && !idem && !xidem {
			out.GetBody = func() (io.ReadCloser, error) { return g.rewind(body) }
		}
		g.mu.Lock()
		g.deadline = time.Now().Add(timeout)
		g.timer = time.AfterFunc(timeout, g.expire)
		g.mu.Unlock()
		resp, err := client.Do(out)
		g.mu.Lock()
		g.stopped = true
		g.timer.Stop()
		incomplete := !g.bodyDone && !g.gotResponse && resp == nil
		rewound := g.rewound
		g.mu.Unlock()
		if cause := context.Cause(ctx); cause != nil && req.Context().Err() == nil {
			if resp != nil {
				resp.Body.Close()
			}
			err = cause
		}
		if err == nil {
			return resp, client, nil // 响应体沿用 attempt 的上下文，读完后一起取消
		}
		cancel(err)
		if !incomplete || req.Context().Err() != nil {
			return nil, client, err
		}
		if len(body) >= largeUpload && strings.Contains(err.Error(), "http2: client connection lost") {
			client = h.proxies.uploadClient(base, host, true)
		} else if !errors.Is(err, errUploadStalled) {
			return nil, client, err
		}
		if retry || rewound {
			return nil, client, err
		}
		if errors.Is(err, errUploadStalled) {
			client = freshUploadClient(client)
		} else {
			client.CloseIdleConnections()
		}
	}
}

func regionFresh(raw []byte) bool {
	msg := strings.ToLower(string(raw))
	for _, phrase := range []string{"unsupported_country_region_territory", "not available in your country", "not available in your region", "region not supported", "country, region, or territory not supported"} {
		if strings.Contains(msg, phrase) {
			return true
		}
	}
	return false
}
