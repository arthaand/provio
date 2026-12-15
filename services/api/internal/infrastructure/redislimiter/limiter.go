// Package redislimiter implements a zero-dependency RESP2 TCP Redis client and
// atomic Lua token-bucket distributed rate limiter for multi-node SENTRIX API & Worker pods.
package redislimiter

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const tokenBucketLua = `
local key = KEYS[1]
local rate = tonumber(ARGV[1])
local burst = tonumber(ARGV[2])
local now_ms = tonumber(ARGV[3])
local ttl_sec = tonumber(ARGV[4])

local data = redis.call('HMGET', key, 'tokens', 'ts')
local tokens = tonumber(data[1])
local last_ms = tonumber(data[2])

if tokens == nil or last_ms == nil then
  tokens = burst
  last_ms = now_ms
else
  local elapsed = math.max(0, now_ms - last_ms) / 1000.0
  tokens = math.min(burst, tokens + elapsed * rate)
  last_ms = now_ms
end

if tokens >= 1.0 then
  tokens = tokens - 1.0
  redis.call('HMSET', key, 'tokens', tostring(tokens), 'ts', tostring(last_ms))
  redis.call('EXPIRE', key, ttl_sec)
  return {1, 0}
else
  local wait_ms = math.ceil(((1.0 - tokens) / rate) * 1000.0)
  redis.call('HMSET', key, 'tokens', tostring(tokens), 'ts', tostring(last_ms))
  redis.call('EXPIRE', key, ttl_sec)
  return {0, wait_ms}
end
`

type Config struct {
	Addr        string
	Password    string
	DB          int
	DialTimeout time.Duration
	IOTimeout   time.Duration
}

func LoadConfigFromEnv() Config {
	db, _ := strconv.Atoi(strings.TrimSpace(os.Getenv("SENTRIX_REDIS_DB")))
	return Config{
		Addr:        strings.TrimSpace(os.Getenv("SENTRIX_REDIS_ADDR")),
		Password:    os.Getenv("SENTRIX_REDIS_PASSWORD"),
		DB:          max(0, db),
		DialTimeout: 800 * time.Millisecond,
		IOTimeout:   800 * time.Millisecond,
	}
}

type Limiter struct {
	cfg  Config
	pool chan net.Conn
	mu   sync.Mutex
}

// NewFromEnv returns a distributed Redis limiter if SENTRIX_REDIS_ADDR is configured, or nil otherwise.
func NewFromEnv() *Limiter {
	cfg := LoadConfigFromEnv()
	if cfg.Addr == "" {
		return nil
	}
	return New(cfg)
}

func New(cfg Config) *Limiter {
	if strings.TrimSpace(cfg.Addr) == "" {
		return nil
	}
	if cfg.DialTimeout <= 0 {
		cfg.DialTimeout = 800 * time.Millisecond
	}
	if cfg.IOTimeout <= 0 {
		cfg.IOTimeout = 800 * time.Millisecond
	}
	return &Limiter{
		cfg:  cfg,
		pool: make(chan net.Conn, 16),
	}
}

func (l *Limiter) Addr() string {
	if l == nil {
		return ""
	}
	return l.cfg.Addr
}

func (l *Limiter) Close() {
	if l == nil {
		return
	}
	for {
		select {
		case c := <-l.pool:
			_ = c.Close()
		default:
			return
		}
	}
}

func (l *Limiter) acquire(ctx context.Context) (net.Conn, error) {
	select {
	case c := <-l.pool:
		return c, nil
	default:
	}
	var d net.Dialer
	d.Timeout = l.cfg.DialTimeout
	conn, err := d.DialContext(ctx, "tcp", l.cfg.Addr)
	if err != nil {
		return nil, err
	}
	if l.cfg.Password != "" {
		if _, err := execRESP(conn, l.cfg.IOTimeout, "AUTH", l.cfg.Password); err != nil {
			_ = conn.Close()
			return nil, err
		}
	}
	if l.cfg.DB > 0 {
		if _, err := execRESP(conn, l.cfg.IOTimeout, "SELECT", strconv.Itoa(l.cfg.DB)); err != nil {
			_ = conn.Close()
			return nil, err
		}
	}
	return conn, nil
}

func (l *Limiter) release(conn net.Conn) {
	if conn == nil {
		return
	}
	select {
	case l.pool <- conn:
	default:
		_ = conn.Close()
	}
}

// Ping verifies TCP + RESP2 connectivity to Redis.
func (l *Limiter) Ping(ctx context.Context) error {
	if l == nil {
		return fmt.Errorf("redis limiter nil")
	}
	conn, err := l.acquire(ctx)
	if err != nil {
		return err
	}
	resp, err := execRESP(conn, l.cfg.IOTimeout, "PING")
	if err != nil {
		_ = conn.Close()
		return err
	}
	l.release(conn)
	if s, ok := resp.(string); !ok || !strings.EqualFold(s, "PONG") {
		return fmt.Errorf("unexpected redis PING reply: %v", resp)
	}
	return nil
}

// Allow evaluates an atomic token-bucket check on Redis for key at rps & burst.
func (l *Limiter) Allow(ctx context.Context, key string, rps float64, burst int) (bool, time.Duration, error) {
	if l == nil {
		return false, 0, fmt.Errorf("redis limiter disabled")
	}
	if rps <= 0 {
		rps = 2.0
	}
	if burst < 1 {
		burst = 5
	}
	nowMs := time.Now().UTC().UnixMilli()
	ttlSec := max(60, int(float64(burst)/rps)*4)

	conn, err := l.acquire(ctx)
	if err != nil {
		return false, 0, err
	}
	reply, err := execRESP(
		conn,
		l.cfg.IOTimeout,
		"EVAL",
		tokenBucketLua,
		"1",
		key,
		strconv.FormatFloat(rps, 'f', 4, 64),
		strconv.Itoa(burst),
		strconv.FormatInt(nowMs, 10),
		strconv.Itoa(ttlSec),
	)
	if err != nil {
		_ = conn.Close()
		return false, 0, err
	}
	l.release(conn)

	arr, ok := reply.([]any)
	if !ok || len(arr) < 2 {
		return false, 0, fmt.Errorf("unexpected EVAL reply: %T", reply)
	}
	allowed := toInt64(arr[0]) == 1
	waitMs := toInt64(arr[1])
	return allowed, time.Duration(max(0, waitMs)) * time.Millisecond, nil
}

// Get fetches a cached value from Redis. Returns (nil, false, nil) on cache miss.
func (l *Limiter) Get(ctx context.Context, key string) ([]byte, bool, error) {
	if l == nil {
		return nil, false, nil
	}
	conn, err := l.acquire(ctx)
	if err != nil {
		return nil, false, err
	}
	reply, err := execRESP(conn, l.cfg.IOTimeout, "GET", key)
	if err != nil {
		_ = conn.Close()
		return nil, false, err
	}
	l.release(conn)
	if reply == nil {
		return nil, false, nil
	}
	if s, ok := reply.(string); ok {
		return []byte(s), true, nil
	}
	return nil, false, nil
}

// SetEx stores a value in Redis with an expiration TTL.
func (l *Limiter) SetEx(ctx context.Context, key string, val []byte, ttl time.Duration) error {
	if l == nil {
		return nil
	}
	ttlSec := int(ttl.Seconds())
	if ttlSec < 1 {
		ttlSec = 1
	}
	conn, err := l.acquire(ctx)
	if err != nil {
		return err
	}
	_, err = execRESP(conn, l.cfg.IOTimeout, "SET", key, string(val), "EX", strconv.Itoa(ttlSec))
	if err != nil {
		_ = conn.Close()
		return err
	}
	l.release(conn)
	return nil
}

// DelPattern deletes all keys matching the given Redis glob pattern.
func (l *Limiter) DelPattern(ctx context.Context, pattern string) error {
	if l == nil {
		return nil
	}
	conn, err := l.acquire(ctx)
	if err != nil {
		return err
	}
	reply, err := execRESP(conn, l.cfg.IOTimeout, "KEYS", pattern)
	if err != nil {
		_ = conn.Close()
		return err
	}
	arr, ok := reply.([]any)
	if !ok || len(arr) == 0 {
		l.release(conn)
		return nil
	}
	args := make([]string, 0, len(arr)+1)
	args = append(args, "DEL")
	for _, item := range arr {
		if k, ok := item.(string); ok && k != "" {
			args = append(args, k)
		}
	}
	if len(args) > 1 {
		if _, err := execRESP(conn, l.cfg.IOTimeout, args...); err != nil {
			_ = conn.Close()
			return err
		}
	}
	l.release(conn)
	return nil
}

func toInt64(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case string:
		n, _ := strconv.ParseInt(x, 10, 64)
		return n
	default:
		return 0
	}
}

func execRESP(conn net.Conn, timeout time.Duration, args ...string) (any, error) {
	_ = conn.SetDeadline(time.Now().Add(timeout))
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("*%d\r\n", len(args)))
	for _, a := range args {
		sb.WriteString(fmt.Sprintf("$%d\r\n%s\r\n", len(a), a))
	}
	if _, err := io.WriteString(conn, sb.String()); err != nil {
		return nil, err
	}
	br := bufio.NewReader(conn)
	return readRESPValue(br)
}

func readRESPValue(br *bufio.Reader) (any, error) {
	line, err := br.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimRight(line, "\r\n")
	if len(line) == 0 {
		return nil, fmt.Errorf("empty RESP reply")
	}
	prefix, payload := line[0], line[1:]
	switch prefix {
	case '+':
		return payload, nil
	case '-':
		return nil, fmt.Errorf("redis error: %s", payload)
	case ':':
		return strconv.ParseInt(payload, 10, 64)
	case '$':
		n, err := strconv.Atoi(payload)
		if err != nil {
			return nil, err
		}
		if n < 0 {
			return nil, nil
		}
		buf := make([]byte, n+2)
		if _, err := io.ReadFull(br, buf); err != nil {
			return nil, err
		}
		return string(buf[:n]), nil
	case '*':
		n, err := strconv.Atoi(payload)
		if err != nil {
			return nil, err
		}
		if n < 0 {
			return nil, nil
		}
		items := make([]any, 0, n)
		for range n {
			v, err := readRESPValue(br)
			if err != nil {
				return nil, err
			}
			items = append(items, v)
		}
		return items, nil
	default:
		return nil, fmt.Errorf("unknown RESP prefix %q", prefix)
	}
}
