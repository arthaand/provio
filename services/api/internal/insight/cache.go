package insight

import (
	"strings"
	"sync"
	"time"
)

// Cache keeps computed analytics per merchant, as the PROViO ETL service did.
// Imports and cost edits invalidate the merchant's entries.
type Cache struct {
	mu      sync.Mutex
	ttl     time.Duration
	entries map[string]cacheEntry
}

type cacheEntry struct {
	value   any
	expires time.Time
}

func NewCache(ttl time.Duration) *Cache {
	return &Cache{ttl: ttl, entries: make(map[string]cacheEntry)}
}

func cacheKey(merchantID, key string) string { return merchantID + "|" + key }

const (
	cacheSweepThreshold = 128
	cacheMaxEntries     = 512
)

// Get returns a fresh cached value for the merchant, lazily deleting expired entries.
func (c *Cache) Get(merchantID, key string) (any, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	k := cacheKey(merchantID, key)
	e, ok := c.entries[k]
	if !ok {
		return nil, false
	}
	if time.Now().After(e.expires) {
		delete(c.entries, k)
		return nil, false
	}
	return e.value, true
}

// Set stores a value for the merchant with bounded heap capacity.
func (c *Cache) Set(merchantID, key string, value any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	if len(c.entries) >= cacheSweepThreshold {
		for k, e := range c.entries {
			if now.After(e.expires) {
				delete(c.entries, k)
			}
		}
	}
	for len(c.entries) >= cacheMaxEntries {
		var oldestKey string
		var oldestExp time.Time
		for k, e := range c.entries {
			if oldestKey == "" || e.expires.Before(oldestExp) {
				oldestKey = k
				oldestExp = e.expires
			}
		}
		if oldestKey == "" {
			break
		}
		delete(c.entries, oldestKey)
	}
	c.entries[cacheKey(merchantID, key)] = cacheEntry{value: value, expires: now.Add(c.ttl)}
}

// Invalidate drops every cached value of the merchant.
func (c *Cache) Invalidate(merchantID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	prefix := merchantID + "|"
	for k := range c.entries {
		if strings.HasPrefix(k, prefix) {
			delete(c.entries, k)
		}
	}
}
