package httpapi

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	"strings"
	"sync"
	"time"
)

// Self-hosted 3x3 visual challenge CAPTCHA & progressive wrong-password cooldown guard,
// modeled directly on Loopa Seller (identity-service/delivery/http/onboarding_captcha.go & login_captcha.go).

const (
	captchaGridSize   = 9
	captchaTTL        = 5 * time.Minute
	captchaMinSolve   = 1200 * time.Millisecond
	captchaMinTargets = 2
	captchaMaxTargets = 4
	captchaMaxNonces  = 16384

	loginEmailCaptchaThreshold  = 3
	loginIPCaptchaThreshold     = 5
	forgotIPCaptchaThreshold    = 2
	loginFailureWindow          = 15 * time.Minute
	loginTrackerMaxTrackedItems = 16384
)

var (
	errCaptchaInvalid = errors.New("captcha invalid")
	errCaptchaWrong   = errors.New("captcha wrong answer")
	errCaptchaTooFast = errors.New("captcha solved too fast")
)

type captchaItem struct {
	Emoji string
	Label string
}

var provioCaptchaItems = []captchaItem{
	{"📦", "paket"},
	{"🛍️", "tas belanja"},
	{"🚚", "truk pengiriman"},
	{"🏷️", "label harga"},
	{"🛒", "keranjang"},
	{"🏪", "toko"},
	{"📊", "grafik"},
	{"🎁", "hadiah"},
	{"🧾", "faktur"},
}

type CaptchaTile struct {
	Emoji string `json:"emoji"`
}

type CaptchaChallenge struct {
	Token       string        `json:"token"`
	TargetEmoji string        `json:"target_emoji"`
	TargetLabel string        `json:"target_label"`
	Tiles       []CaptchaTile `json:"tiles"`
	ExpiresIn   int           `json:"expires_in"`
}

type captchaClaims struct {
	Scope  string `json:"s"`
	Answer uint16 `json:"a"` // bitmask of target tile indexes (0..8)
	Issued int64  `json:"i"` // unix millis
	Nonce  string `json:"n"`
}

type AuthCaptchaService struct {
	secret   []byte
	minSolve time.Duration
	mu       sync.Mutex
	used     map[string]time.Time
}

func NewAuthCaptchaService() *AuthCaptchaService {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		panic("captcha: cannot read random secret: " + err.Error())
	}
	return &AuthCaptchaService{
		secret:   secret,
		minSolve: captchaMinSolve,
		used:     make(map[string]time.Time),
	}
}

func captchaRandInt(n int) int {
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0
	}
	return int(v.Int64())
}

func captchaScopeHash(clientIP string) string {
	ip := strings.TrimSpace(clientIP)
	if ip == "" {
		ip = "unknown"
	}
	sum := sha256.Sum256([]byte("provio-auth-captcha-v1|" + ip))
	return hex.EncodeToString(sum[:16])
}

func (s *AuthCaptchaService) Issue(clientIP string, now time.Time) (CaptchaChallenge, error) {
	target := provioCaptchaItems[captchaRandInt(len(provioCaptchaItems))]
	decoys := make([]captchaItem, 0, len(provioCaptchaItems)-1)
	for _, it := range provioCaptchaItems {
		if it.Emoji != target.Emoji {
			decoys = append(decoys, it)
		}
	}

	targetCount := captchaMinTargets + captchaRandInt(captchaMaxTargets-captchaMinTargets+1)
	tiles := make([]CaptchaTile, captchaGridSize)
	var answer uint16

	positions := make([]int, captchaGridSize)
	for i := range positions {
		positions[i] = i
	}
	for i := len(positions) - 1; i > 0; i-- {
		j := captchaRandInt(i + 1)
		positions[i], positions[j] = positions[j], positions[i]
	}
	for i, pos := range positions {
		if i < targetCount {
			tiles[pos] = CaptchaTile{Emoji: target.Emoji}
			answer |= 1 << pos
		} else {
			tiles[pos] = CaptchaTile{Emoji: decoys[captchaRandInt(len(decoys))].Emoji}
		}
	}

	nonce := make([]byte, 12)
	if _, err := rand.Read(nonce); err != nil {
		return CaptchaChallenge{}, err
	}
	claims := captchaClaims{
		Scope:  captchaScopeHash(clientIP),
		Answer: answer,
		Issued: now.UnixMilli(),
		Nonce:  base64.RawURLEncoding.EncodeToString(nonce),
	}
	token, err := s.sign(claims)
	if err != nil {
		return CaptchaChallenge{}, err
	}
	return CaptchaChallenge{
		Token:       token,
		TargetEmoji: target.Emoji,
		TargetLabel: target.Label,
		Tiles:       tiles,
		ExpiresIn:   int(captchaTTL.Seconds()),
	}, nil
}

func (s *AuthCaptchaService) sign(c captchaClaims) (string, error) {
	payload, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	body := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(body))
	return body + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

// Verify checks HMAC signature, IP scope, TTL, single-use nonce, minimum solve duration, and tile selection.
func (s *AuthCaptchaService) Verify(token string, selected []int, clientIP string, now time.Time) error {
	body, sig, ok := strings.Cut(strings.TrimSpace(token), ".")
	if !ok {
		return errCaptchaInvalid
	}
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(body))
	gotSig, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil || !hmac.Equal(gotSig, mac.Sum(nil)) {
		return errCaptchaInvalid
	}
	raw, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return errCaptchaInvalid
	}
	var c captchaClaims
	if err := json.Unmarshal(raw, &c); err != nil || c.Scope != captchaScopeHash(clientIP) || c.Nonce == "" {
		return errCaptchaInvalid
	}
	issued := time.UnixMilli(c.Issued)
	if now.Sub(issued) > captchaTTL || now.Before(issued.Add(-2*time.Second)) {
		return errCaptchaInvalid
	}

	s.mu.Lock()
	for n, exp := range s.used {
		if now.After(exp) {
			delete(s.used, n)
		}
	}
	if _, seen := s.used[c.Nonce]; seen {
		s.mu.Unlock()
		return errCaptchaInvalid
	}
	if len(s.used) >= captchaMaxNonces {
		for k := range s.used {
			delete(s.used, k)
			break
		}
	}
	s.used[c.Nonce] = issued.Add(captchaTTL)
	s.mu.Unlock()

	if s.minSolve > 0 && now.Sub(issued) < s.minSolve {
		return errCaptchaTooFast
	}
	var picked uint16
	for _, p := range selected {
		if p < 0 || p >= captchaGridSize {
			return errCaptchaWrong
		}
		picked |= 1 << p
	}
	if picked != c.Answer {
		return errCaptchaWrong
	}
	return nil
}

type loginAttemptState struct {
	count         int
	lastFailed    time.Time
	cooldownUntil time.Time
}

// LoginSecurityGuard coordinates CAPTCHA escalation and progressive wrong-password cooldowns.
type LoginSecurityGuard struct {
	Captcha *AuthCaptchaService
	nowFn   func() time.Time

	mu       sync.Mutex
	byUser   map[string]*loginAttemptState
	byIP     map[string]*loginAttemptState
	forgotIP map[string]*loginAttemptState
}

func NewLoginSecurityGuard() *LoginSecurityGuard {
	return &LoginSecurityGuard{
		Captcha:  NewAuthCaptchaService(),
		nowFn:    time.Now,
		byUser:   make(map[string]*loginAttemptState),
		byIP:     make(map[string]*loginAttemptState),
		forgotIP: make(map[string]*loginAttemptState),
	}
}

func (g *LoginSecurityGuard) Now() time.Time {
	if g != nil && g.nowFn != nil {
		return g.nowFn()
	}
	return time.Now()
}

func normalizeGuardKey(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

// progressiveCooldownDuration escalates temporary lockout after repeated wrong passwords:
//   - 1..3 wrong attempts: no cooldown (3rd triggers CAPTCHA)
//   - 4th wrong attempt:   30 seconds
//   - 5th wrong attempt:   60 seconds (1 minute)
//   - 6th wrong attempt:   180 seconds (3 minutes)
//   - 7th+ wrong attempt:  900 seconds (15 minutes, matching Loopa Seller lockout)
func progressiveCooldownDuration(attempts int) time.Duration {
	switch {
	case attempts <= 3:
		return 0
	case attempts == 4:
		return 30 * time.Second
	case attempts == 5:
		return 60 * time.Second
	case attempts == 6:
		return 180 * time.Second
	default:
		return 15 * time.Minute
	}
}

func (g *LoginSecurityGuard) evictExpiredLocked(now time.Time) {
	for k, e := range g.byUser {
		if now.Sub(e.lastFailed) > loginFailureWindow && !now.Before(e.cooldownUntil) {
			delete(g.byUser, k)
		}
	}
	for k, e := range g.byIP {
		if now.Sub(e.lastFailed) > loginFailureWindow && !now.Before(e.cooldownUntil) {
			delete(g.byIP, k)
		}
	}
	for k, e := range g.forgotIP {
		if now.Sub(e.lastFailed) > loginFailureWindow {
			delete(g.forgotIP, k)
		}
	}
}

// ActiveCooldown returns remaining cooldown seconds (>0) if the identifier is currently locked out.
func (g *LoginSecurityGuard) ActiveCooldown(identifier string, now time.Time) (retryAfterSec int, attempts int) {
	g.mu.Lock()
	defer g.mu.Unlock()

	idKey := normalizeGuardKey(identifier)
	if idKey == "" {
		return 0, 0
	}
	e, ok := g.byUser[idKey]
	if !ok {
		return 0, 0
	}
	if now.Before(e.cooldownUntil) {
		rem := int(e.cooldownUntil.Sub(now).Seconds()) + 1
		if rem < 1 {
			rem = 1
		}
		return rem, e.count
	}
	return 0, e.count
}

// RequiresLoginCaptcha reports whether CAPTCHA verification is required before checking password.
func (g *LoginSecurityGuard) RequiresLoginCaptcha(identifier, clientIP string, now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()

	if idKey := normalizeGuardKey(identifier); idKey != "" {
		if e, ok := g.byUser[idKey]; ok && now.Sub(e.lastFailed) <= loginFailureWindow && e.count >= loginEmailCaptchaThreshold {
			return true
		}
	}
	if ipKey := strings.TrimSpace(clientIP); ipKey != "" {
		if e, ok := g.byIP[ipKey]; ok && now.Sub(e.lastFailed) <= loginFailureWindow && e.count >= loginIPCaptchaThreshold {
			return true
		}
	}
	return false
}

// RecordLoginFailure increments failure counters and applies progressive cooldown when threshold is exceeded.
func (g *LoginSecurityGuard) RecordLoginFailure(identifier, clientIP string, now time.Time) (requiresCaptcha bool, attempts int, cooldownSec int) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if len(g.byUser)+len(g.byIP)+len(g.forgotIP) > 2048 {
		g.evictExpiredLocked(now)
	}

	if idKey := normalizeGuardKey(identifier); idKey != "" {
		e, ok := g.byUser[idKey]
		if !ok || (now.Sub(e.lastFailed) > loginFailureWindow && !now.Before(e.cooldownUntil)) {
			if len(g.byUser) >= loginTrackerMaxTrackedItems {
				for k := range g.byUser {
					delete(g.byUser, k)
					break
				}
			}
			e = &loginAttemptState{}
			g.byUser[idKey] = e
		}
		e.count++
		e.lastFailed = now
		attempts = e.count
		if e.count >= loginEmailCaptchaThreshold {
			requiresCaptcha = true
		}
		if dur := progressiveCooldownDuration(e.count); dur > 0 {
			e.cooldownUntil = now.Add(dur)
			cooldownSec = int(dur.Seconds())
		}
	}

	if ipKey := strings.TrimSpace(clientIP); ipKey != "" {
		e, ok := g.byIP[ipKey]
		if !ok || now.Sub(e.lastFailed) > loginFailureWindow {
			if len(g.byIP) >= loginTrackerMaxTrackedItems {
				for k := range g.byIP {
					delete(g.byIP, k)
					break
				}
			}
			e = &loginAttemptState{}
			g.byIP[ipKey] = e
		}
		e.count++
		e.lastFailed = now
		if e.count >= loginIPCaptchaThreshold {
			requiresCaptcha = true
		}
	}

	return requiresCaptcha, attempts, cooldownSec
}

// ResetLogin clears failure counters and cooldown after a verified password or successful password reset.
func (g *LoginSecurityGuard) ResetLogin(identifier, clientIP string) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if idKey := normalizeGuardKey(identifier); idKey != "" {
		delete(g.byUser, idKey)
	}
	if ipKey := strings.TrimSpace(clientIP); ipKey != "" {
		delete(g.byIP, ipKey)
	}
}

// RequiresForgotCaptcha reports whether repeated forgot-password submissions from clientIP require CAPTCHA.
func (g *LoginSecurityGuard) RequiresForgotCaptcha(clientIP string, now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()

	ipKey := strings.TrimSpace(clientIP)
	if ipKey == "" {
		return false
	}
	if e, ok := g.forgotIP[ipKey]; ok && now.Sub(e.lastFailed) <= loginFailureWindow && e.count >= forgotIPCaptchaThreshold {
		return true
	}
	return false
}

// RecordForgotAttempt tracks forgot-password calls per client IP for CAPTCHA escalation.
func (g *LoginSecurityGuard) RecordForgotAttempt(clientIP string, now time.Time) (requiresCaptchaNext bool) {
	g.mu.Lock()
	defer g.mu.Unlock()

	ipKey := strings.TrimSpace(clientIP)
	if ipKey == "" {
		return false
	}
	e, ok := g.forgotIP[ipKey]
	if !ok || now.Sub(e.lastFailed) > loginFailureWindow {
		if len(g.forgotIP) >= loginTrackerMaxTrackedItems {
			for k := range g.forgotIP {
				delete(g.forgotIP, k)
				break
			}
		}
		e = &loginAttemptState{}
		g.forgotIP[ipKey] = e
	}
	e.count++
	e.lastFailed = now
	return e.count >= forgotIPCaptchaThreshold
}
