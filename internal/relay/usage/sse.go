package usage

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"sync"
)

const (
	MaxSSELine  = 4 << 20
	MaxSSEEvent = 8 << 20
)

var ErrSSEEventTooLarge = errors.New("上游事件或单行超过大小限制")
var sseBuffers = sync.Pool{New: func() any { return bufio.NewReaderSize(nil, 64<<10) }}

// Event 是一个 SSE 事件：Raw 是原样的字节（含结尾空行），Data 是拼接后的 data 内容。
type Event struct {
	Raw  []byte
	Data []byte
}

// SSEReader 按事件读取 SSE 流，保留原始字节以便原样转发。
// 兼容 "data:" 后有无空格两种写法，兼容 \r\n 换行。
type SSEReader struct {
	r                           *bufio.Reader
	MaxLineBytes, MaxEventBytes int
}

func NewSSEReader(r io.Reader) *SSEReader {
	buf := sseBuffers.Get().(*bufio.Reader)
	buf.Reset(r)
	return &SSEReader{r: buf, MaxLineBytes: MaxSSELine, MaxEventBytes: MaxSSEEvent}
}

// Close 只归还读缓冲，不关闭底层响应体。
func (s *SSEReader) Close() {
	if s.r != nil {
		s.r.Reset(nil)
		sseBuffers.Put(s.r)
		s.r = nil
	}
}

// Next 返回下一个事件；流结束时返回 io.EOF（结尾没有空行的最后一个事件也会先返回）。
func (s *SSEReader) Next() (*Event, error) {
	if s.r == nil {
		return nil, io.EOF
	}
	var raw, data []byte
	hasData := false
	start := 0
	for {
		fragment, err := s.r.ReadSlice('\n')
		if len(raw)+len(fragment) > s.MaxEventBytes || len(raw)-start+len(fragment) > s.MaxLineBytes {
			s.Close()
			return nil, ErrSSEEventTooLarge
		}
		raw = append(raw, fragment...)
		if err == bufio.ErrBufferFull {
			continue
		}
		if err != nil {
			s.Close()
			if err != io.EOF || len(bytes.TrimSpace(raw)) == 0 {
				return nil, err
			}
		}
		line := bytes.TrimRight(raw[start:], "\r\n")
		if len(line) == 0 {
			if start == 0 && err == nil {
				raw = raw[:0]
				continue
			}
			return &Event{Raw: raw, Data: data}, nil
		}
		if after, ok := bytes.CutPrefix(line, []byte("data:")); ok {
			after = bytes.TrimPrefix(after, []byte(" "))
			if hasData {
				data = append(data, '\n')
			}
			data = append(data, after...)
			hasData = true
		}
		if err == io.EOF {
			return &Event{Raw: raw, Data: data}, nil
		}
		start = len(raw)
	}
}
