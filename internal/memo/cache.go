// Package memo holds bounded, process-local results. No prompts or keys go to disk.
package memo

import (
	"crypto/sha256"
	"encoding/json"
	"sync"
	"time"
)

type Key [32]byte

func Hash(fields ...string) Key {
	raw, _ := json.Marshal(fields)
	return sha256.Sum256(raw)
}

type entry struct {
	data          []byte
	used, expires time.Time
}
type Cache struct {
	mu                 sync.Mutex
	entries            map[Key]entry
	size, limit, count int
}

func New(count, limit int) *Cache {
	return &Cache{entries: make(map[Key]entry), limit: limit, count: count}
}
func (c *Cache) remove(k Key) { c.size -= len(c.entries[k].data); delete(c.entries, k) }

// Get returns immutable data. Expiration is independent of access frequency.
func (c *Cache) Get(k Key) []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[k]
	if !ok {
		return nil
	}
	now := time.Now()
	if !now.Before(e.expires) {
		c.remove(k)
		return nil
	}
	e.used = now
	c.entries[k] = e
	return e.data
}
func (c *Cache) Put(k Key, data []byte) {
	if len(data) == 0 || len(data) > c.limit {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.remove(k)
	now := time.Now()
	for len(c.entries) >= c.count || c.size+len(data) > c.limit {
		var oldest Key
		var last time.Time
		for id, e := range c.entries {
			if !now.Before(e.expires) {
				oldest = id
				break
			}
			if last.IsZero() || e.used.Before(last) {
				oldest, last = id, e.used
			}
		}
		c.remove(oldest)
	}
	c.entries[k] = entry{data, now, now.Add(time.Hour)}
	c.size += len(data)
}
