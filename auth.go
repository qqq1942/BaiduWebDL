package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	sessionCookieName = "bd_webdl_session"
	pbkdf2Iter        = 120000
	pbkdf2KeyLen      = 32
	maxLoginFailures  = 5
	lockoutDuration   = 10 * time.Minute
)

type SessionPayload struct {
	User  string `json:"u"`
	Exp   int64  `json:"exp"`
	Nonce string `json:"n"`
}

type FailRecord struct {
	Count       int
	WindowStart time.Time
	LockedUntil time.Time
}

type AuthManager struct {
	store       *ConfigStore
	limiterMu   sync.Mutex
	failRecords map[string]*FailRecord
}

func newAuthManager(store *ConfigStore) *AuthManager {
	return &AuthManager{
		store:       store,
		failRecords: make(map[string]*FailRecord),
	}
}

func pbkdf2SHA256(password, salt []byte, iter, keyLen int) []byte {
	hashLen := sha256.Size
	numBlocks := (keyLen + hashLen - 1) / hashLen
	dk := make([]byte, 0, numBlocks*hashLen)
	var blockIdx [4]byte

	for block := 1; block <= numBlocks; block++ {
		binary.BigEndian.PutUint32(blockIdx[:], uint32(block))
		mac := hmac.New(sha256.New, password)
		mac.Write(salt)
		mac.Write(blockIdx[:])
		u := mac.Sum(nil)
		t := make([]byte, len(u))
		copy(t, u)

		for i := 2; i <= iter; i++ {
			mac.Reset()
			mac.Write(u)
			u = mac.Sum(u[:0])
			for j := range t {
				t[j] ^= u[j]
			}
		}
		dk = append(dk, t...)
	}
	return dk[:keyLen]
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func hashPassword(password string) (string, string) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		panic(err)
	}
	dk := pbkdf2SHA256([]byte(password), salt, pbkdf2Iter, pbkdf2KeyLen)
	return hex.EncodeToString(salt), hex.EncodeToString(dk)
}

func verifyPassword(password, saltHex, expectedHashHex string) bool {
	salt, err := hex.DecodeString(saltHex)
	if err != nil {
		return false
	}
	expected, err := hex.DecodeString(expectedHashHex)
	if err != nil {
		return false
	}
	actual := pbkdf2SHA256([]byte(password), salt, pbkdf2Iter, len(expected))
	return subtle.ConstantTimeCompare(actual, expected) == 1
}

func isSecureRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		first := strings.TrimSpace(strings.Split(xff, ",")[0])
		if first != "" {
			return first
		}
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		return xri
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		return host
	}
	return r.RemoteAddr
}

func (a *AuthManager) createSessionToken(username string) (string, time.Time, error) {
	cfg := a.store.Get()
	days := cfg.SessionDays
	if days <= 0 {
		days = defaultSessionDays
	}
	exp := time.Now().Add(time.Duration(days) * 24 * time.Hour)
	raw, err := json.Marshal(SessionPayload{
		User:  username,
		Exp:   exp.Unix(),
		Nonce: randomHex(8),
	})
	if err != nil {
		return "", time.Time{}, err
	}
	encoded := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, []byte(cfg.SessionSecret))
	mac.Write([]byte(encoded))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return encoded + "." + sig, exp, nil
}

func (a *AuthManager) validateSession(r *http.Request) (string, bool) {
	c, err := r.Cookie(sessionCookieName)
	if err != nil || c.Value == "" {
		return "", false
	}
	parts := strings.Split(c.Value, ".")
	if len(parts) != 2 {
		return "", false
	}
	cfg := a.store.Get()
	if !cfg.Initialized || cfg.SessionSecret == "" {
		return "", false
	}
	mac := hmac.New(sha256.New, []byte(cfg.SessionSecret))
	mac.Write([]byte(parts[0]))
	expectedSig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(parts[1]), []byte(expectedSig)) != 1 {
		return "", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return "", false
	}
	var payload SessionPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return "", false
	}
	if time.Now().Unix() > payload.Exp || payload.User == "" || payload.User != cfg.Username {
		return "", false
	}
	return payload.User, true
}

func setAuthCookie(w http.ResponseWriter, r *http.Request, token string, exp time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  exp,
		MaxAge:   int(time.Until(exp).Seconds()),
		HttpOnly: true,
		Secure:   isSecureRequest(r),
		SameSite: http.SameSiteLaxMode,
	})
}

func clearAuthCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		Secure:   isSecureRequest(r),
		SameSite: http.SameSiteLaxMode,
	})
}

func (a *AuthManager) checkRateLimit(ip string) (bool, time.Duration) {
	a.limiterMu.Lock()
	defer a.limiterMu.Unlock()
	now := time.Now()
	rec, ok := a.failRecords[ip]
	if !ok {
		return true, 0
	}
	if now.Before(rec.LockedUntil) {
		return false, time.Until(rec.LockedUntil)
	}
	if now.Sub(rec.WindowStart) > lockoutDuration {
		delete(a.failRecords, ip)
	}
	return true, 0
}

func (a *AuthManager) recordFailure(ip string) (int, bool) {
	a.limiterMu.Lock()
	defer a.limiterMu.Unlock()
	now := time.Now()
	rec, ok := a.failRecords[ip]
	if !ok || now.Sub(rec.WindowStart) > lockoutDuration {
		rec = &FailRecord{Count: 0, WindowStart: now}
		a.failRecords[ip] = rec
	}
	rec.Count++
	if rec.Count >= maxLoginFailures {
		rec.LockedUntil = now.Add(lockoutDuration)
		return 0, true
	}
	return maxLoginFailures - rec.Count, false
}

func (a *AuthManager) clearFailure(ip string) {
	a.limiterMu.Lock()
	defer a.limiterMu.Unlock()
	delete(a.failRecords, ip)
}

func (a *AuthManager) handleSetup(w http.ResponseWriter, r *http.Request) {
	if a.store.Get().Initialized {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}
	if r.Method == http.MethodGet {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		io.WriteString(w, renderAuthPage("setup", "admin", ""))
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	_ = r.ParseForm()
	username := strings.TrimSpace(r.FormValue("username"))
	password := r.FormValue("password")
	confirm := r.FormValue("confirm_password")

	if len(username) < 2 || len(username) > 32 {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, renderAuthPage("setup", username, "用户名长度需在 2 到 32 个字符之间"))
		return
	}
	if len(password) < 6 || len(password) > 128 {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, renderAuthPage("setup", username, "密码长度至少需要 6 位"))
		return
	}
	if password != confirm {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, renderAuthPage("setup", username, "两次输入的密码不一致"))
		return
	}

	alreadyInit := false
	err := a.store.Update(func(c *AppConfig) error {
		if c.Initialized {
			alreadyInit = true
			return nil
		}
		salt, hash := hashPassword(password)
		c.Initialized = true
		c.Username = username
		c.PasswordSalt = salt
		c.PasswordHash = hash
		c.SessionSecret = randomHex(32)
		return nil
	})
	if alreadyInit {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}
	if err != nil {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, renderAuthPage("setup", username, "保存配置失败："+err.Error()))
		return
	}
	token, exp, err := a.createSessionToken(username)
	if err == nil {
		setAuthCookie(w, r, token, exp)
	}
	http.Redirect(w, r, "/", http.StatusFound)
}

func (a *AuthManager) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !a.store.Get().Initialized {
		http.Redirect(w, r, "/setup", http.StatusFound)
		return
	}
	if _, ok := a.validateSession(r); ok {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	if r.Method == http.MethodGet {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		io.WriteString(w, renderAuthPage("login", "", ""))
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	_ = r.ParseForm()
	ip := clientIP(r)
	username := strings.TrimSpace(r.FormValue("username"))
	password := r.FormValue("password")

	if allowed, wait := a.checkRateLimit(ip); !allowed {
		msg := fmt.Sprintf("错误次数过多，当前 IP 已锁定，请 %d 分 %d 秒后再试", int(wait.Minutes()), int(wait.Seconds())%60)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusTooManyRequests)
		io.WriteString(w, renderAuthPage("login", username, msg))
		return
	}

	cfg := a.store.Get()
	uOK := subtle.ConstantTimeCompare([]byte(username), []byte(cfg.Username)) == 1
	pOK := verifyPassword(password, cfg.PasswordSalt, cfg.PasswordHash)
	if !uOK || !pOK {
		rem, locked := a.recordFailure(ip)
		msg := fmt.Sprintf("用户名或密码错误（剩余尝试次数：%d）", rem)
		if locked {
			msg = "连续输错 5 次，当前 IP 已被锁定 10 分钟"
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusUnauthorized)
		io.WriteString(w, renderAuthPage("login", username, msg))
		return
	}

	a.clearFailure(ip)
	token, exp, err := a.createSessionToken(cfg.Username)
	if err != nil {
		http.Error(w, "Internal Error", http.StatusInternalServerError)
		return
	}
	setAuthCookie(w, r, token, exp)
	http.Redirect(w, r, "/", http.StatusFound)
}

func renderAuthPage(mode, username, errMsg string) string {
	alert := ""
	if errMsg != "" {
		alert = `<div class="err">` + html.EscapeString(errMsg) + `</div>`
	}
	if mode == "setup" {
		return fmt.Sprintf(`<!DOCTYPE html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>初始化密码 - 百度网盘极速Web</title><style>%s</style></head><body><div class="card">
<div class="hd"><div class="ico">⚡</div><div><h1>百度网盘 · 极速Web</h1><p>首次使用 · 初始化管理员访问密码</p></div></div>
%s<form method="post" action="/setup">
<label>管理员用户名</label><input name="username" value="%s" required minlength="2" maxlength="32" autocomplete="username">
<label>登录密码（至少 6 位）</label><input type="password" name="password" required minlength="6" maxlength="128" autocomplete="new-password">
<label>确认登录密码</label><input type="password" name="confirm_password" required minlength="6" maxlength="128" autocomplete="new-password">
<button type="submit">保存并进入控制台</button>
</form><div class="ft">纯原生 Web 零 VNC · 密码 PBKDF2-SHA256 加密存储</div></div></body></html>`, authCSS, alert, html.EscapeString(username))
	}
	return fmt.Sprintf(`<!DOCTYPE html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>安全登录 - 百度网盘极速Web</title><style>%s</style></head><body><div class="card">
<div class="hd"><div class="ico">🔒</div><div><h1>百度网盘 · 极速Web</h1><p>公网安全认证 · 验证后访问网盘与下载管理</p></div></div>
%s<form method="post" action="/login">
<label>用户名</label><input name="username" value="%s" required autocomplete="username" autofocus>
<label>密码</label><input type="password" name="password" required autocomplete="current-password">
<button type="submit">安全登录</button>
</form><div class="ft">防暴力破解已启用 · 连续失败 5 次锁定 10 分钟</div></div></body></html>`, authCSS, alert, html.EscapeString(username))
}

const authCSS = `*{box-sizing:border-box;margin:0;padding:0}
body{min-height:100vh;display:flex;align-items:center;justify-content:center;padding:20px;background:radial-gradient(circle at top,#182338,#0c1018 70%);color:#e9eef7;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI","PingFang SC","Microsoft YaHei",sans-serif}
.card{width:100%;max-width:400px;background:rgba(22,28,42,.95);border:1px solid rgba(92,140,255,.22);border-radius:16px;padding:28px 24px;box-shadow:0 20px 50px rgba(0,0,0,.45)}
.hd{display:flex;align-items:center;gap:12px;margin-bottom:20px}
.ico{width:42px;height:42px;border-radius:12px;background:linear-gradient(135deg,#2563eb,#38bdf8);display:flex;align-items:center;justify-content:center;font-size:20px;flex-shrink:0}
h1{font-size:19px;font-weight:700;color:#fff}
.hd p{font-size:12px;color:#8e9cb5;margin-top:3px}
.err{background:rgba(239,68,68,.15);border:1px solid rgba(239,68,68,.4);color:#fca5a5;padding:10px 12px;border-radius:10px;font-size:13px;margin-bottom:14px}
label{display:block;font-size:13px;color:#b4c1d8;margin:12px 0 6px}
input{width:100%;padding:11px 13px;border-radius:10px;border:1px solid #2b364d;background:#0f1522;color:#f4f7fc;font-size:14px;outline:none}
input:focus{border-color:#38bdf8}
button{width:100%;margin-top:18px;padding:12px;border:none;border-radius:10px;background:linear-gradient(135deg,#2563eb,#38bdf8);color:#fff;font-size:15px;font-weight:600;cursor:pointer}
button:hover{opacity:.92}
.ft{margin-top:16px;text-align:center;font-size:12px;color:#73809a}`
