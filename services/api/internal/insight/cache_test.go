package insight

import (
	"testing"
	"time"
)

func TestCacheIsolatesAndInvalidatesPerMerchant(t *testing.T) {
	c := NewCache(time.Minute)
	c.Set("m1", "k", 1)
	c.Set("m2", "k", 2)
	if v, ok := c.Get("m1", "k"); !ok || v != 1 {
		t.Fatalf("m1 = %v, %v", v, ok)
	}
	c.Invalidate("m1")
	if _, ok := c.Get("m1", "k"); ok {
		t.Fatal("m1 entry survived invalidation")
	}
	if v, ok := c.Get("m2", "k"); !ok || v != 2 {
		t.Fatalf("m2 entry lost: %v, %v", v, ok)
	}
}

func TestCacheExpires(t *testing.T) {
	c := NewCache(time.Nanosecond)
	c.Set("m", "k", 1)
	time.Sleep(time.Millisecond)
	if _, ok := c.Get("m", "k"); ok {
		t.Fatal("expired entry returned")
	}
}
