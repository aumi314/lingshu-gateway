package relay

import "encoding/json"

// probeEventFields 只取生命周期检查需要的字段。path 对应 SSE data 的点分路径；present 区分缺失和零值。
type probeEventFields struct {
	index, outputIndex   int
	blockType, blockName string
	deltaType            string
	itemType             string
	present              map[string]bool
}

func (f *probeEventFields) load(raw []byte) {
	var top map[string]json.RawMessage
	if json.Unmarshal(raw, &top) != nil {
		return
	}
	f.present = map[string]bool{}
	for key, value := range top {
		if string(value) != "null" {
			f.present[key] = true
		}
	}
	_ = json.Unmarshal(top["index"], &f.index)
	_ = json.Unmarshal(top["output_index"], &f.outputIndex)
	f.loadObject(top, "message", func(obj map[string]json.RawMessage) {
		f.nested(obj, "message", "usage")
	})
	f.loadObject(top, "content_block", func(obj map[string]json.RawMessage) {
		_ = json.Unmarshal(obj["type"], &f.blockType)
		_ = json.Unmarshal(obj["name"], &f.blockName)
		f.nested(obj, "content_block", "id")
	})
	f.loadObject(top, "delta", func(obj map[string]json.RawMessage) {
		_ = json.Unmarshal(obj["type"], &f.deltaType)
		for _, key := range []string{"text", "partial_json", "signature", "stop_reason", "thinking"} {
			f.nested(obj, "delta", key)
		}
	})
	f.loadObject(top, "error", func(obj map[string]json.RawMessage) { f.nested(obj, "error", "message") })
	f.loadObject(top, "response", func(obj map[string]json.RawMessage) {
		f.nested(obj, "response", "id")
		f.nested(obj, "response", "status")
	})
	f.loadObject(top, "item", func(obj map[string]json.RawMessage) {
		_ = json.Unmarshal(obj["type"], &f.itemType)
	})
}

func (f *probeEventFields) has(path string) bool { return f.present[path] }

func (f *probeEventFields) loadObject(top map[string]json.RawMessage, name string, fn func(map[string]json.RawMessage)) {
	raw, ok := top[name]
	if !ok {
		return
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) == nil {
		fn(obj)
	}
}

func (f *probeEventFields) nested(obj map[string]json.RawMessage, parent, key string) {
	if value, ok := obj[key]; ok && string(value) != "null" {
		f.present[parent+"."+key] = true
	}
}
