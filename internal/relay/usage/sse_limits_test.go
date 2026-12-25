package usage

import (
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

func TestSSELimits(t *testing.T) {
	for _, tc := range []struct {
		name, body  string
		line, event int
		want        string
	}{
		{"line", strings.Repeat("a", MaxSSELine+1), MaxSSELine, MaxSSEEvent, ""},
		{"event", strings.Repeat("data: a\n", 8) + "\n", 8, 64, ""},
		{"exact", "data: a\ndata: b\n\n", 8, 17, "a\nb"},
		{"fragmented", "data: " + strings.Repeat("b", 150000) + "\r\n\r\n", 160000, 160000, strings.Repeat("b", 150000)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var source io.Reader = strings.NewReader(tc.body)
			if tc.name == "fragmented" {
				source = iotest.HalfReader(source)
			}
			reader := NewSSEReader(source)
			defer reader.Close()
			reader.MaxLineBytes, reader.MaxEventBytes = tc.line, tc.event
			ev, err := reader.Next()
			if tc.want == "" {
				if !errors.Is(err, ErrSSEEventTooLarge) {
					t.Fatalf("超限错误 = %v", err)
				}
			} else if err != nil || string(ev.Raw) != tc.body || string(ev.Data) != tc.want {
				t.Fatalf("事件还原错误 %v", err)
			}
			if _, err := reader.Next(); err != io.EOF || reader.r != nil {
				t.Fatalf("未归还读缓冲 %v", err)
			}
		})
	}
}
