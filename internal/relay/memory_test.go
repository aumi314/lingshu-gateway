package relay

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aumi314/lingshu/internal/relay/usage"
)

func TestInstanceLimits(t *testing.T) {
	root := t.TempDir()
	write := func(name, value string) {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("memory.max", "max\n")
	write("system.slice/gateway.service/memory.max", "201326592\n")
	write("system.slice/memory.high", "536870912")
	write("memory/test/memory.limit_in_bytes", "536870912")
	for _, tc := range []struct {
		group   string
		goLimit int64
		want    memoryLimits
	}{
		{"0::/system.slice/gateway.service\n", math.MaxInt64, memoryLimits{24 << 20, 8 << 20, 32 << 20}},
		{"0::/system.slice/other", math.MaxInt64, memoryLimits{96 << 20, 24 << 20, 128 << 20}},
		{"5:memory:/test", math.MaxInt64, memoryLimits{96 << 20, 24 << 20, 128 << 20}},
		{"5:memory:/test", 192 << 20, memoryLimits{24 << 20, 8 << 20, 32 << 20}},
		{"", 1024 << 20, memoryLimits{128 << 20, 32 << 20, 192 << 20}},
		{"", math.MaxInt64, memoryLimits{24 << 20, 8 << 20, 32 << 20}},
	} {
		if got := limitsForMemory(cgroupMemory(root, tc.group, tc.goLimit)); got != tc.want {
			t.Fatalf("%q: %+v", tc.group, got)
		}
	}
}

func TestHistoryAdmissionBeforeCopy(t *testing.T) {
	for _, memory := range []int64{192 << 20, 512 << 20} {
		limits := limitsForMemory(memory)
		history := newWSHistoryStore(limits.history)
		history.maxEntry = limits.entry
		history.put(1, "too-large", []json.RawMessage{make([]byte, limits.entry+1)}, nil)
		if len(history.items) != 0 || len(history.pool) != 0 || history.size != 0 {
			t.Fatal("超单条上限的历史进了缓存")
		}
	}
	const node = 1024
	history := newWSHistoryStore(wsHistoryEntryOverhead + 2*(node+wsHistoryBlobOverhead))
	a := bytes.Repeat([]byte("a"), node)
	b := bytes.Repeat([]byte("b"), node)
	history.put(1, "old", []json.RawMessage{a, b}, nil)
	old := history.items["old"].input[0]
	history.put(1, "over-budget", []json.RawMessage{make([]byte, history.max-wsHistoryEntryOverhead)}, nil)
	if len(history.items) != 1 || history.items["old"] == nil {
		t.Fatal("超总上限的条目挤掉了已有历史")
	}
	history.put(1, "new", []json.RawMessage{a, bytes.Repeat([]byte("c"), node)}, nil)
	if history.items["old"] != nil || history.items["new"].input[0] != old || old.refs != 1 || history.size != history.max || len(history.pool) != 2 {
		t.Fatal("淘汰前未保留共享节点或容量记账错误")
	}
	history.remove([]string{"new"})
	if len(history.pool) != 0 || history.size != 0 {
		t.Fatal("淘汰后共享节点没有释放")
	}
}

func TestWSCompleteEventLimit(t *testing.T) {
	data := []byte(":" + strings.Repeat("x", usage.MaxSSEEvent-3) + "\n\n")
	for _, split := range []int{0, 1024} {
		w := newWSResponseWriter(nil, t.Context(), nil)
		w.Header().Set("Content-Type", "text/event-stream")
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data[:split]); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(append([]byte(":"), data[split:]...)); !errors.Is(err, usage.ErrSSEEventTooLarge) || len(w.buf) > 0 {
			t.Fatalf("超限事件未丢弃 %v", err)
		}
	}
}
