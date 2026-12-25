package relay

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/aumi314/lingshu/internal/relay/usage"
)

// 只保留一个未闭合调用。并行、过大或身份不明的项交由上游原样结束。
const maxPendingTool = 1 << 20

type responseToolTidy struct {
	item      map[string]json.RawMessage
	id, kind  string
	index     int
	input     strings.Builder
	inputDone bool
	offset    int64
}

type toolEvent struct {
	Type      string          `json:"type"`
	Index     *int            `json:"output_index"`
	ID        string          `json:"item_id"`
	Sequence  *int64          `json:"sequence_number"`
	Item      json.RawMessage `json:"item"`
	Delta     string          `json:"delta"`
	Arguments *string         `json:"arguments"`
	Input     *string         `json:"input"`
	Response  struct {
		Status     string            `json:"status"`
		Error      json.RawMessage   `json:"error"`
		Incomplete json.RawMessage   `json:"incomplete_details"`
		Output     []json.RawMessage `json:"output"`
	} `json:"response"`
}

type toolItem struct {
	Type      string  `json:"type"`
	ID        string  `json:"id"`
	Status    string  `json:"status"`
	Arguments *string `json:"arguments"`
	Input     *string `json:"input"`
}

func (t *responseToolTidy) forward(ev *usage.Event) []byte {
	var e toolEvent
	if json.Unmarshal(ev.Data, &e) != nil {
		if len(ev.Data) > 0 {
			t.item = nil
		}
		return ev.Raw
	}
	switch e.Type {
	case "response.output_item.added":
		var item toolItem
		if len(e.Item) > maxPendingTool || json.Unmarshal(e.Item, &item) != nil || item.Type != "function_call" && item.Type != "custom_tool_call" {
			break
		}
		if t.item != nil || e.Index == nil || *e.Index < 0 || item.ID == "" {
			t.item = nil
			break
		}
		t.id, t.kind, t.index = item.ID, item.Type, *e.Index
		t.input.Reset()
		t.inputDone = false
		_ = json.Unmarshal(e.Item, &t.item)
		if item.Arguments != nil {
			t.input.WriteString(*item.Arguments)
		} else if item.Input != nil {
			t.input.WriteString(*item.Input)
		}
	case "response.output_item.done":
		if e.Index == nil || *e.Index == t.index {
			t.item = nil
			t.input.Reset()
		}
	case "response.function_call_arguments.delta", "response.custom_tool_call_input.delta", "response.function_call_arguments.done", "response.custom_tool_call_input.done":
		if t.item == nil || e.Index != nil && *e.Index != t.index {
			break
		}
		if e.ID != "" && e.ID != t.id {
			t.item = nil
			break
		}
		if e.Index == nil && e.ID == "" || !strings.HasPrefix(e.Type, "response."+t.kind+"_") || t.inputDone {
			t.item = nil
			break
		}
		if strings.HasSuffix(e.Type, ".done") {
			t.inputDone = true
			value := e.Arguments
			if t.kind == "custom_tool_call" {
				value = e.Input
			}
			if value != nil {
				t.input.Reset()
				e.Delta = *value
			}
		}
		if t.input.Len()+len(e.Delta) > maxPendingTool {
			t.item = nil
			t.input.Reset()
			break
		}
		t.input.WriteString(e.Delta)
	case "response.incomplete", "response.failed", "error":
		t.item = nil
		t.input.Reset()
	case "response.completed":
		if t.item != nil {
			raw := t.closeTool(ev, e)
			t.item = nil
			t.input.Reset()
			if raw != nil {
				return raw
			}
		}
	}
	if t.offset != 0 && e.Sequence != nil {
		return shiftSequence(ev, *e.Sequence+t.offset)
	}
	return ev.Raw
}

func (t *responseToolTidy) closeTool(ev *usage.Event, e toolEvent) []byte {
	r := e.Response
	if r.Status != "completed" || r.Error != nil && string(r.Error) != "null" || r.Incomplete != nil && string(r.Incomplete) != "null" {
		return nil
	}
	var final toolItem
	if len(r.Output) > t.index {
		raw := r.Output[t.index]
		if len(raw) > maxPendingTool || json.Unmarshal(raw, &final) != nil {
			return nil
		}
		if final.ID != "" && final.ID != t.id || final.Type != t.kind || final.Status != "" && final.Status != "completed" {
			return nil
		}
		_ = json.Unmarshal(raw, &t.item)
	}
	value := t.input.String()
	field, event, full := "arguments", "response.function_call_arguments.done", final.Arguments
	if t.kind == "custom_tool_call" {
		if !t.inputDone && final.Status != "completed" {
			return nil
		}
		field, event, full = "input", "response.custom_tool_call_input.done", final.Input
	}
	if full != nil {
		if value != "" && value != *full {
			return nil
		}
		value = *full
	}
	if t.kind == "function_call" && (!strings.HasPrefix(strings.TrimSpace(value), "{") || !json.Valid([]byte(value))) {
		return nil
	}
	t.item[field], _ = json.Marshal(value)
	t.item["status"] = json.RawMessage(`"completed"`)
	var out []byte
	emit := func(kind string, obj map[string]any) {
		obj["type"] = kind
		obj["output_index"] = t.index
		if e.Sequence != nil {
			obj["sequence_number"] = *e.Sequence + t.offset
			t.offset++
		}
		data, _ := json.Marshal(obj)
		out = fmt.Appendf(out, "event: %s\ndata: %s\n\n", kind, data)
	}
	if !t.inputDone {
		emit(event, map[string]any{"item_id": t.id, field: value})
	}
	emit("response.output_item.done", map[string]any{"item": t.item})
	if e.Sequence != nil {
		return append(out, shiftSequence(ev, *e.Sequence+t.offset)...)
	}
	return append(out, ev.Raw...)
}

func shiftSequence(ev *usage.Event, n int64) []byte {
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(ev.Data, &fields)
	fields["sequence_number"], _ = json.Marshal(n)
	data, _ := json.Marshal(fields)
	// 多行 data 合为一行，保留原事件名、注释和其他 SSE 字段。
	var out []byte
	for line := range bytes.SplitAfterSeq(ev.Raw, []byte("\n")) {
		if !bytes.HasPrefix(line, []byte("data:")) {
			out = append(out, line...)
			continue
		}
		if data != nil {
			out = fmt.Appendf(out, "data: %s\n", data)
			data = nil
		}
	}
	return out
}
