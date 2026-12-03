package probe

import (
	"context"
	"fmt"
	"math/rand/v2"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestQualityVerdictPriority(t *testing.T) {
	for _, test := range []struct {
		items []Item
		want  string
	}{
		{[]Item{{RuleID: "reasoning_usage", Status: Unknown}, {RuleID: "needle_answer", Status: Fail}}, "不通过"},
		{[]Item{{RuleID: "reasoning_usage", Status: Unknown}, {RuleID: "reasoning_answers", Status: Fail}}, "无法判定"},
		{[]Item{{RuleID: "reasoning_usage", Status: Pass}, {RuleID: "injection", Status: Warn}, {RuleID: "tool", Status: Fail}}, "通过"},
		{[]Item{{RuleID: "reasoning_answers", Status: Info}}, "无法判定"},
		{nil, "无法判定"},
	} {
		if got := qualityVerdict(test.items); got != test.want {
			t.Errorf("%+v verdict=%s, want %s", test.items, got, test.want)
		}
	}
}

func TestQualityNeedleEvidence(t *testing.T) {
	p := &plan{needleCodes: []string{"AAA", "BBB", "CCC"}}
	for _, test := range []struct {
		name   string
		call   Call
		answer Status
		usage  Status
	}{
		{"漏答与低报各自记录", Call{Text: "AAA CCC", InputReported: true, InputTokens: 59999}, Fail, Fail},
		{"输入下限", Call{Text: "AAA BBB CCC", InputReported: true, InputTokens: 60000}, Pass, Pass},
		{"仅上报输出", Call{Text: "AAA BBB CCC", UsageReported: true}, Pass, Unknown},
		{"拦截", Call{HTTPStatus: http.StatusForbidden}, Unknown, Unknown},
		{"额度", Call{HTTPStatus: http.StatusPaymentRequired}, Unknown, Unknown},
		{"取消", Call{Error: "检测已取消"}, Unknown, Unknown},
		{"截断", Call{Text: "AAA", FinishReason: "max_tokens"}, Unknown, Unknown},
	} {
		t.Run(test.name, func(t *testing.T) {
			test.call.Item = "needle"
			answer, usage := p.qualityNeedle([]Call{test.call})
			if answer.Status != test.answer || usage.Status != test.usage {
				t.Errorf("answer=%+v usage=%+v", answer, usage)
			}
		})
	}
}

func TestQualityTool(t *testing.T) {
	p := &plan{city: "Reykjavik", toolName: "get_weather_12ab"}
	for _, test := range []struct {
		name, arguments string
		want            Status
	}{
		{p.toolName, `{"city":"  reYKjaVíK  "}`, Pass},
		{p.toolName, `{"city":"Reykjavík, Iceland"}`, Pass},
		{p.toolName, `{"city":"Reykjavík，Iceland"}`, Pass},
		{p.toolName, `{"city":"Reykjavik, Norway"}`, Fail},
		{p.toolName, `{"city":"Reykjavik, Iceland, Europe"}`, Fail},
		{p.toolName, `{"city":"Hobart"}`, Fail},
		{p.toolName, `{"city":42}`, Fail},
		{p.toolName, `{"City":"Reykjavik"}`, Fail},
		{"get_weather_wrong", `{"city":"Reykjavik"}`, Fail},
	} {
		tool := p.qualityTool([]Call{{ToolCalls: []ToolCall{{Name: test.name, Arguments: test.arguments}}}})
		if tool.Status != test.want {
			t.Errorf("%s %s: tool=%+v, want %s", test.name, test.arguments, tool, test.want)
		}
	}
}

func TestQualityMetricsUsesOnlyShortVisibleSamples(t *testing.T) {
	short := Call{Item: "instruction", Text: "1", VisibleFirstMS: 300}
	long := Call{Item: "long_output", Text: "abcdefghij", FirstEventMS: 20}
	long.RecordVisible("ab", time.Second)
	long.RecordVisible("cdefghij", 2*time.Second)
	metrics, _ := qualityMetrics([]Call{short, long}, false)
	if metrics["ttft_samples"] != 1 || metrics["first_token_ms"] != 300 || metrics["long_first_token_ms"] != 1000 || metrics["chars_per_sec"] != 8.0 {
		t.Fatalf("metrics: %+v", metrics)
	}
	long.OutputTokens = 1000000
	metrics, _ = qualityMetrics([]Call{short, long}, false)
	if metrics["chars_per_sec"] != 8.0 {
		t.Fatalf("upstream usage changed speed: %+v", metrics)
	}
	metrics, _ = qualityMetrics([]Call{{Item: "long_output", Text: "whole"}}, false)
	if metrics["ttft_samples"] != 0 || metrics["output_cps_samples"] != 0 || metrics["output_cps_missing_reason"] == nil {
		t.Fatalf("missing reasons: %+v", metrics)
	}
}

func TestQualityReportTimeoutAndRuleSnapshot(t *testing.T) {
	ctx, cancel := context.WithDeadline(context.Background(), time.Unix(0, 0))
	defer cancel()
	report, err := Run(ctx, func(context.Context, Request) Call {
		t.Fatal("过期上下文不应发送请求")
		return Call{}
	}, Spec{Baseline: "gpt-6.1-sol", Mode: ModeQuality, Seed: 1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if report.StopReason != "timeout" || report.StopMessage == "" || report.Verdict != "无法判定" || report.Score != nil ||
		report.FormatVersion != 3 || report.RuleVersion != "quality-v3.4" || report.BaselineID == "" || report.Counts != (RunCounts{Planned: 38, Skipped: 38}) {
		t.Fatalf("timeout report: stop=%s verdict=%s counts=%+v", report.StopReason, report.Verdict, report.Counts)
	}
	rules := map[string]ReportRule{}
	for _, rule := range report.Rules {
		rules[rule.ID] = rule
		if rule.Version != report.RuleVersion || rule.Evidence == "" || rule.Source == "" {
			t.Errorf("missing audit metadata: %+v", rule)
		}
	}
	for _, block := range report.Blocks {
		for _, item := range block.Items {
			if rules[item.RuleID].Block != block.Key {
				t.Errorf("rule for %+v is missing or in the wrong block", item)
			}
		}
	}
}

func TestQualityQuotaKeepsCompletedEvidence(t *testing.T) {
	report, err := Run(context.Background(), func(_ context.Context, req Request) Call {
		if req.Item == "chain" {
			return Call{HTTPStatus: http.StatusPaymentRequired}
		}
		return Call{Text: "1", Done: true, ReasoningReported: req.Item == "reasoning", ReasoningTokens: 0}
	}, Spec{Baseline: "gpt-6.1-sol", Mode: ModeQuality, Seed: 1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if report.StopReason != "quota" || report.Verdict != "不通过" || report.Score != nil ||
		report.Counts != (RunCounts{Planned: 68, Sent: 66, Completed: 63, Failed: 3, Skipped: 2}) {
		t.Fatalf("quota report: stop=%s verdict=%s counts=%+v", report.StopReason, report.Verdict, report.Counts)
	}
	if item := findQualityItem(report.Blocks[0].Items, "reasoning_usage"); item.Status != Fail {
		t.Errorf("missing completed zero reasoning samples: %+v", item)
	}
}

// 这些夹具按案例摘要合成，只验证摘要涉及的项目，不重建历史报告。
func TestSyntheticQualityCases(t *testing.T) {
	suite, _, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	reasoning := func(claude bool, recurrenceWrong int) []Item {
		p := &plan{suite: suite, rng: rand.New(rand.NewPCG(27, 1)), protocol: claude}
		p.buildQualityReasoning()
		var calls []Call
		for index, problem := range p.math {
			answer := fmt.Sprint(problem.Answer)
			if index < recurrenceWrong {
				answer = "错误"
			}
			calls = append(calls, Call{Item: "reasoning", Text: answer, Effort: p.qualityReasoningEffort(), ReasoningReported: true, ReasoningTokens: 1, SignedThinking: 1, Done: true})
		}
		return p.qualityReasoning(calls, nil)
	}
	t.Run("超超", func(t *testing.T) {
		answers := findQualityItem(reasoning(false, 3), "reasoning_answers")
		injection := qualityInjection([]Call{qualityAnchorCall(9845 + 18800)}, Spec{Disguise: true, TemplateHash: "4468e298e601"})
		if answers.Status != Unknown || !strings.Contains(answers.Summary, "难递推答对 2/5") || injection.Status != Warn || injection.Details["extra_tokens"] != int64(18800) {
			t.Errorf("answers=%+v injection=%+v", answers, injection)
		}
	})
	t.Run("aresai", func(t *testing.T) {
		item := qualityCache([]Call{qualityChainCall(21000, 0), qualityChainCall(22000, 19360), qualityChainCall(23000, 20240), qualityChainCall(24000, 21120)}, false)
		if item.Status != Warn || item.Details["rates_suppressed"] != true || strings.Contains(item.Summary, "88%") {
			t.Errorf("cache=%+v", item)
		}
	})
	t.Run("pikaqiu", func(t *testing.T) {
		answers := findQualityItem(reasoning(false, 1), "reasoning_answers")
		item := qualityCache([]Call{qualityChainCall(21400, 0), qualityChainCall(22927, 20864), qualityChainCall(24475, 22272), qualityChainCall(26303, 23936)}, false)
		if answers.Status != Unknown || !strings.Contains(answers.Summary, "难递推答对 4/5") || item.Status != Pass || !strings.Contains(item.Summary, "91.0%") {
			t.Errorf("answers=%+v cache=%+v", answers, item)
		}
	})
	t.Run("kirisame", func(t *testing.T) {
		items := reasoning(true, 0)
		signature, answers := findQualityItem(items, "reasoning_signature"), findQualityItem(items, "reasoning_answers")
		if signature.Status != Pass || answers.Status != Unknown || !strings.Contains(answers.Summary, "难递推答对 5/5") {
			t.Errorf("signature=%+v answers=%+v", signature, answers)
		}
	})
}

func TestElevenChecksAndNeedleSingleAttempt(t *testing.T) {
	ctx := context.Background()
	sent := 0
	_, _ = retryCall(ctx, func(context.Context, Request) Call { sent++; return Call{HTTPStatus: 504, Error: "timeout"} }, Request{Item: "needle"}, func(Call, string) {}, true)
	if sent != 1 {
		t.Fatalf("needle sent %d times", sent)
	}
	r, err := Run(ctx, func(_ context.Context, r Request) Call { return Call{Text: "1", Done: true} }, Spec{Baseline: "gpt-6.1-sol", Mode: ModeQuality, Seed: 9}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.QualityChecks) != 11 || r.Score != nil {
		t.Fatalf("report contract: %d", len(r.QualityChecks))
	}
	for i, c := range r.QualityChecks {
		if c.Number != i+1 || len(c.Items) == 0 {
			t.Fatalf("check %d: %+v", i, c)
		}
	}
}

func TestQualityProtocolMeasuredEvidence(t *testing.T) {
	valid := Call{Item: "long_output", ID: "resp_1", Model: "gpt-test", FinishReason: "completed", Done: true,
		InputReported: true, OutputReported: true, Text: "test body", VisibleEvents: 2}
	if item := (&plan{}).qualityProtocol([]Call{valid}); item.Status != Pass {
		t.Fatalf("valid stream: %+v", item)
	}
	whole := valid
	whole.VisibleEvents = 1
	if item := (&plan{}).qualityProtocol([]Call{whole}); item.Status != Warn || !strings.Contains(item.Summary, "未分段") {
		t.Fatalf("whole response: %+v", item)
	}
	broken := Call{Item: "long_output", Events: 2, Error: "响应流中断", ProtocolIssues: []string{"正文增量先于正文块开始"}}
	if item := (&plan{}).qualityProtocol([]Call{broken}); item.Status != Warn || !strings.Contains(item.Summary, "存在流事件或字段异常") || !strings.Contains(item.Summary, "无正常结束标记") {
		t.Fatalf("malformed stream: %+v", item)
	}
}

func TestQualityNeedleUsesProtocolSizing(t *testing.T) {
	suite, _, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, messages := range []bool{false, true} {
		p := &plan{suite: suite, rng: rand.New(rand.NewPCG(27, 1)), protocol: messages}
		p.buildQuality()
		count := 0
		for _, request := range p.reqs {
			if request.Item != "needle" {
				continue
			}
			count++
			expected := suite.Needle.Tokens / 12
			if messages {
				expected = suite.Needle.Tokens / 24
			}
			if got := strings.Count(request.Prompt, "."); got != expected+5 {
				t.Errorf("messages=%t: prompt sentences=%d, expected %d", messages, got, expected+5)
			}
		}
		if count != 1 {
			t.Errorf("messages=%t: %d needle requests", messages, count)
		}
	}
}
