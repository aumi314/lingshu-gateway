package relay

import (
	"encoding/json"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aumi314/lingshu/internal/relay/usage"
	"github.com/aumi314/lingshu/internal/store"
)

func TestNativeResponseToolRepair(t *testing.T) {
	added := `{"type":"response.output_item.added","sequence_number":1,"output_index":0,"item":{"id":"f1","type":"function_call","call_id":"c1","name":"weather","arguments":""}}`
	args := `{"type":"response.function_call_arguments.delta","sequence_number":2,"output_index":0,"item_id":"f1","delta":"{\"a\":1}"}`
	completed := `{"type":"response.completed","sequence_number":3,"response":{"status":"completed","output":[]}}`
	tail := `{"type":"response.metrics","sequence_number":4}`
	h := NewHandler(nil)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/v1/responses", nil)
	c := &call{proto: usage.Responses, tracker: usage.NewTracker(usage.Responses)}
	resp := openCodeResponse(openCodeStream(added, args, completed, tail))
	if f := h.relayStream(w, req, c, store.Route{}, resp, false); f != nil || c.log.Status != "success" {
		t.Fatal(f, c.log.Status)
	}
	reader := usage.NewSSEReader(w.Body)
	defer reader.Close()
	for i, typ := range []string{"response.output_item.added", "response.function_call_arguments.delta", "response.function_call_arguments.done", "response.output_item.done", "response.completed", "response.metrics"} {
		ev, err := reader.Next()
		if err != nil {
			t.Fatal(err)
		}
		var event struct {
			Type     string   `json:"type"`
			Sequence int      `json:"sequence_number"`
			Item     toolItem `json:"item"`
		}
		if json.Unmarshal(ev.Data, &event) != nil || event.Type != typ || event.Sequence != i+1 {
			t.Fatalf("事件 %d %s", i, ev.Data)
		}
		if i == 3 && (event.Item.Status != "completed" || event.Item.ID != "f1" || event.Item.Arguments == nil || *event.Item.Arguments != `{"a":1}`) {
			t.Fatal(string(ev.Data))
		}
	}
	if _, err := reader.Next(); err != io.EOF {
		t.Fatal(err)
	}
}

func TestToolRepairPreservesWire(t *testing.T) {
	const start = `{"type":"response.output_item.added","output_index":0,"item":{"id":"f","type":"function_call"}}`
	const delta = `{"type":"response.function_call_arguments.delta","output_index":0,"delta":"{}"}`
	const end = `{"type":"response.completed","response":{"status":"completed"}}`
	const closed = `{"type":"response.output_item.done","output_index":0,"item":{"id":"f"}}`
	for _, events := range [][]string{
		{start, delta, closed, end},
		{start, strings.Replace(delta, "{}", "{", 1), end},
		{start, strings.Replace(delta, "{}", "[]", 1), end},
		{start, strings.Replace(delta, "{}", strings.Repeat(" ", maxPendingTool)+"{}", 1), end},
		{start, delta, strings.ReplaceAll(end, "completed", "incomplete")},
		{start, delta, strings.ReplaceAll(end, "completed", "failed")},
		{start, delta, strings.Replace(end, `"status"`, `"incomplete_details":{},"status"`, 1)},
		{start, delta, strings.Replace(end, `"status"`, `"error":{"message":"busy"},"status"`, 1)},
		{start, delta, strings.Replace(start, `"f"`, `"g"`, 1), end},
	} {
		var tidy responseToolTidy
		for _, data := range events {
			raw := "data:" + data + "\r\n\r\n"
			if out := tidy.forward(&usage.Event{Data: []byte(data), Raw: []byte(raw)}); string(out) != raw {
				t.Errorf("误补事件 %s", data[:min(len(data), 120)])
			}
		}
	}
}

func TestCustomToolRequiresConfirmation(t *testing.T) {
	const start = `{"type":"response.output_item.added","output_index":0,"item":{"id":"a","type":"custom_tool_call"}}`
	const delta = `{"type":"response.custom_tool_call_input.delta","item_id":"a","delta":"apply"}`
	const done = `{"type":"response.custom_tool_call_input.done","item_id":"a","input":"apply"}`
	const end = `{"type":"response.completed","response":{"status":"completed"}}`
	const final = `{"type":"response.completed","response":{"status":"completed","output":[{"type":"custom_tool_call","id":"a","status":"completed","input":"apply"}]}}`
	for _, tc := range []struct {
		events              []string
		wantItem, wantInput bool
	}{
		{[]string{start, delta, end}, false, false},
		{[]string{start, delta, done, end}, true, false},
		{[]string{start, delta, final}, true, true},
	} {
		var tidy responseToolTidy
		var got string
		for _, data := range tc.events {
			got = string(tidy.forward(&usage.Event{Data: []byte(data), Raw: []byte("data: " + data + "\n\n")}))
		}
		if strings.Contains(got, "response.output_item.done") != tc.wantItem || strings.Contains(got, "response.custom_tool_call_input.done") != tc.wantInput {
			t.Fatal(got)
		}
	}
}
