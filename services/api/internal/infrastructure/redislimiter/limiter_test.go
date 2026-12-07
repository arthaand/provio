package redislimiter

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// startMockRedis launches an in-process RESP2 server supporting PING and our token-bucket EVAL.
func startMockRedis(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	type state struct {
		tokens float64
		lastMs int64
	}
	var mu sync.Mutex
	buckets := map[string]*state{}

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				br := bufio.NewReader(c)
				for {
					val, err := readRESPValue(br)
					if err != nil {
						return
					}
					arr, ok := val.([]any)
					if !ok || len(arr) == 0 {
						return
					}
					cmd := strings.ToUpper(fmt.Sprint(arr[0]))
					switch cmd {
					case "PING":
						_, _ = io.WriteString(c, "+PONG\r\n")
					case "EVAL":
						key := fmt.Sprint(arr[3])
						rps, _ := strconv.ParseFloat(fmt.Sprint(arr[4]), 64)
						burst, _ := strconv.ParseFloat(fmt.Sprint(arr[5]), 64)
						nowMs, _ := strconv.ParseInt(fmt.Sprint(arr[6]), 10, 64)

						mu.Lock()
						st, ok := buckets[key]
						if !ok {
							st = &state{tokens: burst, lastMs: nowMs}
							buckets[key] = st
						} else {
							elapsed := float64(max(int64(0), nowMs-st.lastMs)) / 1000.0
							st.tokens = min(burst, st.tokens+elapsed*rps)
							st.lastMs = nowMs
						}
						if st.tokens >= 1.0 {
							st.tokens -= 1.0
							mu.Unlock()
							_, _ = io.WriteString(c, "*2\r\n:1\r\n:0\r\n")
						} else {
							waitMs := int64(((1.0 - st.tokens) / rps) * 1000.0)
							if waitMs < 1 {
								waitMs = 10
							}
							mu.Unlock()
							_, _ = io.WriteString(c, fmt.Sprintf("*2\r\n:0\r\n:%d\r\n", waitMs))
						}
					default:
						_, _ = io.WriteString(c, "-ERR unsupported\r\n")
					}
				}
			}(conn)
		}
	}()

	return ln.Addr().String()
}

func TestDistributedLimiterTokenBucket(t *testing.T) {
	addr := startMockRedis(t)
	lim := New(Config{Addr: addr, DialTimeout: time.Second, IOTimeout: time.Second})
	defer lim.Close()

	ctx := context.Background()
	if err := lim.Ping(ctx); err != nil {
		t.Fatalf("Ping failed: %v", err)
	}

	// Burst of 2: first two calls allowed, third throttled with positive retryAfter.
	for i := range 2 {
		ok, _, err := lim.Allow(ctx, "synchub:rl:SHOPEE", 5.0, 2)
		if err != nil || !ok {
			t.Fatalf("call %d expected allowed, got ok=%v err=%v", i+1, ok, err)
		}
	}
	ok, wait, err := lim.Allow(ctx, "synchub:rl:SHOPEE", 5.0, 2)
	if err != nil {
		t.Fatalf("3rd call unexpected err: %v", err)
	}
	if ok || wait <= 0 {
		t.Fatalf("expected 3rd call throttled with wait>0, got ok=%v wait=%v", ok, wait)
	}
}
