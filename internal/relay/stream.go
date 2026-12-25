package relay

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/aumi314/lingshu/internal/relay/usage"
)

const maxResponseBody = 32 << 20

var errResponseTooLarge = errors.New("上游响应超过 32 MiB")
var errStreamIdle = errors.New("等待上游数据事件超时")

func readResponseBody(r io.Reader) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r, maxResponseBody+1))
	if len(body) > maxResponseBody {
		return nil, errResponseTooLarge
	}
	return body, err
}

type upstreamStream struct {
	reader   *usage.SSEReader
	timer    *time.Timer
	idle     time.Duration
	timedOut atomic.Bool
}

func (h *Handler) upstreamStream(body io.ReadCloser) *upstreamStream {
	// 只中止上游读取，客户端的 context 仍用于判断是否主动断开。
	s := &upstreamStream{
		reader: usage.NewSSEReader(body),
		idle:   h.streamIdle,
	}
	s.timer = time.AfterFunc(h.streamIdle, func() {
		s.timedOut.Store(true)
		body.Close()
	})
	return s
}

func (s *upstreamStream) Close() {
	s.timer.Stop()
	s.reader.Close()
}

// isKeepaliveEvent 识别仅保活的心跳事件（如 Anthropic 的 {"type":"ping"}），避免无限续命。
func isKeepaliveEvent(data []byte) bool {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return true
	}
	if !bytes.Contains(trimmed, []byte(`"ping"`)) {
		return false
	}
	var ev struct {
		Type string `json:"type"`
	}
	return json.Unmarshal(trimmed, &ev) == nil && ev.Type == "ping"
}

func (s *upstreamStream) Next() (*usage.Event, error) {
	ev, err := s.reader.Next()
	if err != nil {
		s.timer.Stop()
		if s.timedOut.Load() {
			return nil, errStreamIdle
		}
		return nil, err
	}
	if !isKeepaliveEvent(ev.Data) {
		if s.timedOut.Load() {
			s.timer.Stop()
			return nil, errStreamIdle
		}
		s.timer.Reset(s.idle)
	}
	return ev, nil
}

// attemptWriter 记录第一次提交。即便写入或 Flush 报错，也不能重放请求。
type attemptWriter struct {
	http.ResponseWriter
	committed bool
}

func (w *attemptWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *attemptWriter) WriteHeader(status int) {
	w.committed = true
	w.ResponseWriter.WriteHeader(status)
}

func (w *attemptWriter) Write(data []byte) (int, error) {
	w.committed = true
	return w.ResponseWriter.Write(data)
}

func (w *attemptWriter) FlushError() error {
	w.committed = true
	return http.NewResponseController(w.ResponseWriter).Flush()
}

func (h *Handler) writeEvent(w http.ResponseWriter, data []byte) error {
	rc := http.NewResponseController(w)
	rc.SetWriteDeadline(time.Now().Add(h.streamWrite))
	defer rc.SetWriteDeadline(time.Time{})
	n, err := w.Write(data)
	if err != nil {
		return err
	}
	if n != len(data) {
		return io.ErrShortWrite
	}
	return rc.Flush()
}
