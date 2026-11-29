package barcode

import (
	"slices"
	"sync"
	"time"
)

// resultCache is a bounded TTL map. Each Client owns one, so there is no
// package-level state to reset between tests.
type resultCache struct {
	mu       sync.Mutex
	entries  map[string]cacheEntry
	capacity int
}

type cacheEntry struct {
	result  Result
	expires time.Time
}

func newResultCache(capacity int) *resultCache {
	return &resultCache{
		entries:  make(map[string]cacheEntry),
		capacity: capacity,
	}
}

func (c *resultCache) get(key string, now time.Time) (Result, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	entry, ok := c.entries[key]
	if !ok {
		return Result{}, false
	}
	if !now.Before(entry.expires) {
		delete(c.entries, key)
		return Result{}, false
	}

	return cloneResult(entry.result), true
}

func (c *resultCache) put(key string, result Result, expires, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if _, exists := c.entries[key]; !exists && len(c.entries) >= c.capacity {
		c.sweep(now)
		if len(c.entries) >= c.capacity {
			c.evictOne()
		}
	}

	c.entries[key] = cacheEntry{result: cloneResult(result), expires: expires}
}

func (c *resultCache) sweep(now time.Time) {
	for key, entry := range c.entries {
		if !now.Before(entry.expires) {
			delete(c.entries, key)
		}
	}
}

// evictOne drops an arbitrary entry when every slot is live. The upstream
// remains the source of truth, so which one goes is not worth tracking.
func (c *resultCache) evictOne() {
	for key := range c.entries {
		delete(c.entries, key)
		return
	}
}

func cloneResult(result Result) Result {
	result.Product.Tags = slices.Clone(result.Product.Tags)
	return result
}
