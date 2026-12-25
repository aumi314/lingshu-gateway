package store

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func TestMigration0043LegacyLog(t *testing.T) {
	s := openTestStore(t)
	migration, err := migrationFS.ReadFile("migrations/0043_log_observability.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(t.Context(), `CREATE TABLE request_logs(id int PRIMARY KEY); INSERT INTO request_logs VALUES(1);`+string(migration)); err != nil {
		t.Fatal(err)
	}
	var ok bool
	err = s.Pool.QueryRow(t.Context(), `SELECT first_content_ms=0 AND cache_status='' AND cancel_reason='' AND attempt_trace='[]'::jsonb FROM request_logs WHERE id=1`).Scan(&ok)
	if err != nil || !ok {
		t.Fatalf("旧行默认值错误: %v", err)
	}
}

func TestAttemptTraceSettlement(t *testing.T) {
	s := bridgeFixture(t)
	ctx := t.Context()
	const first = `{"attempt":1,"channel_id":1,"channel_name":"渠\u0000道","channel_key_id":4,"protocol":"ch\u0000at","upstream_model":"模\u0000型","start_ms":1,"header_ms":2,"first_byte_ms":3,"first_content_ms":5,"duration_ms":7,"http_status":200,"outcome":"suc\u0000cess","reason":"好\u0000` + "\xff" + `"}`
	raw := []string{"[" + first + ",{\"reason\":\"" + strings.Repeat("中", 8192) + "\"}]", `{`, `{}`, `[null]`, `[1]`, `[{"attempt":1e99999}]`, `[{"reason":"` + strings.Repeat("字", 8192) + `"}]`}
	for i, v := range raw {
		l := RequestLog{RequestID: strconv.Itoa(i), UserID: 1, APIKeyID: 1, GroupID: 1, Protocol: "chat", Status: "client_cancelled", FirstContentMS: 5,
			CacheStatus: "hi\x00t", CancelReason: "after_\x00content", AttemptTrace: json.RawMessage(v), Cost: decimal.RequireFromString("0.25")}
		if i > 0 {
			l.CacheStatus = "\xff"
			l.CancelReason = strings.Repeat("x", 9000)
		}
		if err := s.SettleRequest(ctx, &l); err != nil {
			t.Fatal(err)
		}
	}
	logs, summary, err := s.ListLogs(ctx, LogFilter{})
	if err != nil || len(logs) != len(raw) || !summary.Cost.Equal(decimal.NewFromInt(int64(len(raw))).Div(decimal.NewFromInt(4))) {
		t.Fatalf("结算日志 %d, %s: %v", len(logs), summary.Cost, err)
	}
	for _, l := range logs {
		if l.RequestID != "0" {
			if string(l.AttemptTrace) != "[]" || l.CacheStatus != "�" || l.CancelReason != "" {
				t.Fatalf("异常日志未清洗: %s", l.RequestID)
			}
			continue
		}
		var got []AttemptTrace
		want := AttemptTrace{Attempt: 1, ChannelID: 1, ChannelName: "渠道", ChannelKeyID: 4, Protocol: "chat", UpstreamModel: "模型", StartMS: 1, HeaderMS: 2, FirstByteMS: 3, FirstContentMS: 5, DurationMS: 7, HTTPStatus: 200, Outcome: "success", Reason: "好�"}
		if l.FirstContentMS != 5 || l.CacheStatus != "hit" || l.CancelReason != "after_content" || json.Unmarshal(l.AttemptTrace, &got) != nil || len(got) != 1 || got[0] != want {
			t.Fatalf("清洗后日志错误: %+v %v", l, got)
		}
	}
	many := cleanAttemptTrace(json.RawMessage("[" + strings.Repeat(first+",", 20) + first + "]"))
	var attempts []AttemptTrace
	if len(many) > 8<<10 || json.Unmarshal(many, &attempts) != nil || len(attempts) != 16 {
		t.Fatalf("轨迹上限错误: %d 字节，%d 条", len(many), len(attempts))
	}
}

func TestKnownCacheAndFirstContentSummaries(t *testing.T) {
	s := bridgeFixture(t)
	ctx := t.Context()
	_, err := s.Pool.Exec(ctx, `INSERT INTO request_logs(request_id,user_id,protocol,model,channel_id,status,stream,upstream_start_ms,first_content_ms,cache_status,input_tokens,cache_read_tokens,cache_write_tokens,usage_estimated) VALUES
 ('hit',1,'chat','m',1,'success',true,10,110,'hit',10,80,10,true),
 ('miss',1,'chat','m',1,'success',true,40,340,'miss',290,0,10,false),
 ('estimated',1,'chat','m',1,'success',false,10,99,'unknown',1000,0,0,true),
 ('old',1,'chat','m',1,'success',true,0,0,'',500,200,0,false),
 ('failed',1,'chat','m',1,'upstream_error',true,10,99,'hit',500,200,0,false),
 ('cancel',1,'chat','m',1,'client_cancelled',true,10,99,'hit',500,200,0,false),
 ('other',1,'chat','m',2,'success',true,10,10,'miss',500,0,0,false)`)
	if err != nil {
		t.Fatal(err)
	}
	f := LogFilter{ChannelID: 1, Type: "request", Limit: 1}
	_, logs, err := s.ListLogs(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	_, activity, total, err := s.ListActivityLogs(ctx, f)
	if err != nil || total != 6 {
		t.Fatalf("记录数 %d: %v", total, err)
	}
	for _, sum := range []LogSummary{logs, activity} {
		if sum.Requests != 6 || sum.SuccessRequests != 4 || sum.CacheKnownRequests != 2 || sum.CacheKnownRead != 80 || sum.CacheKnownInput != 400 || sum.MedianFirstContentMS == nil || *sum.MedianFirstContentMS != 200 {
			t.Fatalf("日志汇总错误: %+v", sum)
		}
	}
	stats, err := s.ChannelStats(ctx, time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	st := stats[1]
	if st.Success != 4 || st.CacheKnownRequests != 2 || st.CacheKnownRead != 80 || st.CacheKnownInput != 400 || st.FirstContentMS == nil || *st.FirstContentMS != 200 || stats[2].FirstContentMS != nil {
		t.Fatalf("渠道汇总错误: %+v", stats)
	}
}
