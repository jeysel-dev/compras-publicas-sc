package cache

import (
	"testing"
	"time"
)

func TestTTLCacheHitMissAndExpiry(t *testing.T) {
	c := New[string, int](50*time.Millisecond, 10)
	if _, ok := c.Get("k1"); ok {
		t.Fatal("expected miss on empty cache")
	}

	c.Set("k1", 42)
	v, ok := c.Get("k1")
	if !ok || v != 42 {
		t.Fatalf("got (%d, %v), want (42, true)", v, ok)
	}

	time.Sleep(70 * time.Millisecond)
	if _, ok := c.Get("k1"); ok {
		t.Fatal("expected miss after TTL expiration")
	}
}

func TestTTLCacheEviction(t *testing.T) {
	c := New[string, int](time.Minute, 2)
	c.Set("a", 1)
	c.Set("b", 2)
	c.Set("c", 3)

	if _, ok := c.Get("a"); ok {
		t.Fatal("expected oldest key 'a' to be evicted")
	}
	if v, ok := c.Get("b"); !ok || v != 2 {
		t.Fatalf("expected 'b'=2, got (%d, %v)", v, ok)
	}
	if v, ok := c.Get("c"); !ok || v != 3 {
		t.Fatalf("expected 'c'=3, got (%d, %v)", v, ok)
	}
}

func TestTTLCacheDisabledWhenZeroTTL(t *testing.T) {
	c := New[string, string](0, 10)
	c.Set("k", "v")
	if _, ok := c.Get("k"); ok {
		t.Fatal("expected cache to be disabled when TTL <= 0")
	}
}
