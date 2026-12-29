// Package API HTTP 层：chi 路由 + JWT/RBAC + 审计中间件。
package api

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"dsc-platform/server/internal/secret"
	"dsc-platform/server/internal/store"
)

type Server struct {
	Store          *store.Store
	Box            *secret.Box
	JWTSecret      []byte
	ReportDir      string
	AllowedOrigins map[string]bool // CORS 显式白名单；空=拒绝跨域

	loginMu    sync.Mutex
	loginFails map[string]*loginFail // 登录失败锁定（按用户名，进程内存）

	openMu      sync.Mutex
	openBuckets map[int64]*openBucket // Open API 每 Key 令牌桶限流
}

func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(120 * time.Second))
	r.Use(s.cors)

	r.Post("/api/auth/login", s.handleLogin)
	r.Post("/api/auth/refresh", s.handleRefresh)

	// 部署探活（nginx/systemd/负载均衡健康检查，无认证）
	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "service": "dsc-api"})
	})

	// Open API：能力对外输出（API Key 认证，独立于控制台 JWT）
	r.Route("/open/v1", func(r chi.Router) {
		r.Use(s.openKeyAuth)
		r.Get("/ping", s.handleOpenPing)
		r.Post("/identify", s.handleOpenIdentify)
		r.Get("/lookup", s.handleOpenLookup)
		r.Get("/classifications", s.handleOpenClassifications)
		r.Get("/rules", s.handleOpenRules)
	})

	r.Group(func(r chi.Router) {
		r.Use(s.authMiddleware)
		r.Get("/api/auth/me", s.handleMe)

		// 只读端点：所有角色可访问（auditor 仅此类）
		r.Get("/api/stats", s.handleStats)
		r.Get("/api/datasources", s.handleListDataSources)
		r.Get("/api/tasks", s.handleListTasks)
		r.Get("/api/tasks/{id}", s.handleGetTask)
		r.Get("/api/tasks/{id}/jobs", s.handleTaskJobs)
		r.Get("/api/tasks/{id}/gaps", s.handleTaskGaps)
		r.Get("/api/tasks/{id}/diff", s.handleTaskDiff)
		r.Get("/api/assets/instances", s.handleAssetInstances)
		r.Get("/api/assets/catalog", s.handleAssetCatalog)
		r.Get("/api/assets/databases", s.handleAssetDBs)
		r.Get("/api/assets/tables", s.handleAssetTables)
		r.Get("/api/assets/columns", s.handleAssetColumns)
		r.Get("/api/findings", s.handleListFindings)
		r.Get("/api/findings/{id}", s.handleGetFinding)
		r.Get("/api/rules", s.handleListRules)
		r.Get("/api/schedules", s.handleListSchedules)
		r.Get("/api/reports", s.handleListReports)
		r.Get("/api/reports/{id}/download", s.handleDownloadReport)
		r.With(s.requireRole("admin", "auditor")).Get("/api/audit", s.handleListAudit)
		r.With(s.requireRole("admin", "auditor")).Get("/api/audit/export", s.handleAuditExport)
		r.With(s.requireRole("admin")).Get("/api/users", s.handleListUsers)
		r.With(s.requireRole("admin")).Get("/api/settings/webhook", s.handleGetWebhook)
		r.With(s.requireRole("admin")).Get("/api/keys", s.handleListKeys)
		r.With(s.requireRole("admin")).Post("/api/keys", s.handleCreateKey)
		r.With(s.requireRole("admin")).Post("/api/keys/{id}/revoke", s.handleRevokeKey)

		// 操作端点
		r.With(s.requireRole("admin")).Post("/api/datasources", s.handleCreateDataSource)
		r.With(s.requireRole("admin")).Delete("/api/datasources/{id}", s.handleDeleteDataSource)
		r.With(s.requireRole("admin", "operator")).Post("/api/datasources/{id}/test", s.handleTestDataSource)
		r.With(s.requireRole("admin", "operator")).Post("/api/tasks", s.handleCreateTask)
		r.With(s.requireRole("admin", "operator")).Post("/api/tasks/{id}/cancel", s.handleCancelTask)
		r.With(s.requireRole("admin", "reviewer")).Post("/api/findings/{id}/review", s.handleReview)
		r.With(s.requireRole("admin", "reviewer")).Post("/api/findings/batch-review", s.handleBatchReview)
		r.With(s.requireRole("admin", "reviewer")).Put("/api/findings/{id}", s.handleUpdateFinding)
		r.With(s.requireRole("admin", "operator")).Post("/api/schedules", s.handleCreateSchedule)
		r.With(s.requireRole("admin", "operator")).Put("/api/schedules/{id}", s.handleUpdateSchedule)
		r.With(s.requireRole("admin", "operator")).Delete("/api/schedules/{id}", s.handleDeleteSchedule)
		r.With(s.requireRole("admin", "operator")).Post("/api/schedules/{id}/trigger", s.handleTriggerSchedule)
		r.With(s.requireRole("admin")).Put("/api/rules/{ruleID}", s.handleSetRule)
		r.With(s.requireRole("admin")).Post("/api/rules/custom", s.handleCreateCustomRule)
		r.With(s.requireRole("admin")).Put("/api/rules/custom/{id}", s.handleUpdateCustomRule)
		r.With(s.requireRole("admin")).Delete("/api/rules/custom/{id}", s.handleDeleteCustomRule)
		r.With(s.requireRole("admin", "operator")).Post("/api/rules/test", s.handleTestCustomRule)
		r.With(s.requireRole("admin", "operator", "reviewer")).Post("/api/tasks/{id}/report", s.handleGenerateReport)
		r.With(s.requireRole("admin")).Post("/api/users", s.handleCreateUser)
		r.With(s.requireRole("admin")).Put("/api/users/{id}/disabled", s.handleSetUserDisabled)
		r.With(s.requireRole("admin")).Put("/api/settings/webhook", s.handlePutWebhook)
		r.With(s.requireRole("admin")).Post("/api/settings/webhook/test", s.handleTestWebhook)
	})
	return r
}

func (s *Server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && s.AllowedOrigins[origin] {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// --------------------------------------------------------------------------
// 响应与上下文工具
// --------------------------------------------------------------------------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func readJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	return json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20)).Decode(v)
}

type ctxKey string

const userCtxKey ctxKey = "user"

func ctxUser(ctx context.Context) *store.User {
	u, _ := ctx.Value(userCtxKey).(*store.User)
	return u
}

// audit 写审计日志（操作留痕）。
func (s *Server) audit(r *http.Request, action, target string, detail any) {
	u := ctxUser(r.Context())
	var uid *int64
	username := ""
	if u != nil {
		uid = &u.ID
		username = u.Username
	}
	buf, _ := json.Marshal(detail)
	s.Store.InsertAudit(r.Context(), uid, username, action, target, buf, r.RemoteAddr)
}

// --------------------------------------------------------------------------
// 认证中间件与 RBAC
// --------------------------------------------------------------------------

func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := r.Header.Get("Authorization")
		if !strings.HasPrefix(h, "Bearer ") {
			writeErr(w, http.StatusUnauthorized, "缺少 Bearer token")
			return
		}
		claims, err := s.parseToken(strings.TrimPrefix(h, "Bearer "))
		if err != nil {
			writeErr(w, http.StatusUnauthorized, "token 无效或已过期")
			return
		}
		if claims.Type != "access" {
			writeErr(w, http.StatusUnauthorized, "需要 access token")
			return
		}
		u, err := s.Store.GetUserByID(r.Context(), claims.UserID)
		if err != nil || u.Disabled {
			writeErr(w, http.StatusUnauthorized, "用户不存在或已停用")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userCtxKey, u)))
	})
}

func (s *Server) requireRole(roles ...string) func(http.Handler) http.Handler {
	allow := map[string]bool{}
	for _, role := range roles {
		allow[role] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u := ctxUser(r.Context())
			if u == nil || !allow[u.Role] {
				writeErr(w, http.StatusForbidden, "角色无权执行此操作")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// --------------------------------------------------------------------------
// 系统管理
// --------------------------------------------------------------------------

func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.Store.ListUsers(r.Context())
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"items": users})
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username    string `json:"username"`
		Password    string `json:"password"`
		DisplayName string `json:"display_name"`
		Role        string `json:"role"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, "请求体非法")
		return
	}
	if req.Username == "" || len(req.Password) < 8 {
		writeErr(w, 400, "用户名必填，密码至少 8 位")
		return
	}
	switch req.Role {
	case "admin", "operator", "reviewer", "auditor":
	default:
		writeErr(w, 400, "角色必须是 admin/operator/reviewer/auditor")
		return
	}
	hash, err := hashPassword(req.Password)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	u, err := s.Store.CreateUser(r.Context(), req.Username, hash, req.DisplayName, req.Role)
	if err != nil {
		writeErr(w, 400, "创建失败（用户名可能已存在）")
		return
	}
	s.audit(r, "user.create", req.Username, map[string]string{"role": req.Role})
	writeJSON(w, 201, u)
}

func (s *Server) handleSetUserDisabled(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		Disabled bool `json:"disabled"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, "请求体非法")
		return
	}
	if err := s.Store.SetUserDisabled(r.Context(), id, req.Disabled); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.audit(r, "user.disabled", chi.URLParam(r, "id"), req)
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

func (s *Server) handleListAudit(w http.ResponseWriter, r *http.Request) {
	limit, offset := pageParams(r, 50)
	items, total, err := s.Store.ListAudit(r.Context(), limit, offset)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"items": items, "total": total})
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	st, err := s.Store.Stats(r.Context())
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, st)
}

// SeedAdmin 首次启动无用户时创建管理员（密码来自环境变量，缺省随机并打印一次）。
func (s *Server) SeedAdmin(ctx context.Context, password string) {
	n, err := s.Store.CountUsers(ctx)
	if err != nil || n > 0 {
		return
	}
	if password == "" {
		password = randomPassword()
		log.Printf("初始管理员账号 admin，密码（仅显示一次）: %s", password)
	}
	hash, err := hashPassword(password)
	if err != nil {
		log.Printf("创建初始管理员失败: %v", err)
		return
	}
	if _, err := s.Store.CreateUser(ctx, "admin", hash, "系统管理员", "admin"); err != nil {
		log.Printf("创建初始管理员失败: %v", err)
	}
}
