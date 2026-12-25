package relay

import (
	"container/list"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
	"syscall"
	"time"
)

const bodyChunkSize = 64 << 10

type bodyChunk [bodyChunkSize]byte

var bodyChunks = sync.Pool{New: func() any { return new(bodyChunk) }}
var errBodyBusy = errors.New("网关正在处理大量请求，请稍后重试")

type bodyGate struct {
	mu           sync.Mutex
	budget, used int64
	queue        list.List
}

func newBodyGate(budget int) *bodyGate {
	return &bodyGate{budget: int64(budget)}
}

type bodyWaiter struct {
	bytes int64
	ready chan struct{}
}

func (g *bodyGate) admitLocked() {
	for g.queue.Len() > 0 {
		e := g.queue.Front()
		w := e.Value.(*bodyWaiter)
		if g.used+w.bytes > g.budget {
			return
		}
		g.queue.Remove(e)
		g.used += w.bytes
		close(w.ready)
	}
}

var requestBodies = newBodyGate(instanceLimits.bodies)

type bodyLease struct {
	gate *bodyGate
	held int64
	wait time.Duration
}

func (l *bodyLease) release() {
	g := l.gate
	g.mu.Lock()
	g.used -= l.held
	l.held = 0
	g.admitLocked()
	g.mu.Unlock()
}

// 新请求按到达顺序排队。已开始的上传优先读完，否则队首独占请求会等着它释放配额，互相阻塞。
func (l *bodyLease) reserve(ctx context.Context, size int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	g := l.gate
	add := min(size, g.budget) - l.held
	if add <= 0 {
		return nil
	}
	g.mu.Lock()
	if (l.held > 0 || g.queue.Len() == 0) && g.used+add <= g.budget {
		g.used += add
		l.held += add
		g.mu.Unlock()
		return nil
	}
	w := &bodyWaiter{bytes: add, ready: make(chan struct{})}
	var e *list.Element
	if l.held > 0 {
		e = g.queue.PushFront(w)
	} else {
		e = g.queue.PushBack(w)
	}
	g.mu.Unlock()
	start := time.Now()
	wait, cancel := context.WithTimeout(ctx, l.wait)
	defer cancel()
	select {
	case <-w.ready:
		l.wait -= time.Since(start)
		l.held += add
		return ctx.Err()
	case <-wait.Done():
		g.mu.Lock()
		select {
		case <-w.ready: // 超时和放行同时发生，退还刚分配的份额。
			g.used -= add
		default:
			g.queue.Remove(e)
		}
		g.admitLocked()
		g.mu.Unlock()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errBodyBusy
	}
}

type idleBody struct {
	io.Reader
	rc   *http.ResponseController
	idle time.Duration
}

func (b idleBody) Read(p []byte) (int, error) {
	n, err := b.Reader.Read(p)
	if n > 0 && err == nil {
		b.rc.SetReadDeadline(time.Now().Add(b.idle))
	}
	return n, err
}

func (l *bodyLease) read(w http.ResponseWriter, r *http.Request, idle time.Duration) ([]byte, error) {
	if r.ContentLength > maxRequestBody {
		return nil, &http.MaxBytesError{Limit: maxRequestBody}
	}
	if err := l.reserve(r.Context(), max(r.ContentLength, bodyChunkSize)); err != nil {
		return nil, err
	}
	rc := http.NewResponseController(w)
	rc.SetReadDeadline(time.Now().Add(idle))
	reader := idleBody{http.MaxBytesReader(w, r.Body, maxRequestBody), rc, idle}
	var chunks []*bodyChunk
	defer func() {
		// 大包读完只回收前四块，避免一次上传让池里长期留着几十 MiB。
		for _, chunk := range chunks[:min(4, len(chunks))] {
			bodyChunks.Put(chunk)
		}
	}()
	total := 0
read:
	for {
		if total == maxRequestBody {
			var extra [1]byte
			_, err := reader.Read(extra[:])
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, err
			}
			continue
		}
		if r.ContentLength > 0 && int64(total) == r.ContentLength {
			break
		}
		if r.ContentLength <= 0 {
			if err := l.reserve(r.Context(), int64(total+bodyChunkSize)); err != nil {
				return nil, err
			}
		}
		chunk := bodyChunks.Get().(*bodyChunk)
		chunks = append(chunks, chunk)
		for buf := chunk[:]; len(buf) > 0; {
			n, err := reader.Read(buf)
			total += n
			buf = buf[n:]
			if err == io.EOF {
				if r.ContentLength > int64(total) {
					return nil, io.ErrUnexpectedEOF
				}
				break read
			}
			if err != nil {
				return nil, err
			}
		}
	}
	rc.SetReadDeadline(time.Time{})
	body := make([]byte, total)
	for i, chunk := range chunks {
		copy(body[i*bodyChunkSize:], chunk[:])
	}
	return body, nil
}

func (c *call) uploadError(w http.ResponseWriter, r *http.Request, err error) {
	cancelled := r.Context().Err() != nil
	w.Header().Set("Connection", "close")
	http.NewResponseController(w).SetReadDeadline(time.Now().Add(-time.Second))
	r.Body.Close()

	var tooLarge *http.MaxBytesError
	var timeout net.Error
	switch {
	case errors.As(err, &tooLarge):
		c.reject(w, http.StatusRequestEntityTooLarge, "请求体超过 32 MiB，请缩小请求后重试")
	case errors.Is(err, errBodyBusy):
		c.reject(w, http.StatusServiceUnavailable, err.Error())
	case errors.As(err, &timeout) && timeout.Timeout() && !(cancelled && errors.Is(err, context.DeadlineExceeded)):
		c.reject(w, http.StatusRequestTimeout, "上传请求超时，请重新发送")
	case cancelled || errors.Is(err, context.Canceled) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, syscall.ECONNRESET) || errors.Is(err, net.ErrClosed):
		c.log.Status, c.log.CancelReason = "client_cancelled", "before_upstream"
	default:
		c.reject(w, http.StatusBadRequest, "请求体读取失败，请重新发送")
	}
}
