package router

import (
	"net/http"
	"testing"
	"time"
)

func TestClassifyError(t *testing.T) {
	for _, tc := range []struct {
		status  int
		body    string
		bridged bool
		want    FailureAction
	}{
		{401, "", false, RetryKey},
		{402, "", false, RetryKey},
		{403, "invalid key", false, RetryKey},
		{429, "", true, RetryKey},
		{404, "", false, RetryChannel},
		{500, "", false, RetryChannel},
		{503, "", false, RetryChannel},
		{400, "", false, ReturnError},
		{413, "", false, ReturnError},
		{422, "", false, ReturnError},
		{403, "claude code only", true, SkipChannel},
		{403, "Blocked by content filter", true, ReturnError},
		{403, "history_call_conflict", true, ReturnError},
		{400, `{"error":{"code":"history_call_conflict","type":"invalid_request_error","message":"Upstream could not download the referenced content before its timeout."}}`, true, ReturnError},
		{403, "invalid_request_error", false, ReturnError},
		{403, "safety", false, ReturnError},
		{403, "blocked by moderation", false, ReturnError},
		{403, "invalid API key for moderation endpoint", false, RetryKey},
		{503, "moderation service unavailable", false, RetryChannel},
		{400, `{"error":{"type":"authentication_error","message":"Upstream could not download the referenced content before its timeout."}}`, true, ReturnError},
	} {
		if got := ClassifyError(tc.status, []byte(tc.body), tc.bridged); got != tc.want {
			t.Errorf("%+v: got %d", tc, got)
		}
	}
}

func TestReferencedContentTimeoutClassification(t *testing.T) {
	const msg = "Upstream could not download the referenced content before its timeout."
	cases := []struct {
		name   string
		status int
		body   string
		want   bool
	}{
		{"known", 400, `{"error":{"type":"invalid_request_error","message":"` + msg + `"}}`, true},
		{"parameter", 400, `{"error":{"type":"invalid_request_error","message":"Invalid timeout parameter"}}`, false},
		{"wrong type", 400, `{"error":{"type":"authentication_error","message":"` + msg + `"}}`, false},
		{"plain text", 400, msg, false},
		{"wrong status", 422, `{"error":{"type":"invalid_request_error","message":"` + msg + `"}}`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := referencedContentTimeout(tc.status, []byte(tc.body)); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCooldown(t *testing.T) {
	now := time.Unix(0, 0)
	h := NewHealth()
	h.now = func() time.Time { return now }

	h.Record(1, Failure)
	h.Record(1, Failure)
	if h.Cooling(1) {
		t.Fatal("失败 2 次不应冷却")
	}
	h.Record(1, Success)
	h.Record(1, Failure)
	h.Record(1, Failure)
	if h.Cooling(1) {
		t.Fatal("成功一次后失败计数应清零")
	}
	h.Record(1, Failure)
	if !h.Cooling(1) {
		t.Fatal("连续失败 3 次应冷却")
	}
	until := h.CoolingUntil(1)
	if until == nil || !until.Equal(now.Add(CooldownDuration)) {
		t.Fatalf("冷却截止时间错误: %v", until)
	}
	*until = now
	if !h.Cooling(1) {
		t.Fatal("返回的截止时间影响了渠道状态")
	}
	now = now.Add(CooldownDuration)
	if h.Cooling(1) || h.CoolingUntil(1) != nil {
		t.Fatal("冷却时间到了应恢复")
	}

	h.Record(2, Unhealthy)
	if !h.Cooling(2) {
		t.Fatal("401/403 应立刻冷却")
	}
	h.Record(3, Neutral)
	h.Record(3, Neutral)
	h.Record(3, Neutral)
	if h.Cooling(3) {
		t.Fatal("和渠道无关的结果不应影响健康")
	}
}

// 单把 key：429 按 Retry-After 冷却（有上限、没给按默认），失效 30 分钟后自动再试，成功清零。
func TestKeyHealth(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	k := NewKeyHealth()
	k.now = func() time.Time { return now }
	k.Fail(1, http.StatusTooManyRequests, 0, "限流")
	if k.Usable(1) || k.Status(1).State != "cooling" || !k.Usable(2) {
		t.Fatal("429 后这把 key 应冷却，别的 key 不受影响")
	}
	now = now.Add(KeyLimitDefault)
	if !k.Usable(1) || k.Status(1).State != "ok" {
		t.Fatal("没给 Retry-After 时默认冷却到期后恢复")
	}
	k.Fail(1, http.StatusTooManyRequests, time.Hour, "限流")
	now = now.Add(KeyLimitMax)
	if !k.Usable(1) {
		t.Fatal("Retry-After 再长也最多冷却 KeyLimitMax")
	}
	k.Fail(2, http.StatusUnauthorized, 0, "key 无效")
	if k.Usable(2) || k.Status(2).State != "invalid" {
		t.Fatal("401 标为失效")
	}
	now = now.Add(KeyInvalidRecheck)
	if !k.Usable(2) {
		t.Fatal("失效 30 分钟后自动再试")
	}
	k.Fail(3, http.StatusForbidden, 0, "欠费")
	k.OK(3)
	if !k.Usable(3) || k.Status(3).State != "ok" {
		t.Fatal("成功后清掉失效标记")
	}
}

func TestLateSuccessCannotClearNewCooldown(t *testing.T) {
	h, k := NewHealth(), NewKeyHealth()
	for _, status := range []int{401, 402, 403, 429} {
		ch, key := h.Version(1), k.Version(1)
		for range FailureThreshold {
			h.RecordVersion(1, Failure, ch)
		}
		k.Fail(1, status, 0, "rejected")
		chFail, keyFail := h.Version(1), k.Version(1)
		h.RecordVersion(1, Success, ch)
		k.OKVersion(1, key)
		if !h.Cooling(1) || k.Usable(1) || h.Version(1) != chFail || k.Version(1) != keyFail {
			t.Fatal("旧请求成功覆盖了新失败")
		}
		h.RecordVersion(1, Success, chFail)
		k.OKVersion(1, keyFail)
		if h.Cooling(1) || !k.Usable(1) || h.Version(1) <= chFail || k.Version(1) <= keyFail {
			t.Fatal("恢复后未清除冷却或版本号回退")
		}
		h.Record(2, Unhealthy)
		k.Fail(2, status, 0, "rejected")
		if h.Version(2) <= h.Version(1) || k.Version(2) <= k.Version(1) {
			t.Fatal("不同记录复用了版本号")
		}
	}
}

func TestStaleProbeRelease(t *testing.T) {
	now := time.Now()
	k := NewKeyHealth()
	k.now = func() time.Time { return now }
	k.Fail(1, 401, 0, "first")
	now = now.Add(KeyInvalidRecheck)
	release, _, ok := k.TryAcquireProbe(1)
	_, wait, other := k.TryAcquireProbe(1)
	if !ok || other || wait == nil {
		t.Fatal("复查应只放行一人")
	}
	k.Fail(1, 403, 0, "second")
	release(true)
	release(false)
	select {
	case <-wait:
		if k.Usable(1) {
			t.Fatal("复查成功覆盖了新的拒绝")
		}
	default:
		t.Fatal("未唤醒等待者")
	}
}
