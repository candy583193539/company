package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const SessionCookieName = "cms_session"

type Manager struct {
	secret       []byte
	secureCookie bool
	mu           sync.Mutex
	loginFails   map[string][]time.Time
	gbSubmits    map[string][]time.Time
}

type Session struct {
	AdminID  int64
	Username string
	CSRF     string
	Exp      int64
}

func NewManager(secretPath, envSecret string, secureCookie bool) (*Manager, error) {
	var sec []byte
	if strings.TrimSpace(envSecret) != "" {
		sec = []byte(envSecret)
	} else {
		if b, err := os.ReadFile(secretPath); err == nil && len(bytesTrim(b)) >= 32 {
			sec = bytesTrim(b)
		} else {
			sec = make([]byte, 32)
			if _, err := rand.Read(sec); err != nil {
				return nil, err
			}
			hexSec := hex.EncodeToString(sec)
			_ = os.MkdirAll(filepath.Dir(secretPath), 0700)
			_ = os.WriteFile(secretPath, []byte(hexSec), 0600)
			sec = []byte(hexSec)
		}
	}
	return &Manager{
		secret:       sec,
		secureCookie: secureCookie,
		loginFails:   make(map[string][]time.Time),
		gbSubmits:    make(map[string][]time.Time),
	}, nil
}

func bytesTrim(b []byte) []byte {
	return []byte(strings.TrimSpace(string(b)))
}

func HashPassword(plain string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.DefaultCost)
	return string(b), err
}

func VerifyPassword(hash, plain string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) == nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (m *Manager) sign(payload string) string {
	mac := hmac.New(sha256.New, m.secret)
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (m *Manager) CreateSession(w http.ResponseWriter, adminID int64, username string) *Session {
	s := &Session{
		AdminID:  adminID,
		Username: username,
		CSRF:     randomHex(16),
		Exp:      time.Now().Add(12 * time.Hour).Unix(),
	}
	payload := fmt.Sprintf("%d|%s|%s|%d", s.AdminID, s.Username, s.CSRF, s.Exp)
	encoded := base64.RawURLEncoding.EncodeToString([]byte(payload))
	token := encoded + "." + m.sign(encoded)
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   m.secureCookie,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   12 * 3600,
	})
	return s
}

func (m *Manager) ClearSession(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   m.secureCookie,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func (m *Manager) ParseSession(r *http.Request) (*Session, error) {
	c, err := r.Cookie(SessionCookieName)
	if err != nil || c.Value == "" {
		return nil, errors.New("no session")
	}
	parts := strings.Split(c.Value, ".")
	if len(parts) != 2 {
		return nil, errors.New("invalid token")
	}
	expected := m.sign(parts[0])
	if !hmac.Equal([]byte(parts[1]), []byte(expected)) {
		return nil, errors.New("invalid signature")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, err
	}
	fields := strings.Split(string(raw), "|")
	if len(fields) != 4 {
		return nil, errors.New("bad payload")
	}
	aid, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil {
		return nil, err
	}
	exp, err := strconv.ParseInt(fields[3], 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return nil, errors.New("expired")
	}
	return &Session{
		AdminID:  aid,
		Username: fields[1],
		CSRF:     fields[2],
		Exp:      exp,
	}, nil
}

func (m *Manager) VerifyCSRF(sess *Session, token string) bool {
	if sess == nil || token == "" {
		return false
	}
	return hmac.Equal([]byte(sess.CSRF), []byte(token))
}

// Brute-force login protection: max 5 failed attempts per 10 minutes
func (m *Manager) IsLoginLocked(ip string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	cutoff := time.Now().Add(-10 * time.Minute)
	var recent []time.Time
	for _, t := range m.loginFails[ip] {
		if t.After(cutoff) {
			recent = append(recent, t)
		}
	}
	m.loginFails[ip] = recent
	return len(recent) >= 5
}

func (m *Manager) RecordLoginFail(ip string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.loginFails[ip] = append(m.loginFails[ip], time.Now())
}

func (m *Manager) ClearLoginFail(ip string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.loginFails, ip)
}

// Anti-spam guestbook limiter: max 5 submissions per 10 minutes per IP
func (m *Manager) AllowGuestbook(ip string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	cutoff := time.Now().Add(-10 * time.Minute)
	var recent []time.Time
	for _, t := range m.gbSubmits[ip] {
		if t.After(cutoff) {
			recent = append(recent, t)
		}
	}
	if len(recent) >= 5 {
		m.gbSubmits[ip] = recent
		return false
	}
	m.gbSubmits[ip] = append(recent, time.Now())
	return true
}

func ClientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		return strings.TrimSpace(strings.Split(xff, ",")[0])
	}
	if xri := r.Header.Get("X-Real-IP"); xri != "" {
		return strings.TrimSpace(xri)
	}
	addr := r.RemoteAddr
	if idx := strings.LastIndex(addr, ":"); idx != -1 {
		return addr[:idx]
	}
	return addr
}
