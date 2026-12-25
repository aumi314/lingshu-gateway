// Package router 负责渠道健康状态和重试决策。状态只放内存（MVP 单实例部署）。
package router

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	FailureThreshold = 3               // 连续失败几次进入冷却
	CooldownDuration = 5 * time.Minute // 冷却多久
	// RetryBudget 是一个请求换渠道、换 key 重试的总时限（重试次数由服务分组设置），超过后不再开始新的尝试。
	// 必须明显长于等响应头的时限（relay 的 StreamHeaderTimeout，现为 45 秒）：原来两者都是 60 秒，
	// 上游卡死时第一次尝试就把预算耗光，后面的渠道一个都没试（2026-11-11 超超 gpt 连续 5 次）。
	// 2 分钟保证卡死超时后还能换一个渠道再跑一次；只在上游出故障时才会用到这么久（以前是 60 秒后直接报错）。
	// 等响应头的时限会按日志里的 upstream_header_ms 分布再缩短
	RetryBudget = 2 * time.Minute
)

// Outcome 是一次尝试对渠道健康的影响。
type Outcome int

const (
	Neutral   Outcome = iota // 和渠道无关（请求本身有问题、用户断开），不影响健康
	Success                  // 成功，清零失败计数
	Failure                  // 渠道失败，累计
	Unhealthy                // 渠道明显坏了（key 失效、欠费），立刻冷却
)

// FailureAction 同时决定下一次尝试的范围和失败统计。非 HTTP 的连接或读流失败默认换渠道。
type FailureAction int

const (
	RetryChannel FailureAction = iota
	RetryKey
	SkipChannel // 桥接客户端不兼容，跳过整个渠道，不计失败
	ReturnError // 请求本身的问题，直接按入口协议返回
)

// ClassifyError 只接收脱敏后的原始上游错误，桥接改写会丢失错误码和类型。
func ClassifyError(status int, body []byte, bridged bool) FailureAction {
	msg := strings.ToLower(string(body))
	switch {
	case ContentBlocked(msg), strings.Contains(msg, "history_call_conflict"):
		return ReturnError
	case referencedContentTimeout(status, body):
		return RetryChannel
	case status == http.StatusForbidden:
		if strings.Contains(msg, "invalid_request_error") {
			return ReturnError
		}
		if bridged {
			return SkipChannel
		}
		return RetryKey
	case status == http.StatusUnauthorized, status == http.StatusPaymentRequired, status == http.StatusTooManyRequests:
		return RetryKey
	case status == http.StatusNotFound, status >= 500:
		return RetryChannel
	default:
		return ReturnError
	}
}

// 只认审核拒绝信号，避免把 safety_identifier 等普通参数名当成审核结果。
var contentBlock = regexp.MustCompile(`(?i)\b(content_policy_violation|policy_blocked|content_filter|blocked by content filter|safety_violation|moderation_blocked)\b` +
	`|(?:^|"|HTTP 403 )(?:safety|moderation)(?:"|$)|(?:blocked|rejected) by (?:safety|moderation)|safety (?:policy|filter|system)|content policy violation|violates (?:our |the )?content policy|内容审核|安全策略拒绝`)

// ContentBlocked 由模型检测和转发共用。
func ContentBlocked(message string) bool { return contentBlock.MatchString(message) }

// referencedContentTimeout 仅识别已知的引用内容下载超时，其他 400 保留原分类。
func referencedContentTimeout(status int, body []byte) bool {
	if status != http.StatusBadRequest {
		return false
	}
	var payload struct {
		Error struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &payload) != nil {
		return false
	}
	const message = "Upstream could not download the referenced content before its timeout."
	return payload.Error.Type == "invalid_request_error" && (payload.Error.Message == message || payload.Error.Message == message+" Check the URL's reachability and lifetime.")
}

type health struct {
	version uint64
	fails   int
	until   time.Time
}

// Health 记录每个渠道的连续失败次数和冷却截止时间。
type Health struct {
	mu          sync.Mutex
	nextVersion uint64
	state       map[int64]*health
	now         func() time.Time
}

func NewHealth() *Health {
	return &Health{state: map[int64]*health{}, now: time.Now}
}

func (h *Health) Record(channelID int64, o Outcome) {
	var version uint64
	if o == Success {
		version = h.Version(channelID)
	}
	h.RecordVersion(channelID, o, version)
}

func (h *Health) Version(channelID int64) uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	if s := h.state[channelID]; s != nil {
		return s.version
	}
	return 0
}

func (h *Health) RecordVersion(channelID int64, o Outcome, snapVersion uint64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.state[channelID]
	if s == nil {
		s = &health{}
		h.state[channelID] = s
	}
	switch o {
	case Success:
		if s.version != snapVersion {
			return
		}
		s.fails, s.until = 0, time.Time{}
	case Failure:
		s.fails++
		if s.fails >= FailureThreshold {
			s.until = h.now().Add(CooldownDuration)
		}
	case Unhealthy:
		s.fails = FailureThreshold
		s.until = h.now().Add(CooldownDuration)
	default:
		return
	}
	h.nextVersion++
	s.version = h.nextVersion
}

// Cooling 表示渠道是否在冷却中。
func (h *Health) Cooling(channelID int64) bool {
	return h.CoolingUntil(channelID) != nil
}

func (h *Health) CoolingUntil(channelID int64) *time.Time {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.state[channelID]
	if s == nil || !h.now().Before(s.until) {
		return nil
	}
	until := s.until
	return &until
}

// ---- 渠道内的单把 key（docs/decisions.md「渠道多 key 与渠道备注」） ----

const (
	KeyLimitDefault   = 60 * time.Second // 429 没给 Retry-After 时这把 key 冷却多久
	KeyLimitMax       = 10 * time.Minute // Retry-After 的上限：上游给得再长也最多冷却这么久，到点再试
	KeyInvalidRecheck = 30 * time.Minute // 401 / 402 / 403 标为失效，多久后自动再试一次
)

type keyState struct {
	version   uint64
	probeDone chan struct{}
	until     time.Time
	invalid   bool
	reason    string
}

// KeyHealth 记录每把 key 的冷却和失效状态，只放内存（单实例部署，重启清零）。
type KeyHealth struct {
	mu          sync.Mutex
	nextVersion uint64
	state       map[int64]*keyState
	now         func() time.Time
}

func NewKeyHealth() *KeyHealth {
	return &KeyHealth{state: map[int64]*keyState{}, now: time.Now}
}

// Fail 记一次这把 key 自己的失败：429 冷却 retryAfter（0 表示没给，按默认），其余标为失效。
func (k *KeyHealth) Fail(id int64, status int, retryAfter time.Duration, reason string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.nextVersion++
	s := &keyState{reason: reason, version: k.nextVersion}
	if status == http.StatusTooManyRequests {
		if retryAfter <= 0 {
			retryAfter = KeyLimitDefault
		}
		s.until = k.now().Add(min(retryAfter, KeyLimitMax))
	} else {
		s.invalid = true
		s.until = k.now().Add(KeyInvalidRecheck)
	}
	k.state[id] = s
}

// MinCooldown 返回这些 key 里限流冷却中（429）最早恢复的剩余时间；没有一把在限流冷却时 ok 为 false（可能都是失效的）。
func (k *KeyHealth) MinCooldown(ids []int64) (time.Duration, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	now := k.now()
	best, ok := time.Duration(0), false
	for _, id := range ids {
		s := k.state[id]
		if s == nil || s.invalid || !now.Before(s.until) {
			continue
		}
		if d := s.until.Sub(now); !ok || d < best {
			best, ok = d, true
		}
	}
	return best, ok
}

// OK 这把 key 刚成功过：清掉冷却和失效标记。
func (k *KeyHealth) OK(id int64) {
	k.OKVersion(id, k.Version(id))
}

func (k *KeyHealth) Version(id int64) uint64 {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.version(id)
}

func (k *KeyHealth) version(id int64) uint64 {
	if s := k.state[id]; s != nil {
		return s.version
	}
	return 0
}

func (k *KeyHealth) OKVersion(id int64, snapVersion uint64) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.version(id) == snapVersion {
		k.nextVersion++
		k.state[id] = &keyState{version: k.nextVersion}
	}
}

// Ready 表示无需探活即可接手其他请求的健康备选。
func (k *KeyHealth) Ready(id int64) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	s := k.state[id]
	return s == nil || !s.invalid && !k.now().Before(s.until)
}

// TryAcquireProbe 仅串行复查已到期的失效 key。未取得且没有等待通道表示已重新冷却。
func (k *KeyHealth) TryAcquireProbe(id int64) (release func(passed bool), waitCh <-chan struct{}, acquired bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	s := k.state[id]
	if s != nil && k.now().Before(s.until) {
		return nil, nil, false
	}
	if s == nil || !s.invalid {
		return func(bool) {}, nil, true
	}
	if s.probeDone != nil {
		return nil, s.probeDone, false
	}
	done := make(chan struct{})
	s.probeDone = done
	var once sync.Once
	return func(passed bool) {
		once.Do(func() {
			if passed {
				k.OKVersion(id, s.version)
			}
			// Fail / OKVersion 会换掉整条记录，只释放自己持有的探活位。
			k.mu.Lock()
			s.probeDone = nil
			close(done)
			k.mu.Unlock()
		})
	}, nil, true
}

// Usable 表示这把 key 现在可以用（没在冷却，失效的也已到复查时间）。
func (k *KeyHealth) Usable(id int64) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	s := k.state[id]
	return s == nil || !k.now().Before(s.until)
}

// KeyStatus 是给管理端看的单把 key 状态。
type KeyStatus struct {
	State  string     `json:"state"` // ok、cooling（限流冷却中）、invalid（失效，到点自动再试）
	Until  *time.Time `json:"until,omitempty"`
	Reason string     `json:"reason,omitempty"`
}

func (k *KeyHealth) Status(id int64) KeyStatus {
	k.mu.Lock()
	defer k.mu.Unlock()
	s := k.state[id]
	if s == nil || !k.now().Before(s.until) {
		return KeyStatus{State: "ok"}
	}
	st := KeyStatus{State: "cooling", Until: &s.until, Reason: s.reason}
	if s.invalid {
		st.State = "invalid"
	}
	return st
}
