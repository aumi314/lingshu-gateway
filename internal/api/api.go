// Package api 是管理端和用户端页面用的 JSON 接口，挂在 /api 下，用登录会话鉴权。
package api

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/aumi314/lingshu/internal/config"
	"github.com/aumi314/lingshu/internal/payments"
	"github.com/aumi314/lingshu/internal/relay"
	"github.com/aumi314/lingshu/internal/store"
)

type Server struct {
	Store     *store.Store
	Relay     *relay.Handler // 复用网关的上游客户端和渠道健康状态
	Web       fs.FS          // 前端构建产物，nil 时不提供页面
	PublicURL string
	Payments  *payments.Gateway
	FXURL     string // 实时汇率接口，测试时替换；空表示 fx.URL
	Site      config.Site
	// Storefront 非空时挂载外部静态门面；公开页面交给它，/console 和 /assets 仍用内置页面。
	Storefront *Storefront

	mail           *mailGateway
	emailLimitMu   sync.Mutex
	emailLimits    map[string][]time.Time
	guard          *loginGuard
	redeemGuard    *redeemGuard
	probeProgress  sync.Map // 进行中的检测：id → [已完成, 总请求数]
	probeAdmission sync.Mutex
}

func (s *Server) Register(mux *http.ServeMux) {
	// 登录
	s.guard = newLoginGuard()
	s.redeemGuard = &redeemGuard{fails: map[int64][]time.Time{}}
	if s.Site == (config.Site{}) {
		s.Site = config.DefaultSite()
	}
	if s.Payments == nil {
		s.Payments = payments.NewGateway()
	}
	s.registerPayments(mux)
	s.registerMail(mux)
	mux.HandleFunc("POST /api/auth/login", s.guardWrite(s.login))
	mux.HandleFunc("GET /api/auth/registration", s.registrationStatus)
	mux.HandleFunc("GET /api/auth/legal", s.legalDocs)
	mux.HandleFunc("POST /api/auth/register", s.guardWrite(s.registerWithCode))
	mux.HandleFunc("POST /api/auth/challenge", s.challenge)
	mux.HandleFunc("POST /api/auth/logout", s.guardWrite(s.logout))

	// 当前用户
	mux.HandleFunc("GET /api/me", s.user(s.me))
	mux.HandleFunc("GET /api/me/endpoints", s.user(s.getAPIEndpoints))
	mux.HandleFunc("PUT /api/me/preferences", s.user(s.setPreferences))
	mux.HandleFunc("PUT /api/me/password", s.user(s.changePassword))
	mux.HandleFunc("GET /api/me/models", s.user(s.myModels))
	mux.HandleFunc("GET /api/me/keys", s.user(s.listKeys))
	mux.HandleFunc("POST /api/me/keys", s.user(s.createKey))
	mux.HandleFunc("PATCH /api/me/keys/{id}", s.user(s.updateKey))
	mux.HandleFunc("DELETE /api/me/keys/{id}", s.user(s.deleteKey))
	mux.HandleFunc("GET /api/me/logs", s.user(s.myLogs))
	// 项目额度（docs/decisions.md「项目额度」）
	mux.HandleFunc("GET /api/me/projects", s.user(s.myProjects))
	mux.HandleFunc("POST /api/me/projects", s.user(s.createProject))
	mux.HandleFunc("POST /api/me/projects/join", s.user(s.joinProject))
	mux.HandleFunc("GET /api/me/projects/{id}", s.user(s.getProject))
	mux.HandleFunc("PATCH /api/me/projects/{id}", s.user(s.updateProject))
	mux.HandleFunc("POST /api/me/projects/{id}/invite-code", s.user(s.resetProjectCode))
	mux.HandleFunc("POST /api/me/projects/{id}/transfer", s.user(s.transferProject))
	mux.HandleFunc("POST /api/me/projects/{id}/owner", s.user(s.transferProjectOwner))
	mux.HandleFunc("DELETE /api/me/projects/{id}", s.user(s.closeProject))
	mux.HandleFunc("POST /api/me/projects/{id}/members/{uid}/approve", s.user(s.approveProjectMember))
	mux.HandleFunc("PUT /api/me/projects/{id}/members/{uid}/limit", s.user(s.setProjectMemberLimit))
	mux.HandleFunc("DELETE /api/me/projects/{id}/members/{uid}", s.user(s.removeProjectMember))
	mux.HandleFunc("GET /api/admin/projects", s.admin(s.adminProjects))
	mux.HandleFunc("PUT /api/admin/projects/{id}/frozen", s.admin(s.adminFreezeProject))

	// 管理端
	mux.HandleFunc("GET /api/admin/users", s.admin(s.listUsers))
	mux.HandleFunc("POST /api/admin/users", s.admin(s.createUser))
	mux.HandleFunc("PATCH /api/admin/users/{id}", s.admin(s.updateUser))
	mux.HandleFunc("POST /api/admin/users/{id}/balance", s.admin(s.adjustBalance))
	mux.HandleFunc("GET /api/admin/users/{id}/balance", s.admin(s.balanceHistory))
	mux.HandleFunc("PUT /api/admin/users/{id}/user-groups", s.admin(s.setUserGroups))
	mux.HandleFunc("GET /api/admin/registration-codes", s.admin(s.listRegistrationCodes))
	mux.HandleFunc("POST /api/admin/registration-codes", s.admin(s.createRegistrationCodes))
	mux.HandleFunc("DELETE /api/admin/registration-codes/{id}", s.admin(s.revokeRegistrationCode))

	// 兑换码充值
	mux.HandleFunc("GET /api/admin/redeem-codes", s.admin(s.listRedeemCodes))
	mux.HandleFunc("POST /api/admin/redeem-codes", s.admin(s.createRedeemCodes))
	mux.HandleFunc("DELETE /api/admin/redeem-codes/{id}", s.admin(s.revokeRedeemCode))
	mux.HandleFunc("POST /api/me/redeem", s.user(s.redeem))

	mux.HandleFunc("GET /api/admin/user-groups", s.admin(s.listUserGroups))
	mux.HandleFunc("POST /api/admin/user-groups", s.admin(s.saveUserGroup))
	mux.HandleFunc("PUT /api/admin/user-groups/{id}", s.admin(s.saveUserGroup))
	mux.HandleFunc("DELETE /api/admin/user-groups/{id}", s.admin(s.deleteUserGroup))

	mux.HandleFunc("GET /api/admin/groups", s.admin(s.listGroups))
	mux.HandleFunc("POST /api/admin/groups", s.admin(s.saveGroup))
	mux.HandleFunc("PUT /api/admin/groups/order", s.admin(s.reorderGroups))
	mux.HandleFunc("PUT /api/admin/groups/{id}", s.admin(s.saveGroup))
	mux.HandleFunc("GET /api/admin/groups/{id}/delete-impact", s.admin(s.groupDeleteImpact))
	mux.HandleFunc("DELETE /api/admin/groups/{id}", s.admin(s.deleteGroup))

	mux.HandleFunc("GET /api/admin/models", s.admin(s.listModels))
	mux.HandleFunc("POST /api/admin/models", s.admin(s.saveModel))
	mux.HandleFunc("PUT /api/admin/models/{id}", s.admin(s.saveModel))
	mux.HandleFunc("DELETE /api/admin/models/{id}", s.admin(s.deleteModel))

	mux.HandleFunc("GET /api/admin/channel-templates", s.admin(s.channelTemplates))
	mux.HandleFunc("GET /api/admin/channels", s.admin(s.listChannels))
	mux.HandleFunc("POST /api/admin/channels", s.admin(s.saveChannel))
	mux.HandleFunc("PUT /api/admin/channels/order", s.admin(s.reorderChannels))
	mux.HandleFunc("PUT /api/admin/channels/{id}", s.admin(s.saveChannel))
	mux.HandleFunc("DELETE /api/admin/channels/{id}", s.admin(s.deleteChannel))
	mux.HandleFunc("POST /api/admin/channels/fetch-models", s.admin(s.fetchModels))
	mux.HandleFunc("POST /api/admin/channels/probe", s.admin(s.probeChannel))
	mux.HandleFunc("POST /api/admin/channels/{id}/balance", s.admin(s.queryChannelBalance))
	mux.HandleFunc("GET /api/admin/probe-baselines", s.admin(s.listProbeBaselines))
	mux.HandleFunc("GET /api/admin/probes", s.admin(s.listProbes))
	mux.HandleFunc("POST /api/admin/probes", s.admin(s.startProbe))
	mux.HandleFunc("GET /api/admin/probes/{id}", s.admin(s.getProbe))

	mux.HandleFunc("GET /api/admin/logs", s.admin(s.adminLogs))
	mux.HandleFunc("GET /api/admin/logs/{id}/conversation", s.admin(s.logConversation))
	mux.HandleFunc("GET /api/site-config", s.getSiteConfig)
	mux.HandleFunc("GET /api/admin/settings", s.admin(s.getSettings))
	mux.HandleFunc("PUT /api/admin/settings", s.admin(s.putSettings))

	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "接口不存在")
	})

	// 其余路径交给前端页面
	if s.Web != nil {
		builtin := Static(s.Web, s.Site, s.Storefront != nil)
		if s.Storefront != nil {
			mux.Handle("/", s.Storefront.Handler(builtin))
		} else {
			mux.Handle("/", builtin)
		}
	} else if s.Storefront != nil {
		mux.Handle("/", s.Storefront.Handler(Static(nil, s.Site, true)))
	}
}

func (s *Server) site() config.Site {
	return s.Site.Normalized()
}

// ---- 通用 ----

type ctxKey struct{}

func currentUser(r *http.Request) *store.User {
	return r.Context().Value(ctxKey{}).(*store.User)
}

type handler func(w http.ResponseWriter, r *http.Request)

// user 要求已登录。
func (s *Server) user(next handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// 登录态下的写操作也要查来源，防止别的站点借用户的 cookie 改数据。
		if isWriteMethod(r.Method) && !s.allowWrite(w, r) {
			return
		}
		u, err := s.sessionUser(r)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "请先登录")
			return
		}
		ctx := store.WithActor(context.WithValue(r.Context(), ctxKey{}, u), u.ID) // 写操作日志时取操作人
		next(w, r.WithContext(ctx))
	}
}

// admin 要求已登录且是管理员。
func (s *Server) admin(next handler) http.HandlerFunc {
	return s.user(func(w http.ResponseWriter, r *http.Request) {
		if !isAdmin(currentUser(r).Role) {
			writeError(w, http.StatusForbidden, "只有管理员能做这个操作")
			return
		}
		next(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	if w.Header().Get("Cache-Control") == "" {
		w.Header().Set("Cache-Control", "no-store")
	}
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// writeStoreError 把数据层错误换成合适的状态码和提示，未知错误只记日志不外露。
func writeStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrKeyExpiration):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "要操作的记录不存在，可能已被删除，请刷新页面")
	case errors.Is(err, store.ErrUsernameTaken):
		writeError(w, http.StatusConflict, "用户名已存在，请换一个")
	case errors.Is(err, store.ErrNameTaken):
		writeError(w, http.StatusConflict, "名称已存在，换一个名称")
	case errors.Is(err, store.ErrInUse):
		writeError(w, http.StatusConflict, "还有数据在使用它，先解除关联再删除")
	default:
		slog.Error("接口出错", "err", err)
		writeError(w, http.StatusInternalServerError, "服务器出错了，请稍后重试")
	}
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "请求内容格式不对: "+err.Error())
		return false
	}
	return true
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "id 不对")
		return 0, false
	}
	return id, true
}

func ok(w http.ResponseWriter) {
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
