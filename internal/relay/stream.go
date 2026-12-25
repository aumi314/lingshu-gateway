package relay

import (
	"bytes"
	"errors"
	"io"
	"net/http"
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
	reader *usage.SSEReader
	timer  *time.Timer
	idle   time.Duration
}

func (h *Handler) upstreamStream(body io.ReadCloser) *upstreamStream {
	// 只中止上游读取，客户端的 context 仍用于判断是否主动断开。
	return &upstreamStream{
		reader: usage.NewSSEReader(body),
		idle:   h.streamIdle,
		timer:  time.AfterFunc(h.streamIdle, func() { body.Close() }),
	}
}

func (s *upstreamStream) Close() {
	s.timer.Stop()
	s.reader.Close()
}

func (s *upstreamStream) Next() (*usage.Event, error) {
	ev, err := s.reader.Next()
	if err != nil {
		if !s.timer.Stop() {
			return nil, errStreamIdle
		}
		return nil, err
	}
	if len(bytes.TrimSpace(ev.Data)) > 0 {
		if !s.timer.Reset(s.idle) {
			s.timer.Stop()
			return nil, errStreamIdle
		}
	}
	return ev, nil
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
