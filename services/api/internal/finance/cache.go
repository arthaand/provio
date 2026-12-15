package finance

import (
	"context"
	"path"
	"sync"
	"time"
)

// memoryCacheEntry stores a cached payload with an expiration timestamp for
// local fallback when Redis (SENTRIX_REDIS_ADDR) is not configured or offline.
type memoryCacheEntry struct {
	data      []byte
	expiresAt time.Time
}

type tieredCache struct {
	redis Cache
	mu    sync.RWMutex
	mem   map[string]memoryCacheEntry
}

func newTieredCache(redis Cache) *tieredCache {
	return &tieredCache{
		redis: redis,
		mem:   make(map[string]memoryCacheEntry),
	}
}

func (c *tieredCache) Get(ctx context.Context, key string) ([]byte, bool, error) {
	if c == nil {
		return nil, false, nil
	}
	if c.redis != nil {
		if b, ok, err := c.redis.Get(ctx, key); err == nil && ok {
			return b, true, nil
		}
	}
	c.mu.RLock()
	e, ok := c.mem[key]
	c.mu.RUnlock()
	if !ok || time.Now().After(e.expiresAt) {
		return nil, false, nil
	}
	return e.data, true, nil
}

func (c *tieredCache) SetEx(ctx context.Context, key string, val []byte, ttl time.Duration) error {
	if c == nil {
		return nil
	}
	if c.redis != nil {
		_ = c.redis.SetEx(ctx, key, val, ttl)
	}
	cp := make([]byte, len(val))
	copy(cp, val)
	c.mu.Lock()
	c.mem[key] = memoryCacheEntry{data: cp, expiresAt: time.Now().Add(ttl)}
	c.mu.Unlock()
	return nil
}

func (c *tieredCache) DelPattern(ctx context.Context, pattern string) error {
	if c == nil {
		return nil
	}
	if c.redis != nil {
		_ = c.redis.DelPattern(ctx, pattern)
	}
	c.mu.Lock()
	for k := range c.mem {
		if matched, _ := path.Match(pattern, k); matched {
			delete(c.mem, k)
		}
	}
	c.mu.Unlock()
	return nil
}

func (m *Module) invalidateFinancialOverviewCache(ctx context.Context, merchantID string) {
	if m == nil || m.cache == nil || merchantID == "" {
		return
	}
	_ = m.cache.DelPattern(ctx, "provio:finance:exec-overview:*:"+merchantID+":*")
	_ = m.cache.DelPattern(ctx, "provio:finance:exec-overview:"+merchantID+":*")
}
