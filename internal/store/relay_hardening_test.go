package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

func TestDecimalScanFailures(t *testing.T) {
	s := bridgeFixture(t)
	ctx := t.Context()
	if _, _, err := s.Reserve(ctx, -1, decimal.NewFromInt(1)); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("用户不存在时预扣应返回无行错误: %v", err)
	}
	if src, err := s.ModelSource(ctx, 1, "missing"); err != nil || src != nil {
		t.Fatalf("无成员分组: %v %v", src, err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := s.ModelSource(cancelled, 1, "m1"); !errors.Is(err, context.Canceled) {
		t.Fatalf("查询集合: %v", err)
	}
	if _, _, err := s.RecentMaxCost(cancelled, 1, "m1"); !errors.Is(err, context.Canceled) {
		t.Fatalf("查询历史价: %v", err)
	}

	// 让各列表在金额列或之前扫到 NULL，模拟数据库返回不符合预期的行。
	if _, err := s.Pool.Exec(ctx, `
		ALTER TABLE api_keys ALTER COLUMN quota_used DROP NOT NULL;
		UPDATE api_keys SET quota_used = NULL;
		ALTER TABLE groups ALTER COLUMN name DROP NOT NULL;
		UPDATE groups SET name = NULL;
		ALTER TABLE models ALTER COLUMN name DROP NOT NULL;
		UPDATE models SET name = NULL;
		ALTER TABLE request_logs ALTER COLUMN model DROP NOT NULL;
		INSERT INTO request_logs(request_id,user_id,model,status,protocol) VALUES('r',1,NULL,'success','chat');
		ALTER TABLE balance_adjustments ALTER COLUMN amount DROP NOT NULL;
		INSERT INTO balance_adjustments(user_id,amount,balance_after) VALUES(1,NULL,0);
		ALTER TABLE redeem_codes ALTER COLUMN amount DROP NOT NULL;
		INSERT INTO redeem_codes(code_hash,code_prefix,amount) VALUES('hash','prefix',NULL);
		INSERT INTO projects(id,owner_id,name,invite_code) VALUES(1,1,'testing','abc');
		ALTER TABLE project_members ALTER COLUMN limit_period DROP NOT NULL;
		INSERT INTO project_members(project_id,user_id,status,limit_period) VALUES(1,1,'active',NULL)`); err != nil {
		t.Fatal(err)
	}
	check := func(name string, err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), "scan") {
			t.Errorf("%s 应返回 Scan 错误: %v", name, err)
		}
	}
	_, err := s.ListAPIKeys(ctx, 1)
	check("ListAPIKeys", err)
	_, _, err = s.ListLogs(ctx, LogFilter{})
	check("ListLogs", err)
	_, err = s.ProjectMembers(ctx, 1)
	check("ProjectMembers", err)
	_, err = s.BalanceAdjustments(ctx, 1)
	check("BalanceAdjustments", err)
	_, err = s.ListGroups(ctx)
	check("ListGroups", err)
	_, err = s.ListModels(ctx)
	check("ListModels", err)
	_, err = s.PricedModels(ctx, []int64{1})
	check("PricedModels", err)
	_, err = s.ListRedeemCodes(ctx)
	check("ListRedeemCodes", err)
}

func TestDirtyRequestLogsSettleOnce(t *testing.T) {
	s := bridgeFixture(t)
	ctx := t.Context()
	if _, err := s.Pool.Exec(ctx, `
		UPDATE users SET balance=10 WHERE id=1;
		INSERT INTO projects(id,owner_id,name,invite_code,balance) VALUES(1,1,'p','abc',10);
		INSERT INTO project_members(project_id,user_id,status) VALUES(1,1,'active');
		INSERT INTO api_keys(id,user_id,name,key_hash,key_prefix,group_id,project_id) VALUES(2,1,'project','h2','p',1,1)`); err != nil {
		t.Fatal(err)
	}
	hold := decimal.NewFromInt(2)
	held, _, err := s.Reserve(ctx, 1, hold)
	if err != nil || !held.Equal(hold) {
		t.Fatalf("个人预扣: %s %v", held, err)
	}
	project, err := s.ReserveProject(ctx, 1, 1, hold)
	if err != nil || !project.Held.Equal(hold) {
		t.Fatalf("项目预扣: %v %v", project, err)
	}
	const dirty = "中\x00文\xff"
	const clean = "中文�"
	long := `[{"field":"未知\u0000字段","message":"工具` + "中文\xff" + `"},` + strings.Repeat(`{"field":"中"},`, 1000) + `{}]`
	for _, tc := range []struct {
		id               string
		keyID, projectID int64
		raw              string
	}{
		{"user", 1, 0, long},
		{"project", 2, 1, `[{"message":"截断`},
	} {
		l := RequestLog{
			RequestID: tc.id + dirty, UserID: 1, APIKeyID: tc.keyID, GroupID: 1, ProjectID: tc.projectID,
			Protocol: "ch\x00at", UpstreamProtocol: "mess\x00ages", Operation: "generat\x00ion", Status: "succe\x00ss",
			Model: dirty, UpstreamModel: dirty, ChannelName: dirty, KeyName: dirty, GroupName: dirty, ClientIP: dirty,
			ReasoningEffort: dirty, ServiceTier: dirty, Error: dirty, UpstreamResponseID: dirty, PriceRule: dirty,
			ConversionDiagnostics: json.RawMessage(tc.raw), Cost: decimal.RequireFromString("0.25"), Reserved: hold, GroupRatio: decimal.NewFromInt(1),
		}
		if err := s.SettleRequest(ctx, &l); err != nil {
			t.Fatal(err)
		}
		var fields []string
		var diagnostics []map[string]string
		err := s.Pool.QueryRow(ctx, `SELECT ARRAY[model,upstream_model,channel_name,key_name,group_name,client_ip,
			reasoning_effort,service_tier,error,upstream_response_id,price_rule],conversion_diagnostics FROM request_logs
			WHERE api_key_id=$1 AND protocol='chat' AND upstream_protocol='messages' AND operation='generation' AND status='success'`, l.APIKeyID).Scan(&fields, &diagnostics)
		if err != nil {
			t.Fatal(err)
		}
		for _, field := range fields {
			if field != clean {
				t.Errorf("日志清洗结果 %q", field)
			}
		}
		if tc.projectID == 0 && (len(diagnostics) != MaxLogDiagnostics || diagnostics[0]["field"] != "未知字段" || diagnostics[0]["message"] != "工具"+clean) {
			t.Fatalf("清洗或限量错误: %d 条", len(diagnostics))
		}
		if tc.projectID != 0 && (diagnostics == nil || len(diagnostics) != 0) {
			t.Fatalf("坏 JSON 应回退空数组: %#v", diagnostics)
		}
	}
	var ok bool
	err = s.Pool.QueryRow(ctx, `SELECT u.balance=9.75 AND u.reserved=0 AND p.balance=9.75 AND p.reserved=0 AND m.reserved=0
		AND (SELECT count(*) FROM api_keys WHERE quota_used=0.25)=2
		AND (SELECT count(*) FROM request_logs WHERE cost=0.25)=2
		FROM users u JOIN project_members m ON m.user_id=u.id JOIN projects p ON p.id=m.project_id WHERE u.id=1`).Scan(&ok)
	if err != nil || !ok {
		t.Fatalf("余额、冻结、额度或日志错误: %v", err)
	}
}

func TestDiagnosticsKeepWholeElements(t *testing.T) {
	first := `{"field":"工具名"}`
	raw := `[` + first + `,{"message":"` + strings.Repeat("中", maxDiagnosticBytes/3) + `"}]`
	if got := cleanDiagnostics(json.RawMessage(raw)); string(got) != "["+first+"]" {
		t.Fatalf("超限时应丢弃完整的下一条诊断: %d 字节", len(got))
	}
	s := bridgeFixture(t)
	l := RequestLog{RequestID: "chinese", UserID: 1, APIKeyID: 1, GroupID: 1, Protocol: "responses", Status: "success", ConversionDiagnostics: json.RawMessage(raw)}
	if err := s.SettleRequest(t.Context(), &l); err != nil {
		t.Fatal(err)
	}
	var ok bool
	if err := s.Pool.QueryRow(t.Context(), `SELECT conversion_diagnostics='[{"field":"工具名"}]'::jsonb FROM request_logs WHERE request_id='chinese'`).Scan(&ok); err != nil || !ok {
		t.Fatalf("入库诊断超限或截断: %v", err)
	}
	for _, bad := range []string{`null`, `{}`, `[{"field":"未完成`, `[{"field":1e999999}]`, `["a"]`} {
		if got := string(cleanDiagnostics(json.RawMessage(bad))); got != "[]" {
			t.Errorf("异常诊断 %q 返回 %s", bad, got)
		}
	}
}
