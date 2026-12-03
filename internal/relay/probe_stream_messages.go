package relay

import "fmt"

// probeMessagesStream 只记录 v3 质量检测需要的 SSE 生命周期证据；不参与响应解析和路由。
type probeMessagesStream struct {
	started, stopped, stopReason bool
	blocks                       map[int]*probeMessagesBlock
	issues                       []string
}

type probeMessagesBlock struct {
	started, stopped bool
}

func newProbeMessagesStream() *probeMessagesStream {
	return &probeMessagesStream{blocks: map[int]*probeMessagesBlock{}}
}

func (s *probeMessagesStream) block(index int) *probeMessagesBlock {
	b := s.blocks[index]
	if b == nil {
		b = &probeMessagesBlock{}
		s.blocks[index] = b
	}
	return b
}

func (s *probeMessagesStream) observe(eventType string, raw []byte, hasMessageID bool) {
	var fields probeEventFields
	fields.load(raw)
	switch eventType {
	case "message_start":
		if s.started {
			s.record("message_start 重复")
		}
		s.started = true
		s.stopped, s.stopReason = false, false
		if !hasMessageID {
			s.record("message_start 缺少 message.id")
		}
		if !fields.has("message") || !fields.has("message.usage") {
			s.record("message_start 缺少 message 或 usage")
		}
	case "message_stop":
		if !s.started {
			s.record("message_stop 出现在 message_start 之前")
		}
		if s.stopped {
			s.record("message_stop 重复")
		}
		if !s.stopReason {
			s.record("结束前缺少 delta.stop_reason")
		}
		for index, b := range s.blocks {
			if !b.stopped {
				s.record(fmt.Sprintf("内容块 %d 没有 content_block_stop", index))
			}
		}
		s.stopped = true
	case "content_block_start":
		if !s.started || s.stopped {
			s.record("content_block_start 不在消息生命周期内")
		}
		b := s.block(fields.index)
		if b.started {
			s.record(fmt.Sprintf("内容块 %d 重复 content_block_start", fields.index))
		}
		b.started = true
		if fields.blockType == "" {
			s.record(fmt.Sprintf("内容块 %d 的 content_block.type 缺失", fields.index))
		}
		if fields.blockType == "tool_use" && (fields.blockName == "" || !fields.has("content_block.id")) {
			s.record(fmt.Sprintf("内容块 %d 的 tool_use 缺少 name 或 id", fields.index))
		}
		if b.stopped {
			s.record(fmt.Sprintf("内容块 %d 在停止后重新开始", fields.index))
		}
	case "content_block_delta":
		b := s.block(fields.index)
		if !b.started {
			s.record(fmt.Sprintf("内容块 %d 的增量出现在 content_block_start 之前", fields.index))
		}
		if b.stopped {
			s.record(fmt.Sprintf("内容块 %d 的增量出现在 content_block_stop 之后", fields.index))
		}
		switch fields.deltaType {
		case "text_delta":
			if !fields.has("delta.text") {
				s.record(fmt.Sprintf("内容块 %d 的 text_delta 缺少 text 字段", fields.index))
			}
		case "input_json_delta":
			if !fields.has("delta.partial_json") {
				s.record(fmt.Sprintf("内容块 %d 的 input_json_delta 缺少 partial_json", fields.index))
			}
		case "signature_delta":
			if !fields.has("delta.signature") {
				s.record(fmt.Sprintf("内容块 %d 的 signature_delta 缺少 signature", fields.index))
			}
		case "thinking_delta":
			if !fields.has("delta.thinking") {
				s.record(fmt.Sprintf("内容块 %d 的 thinking_delta 缺少 thinking", fields.index))
			}
		}
	case "content_block_stop":
		b := s.block(fields.index)
		if !b.started {
			s.record(fmt.Sprintf("内容块 %d 的 content_block_stop 出现在 content_block_start 之前", fields.index))
		}
		if b.stopped {
			s.record(fmt.Sprintf("内容块 %d 的 content_block_stop 重复", fields.index))
		}
		b.stopped = true
	case "message_delta":
		if !s.started || s.stopped {
			s.record("message_delta 不在消息生命周期内")
		}
		s.stopReason = s.stopReason || fields.has("delta.stop_reason")
	case "error":
		if !fields.has("error.message") {
			s.record("error 事件缺少 error.message")
		}
	}
}

func (s *probeMessagesStream) finish() []string {
	var issues []string
	if s.started && !s.stopped {
		issues = append(issues, "流缺少 message_stop")
	}
	return append(issues, s.issues...)
}

func (s *probeMessagesStream) record(issue string) {
	s.issues = append(s.issues, issue)
}
