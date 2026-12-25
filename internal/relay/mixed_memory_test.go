package relay

import (
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aumi314/lingshu/internal/relay/usage"
)

func TestMixedRelayMemory(t *testing.T) {
	e := newEnv(t)
	e.exec(`INSERT INTO settings (key,value) VALUES ('capture_conversations','true'),('user_concurrency','0'),('user_rpm','0')`)
	e.handler.bodies = newBodyGate(limitsForMemory(192 << 20).bodies)
	e.upstream = func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/anthropic/v1/messages":
			bridgeText(w, "hi", "end_turn")
		case "/v1/responses":
			reverseText(w, "hi")
		default:
			okUpstream(w, r)
		}
	}
	image := `{"model":"std-chat","messages":[{"role":"user","content":[{"type":"image_url","image_url":{"url":"data:image/jpeg;base64,` + strings.Repeat("a", 2<<20) + `"}}]}]}`
	history := `{"model":"std-chat","messages":[` + strings.Repeat(`{"role":"user","content":"`+strings.Repeat("h", 4096)+`"},`, 256) + `{"role":"user","content":"hi"}]}`
	runtime.GC()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	base := stats.HeapAlloc
	var wg sync.WaitGroup
	start := make(chan struct{})
	const count = 32
	for i := range count {
		wg.Go(func() {
			<-start
			proto, body := usage.Chat, uploadJSON
			switch i {
			case 0, 1:
				body = image
			case 2, 3:
				body = history
			case 4, 5:
				proto, body = usage.Responses, streamResponses
			case 6, 7:
				proto, body = usage.Messages, reverseRequest
			}
			r := httptest.NewRequest("POST", entryPaths[string(proto)], strings.NewReader(body))
			if i%2 == 1 {
				r.ContentLength = -1
			}
			r.Header.Set("Authorization", "Bearer "+e.key)
			w := httptest.NewRecorder()
			e.handler.Serve(proto)(w, r)
			if w.Code != 200 {
				t.Errorf("请求 %d 返回 %d %s", i, w.Code, w.Body)
			}
		})
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	tick := time.NewTicker(2 * time.Millisecond)
	defer tick.Stop()
	close(start)
	peak := base
	for {
		select {
		case <-tick.C:
			runtime.ReadMemStats(&stats)
			peak = max(peak, stats.HeapAlloc)
		case <-done:
			checkReleased(t, e.handler.bodies)
			captures, _ := e.captureCount()
			if captures != count {
				t.Fatalf("留存 %d/%d", captures, count)
			}
			t.Logf("并发 %d，留存 %d，起始堆 %.2f MiB，采样峰值 %.2f MiB", count, captures, float64(base)/(1<<20), float64(peak)/(1<<20))
			return
		}
	}
}
