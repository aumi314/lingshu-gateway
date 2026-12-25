package relay

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

const streamChat = `{"model":"std-chat","stream":true,"messages":[{"role":"user","content":"hi"}]}`
const streamResponses = `{"model":"std-msg","stream":true,"input":"hi"}`

func TestStreamDeadline(t *testing.T) {
	for _, tc := range []struct {
		name, path, body string
		openCode         bool
	}{
		{"native", "/v1/chat/completions", streamChat, false},
		{"responses", "/v1/responses", streamResponses, false},
		{"messages", "/v1/messages", reverseRequest, false},
		{"openCode", "/v1/chat/completions", streamChat, true},
		{"openCodeJSON", "/v1/chat/completions", strings.Replace(streamChat, "true", "false", 1), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.exec(`UPDATE groups SET retry_count=0 WHERE id=1`)
			if tc.openCode {
				e.exec(`UPDATE channels SET template='opencode-zen' WHERE id=1;UPDATE channel_models SET upstream_name='iceman-free' WHERE channel_id=1`)
			}
			e.handler.streamIdle = 100 * time.Millisecond
			e.upstream = func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				end := time.After(2 * time.Second)
				for {
					io.WriteString(w, ": ping\n\n\n")
					w.(http.Flusher).Flush()
					select {
					case <-r.Context().Done():
						return
					case <-time.After(10 * time.Millisecond):
					case <-end:
						t.Error("上游心跳持续续期")
						return
					}
				}
			}
			resp := e.post(tc.path, tc.body, nil)
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			log := e.waitLog(resp.Header.Get("X-Lingshu-Request-Id"))
			if log.Status != "upstream_error" || !strings.Contains(log.Error, errStreamIdle.Error()) {
				t.Fatalf("等待超时日志错误 %+v", log)
			}
		})
	}
}

func TestStreamProgress(t *testing.T) {
	e := newEnv(t)
	e.handler.streamIdle = 200 * time.Millisecond
	e.upstream = func(w http.ResponseWriter, r *http.Request) {
		for range 5 {
			sse(w, `{"choices":[{"delta":{"content":"hi"}}]}`)
			time.Sleep(60 * time.Millisecond)
		}
		sse(w, "[DONE]")
	}
	resp := e.post("/v1/chat/completions", streamChat, nil)
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if log := e.waitLog(resp.Header.Get("X-Lingshu-Request-Id")); log.Status != "success" {
		t.Fatalf("正常流被中断 %+v", log)
	}
}

func TestStreamWriteDeadline(t *testing.T) {
	e := newEnv(t)
	e.exec(`INSERT INTO settings (key,value) VALUES ('capture_conversations','true')`)
	e.handler.streamWrite = 100 * time.Millisecond
	e.upstream = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		data := "data: " + strings.Repeat(" ", 128<<10) + "{}\n\n"
		for range 128 {
			if _, err := io.WriteString(w, data); err != nil {
				return
			}
		}
	}
	conn, err := net.DialTimeout("tcp", e.gateway.Listener.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.(*net.TCPConn).SetReadBuffer(4096)
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	fmt.Fprintf(conn, "POST /v1/chat/completions HTTP/1.1\r\nHost: local\r\nAuthorization: Bearer %s\r\nContent-Length: %d\r\n\r\n%s", e.key, len(streamChat), streamChat)
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	// 客户端只收响应头，保持连接直到服务端自行结束。
	if log := e.waitLog(resp.Header.Get("X-Lingshu-Request-Id")); log.Status != "client_cancelled" {
		t.Fatalf("慢客户端分类错误 %+v", log)
	}
}

func TestResponseBodyLimit(t *testing.T) {
	body, err := readResponseBody(strings.NewReader(strings.Repeat("a", maxResponseBody+1)))
	if !errors.Is(err, errResponseTooLarge) || body != nil {
		t.Fatalf("超限响应 %d %v", len(body), err)
	}
}

func TestStreamAnthropicPingDoesNotExtendIdle(t *testing.T) {
	e := newEnv(t)
	e.exec(`UPDATE groups SET retry_count=0 WHERE id=1`)
	e.handler.streamIdle = 100 * time.Millisecond
	e.upstream = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		end := time.After(2 * time.Second)
		for {
			io.WriteString(w, "event: ping\ndata: {\"type\":\"ping\"}\n\n")
			w.(http.Flusher).Flush()
			select {
			case <-r.Context().Done():
				return
			case <-time.After(15 * time.Millisecond):
			case <-end:
				t.Error("Anthropic ping 事件持续续期")
				return
			}
		}
	}
	resp := e.post("/v1/messages", `{"model":"std-msg","stream":true,"max_tokens":16,"messages":[{"role":"user","content":"hi"}]}`, nil)
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	log := e.waitLog(resp.Header.Get("X-Lingshu-Request-Id"))
	if log.Status != "upstream_error" || !strings.Contains(log.Error, errStreamIdle.Error()) {
		t.Fatalf("Anthropic ping 超时日志错误 %+v", log)
	}
}
