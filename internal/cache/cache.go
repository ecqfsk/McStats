package cache

import (
	"sync"
	"time"

	"github.com/mcstats/api/internal/models"
)

type entry struct {
	status    *models.ServerStatus
	expiresAt time.Time
}

// StatusCache is a simple TTL cache for server status responses.
type StatusCache struct {
	mu    sync.RWMutex
	items map[string]entry
	ttl   time.Duration
}

// New creates a status cache with the given TTL.
func New(ttl time.Duration) *StatusCache {
	if ttl <= 0 {
		ttl = 30 * time.Second
	}
	c := &StatusCache{
		items: make(map[string]entry),
		ttl:   ttl,
	}
	go c.cleanupLoop()
	return c
}

// Get returns a cached status if still valid.
func (c *StatusCache) Get(key string) (*models.ServerStatus, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	e, ok := c.items[key]
	if !ok || time.Now().After(e.expiresAt) {
		return nil, false
	}
	// Return a shallow copy with Cached=true
	cp := *e.status
	cp.Cached = true
	return &cp, true
}

// Set stores a status under key.
func (c *StatusCache) Set(key string, status *models.ServerStatus) {
	if status == nil {
		return
	}
	cp := *status
	cp.Cached = false
	c.mu.Lock()
	c.items[key] = entry{status: &cp, expiresAt: time.Now().Add(c.ttl)}
	c.mu.Unlock()
}

// Invalidate removes a key.
func (c *StatusCache) Invalidate(key string) {
	c.mu.Lock()
	delete(c.items, key)
	c.mu.Unlock()
}

// Len returns the number of entries (including possibly expired).
func (c *StatusCache) Len() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.items)
}

func (c *StatusCache) cleanupLoop() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		now := time.Now()
		c.mu.Lock()
		for k, e := range c.items {
			if now.After(e.expiresAt) {
				delete(c.items, k)
			}
		}
		c.mu.Unlock()
	}
}
