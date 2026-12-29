package api

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

// token 口径与 Archery 对齐：access 4h，refresh 3d，HS256。
const (
	accessTTL  = 4 * time.Hour
	refreshTTL = 72 * time.Hour
)

type claims struct {
	UserID int64  `json:"uid"`
	Type   string `json:"typ"` // access / refresh
	jwt.RegisteredClaims
}

func (s *Server) signToken(userID int64, typ string, ttl time.Duration) (string, error) {
	now := time.Now()
	c := claims{
		UserID: userID, Type: typ,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
			Issuer:    "dsc-platform",
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(s.JWTSecret)
}

func (s *Server) parseToken(tokenStr string) (*claims, error) {
	tok, err := jwt.ParseWithClaims(tokenStr, &claims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("非 HMAC 签名")
		}
		return s.JWTSecret, nil
	})
	if err != nil {
		return nil, err
	}
	c, ok := tok.Claims.(*claims)
	if !ok || !tok.Valid {
		return nil, errors.New("claims 非法")
	}
	return c, nil
}

func hashPassword(p string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(p), bcrypt.DefaultCost)
	return string(b), err
}

func randomPassword() string {
	buf := make([]byte, 12)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

// --------------------------------------------------------------------------
// 登录（失败锁定：同一用户名 5 次失败锁 15 分钟，进程内存）
// --------------------------------------------------------------------------

const (
	maxLoginFails = 5
	loginLockFor  = 15 * time.Minute
)

type loginFail struct {
	count       int
	lockedUntil time.Time
}

// loginLocked 返回剩余锁定秒数（0=未锁）。
func (s *Server) loginLocked(username string) int {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	f := s.loginFails[username]
	if f == nil || time.Now().After(f.lockedUntil) {
		return 0
	}
	return int(time.Until(f.lockedUntil).Seconds()) + 1
}

func (s *Server) loginFailed(username string) bool {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	if s.loginFails == nil {
		s.loginFails = map[string]*loginFail{}
	}
	f := s.loginFails[username]
	// 零值 lockedUntil 表示尚未锁定，不能当作已过期而重置计数
	if f == nil || (!f.lockedUntil.IsZero() && time.Now().After(f.lockedUntil)) {
		f = &loginFail{}
		s.loginFails[username] = f
	}
	f.count++
	if f.count >= maxLoginFails {
		f.lockedUntil = time.Now().Add(loginLockFor)
		return true
	}
	return false
}

func (s *Server) loginOK(username string) {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	delete(s.loginFails, username)
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, "请求体非法")
		return
	}
	if secs := s.loginLocked(req.Username); secs > 0 {
		writeErr(w, 423, fmt.Sprintf("失败次数过多，账号已临时锁定，请 %d 分钟后再试", (secs+59)/60))
		return
	}
	u, err := s.Store.GetUserByName(r.Context(), req.Username)
	if err != nil || u.Disabled ||
		bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.Password)) != nil {
		if s.loginFailed(req.Username) {
			s.Store.InsertAudit(r.Context(), nil, req.Username, "auth.locked", "",
				[]byte(`{"reason":"连续失败达到上限","lock_minutes":15}`), r.RemoteAddr)
		}
		// 统一报错，不泄露用户是否存在
		writeErr(w, 401, "用户名或密码错误")
		return
	}
	s.loginOK(req.Username)
	access, err := s.signToken(u.ID, "access", accessTTL)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	refresh, err := s.signToken(u.ID, "refresh", refreshTTL)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.Store.InsertAudit(r.Context(), &u.ID, u.Username, "auth.login", "", []byte("{}"), r.RemoteAddr)
	writeJSON(w, 200, map[string]any{
		"access": access, "refresh": refresh,
		"user": map[string]any{
			"id": u.ID, "username": u.Username,
			"display_name": u.DisplayName, "role": u.Role,
		},
	})
}

func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Refresh string `json:"refresh"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, "请求体非法")
		return
	}
	c, err := s.parseToken(req.Refresh)
	if err != nil || c.Type != "refresh" {
		writeErr(w, 401, "refresh token 无效")
		return
	}
	u, err := s.Store.GetUserByID(r.Context(), c.UserID)
	if err != nil || u.Disabled {
		writeErr(w, 401, "用户不存在或已停用")
		return
	}
	access, err := s.signToken(u.ID, "access", accessTTL)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]string{"access": access})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	u := ctxUser(r.Context())
	writeJSON(w, 200, map[string]any{
		"id": u.ID, "username": u.Username,
		"display_name": u.DisplayName, "role": u.Role,
	})
}

// --------------------------------------------------------------------------
// 参数工具
// --------------------------------------------------------------------------

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, 400, "id 非法")
		return 0, false
	}
	return id, true
}

func queryInt(r *http.Request, key string, def int) int {
	if v := r.URL.Query().Get(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func pageParams(r *http.Request, defLimit int) (limit, offset int) {
	limit = queryInt(r, "limit", defLimit)
	if limit <= 0 || limit > 1000 {
		limit = defLimit
	}
	offset = queryInt(r, "offset", 0)
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}
