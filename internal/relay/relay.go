// Package relay 是网关的透传核心：鉴权、选渠道、改写请求、转发、提取 usage、写日志。
package relay

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/aumi314/lingshu/internal/auth"
	"github.com/aumi314/lingshu/internal/billing"
	"github.com/aumi314/lingshu/internal/relay/bridge"
	"github.com/aumi314/lingshu/internal/relay/messagesbridge"
	"github.com/aumi314/lingshu/internal/relay/usage"
	"github.com/aumi314/lingshu/internal/router"
	"github.com/aumi314/lingshu/internal/store"
	"github.com/shopspring/decimal"
)

const maxRequestBody = 32 << 20 // 32MB，够放带图片的长上下文

// 各协议在渠道地址后面拼的路径。
var upstreamPaths = map[usage.Protocol]string{
	usage.Chat:      "/chat/completions",
	usage.Messages:  "/v1/messages",
	usage.Responses: "/responses",
	usage.SystemOne: "/systemone",
}

// 各协议对应的灵枢入口，用于提示用户换入口。
var entryPaths = map[string]string{
	"chat":      "/v1/chat/completions",
	"messages":  "/v1/messages",
	"responses": "/v1/responses",
	"systemone": "/v1/systemone",
}

type Handler struct {
	// Disguise 是模型检测的伪装配置（真实客户端的请求头、系统提示、工具）；nil 表示用简版伪装
	Disguise *ProbeDisguise
	Store    *store.Store
	Client   *http.Client
	Health   *router.Health    // 渠道整体的健康（5xx、超时）
	Keys     *router.KeyHealth // 渠道里单把 key 的冷却和失效（429、401 / 402 / 403）

	// 等上游响应头的时限，超时就换渠道。流式请求上游通常几秒内就会回响应头；
	// 非流式的推理模型要等全部生成完才回，所以给得长。
	StreamHeaderTimeout time.Duration
	BodyHeaderTimeout   time.Duration
	RetryBudget         time.Duration // 换渠道重试的总时限，见 router.RetryBudget
	ProbeWaitTimeout    time.Duration
	uploadStallTimeout  time.Duration

	bodies      *bodyGate
	bodyWait    time.Duration
	uploadIdle  time.Duration
	streamIdle  time.Duration
	streamWrite time.Duration

	limits *limiter // 每个用户的并发数和每分钟请求数

	proxies proxyClients
}

func NewHandler(s *store.Store) *Handler {
	return &Handler{
		Store:  s,
		Client: &http.Client{Transport: newTransport(http.ProxyFromEnvironment)},
		Health: router.NewHealth(),
		Keys:   router.NewKeyHealth(),
		// 45 秒没回响应头就换渠道：实测成功请求的响应头耗时存在 30 秒以上的长尾，30 秒会误伤正常请求。
		StreamHeaderTimeout: 45 * time.Second,
		BodyHeaderTimeout:   5 * time.Minute,
		RetryBudget:         router.RetryBudget,
		ProbeWaitTimeout:    10 * time.Second,
		uploadStallTimeout:  90 * time.Second,
		limits:              newLimiter(),
		bodies:              requestBodies,
		bodyWait:            20 * time.Second,
		uploadIdle:          60 * time.Second,
		streamIdle:          120 * time.Second,
		streamWrite:         30 * time.Second,
	}
}

// call 记录一次请求从进来到结束的全部信息。
type call struct {
	proto          usage.Protocol
	start          time.Time
	log            store.RequestLog
	tracker        *usage.Tracker
	trace          []store.AttemptTrace
	upstreamStatus int
	chVer, keyVer  uint64
	body           []byte // 客户端原始请求体，上游没给 usage 时用来估算输入
	// 对话留存：开关打开时记下客户端原始请求体（body 会被换成发往上游的版本）、会话编号和客户端收到的回复
	clientBody []byte
	session    string
	capture    *captureWriter
	retries    int  // 渠道级失败后最多重试几次（服务分组设置）
	gotResp    bool // 当前尝试已收到 <400 的响应头，且未判为失败

	basePrices billing.Prices // 模型基础价，结算时按价格规则换成实际单价
	rules      []billing.PriceRule

	fastMultiplier decimal.Decimal // 原样转发了 GPT Fast 请求时的计费倍数，0 表示标准请求
	dropTier       bool            // 模型没开放客户端要的高速档位：转发前去掉 service_tier
}

func (h *Handler) Serve(proto usage.Protocol) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c := &call{proto: proto, start: time.Now(), tracker: usage.NewTracker(proto)}
		c.log.RequestID = newRequestID()
		c.log.Protocol = string(proto)
		c.log.UpstreamProtocol = proto
		c.log.Operation = "generation"
		if proto == usage.Responses && strings.HasSuffix(r.URL.Path, "/compact") {
			c.log.Operation = "compaction"
		}
		w.Header().Set("X-Lingshu-Request-Id", c.log.RequestID)
		h.serve(w, r, c)
	}
}

func (h *Handler) serve(w http.ResponseWriter, r *http.Request, c *call) {
	owner, ok := h.authenticate(w, r, c.proto)
	if !ok {
		return // 没认出用户，不写日志
	}
	c.log.UserID, c.log.APIKeyID, c.log.GroupID, c.log.KeyName, c.log.GroupName = owner.UserID, owner.KeyID, owner.GroupID, owner.KeyName, owner.GroupName
	c.log.ClientIP = auth.ClientIP(r)
	lease := bodyLease{gate: h.bodies, wait: h.bodyWait}
	defer lease.release()
	defer h.finish(r.Context(), c)
	if h.limits.limits(r.Context(), h.Store).CaptureConversations {
		c.capture = &captureWriter{ResponseWriter: w}
		w = c.capture
	}

	readStart := time.Now()
	body, err := lease.read(w, r, h.uploadIdle)
	c.log.ReadMS = int(time.Since(readStart).Milliseconds())
	if err != nil {
		c.uploadError(w, r, err)
		return
	}
	req, err := parseRequest(body)
	if err != nil {
		c.reject(w, http.StatusBadRequest, err.Error())
		return
	}
	c.log.Model, c.log.Stream, c.log.ReasoningEffort = req.model, req.stream, req.effort
	c.body = body
	c.session = sessionOf(r, req)
	if c.capture != nil {
		c.clientBody = body
	}
	if c.proto == usage.Responses && hasCompactionTrigger(req.fields["input"]) {
		c.log.Operation = "compaction"
	}
	if c.log.Operation == "compaction" && strings.HasSuffix(r.URL.Path, "/compact") && req.stream {
		c.reject(w, http.StatusBadRequest, "responses/compact 不支持 stream:true")
		return
	}
	if c.proto == usage.SystemOne && req.stream {
		c.reject(w, http.StatusBadRequest, "System One 不支持流式调用，请移除 stream 或设为 false")
		return
	}

	// 项目 Key（docs/decisions.md「项目额度」）：钱走项目池，先看项目还能不能用
	if owner.ProjectID != 0 {
		c.log.ProjectID = owner.ProjectID
		if msg := projectBlocked(owner, h.limits.limits(r.Context(), h.Store)); msg != "" {
			c.reject(w, http.StatusForbidden, msg)
			return
		}
	}
	if !owner.GroupAllowed {
		msg := "你已经没有这个 key 所在分组的使用权限，请换一个 key 或联系管理员"
		if owner.ProjectID != 0 {
			msg = "项目「" + owner.ProjectName + "」没有开放这个 key 所在的分组，请联系项目负责人 " + owner.ProjectOwner
		}
		c.reject(w, http.StatusForbidden, msg)
		return
	}
	if owner.ProjectID != 0 {
		if avail := owner.ProjectBalance.Sub(owner.ProjectReserved); !avail.IsPositive() {
			c.reject(w, http.StatusPaymentRequired, fmt.Sprintf("项目「%s」的额度用完了（可用 $%s），请联系项目负责人 %s 转入额度", owner.ProjectName, avail.StringFixed(4), owner.ProjectOwner))
			return
		}
		if rej := billing.AdmitQuota(owner.QuotaLimit, owner.QuotaUsed); rej != nil {
			c.reject(w, rej.Status, rej.Message)
			return
		}
	} else if rej := billing.Admit(owner.Balance, owner.QuotaLimit, owner.QuotaUsed); rej != nil {
		c.reject(w, rej.Status, rej.Message)
		return
	}
	// 并发与频率限制：超限返回 429 和 Retry-After，客户端会自动退避重试
	limits := h.limits.limits(r.Context(), h.Store)
	release, reason, retryAfter := h.limits.acquire(owner.UserID, limits, time.Now())
	if release == nil {
		w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
		c.reject(w, http.StatusTooManyRequests, reason)
		return
	}
	defer release()

	// key 绑的是集合时，按模型找到提供它的成员分组，用成员的渠道和倍率；失败重试次数仍按 key 绑的分组
	routeGroup, ratio := owner.GroupID, owner.GroupRatio
	src, err := h.Store.ModelSource(r.Context(), owner.GroupID, req.model)
	if err != nil {
		c.reject(w, http.StatusInternalServerError, "查询渠道失败，请稍后重试")
		slog.Error("查询集合成员失败", "err", err)
		return
	}
	if src != nil {
		routeGroup, ratio = src.GroupID, src.Ratio
		c.log.GroupName = owner.GroupName + " › " + src.GroupName
	}
	routes, err := h.Store.FindRoutes(r.Context(), routeGroup, string(c.proto), req.model)
	if err != nil {
		c.reject(w, http.StatusInternalServerError, "查询渠道失败，请稍后重试")
		slog.Error("查询渠道失败", "err", err)
		return
	}
	routes = withoutDisabledBridges(routes, c.proto, limits)
	// 同一会话固定用同一把 key（按“灵枢 key + 会话编号”），坏 key 和冷却中的渠道排到后面
	sticky := strconv.FormatInt(owner.KeyID, 10) + "\x00" + c.session
	var pinKey int64
	previous, _ := r.Context().Value(wsPreviousResponseKey{}).(wsPreviousResponse)
	if c.proto == usage.Responses {
		id, err := previousResponseID(req.fields["previous_response_id"])
		if err != nil {
			c.reject(w, http.StatusBadRequest, err.Error())
			return
		}
		if id != "" {
			previous = wsPreviousResponse{id: id}
		}
	}
	if previous.id != "" && !previous.warmup {
		chID, keyID, err := h.Store.ChannelForResponse(r.Context(), owner.UserID, previous.id)
		if err != nil {
			slog.Error("查询原渠道失败", "err", err)
			c.reject(w, http.StatusInternalServerError, "查询上一轮对话来源失败，请稍后重试")
			return
		}
		routes, pinKey = onlyChannel(routes, chID), keyID
		if pinKey == 0 || len(routes) == 0 {
			rejectPreviousResponse(w, c)
			return
		}
	} else if len(routes) == 0 {
		h.rejectNoRoute(w, r.Context(), c, routeGroup, req.model, limits)
		return
	}
	if c.proto == usage.Messages {
		previous, err := messagesbridge.ReplayResponseID(req.body)
		if err != nil {
			c.reject(w, http.StatusBadRequest, err.Error())
			return
		}
		if previous != "" {
			channelID, keyID, err := h.Store.ChannelForResponse(r.Context(), owner.UserID, previous)
			if err != nil {
				c.reject(w, http.StatusInternalServerError, "查询思考状态来源失败")
				return
			}
			routes, pinKey = onlyChannel(routes, channelID), keyID
			if channelID == 0 || len(routes) == 0 || routes[0].UpstreamProtocol != usage.Responses {
				c.reject(w, http.StatusBadRequest, "思考状态的原 Responses 渠道已不可用，请开启新对话")
				return
			}
		}
	}
	ordered := h.orderAttempts(routes, sticky, pinKey)
	if len(ordered) == 0 {
		if c.proto == usage.Responses {
			rejectPreviousResponse(w, c)
			return
		}
		c.reject(w, http.StatusServiceUnavailable, "这轮对话接着的上一次响应来自一个现在不可用的渠道或 key，没法继续，请开启新对话")
		return
	}
	c.log.GroupRatio, c.retries = ratio, owner.GroupRetries

	// GPT 的 Fast（docs/decisions.md「GPT Fast 计费」）：只看 OpenAI 协议的 service_tier。
	// 模型开放了 Fast 就原样转发、按倍率计费；没开放（或要的是 Ultrafast）就去掉档位，按标准处理，不让上游按高价收费而我们按标准价扣
	if req.premiumTier != "" && (c.proto == usage.Chat || c.proto == usage.Responses) && ordered[0].UpstreamProtocol != usage.Messages {
		if m := ordered[0].FastMultiplier; req.premiumTier == "fast" && m != nil {
			c.fastMultiplier = *m
		} else {
			c.dropTier = true
			c.log.ServiceTier = "unavailable"
		}
	}

	// 预扣：按最大可能费用冻结额度，可用余额不够就拒绝；结算时解冻并按实际扣费（finish → SettleRequest）
	// 输出按“请求写的上限”和“预扣上限”取小：Claude Code 等常写 3–6 万，实际回复多为几千，
	// 全额冻结会让余额不多的用户几乎无法并发；超过预扣上限的部分在结算时按实际扣（有界的小额透支）。
	// 预扣上限设为 0 表示完全按请求写的上限冻结。
	maxOutput := req.maxOutput
	if cap := limits.ReserveOutput; cap > 0 && (maxOutput == 0 || maxOutput > cap) {
		maxOutput = cap
	}
	input := usage.EstimateRequest(body)
	reserve := billing.Reserve(input, maxOutput, ordered[0].Prices, ordered[0].PriceRules, ratio, c.start)
	// 有历史时按“最近 20 次里最贵的一次 × 2”封顶：公式按原始请求体估输入、缓存按全价，
	// 长上下文 + 高缓存命中时会高估几十倍（实测 $1.22 对实际 $0.02），把余额不多的正常用户拦住
	if recent, n, err := h.Store.RecentMaxCost(r.Context(), owner.UserID, req.model); err != nil {
		slog.Warn("查询历史费用失败，按公式预扣", "request_id", c.log.RequestID, "err", err)
	} else if n > 0 {
		reserve = decimal.Min(reserve, recent.Mul(decimal.NewFromInt(2)))
	}
	if c.fastMultiplier.IsPositive() {
		reserve = reserve.Mul(c.fastMultiplier) // 历史多是标准请求，封顶后再乘，Fast 请求的冻结额同样够
	}
	if reserve.IsPositive() && owner.ProjectID != 0 {
		hold, err := h.Store.ReserveProject(r.Context(), owner.ProjectID, owner.UserID, reserve)
		if err != nil {
			c.reject(w, http.StatusInternalServerError, "冻结额度失败，请稍后重试")
			slog.Error("项目预扣失败", "err", err)
			return
		}
		if !hold.Held.IsPositive() {
			msg := fmt.Sprintf("项目「%s」的可用额度不够这次请求的最大可能费用：预估最多 $%s，项目池可用 $%s（已扣除进行中请求冻结的额度）。请联系项目负责人 %s 转入额度，或调低 max_tokens",
				owner.ProjectName, reserve.StringFixed(4), hold.Available.StringFixed(4), owner.ProjectOwner)
			if hold.PeriodRemain != nil && hold.PeriodRemain.LessThan(hold.Available) {
				word, reset := periodWords(hold.Period)
				msg = fmt.Sprintf("你在项目「%s」%s的额度不够这次请求的最大可能费用：预估最多 $%s，%s还剩 $%s（%s%s重置）。可以联系项目负责人 %s 调高你的额度",
					owner.ProjectName, word, reserve.StringFixed(4), word, decimal.Max(*hold.PeriodRemain, decimal.Zero).StringFixed(4), billing.ZoneLabel(), reset, owner.ProjectOwner)
			}
			c.reject(w, http.StatusPaymentRequired, msg)
			return
		}
		c.log.Reserved = hold.Held
	} else if reserve.IsPositive() {
		held, available, err := h.Store.Reserve(r.Context(), owner.UserID, reserve)
		if err != nil {
			c.reject(w, http.StatusInternalServerError, "冻结额度失败，请稍后重试")
			slog.Error("预扣失败", "err", err)
			return
		}
		if !held.IsPositive() {
			c.reject(w, http.StatusPaymentRequired, fmt.Sprintf("可用余额不够这次请求的最大可能费用：预估最多 $%s（输入约 %d token、最多输出 %d token），当前可用 $%s（已扣除进行中请求冻结的额度）。可以调低 max_tokens，或充值后再试",
				reserve.StringFixed(4), input, maxOutput, available.StringFixed(4)))
			return
		}
		c.log.Reserved = held
	}
	h.attemptAll(w, r, c, req, ordered)
}

func rejectPreviousResponse(w http.ResponseWriter, c *call) {
	rejectBridge(w, c, &bridge.Error{Code: bridge.CodePreviousNotFound, Field: "previous_response_id", Message: "上一轮对话来源已失效或无法确认原账号，请开启新对话"})
}

func onlyChannel(routes []store.Route, channelID int64) []store.Route {
	for _, rt := range routes {
		if rt.ChannelID == channelID {
			return []store.Route{rt}
		}
	}
	return nil
}

func (h *Handler) authenticate(w http.ResponseWriter, r *http.Request, proto usage.Protocol) (*store.KeyOwner, bool) {
	keys := auth.KeysFromRequest(r)
	if len(keys) == 0 {
		writeError(w, proto, http.StatusUnauthorized, "缺少 API key，请在 Authorization: Bearer 或 x-api-key 请求头里带上灵枢的 key")
		return nil, false
	}
	var owner *store.KeyOwner
	for _, key := range keys {
		o, err := h.Store.LookupKey(r.Context(), auth.HashAPIKey(key))
		if err != nil {
			writeError(w, proto, http.StatusInternalServerError, "鉴权失败，请稍后重试")
			slog.Error("查询 key 失败", "err", err)
			return nil, false
		}
		if o != nil {
			owner = o
			break
		}
	}
	if owner == nil {
		writeError(w, proto, http.StatusUnauthorized, "API key 无效，请检查是否复制完整")
		return nil, false
	}
	// 账号停用只能找管理员；key 是用户自己停的，告诉他去哪里重新打开
	if !owner.UserEnabled {
		writeError(w, proto, http.StatusForbidden, "账号已被停用，请联系管理员")
		return nil, false
	}
	if !owner.KeyEnabled {
		writeError(w, proto, http.StatusForbidden, "这个 API key 已停用，可以在控制台 API keys 页面重新启用")
		return nil, false
	}
	if owner.ExpiresAt != nil && !owner.ExpiresAt.After(time.Now()) {
		writeError(w, proto, http.StatusUnauthorized, "API key 已过期，请在 API keys 页面延长有效期或创建新 key")
		return nil, false
	}
	if owner.GroupID == 0 {
		writeError(w, proto, http.StatusForbidden, "这把 key 的服务分组已被管理员删除，请到 API keys 页面重新选择一个分组")
		return nil, false
	}
	return owner, true
}

// withoutDisabledBridges 去掉被“调用设置”里的应急开关关掉的转接路由（上游协议和入口不同的那些）。
func withoutDisabledBridges(routes []store.Route, proto usage.Protocol, limits store.CallLimits) []store.Route {
	if (proto != usage.Responses || limits.BridgeResponsesToMessages) && (proto != usage.Messages || limits.BridgeMessagesToResponses) {
		return routes
	}
	kept := routes[:0:0]
	for _, rt := range routes {
		if rt.UpstreamProtocol == proto {
			kept = append(kept, rt)
		}
	}
	return kept
}

// withBridgedProtocols 在原生协议之外补上能转接到的入口（Messages 与 Responses 互转，各自受开关控制）。
func withBridgedProtocols(native []string, limits store.CallLimits) []string {
	has := map[string]bool{}
	for _, p := range native {
		has[p] = true
	}
	out := append([]string(nil), native...)
	if has["messages"] && !has["responses"] && limits.BridgeResponsesToMessages {
		out = append(out, "responses")
	}
	if has["responses"] && !has["messages"] && limits.BridgeMessagesToResponses {
		out = append(out, "messages")
	}
	return out
}

func (h *Handler) rejectNoRoute(w http.ResponseWriter, ctx context.Context, c *call, groupID int64, model string, limits store.CallLimits) {
	protocols, err := h.Store.ModelProtocols(ctx, groupID, model)
	protocols = withBridgedProtocols(protocols, limits)
	if err == nil && len(protocols) > 0 {
		entries := make([]string, len(protocols))
		for i, p := range protocols {
			entries[i] = entryPaths[p]
		}
		c.reject(w, http.StatusBadRequest, fmt.Sprintf("模型 %s 不支持 %s，请改用 %s 调用", model, entryPaths[string(c.proto)], strings.Join(entries, " 或 ")))
		return
	}
	c.reject(w, http.StatusNotFound, fmt.Sprintf("模型 %s 不存在，或你的 key 所在分组不能使用它", model))
}

func (c *call) reject(w http.ResponseWriter, status int, msg string) {
	c.log.Status, c.log.HTTPStatus, c.log.Error = "rejected", status, msg
	writeError(w, c.proto, status, msg)
}

// failure 是一次可以换渠道重试的失败。所有渠道都失败时，把最后一次的失败返回给客户端。
type failure struct {
	status int
	header http.Header // 上游的原始响应（有的话原样返回）
	body   []byte
	reason string // 写进日志的简短原因
	msg    string // 没有上游原始响应时，返回给客户端的说明

	action router.FailureAction
}

func (f *failure) write(w http.ResponseWriter, proto usage.Protocol) {
	if f.body != nil {
		copyResponseHeaders(w.Header(), f.header)
		w.WriteHeader(f.status)
		w.Write(f.body)
		return
	}
	writeError(w, proto, f.status, f.msg)
}

// 重试规则（docs/decisions.md「路由与重试」）
const (
	maxKeysPerChannel     = 10              // 后面还有别的渠道时，同一渠道一次请求最多连换几把 key
	sameChannelRetryDelay = 1 * time.Second // 没有别的渠道可换时，渠道级失败后等多久同渠道再试
)

// attemptAll 按顺序尝试“渠道 + key”，直到有一个给客户端写出了响应。只在还没给客户端写任何字节之前换；失败的尝试不收钱。
//   - key 自己的问题（429、401 / 402 / 403）：换下一把 key，不占重试次数。同一渠道最多连换 maxKeysPerChannel 把，
//     后面还有别的渠道时去下一个渠道；是最后一个渠道时一直换到可用的 key 用完（免费 key 聚合类渠道，限流是常态）。
//     冷却中、失效的 key 不碰。
//   - 渠道级失败（5xx、超时、断流）：占一次重试（服务分组设置，默认 2 次），换下一个渠道；没有别的渠道可换时等 1 秒同渠道再试。
//   - 整个请求最多 router.RetryBudget。
func (h *Handler) attemptAll(w http.ResponseWriter, r *http.Request, c *call, req *request, routes []store.Route) {
	fallback := false // true：没有可用的 key，只剩失效的，照样试（可能已经恢复，比如刚充值）
	var usable []store.Route
	for _, rt := range routes {
		if h.Keys.Usable(rt.KeyID) {
			usable = append(usable, rt)
		}
	}
	if len(usable) == 0 {
		ids := make([]int64, len(routes))
		for i, rt := range routes {
			ids[i] = rt.KeyID
		}
		if wait, ok := h.Keys.MinCooldown(ids); ok {
			// 所有 key 都在限流冷却：直接告诉客户端多久后再试（客户端按 Retry-After 退避），不去上游白挨 429
			secs := max(int((wait+time.Second-1)/time.Second), 1)
			w.Header().Set("Retry-After", strconv.Itoa(secs))
			c.reject(w, http.StatusTooManyRequests, fmt.Sprintf("这个模型可用渠道的 key 都在限流，约 %d 秒后恢复，请稍后重试", secs))
			return
		}
		usable, fallback = routes, true
	}
	alive := func(rt store.Route) bool { return fallback || h.Keys.Usable(rt.KeyID) }
	skip := map[int64]bool{} // 渠道级失败、不再试的渠道
	otherChannel := func(rest []store.Route, ch int64) bool {
		for _, rt := range rest {
			if rt.ChannelID != ch && !skip[rt.ChannelID] && alive(rt) {
				return true
			}
		}
		return false
	}

	out := &attemptWriter{ResponseWriter: w}
	var last *failure
	var reasons []string
	var probeWaitUntil time.Time
	keysTried := map[int64]int{}
	chFails, n := 0, 0
	for i := 0; i < len(usable); i++ {
		route := usable[i]
		if skip[route.ChannelID] || !alive(route) {
			continue
		}
		if keysTried[route.ChannelID] >= maxKeysPerChannel && otherChannel(usable[i+1:], route.ChannelID) {
			continue
		}
		if n > 0 && time.Since(c.start) > h.RetryBudget {
			break
		}
		release := h.acquireKey(r.Context(), usable[i:], skip, fallback, &probeWaitUntil)
		if release == nil {
			if r.Context().Err() != nil {
				c.log.Status, c.log.CancelReason = "client_cancelled", "retry_wait"
				return
			}
			continue
		}
		if n > 0 && time.Since(c.start) > h.RetryBudget {
			release(false)
			break
		}
		n++
		c.useRoute(route, n)
		f := h.attempt(out, r, c, route, req, release)
		if f != nil {
			f.reason = redactKeyText(f.reason, route.APIKey)
			f.msg = redactKeyText(f.msg, route.APIKey)
		}
		c.log.Error = redactKeyText(c.log.Error, route.APIKey)
		if c.tracker.ResponseID != "" {
			c.log.UpstreamResponseID = c.tracker.ResponseID
		}
		if id := c.log.UpstreamResponseID; redactKeyText(id, route.APIKey) != id {
			c.log.UpstreamResponseID = store.ResponseIDDigest(id)
		}
		c.recordAttempt(f)
		if f == nil {
			return // 已经给客户端写了响应（成功、不该重试的错误），或者用户已经断开
		}
		c.gotResp = false
		if out.committed || c.tracker.Failed && r.Context().Err() != nil {
			c.log.Status, c.log.Error = "upstream_error", f.reason
			return
		}
		last = f
		reasons = append(reasons, c.log.ChannelName+": "+f.reason)
		if f.action == router.SkipChannel {
			// 这个渠道只认原生客户端，同渠道其他 key 也会被同样的检查挡住：整条渠道跳过。
			// 不占重试次数——是客户端类型不匹配，不是渠道故障。
			skip[route.ChannelID] = true
			slog.Warn("桥接请求被渠道拒绝，换下一个", "request_id", c.log.RequestID, "channel", c.log.ChannelName, "reason", f.reason)
			continue
		}
		c.log.FailedChannelIDs = append(c.log.FailedChannelIDs, route.ChannelID)
		c.log.FailedKeyIDs = append(c.log.FailedKeyIDs, route.KeyID)
		if f.action == router.RetryKey {
			keysTried[route.ChannelID]++
			slog.Warn("key 失败，换下一把", "request_id", c.log.RequestID, "channel", c.log.ChannelName, "key_id", route.KeyID, "reason", f.reason)
			continue
		}
		chFails++
		if chFails > c.retries {
			break
		}
		if !otherChannel(usable[i+1:], route.ChannelID) {
			// 没有别的渠道可换：等一下同渠道（同一把 key）再试，偶发的 524、抖动常常过一下就好
			slog.Warn("渠道失败，稍后同渠道再试", "request_id", c.log.RequestID, "channel", c.log.ChannelName, "reason", f.reason)
			select {
			case <-r.Context().Done():
				if c.tracker.Failed {
					c.log.Status, c.log.Error = "upstream_error", f.reason
					return
				}
				c.log.Status, c.log.CancelReason = "client_cancelled", "retry_wait"
				return
			case <-time.After(sameChannelRetryDelay):
			}
			i--
			continue
		}
		skip[route.ChannelID] = true
		slog.Warn("渠道失败，换下一个", "request_id", c.log.RequestID, "channel", c.log.ChannelName, "reason", f.reason)
	}
	if last == nil {
		c.reject(w, http.StatusServiceUnavailable, "没有可用的渠道，请稍后重试")
		return
	}
	c.log.Status, c.log.HTTPStatus = "upstream_error", last.status
	c.log.Error = truncate(strings.Join(reasons, "; "), 1000)
	last.write(w, c.proto)
}

// useRoute 切换到一个渠道，重置上一次尝试留下的状态。
func (c *call) useRoute(route store.Route, attempt int) {
	c.log.ChannelID, c.log.Prices = route.ChannelID, route.Prices
	c.log.ChannelName = redactKeyText(route.ChannelName, route.APIKey)
	c.log.UpstreamModel = redactKeyText(route.UpstreamModel, route.APIKey)
	c.log.ChannelKeyID = route.KeyID
	c.basePrices, c.rules = route.Prices, route.PriceRules
	c.log.Attempts = attempt
	c.log.UpstreamStartMS, c.log.UpstreamHeaderMS, c.upstreamStatus = 0, 0, 0
	c.log.FirstByteMS, c.log.FirstContentMS = 0, 0
	upstream := route.UpstreamProtocol
	if upstream == "" {
		upstream = c.proto
	}
	c.log.UpstreamProtocol = upstream
	c.log.UpstreamResponseID = ""
	c.log.ConversionDiagnostics = nil
	if upstream == usage.Responses && c.log.Operation == "compaction" {
		upstream = usage.Compaction
	}
	c.tracker = usage.NewTracker(upstream)
	c.gotResp = false
}

func (c *call) recordAttempt(f *failure) {
	if c.log.UpstreamStartMS == 0 || len(c.trace) >= store.MaxLogAttempts {
		return
	}
	outcome, reason := c.log.Status, c.log.Error
	switch {
	case f != nil:
		outcome, reason = "retry_channel", f.reason
		if f.action == router.RetryKey {
			outcome = "retry_key"
		}
	case outcome == "upstream_error" && c.upstreamStatus >= 400:
		outcome = "return_error"
	}
	c.trace = append(c.trace, store.AttemptTrace{
		Attempt: c.log.Attempts, ChannelID: c.log.ChannelID, ChannelName: c.log.ChannelName,
		ChannelKeyID: c.log.ChannelKeyID, UpstreamModel: c.log.UpstreamModel, Protocol: string(c.log.UpstreamProtocol),
		StartMS: c.log.UpstreamStartMS, HeaderMS: c.log.UpstreamHeaderMS,
		FirstByteMS: c.log.FirstByteMS, FirstContentMS: c.log.FirstContentMS,
		DurationMS: max(int(time.Since(c.start).Milliseconds())-c.log.UpstreamStartMS, 0),
		HTTPStatus: c.upstreamStatus, Outcome: outcome, Reason: truncate(reason, 200-len("…")),
	})
}

func logDiagnostics(items []bridge.Diagnostic) json.RawMessage {
	if len(items) == 0 {
		return nil
	}
	raw, _ := json.Marshal(items[:min(len(items), store.MaxLogDiagnostics)])
	return raw
}

// attempt 向一个渠道发请求。返回 nil 表示响应已经交给客户端（或用户已断开），否则返回可重试的失败。
func (h *Handler) attempt(w *attemptWriter, r *http.Request, c *call, route store.Route, req *request, release func(bool)) *failure {
	defer release(false)
	c.chVer = h.Health.Version(route.ChannelID)
	c.keyVer = h.Keys.Version(route.KeyID)
	upstream := usage.Protocol(c.log.UpstreamProtocol)
	c.fastMultiplier = decimal.Zero
	c.log.ServiceTier = ""
	if req.premiumTier != "" && upstream == usage.Messages {
		c.log.ServiceTier = "unavailable"
	}
	c.dropTier = false
	if req.premiumTier != "" && (upstream == usage.Chat || upstream == usage.Responses) {
		if req.premiumTier == "fast" && route.FastMultiplier != nil {
			c.fastMultiplier = *route.FastMultiplier
		} else {
			c.dropTier = true
			c.log.ServiceTier = "unavailable"
		}
	}
	body, injected := req.bodyFor(c.proto, route.UpstreamModel, c.dropTier)
	var converted *bridge.Request
	var reverse *messagesbridge.Request
	if c.proto == usage.Responses && upstream == usage.Messages {
		source := req.body
		if strings.HasSuffix(r.URL.Path, "/compact") {
			source = withCompactionTrigger(source)
		}
		var err error
		converted, err = bridge.Prepare(source, route.UpstreamModel)
		if err != nil {
			rejectBridge(w, c, err)
			return nil
		}
		body = converted.Body
		c.log.ConversionDiagnostics = logDiagnostics(converted.Diagnostics)
		c.fastMultiplier = decimal.Zero
	}
	if c.proto == usage.Messages && upstream == usage.Responses {
		var err error
		reverse, err = messagesbridge.Prepare(req.body, route.UpstreamModel)
		if err != nil {
			c.reject(w, http.StatusBadRequest, err.Error())
			return nil
		}
		body = reverse.Body
		c.log.ConversionDiagnostics = logDiagnostics(reverse.Diagnostics)
		c.fastMultiplier = decimal.Zero
	}
	c.body = body
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel() // 返回时（包括客户端断开）立刻取消上游请求

	url := strings.TrimRight(route.BaseURL, "/") + upstreamPaths[upstream]
	if c.proto == usage.Responses && strings.HasSuffix(r.URL.Path, "/compact") && converted == nil {
		url += "/compact"
	}
	if r.URL.RawQuery != "" && reverse == nil {
		url += "?" + r.URL.RawQuery // Claude Code 会带 ?beta=true
	}
	upReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, nil)
	if err != nil {
		return &failure{status: http.StatusInternalServerError, reason: "构造请求失败", msg: "构造上游请求失败: " + err.Error()}
	}
	copyRequestHeaders(upReq.Header, r.Header)
	setUpstreamAuth(upReq.Header, upstream, route.APIKey)
	if reverse != nil {
		// Anthropic 专用版本和 beta 只属于客户端，不发给 Responses 上游。
		upReq.Header.Del("Anthropic-Version")
		upReq.Header.Del("Anthropic-Beta")
	}
	var openCode *openCodeRequest
	if route.Template == openCodeTemplate && c.proto == usage.Chat && strings.HasSuffix(route.UpstreamModel, "-free") {
		// 会话归属用灵枢 key 的标识，随后恢复上游鉴权，不将用户 key 发给厂商。
		upReq.Header.Set("Authorization", fmt.Sprintf("lingshu-key:%d", c.log.APIKeyID))
		body, openCode, err = prepareOpenCode(upReq, body, route.KeyID) // 会话按 key 区分：不同账号的会话不混用
		setUpstreamAuth(upReq.Header, upstream, route.APIKey)
		if err != nil {
			c.reject(w, http.StatusBadRequest, err.Error())
			return nil
		}
	}

	timeout := h.BodyHeaderTimeout
	if req.stream || openCode != nil || converted != nil || reverse != nil {
		timeout = h.StreamHeaderTimeout
	}
	c.log.UpstreamStartMS = max(int(time.Since(c.start).Milliseconds()), 1) // 换渠道时以最后一次为准
	client := h.clientFor(route.ProxyURL)
	if route.Template == openCodeTemplate {
		client = h.openCodeClientFor(route.ProxyURL)
	}
	resp, client, err := h.sendUpstream(client, upReq, body, timeout)
	if err != nil {
		if r.Context().Err() != nil {
			c.log.Status, c.log.CancelReason = "client_cancelled", "before_header"
			return nil
		}
		h.Health.Record(route.ChannelID, router.Failure)
		reason := "连接失败: " + redactKeyText(err.Error(), route.APIKey)
		if errors.Is(err, context.DeadlineExceeded) {
			reason = fmt.Sprintf("%v 内没有响应", timeout)
		}
		return &failure{status: http.StatusBadGateway, reason: reason, msg: "上游暂时连不上，已经试过所有可用渠道，请稍后重试"}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 400 {
		release(true)
	}
	c.upstreamStatus = resp.StatusCode
	c.log.UpstreamHeaderMS = max(int(time.Since(c.start).Milliseconds()), 1)
	for _, values := range resp.Header {
		for i, value := range values {
			values[i] = redactKeyText(value, route.APIKey)
		}
	}

	if resp.StatusCode >= 400 {
		raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		if err != nil && r.Context().Err() != nil {
			c.log.Status = "client_cancelled"
			return nil
		}
		raw = redactKey(raw, route.APIKey)
		if regionFresh(raw) {
			client.CloseIdleConnections()
		}
		action := router.ClassifyError(resp.StatusCode, raw, converted != nil || reverse != nil)
		body := raw
		if converted != nil {
			body = responsesErrorBody(resp.StatusCode, upstreamErrorMessage(raw))
			resp.Header.Set("Content-Type", "application/json")
		} else if reverse != nil {
			body = messagesErrorBody(resp.StatusCode, upstreamErrorMessage(raw))
			resp.Header.Set("Content-Type", "application/json")
		}
		f := &failure{status: resp.StatusCode, header: resp.Header.Clone(), body: body, action: action,
			reason: fmt.Sprintf("HTTP %d %s", resp.StatusCode, truncate(string(raw), 200))}
		switch action {
		case router.ReturnError:
			c.log.Status, c.log.HTTPStatus, c.log.Error = "upstream_error", resp.StatusCode, truncate(string(raw), 1000)
			f.write(w, c.proto)
			return nil
		case router.RetryKey:
			h.Keys.Fail(route.KeyID, resp.StatusCode, retryAfter(resp.Header), fmt.Sprintf("HTTP %d %s", resp.StatusCode, truncate(string(raw), 120)))
			release(false)
		case router.RetryChannel:
			h.Health.Record(route.ChannelID, router.Failure)
		}
		return f
	}

	c.gotResp = true
	if reverse != nil {
		return h.relayMessagesBridge(w, r, c, route, resp, req.stream, reverse)
	}
	if converted != nil {
		return h.relayResponsesBridge(w, r, c, route, resp, req.stream, converted, strings.HasSuffix(r.URL.Path, "/compact"))
	}
	if strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		if openCode != nil {
			if !req.stream {
				openCode.observe = c.observeEvent
				if err := h.collectOpenCodeChat(resp, openCode); err != nil {
					if r.Context().Err() != nil && !c.tracker.Failed {
						c.log.Status = "client_cancelled"
						return nil
					}
					h.Health.Record(route.ChannelID, router.Failure)
					return &failure{status: http.StatusBadGateway, reason: err.Error(), msg: err.Error()}
				}
				return h.relayBody(w, r, c, route, resp)
			}
			return h.relayOpenCodeStream(w, r, c, route, resp, injected, openCode)
		}
		return h.relayStream(w, r, c, route, resp, injected)
	}
	if openCode != nil {
		h.Health.Record(route.ChannelID, router.Failure)
		return &failure{status: http.StatusBadGateway, reason: "OpenCode 未返回流式响应", msg: "OpenCode 未返回预期的流式响应，请重试"}
	}
	return h.relayBody(w, r, c, route, resp)
}

func (h *Handler) recordSuccess(c *call, route store.Route) {
	h.Health.RecordVersion(route.ChannelID, router.Success, c.chVer)
	h.Keys.OKVersion(route.KeyID, c.keyVer)
}

func (h *Handler) relayBody(w http.ResponseWriter, r *http.Request, c *call, route store.Route, resp *http.Response) *failure {
	body, err := readResponseBody(resp.Body)
	if err != nil {
		if r.Context().Err() != nil {
			c.log.Status = "client_cancelled"
			return nil
		}
		h.Health.Record(route.ChannelID, router.Failure)
		return &failure{status: http.StatusBadGateway, reason: "读取响应失败: " + redactKeyText(err.Error(), route.APIKey), msg: "读取上游响应失败，请稍后重试"}
	}
	c.observeBody(body)
	if !c.tracker.Success() {
		h.Health.Record(route.ChannelID, router.Failure)
		return &failure{status: http.StatusBadGateway, reason: "无效的 " + string(c.proto) + " 响应", msg: "上游没有返回有效结果，请稍后重试"}
	}
	h.recordSuccess(c, route)
	copyResponseHeaders(w.Header(), resp.Header)
	c.log.HTTPStatus = resp.StatusCode
	w.WriteHeader(resp.StatusCode)
	if _, err := w.Write(body); err != nil {
		c.log.Status, c.log.CancelReason = "client_cancelled", "downstream_write"
		return nil
	}
	c.markFirstByte()
	c.log.Status = "success"
	return nil
}

func (h *Handler) relayStream(w http.ResponseWriter, r *http.Request, c *call, route store.Route, resp *http.Response, injected bool) *failure {
	return h.relayOpenCodeStream(w, r, c, route, resp, injected, nil)
}

func (h *Handler) relayOpenCodeStream(w http.ResponseWriter, r *http.Request, c *call, route store.Route, resp *http.Response, injected bool, openCode *openCodeRequest) *failure {
	reader := h.upstreamStream(resp.Body)
	defer reader.Close()

	// 首次实际写出前仍可换渠道，过滤掉的 usage 尾块不提交响应头。
	var tidy responseToolTidy
	var err error
	committed := false
	for {
		var ev *usage.Event
		ev, err = reader.Next()
		if err != nil {
			break
		}
		c.observeEvent(ev.Data)
		if openCode != nil && !c.tracker.Failed {
			if checkErr := openCode.sanitizeEvent(ev.Data); checkErr != nil {
				c.tracker.Failed = true
				ev.Data, _ = json.Marshal(map[string]any{"error": map[string]string{"type": "upstream_error", "message": checkErr.Error()}})
				ev.Raw = fmt.Appendf(nil, "data: %s\n\n", ev.Data)
			}
		}
		if injected && !c.tracker.Failed && usage.IsUsageOnlyChatChunk(ev.Data) {
			continue
		}
		if c.tracker.InvalidTerminal {
			if !committed {
				h.Health.Record(route.ChannelID, router.Failure)
				return &failure{status: http.StatusBadGateway, reason: "上游返回无效终态", msg: "上游没有返回有效结果，请稍后重试"}
			}
			if c.proto == usage.Messages {
				ev.Raw = []byte("event: error\n" + `data: {"type":"error","error":{"type":"api_error","message":"上游没有返回有效结果，请稍后重试"}}` + "\n\n")
			} else {
				ev.Raw = []byte(`data: {"type":"error","error":{"type":"upstream_error","message":"上游没有返回有效结果，请稍后重试"}}` + "\n\n")
			}
		}
		if !committed {
			if c.tracker.Failed {
				h.Health.Record(route.ChannelID, router.Failure)
				return &failure{status: http.StatusBadGateway, header: resp.Header.Clone(), body: redactKey(ev.Raw, route.APIKey), reason: "流的第一个事件就是错误: " + truncate(string(redactKey(ev.Data, route.APIKey)), 200)}
			}
			copyResponseHeaders(w.Header(), resp.Header)
			c.log.HTTPStatus = resp.StatusCode
			w.WriteHeader(resp.StatusCode)
			committed = true
		}
		raw := ev.Raw
		if c.proto == usage.Responses && !c.tracker.Failed && c.log.Operation != "compaction" {
			raw = tidy.forward(ev)
		}
		if err = h.writeEvent(w, redactKey(raw, route.APIKey)); err != nil {
			if c.tracker.Failed {
				break
			}
			c.log.Status, c.log.CancelReason = "client_cancelled", "downstream_write"
			return nil
		}
		c.markFirstByte()
		if c.tracker.Failed {
			break
		}
	}
	switch {
	case c.tracker.Failed:
		c.log.Status, c.log.Error = "upstream_error", "上游在流中报告错误"
	case r.Context().Err() != nil:
		c.log.Status = "client_cancelled"
	case !committed:
		h.Health.Record(route.ChannelID, router.Failure)
		reason := "返回内容前断开"
		if errors.Is(err, errStreamIdle) || errors.Is(err, usage.ErrSSEEventTooLarge) {
			reason = err.Error()
		}
		return &failure{status: http.StatusBadGateway, reason: reason, msg: "上游在返回内容前断开了连接，请稍后重试"}
	case errors.Is(err, io.EOF) && c.tracker.Success():
		c.log.Status = "success"
	case errors.Is(err, io.EOF):
		c.log.Status, c.log.Error = "upstream_error", "上游流在正常结束前断开"
	default:
		c.log.Status, c.log.Error = "upstream_error", "读取上游流失败: "+redactKeyText(err.Error(), route.APIKey)
	}
	switch c.log.Status {
	case "success":
		h.recordSuccess(c, route)
	case "upstream_error":
		h.Health.Record(route.ChannelID, router.Failure)
	}
	return nil
}

func (c *call) observeEvent(data []byte) {
	c.tracker.ObserveEvent(data)
	if c.tracker.HasProgress {
		c.markFirstContent()
	}
}

func (c *call) observeBody(data []byte) {
	c.tracker.ObserveBody(data)
	if c.tracker.Success() {
		c.markFirstContent()
	}
}

func (c *call) markFirstContent() {
	if c.log.FirstContentMS == 0 {
		c.log.FirstContentMS = max(int(time.Since(c.start).Milliseconds()), 1)
	}
}

func (c *call) markFirstByte() {
	if c.log.FirstByteMS == 0 {
		c.log.FirstByteMS = max(int(time.Since(c.start).Milliseconds()), 1)
	}
}

// finish 按计费规则算出用量和扣费，结算并写日志。用独立的 context，客户端断开后也要写进去。
func (h *Handler) finish(reqCtx context.Context, c *call) {
	if c.log.Status == "" {
		c.log.Status = "upstream_error"
	}
	if c.log.Status == "client_cancelled" && c.log.CancelReason == "" {
		switch {
		case c.tracker.HasProgress:
			c.log.CancelReason = "after_content"
		case c.tracker.Seen():
			c.log.CancelReason = "after_usage"
		case c.gotResp:
			c.log.CancelReason = "header_only"
		default:
			c.log.CancelReason = "before_upstream"
		}
	}
	if len(c.trace) > 0 {
		last := &c.trace[len(c.trace)-1]
		if last.Attempt == c.log.Attempts && c.log.Status == "upstream_error" && last.Outcome != "return_error" {
			last.Outcome = "upstream_error"
		}
		c.log.AttemptTrace, _ = json.Marshal(c.trace)
	}
	u, estimated := c.settledUsage()
	c.log.InputTokens, c.log.CacheReadTokens, c.log.CacheWriteTokens = u.Input, u.CacheRead, u.CacheWrite
	c.log.OutputTokens, c.log.ReasoningTokens, c.log.UsageEstimated = u.Output, u.Reasoning, estimated
	c.log.TotalMS = int(time.Since(c.start).Milliseconds())

	// 计费规则（docs/decisions.md）：成功和用户断开要扣；上游出错、被拒绝不扣，用量照记
	// 价格规则（阶梯、分时段）：按实际用量和请求开始时间选出单价，日志记的是生效的单价和规则名
	if c.log.ChannelID != 0 {
		c.log.Prices, c.log.PriceRule = billing.Select(c.basePrices, c.rules, u, c.start)
		// Fast 在规则选出的单价（含长上下文价）上再乘倍率。以响应里的实际档位为准：被上游降回标准（default）按标准价；
		// 响应没写档位（有的中转会去掉）按请求的档位算
		if c.fastMultiplier.IsPositive() {
			if t := c.tracker.ServiceTier; t == "" || premiumTier(t) == "fast" {
				c.log.Prices = c.log.Prices.Scale(c.fastMultiplier)
				c.log.ServiceTier = "fast"
			} else {
				c.log.ServiceTier = "fast_downgraded"
			}
		}
	}
	if c.log.Status == "success" || c.log.Status == "client_cancelled" {
		c.log.Cost = billing.Cost(u, c.log.Prices, c.log.GroupRatio)
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(reqCtx), 10*time.Second)
	defer cancel()
	if err := h.Store.SettleRequest(ctx, &c.log); err != nil {
		slog.Error("结算失败", "request_id", c.log.RequestID, "cost", c.log.Cost, "err", err)
		return
	}
	// 对话留存在结算之后、失败不影响计费：调用日志写好才能挂上（外键）
	if c.capture != nil && c.clientBody != nil {
		if err := h.Store.SaveCapture(ctx, store.Capture{RequestID: c.log.RequestID, Session: c.session, Request: c.clientBody,
			Response: c.capture.buf, ResponseTruncated: c.capture.truncated}); err != nil {
			slog.Warn("对话留存失败", "request_id", c.log.RequestID, "err", err)
		}
	}
}

// settledUsage 决定用哪份用量计费，返回是否用了估算值。
func (c *call) settledUsage() (usage.Usage, bool) {
	if c.log.Status == "client_cancelled" && !c.gotResp {
		return usage.Usage{}, false
	}
	u := c.tracker.Result()
	if c.log.Status != "success" && c.log.Status != "client_cancelled" {
		return u, false
	}
	if c.gotResp {
		switch {
		case !c.tracker.InputReported():
			c.log.CacheStatus = "unknown"
		case u.CacheRead > 0:
			c.log.CacheStatus = "hit"
		case c.tracker.CacheReadReported() || c.tracker.CacheWriteReported():
			c.log.CacheStatus = "miss"
		default:
			c.log.CacheStatus = "unknown"
		}
	}
	estimated := false
	if !c.tracker.InputReported() {
		u.Input, estimated = usage.EstimateRequest(c.body), true
		if c.log.Status == "client_cancelled" && !c.tracker.Seen() && !c.tracker.HasProgress {
			slog.Info("收到响应头后取消", "cancel_stage", "header_only", "request_id", c.log.RequestID, "channel", c.log.ChannelName, "model", c.log.Model, "estimated_input", u.Input)
		}
	}
	if !c.tracker.OutputReported() && (c.log.Status == "success" || c.tracker.HasProgress) {
		u.Output, estimated = c.tracker.EstimatedOutput(), true
	}
	// 缓存占实报输入至少 3/4，估算量至多为实报的 5/6。只告警，保留原始账单。
	if c.log.UpstreamProtocol == usage.Messages {
		cache := u.CacheRead + u.CacheWrite
		if cache > 0 && u.Input >= cache && cache >= u.Input-u.Input/4 {
			if est := usage.EstimateRequest(c.body); est > 0 && (est*6+4)/5 <= u.Input {
				slog.Warn("疑似上游重复计入缓存", "request_id", c.log.RequestID, "channel", c.log.ChannelName, "model", c.log.Model, "input", u.Input, "cache_read", u.CacheRead, "cache_write", u.CacheWrite, "estimated_input", est)
			}
		}
	}
	return u, estimated
}

const minRedactedKeyLength = 4

func redactKey(b []byte, key string) []byte {
	if len(key) < minRedactedKeyLength || !bytes.Contains(b, []byte(key)) {
		return b
	}
	return bytes.ReplaceAll(b, []byte(key), []byte("***"))
}

func redactKeyText(text, key string) string {
	if len(key) < minRedactedKeyLength {
		return text
	}
	return strings.ReplaceAll(text, key, "***")
}

func newRequestID() string {
	return "req_" + strings.ToLower(rand.Text())
}

// truncate 按字节截到 n 以内。结果要写进数据库，必须是合法 UTF-8：切在多字节字符中间的残字节、
// 直接去掉，上游原文里的非法字节替换成 U+FFFD。
func truncate(s string, n int) string {
	s = strings.ToValidUTF8(s, "\uFFFD")
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "") + "…"
}

// ServeUsage 实现 GET /v1/usage：用 API key 查余额，给 Magpie 等工具的“余额查询”用（鉴权方式同对话请求）。
// available 是这个 key 实际还能花的钱：账户余额与 key 剩余限额取小。金额是美元，按 JSON 数字输出，不经过 float。
func (h *Handler) ServeUsage(w http.ResponseWriter, r *http.Request) {
	owner, ok := h.authenticate(w, r, usage.Chat)
	if !ok {
		return
	}
	num := func(d decimal.Decimal) json.RawMessage { return json.RawMessage(d.String()) }
	available := owner.Balance.Sub(owner.Reserved) // 扣掉进行中请求冻结的额度
	if owner.ProjectID != 0 {                      // 项目 key 花的是项目池，报项目池的余额
		owner.Balance, available = owner.ProjectBalance, owner.ProjectBalance.Sub(owner.ProjectReserved)
	}
	key := map[string]any{"name": owner.KeyName, "group": owner.GroupName, "quota_used": num(owner.QuotaUsed), "quota_limit": nil, "quota_remaining": nil}
	if owner.QuotaLimit != nil {
		remaining := owner.QuotaLimit.Sub(owner.QuotaUsed)
		key["quota_limit"], key["quota_remaining"] = num(*owner.QuotaLimit), num(remaining)
		available = decimal.Min(available, remaining)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"object": "usage", "currency": "USD", "balance": num(owner.Balance), "available": num(available), "key": key})
}

// ServeModels 实现 GET /v1/models，列出 key 所在分组能用的模型（OpenAI 格式）。
func (h *Handler) ServeModels(w http.ResponseWriter, r *http.Request) {
	owner, ok := h.authenticate(w, r, usage.Chat)
	if !ok {
		return
	}
	names, err := h.Store.GroupModels(r.Context(), owner.GroupID)
	if err != nil {
		writeError(w, usage.Chat, http.StatusInternalServerError, "查询模型失败，请稍后重试")
		return
	}
	type model struct {
		ID      string `json:"id"`
		Object  string `json:"object"`
		OwnedBy string `json:"owned_by"`
	}
	data := make([]model, len(names))
	for i, n := range names {
		data[i] = model{ID: n, Object: "model", OwnedBy: "lingshu"}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"object": "list", "data": data})
}
