package cache

import (
	"sync"
	"time"
)

type entry[V any] struct {
	expiresAt time.Time
	value     V
}

// TTLCache é um cache em memória thread-safe com expiração TTL e eviction FIFO
// para endpoints de metadados e KPIs estáveis (espelha api/app/cache.py).
type TTLCache[K comparable, V any] struct {
	mu      sync.RWMutex
	ttl     time.Duration
	maxSize int
	store   map[K]entry[V]
	order   []K
}

// New cria um TTLCache com TTL e capacidade máxima configuráveis.
func New[K comparable, V any](ttl time.Duration, maxSize int) *TTLCache[K, V] {
	if maxSize <= 0 {
		maxSize = 128
	}
	return &TTLCache[K, V]{
		ttl:     ttl,
		maxSize: maxSize,
		store:   make(map[K]entry[V], maxSize),
		order:   make([]K, 0, maxSize),
	}
}

// Get retorna o valor se presente e não expirado.
func (c *TTLCache[K, V]) Get(key K) (V, bool) {
	var zero V
	if c.ttl <= 0 {
		return zero, false
	}
	now := time.Now()
	c.mu.RLock()
	e, ok := c.store[key]
	c.mu.RUnlock()
	if !ok {
		return zero, false
	}
	if !now.Before(e.expiresAt) {
		c.mu.Lock()
		if curr, exists := c.store[key]; exists && !time.Now().Before(curr.expiresAt) {
			delete(c.store, key)
		}
		c.mu.Unlock()
		return zero, false
	}
	return e.value, true
}

// Set armazena o valor sob key com expiração relativa ao relógio monotônico do Go.
func (c *TTLCache[K, V]) Set(key K, value V) {
	if c.ttl <= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	if _, exists := c.store[key]; !exists {
		for len(c.store) >= c.maxSize && len(c.order) > 0 {
			oldest := c.order[0]
			c.order = c.order[1:]
			delete(c.store, oldest)
		}
		c.order = append(c.order, key)
	}
	c.store[key] = entry[V]{
		expiresAt: time.Now().Add(c.ttl),
		value:     value,
	}
}

// Clear esvazia o cache.
func (c *TTLCache[K, V]) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.store)
	c.order = c.order[:0]
}
