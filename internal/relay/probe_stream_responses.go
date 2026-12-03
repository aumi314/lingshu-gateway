package relay

import "fmt"

// probeResponsesStream 只记录 v3 质量检测需要的 SSE 生命周期证据；未知事件和 ping 不影响判定。
type probeResponsesStream struct {
	created, terminal bool
	items             map[int]*probeResponsesItem
	issues            []string
}

type probeResponsesItem struct {
	added, done bool
	kind        string
}

var probeResponsesKnownEvents = map[string]bool{
	"response.created":                       true,
	"response.in_progress":                   true,
	"response.queued":                        true,
	"response.completed":                     true,
	"response.incomplete":                    true,
	"response.failed":                        true,
	"response.error":                         true,
	"error":                                  true,
	"response.output_item.added":             true,
	"response.output_item.done":              true,
	"response.content_part.added":            true,
	"response.content_part.done":             true,
	"response.output_text.delta":             true,
	"response.output_text.done":              true,
	"response.output_text.annotation.added":  true,
	"response.reasoning_summary_text.delta":  true,
	"response.reasoning_summary_text.done":   true,
	"response.reasoning_summary_part.added":  true,
	"response.reasoning_summary_part.done":   true,
	"response.refusal.delta":                 true,
	"response.refusal.done":                  true,
	"response.function_call_arguments.delta": true,
	"response.function_call_arguments.done":  true,
	"response.custom_tool_call_input.delta":  true,
	"response.custom_tool_call_input.done":   true,
	"response.file_search_call.in_progress":  true,
	"response.file_search_call.searching":    true,
	"response.file_search_call.completed":    true,
	"response.web_search_call.in_progress":   true,
	"response.web_search_call.searching":     true,
	"response.web_search_call.completed":     true,
	"response.computer_use_call.in_progress": true,
	"response.computer_use_call.executing":   true,
	"response.computer_use_call.completed":   true,
	"response.local_shell_call.in_progress":  true,
	"response.local_shell_call.executing":    true,
	"response.local_shell_call.completed":    true,
	"response.apply_patch_call.in_progress":  true,
	"response.apply_patch_call.executing":    true,
	"response.apply_patch_call.completed":    true,
	"response.audio_transcript.delta":        true,
	"response.audio_transcript.done":         true,
	"response.audio.delta":                   true,
	"response.audio.done":                    true,
	"response.reasoning.delta":               true,
	"response.reasoning.done":                true,
	"response.token_count":                   true,
}

func newProbeResponsesStream() *probeResponsesStream {
	return &probeResponsesStream{items: map[int]*probeResponsesItem{}}
}

func (s *probeResponsesStream) item(index int) *probeResponsesItem {
	it := s.items[index]
	if it == nil {
		it = &probeResponsesItem{}
		s.items[index] = it
	}
	return it
}

func (s *probeResponsesStream) observe(eventType string, raw []byte) {
	if eventType == "" || eventType == "ping" {
		return
	}
	if !probeResponsesKnownEvents[eventType] {
		return
	}
	var fields probeEventFields
	fields.load(raw)
	switch eventType {
	case "response.created":
		if s.created {
			s.record("response.created 重复")
		}
		s.created = true
		s.terminal = false
		if !fields.has("response.id") {
			s.record("response.created 缺少 response.id")
		}
	case "response.completed", "response.incomplete", "response.failed":
		if !s.created {
			s.record(eventType + " 出现在 response.created 之前")
		}
		if s.terminal {
			s.record("终止事件重复")
		}
		s.terminal = true
		if !fields.has("response.status") {
			s.record(eventType + " 缺少 response.status")
		}
		for index, it := range s.items {
			if it.added && !it.done {
				s.record(fmt.Sprintf("输出项 %d 没有 output_item.done", index))
			}
		}
	case "response.output_item.added":
		if !s.created || s.terminal {
			s.record("response.output_item.added 不在响应生命周期内")
		}
		it := s.item(fields.outputIndex)
		if it.added {
			s.record(fmt.Sprintf("输出项 %d 重复 output_item.added", fields.outputIndex))
		}
		it.added = true
		it.kind = fields.itemType
		if fields.itemType == "" {
			s.record(fmt.Sprintf("输出项 %d 缺少 item.type", fields.outputIndex))
		}
	case "response.output_item.done":
		it := s.item(fields.outputIndex)
		if !it.added || it.done || s.terminal {
			s.record(fmt.Sprintf("输出项 %d 的 output_item.done 顺序异常", fields.outputIndex))
		}
		it.done = true
	case "response.function_call_arguments.delta", "response.output_text.delta":
		it := s.item(fields.outputIndex)
		if !fields.has("output_index") || !it.added || it.done || s.terminal {
			s.record(fmt.Sprintf("%s 缺输出项编号或顺序异常", eventType))
		}
		if eventType == "response.function_call_arguments.delta" && it.kind != "" && it.kind != "function_call" {
			s.record(fmt.Sprintf("输出项 %d 的参数增量类型不是 function_call", fields.outputIndex))
		}
		if !fields.has("delta") {
			s.record(eventType + " 缺少 delta")
		}
	}
}

func (s *probeResponsesStream) finish() []string {
	var issues []string
	if s.created && !s.terminal {
		issues = append(issues, "流缺少终止事件")
	}
	return append(issues, s.issues...)
}

func (s *probeResponsesStream) record(issue string) {
	s.issues = append(s.issues, issue)
}
