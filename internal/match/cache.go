package match

import "sync"

// Cache holds compiled patterns built from script strings (=/, !/, regmatch,
// /list and the like), so that a loop compiles each one once. Failures are
// kept too. It is bounded: when the young generation is full it becomes the old
// one, and what was not used since is dropped. It is safe for concurrent use.
// The zero value is not usable; use NewCache.
type Cache struct {
	mu         sync.Mutex
	size       int
	young, old map[cacheKey]cacheEntry
}

type cacheKey struct {
	style Style
	src   string
}

type cacheEntry struct {
	p   *Pattern
	err error
}

// NewCache returns a cache holding at most about 2*size patterns.
func NewCache(size int) *Cache {
	return &Cache{size: max(size, 1), young: map[cacheKey]cacheEntry{}}
}

// Compile is Compile with the result remembered.
func (c *Cache) Compile(style Style, src string) (*Pattern, error) {
	k := cacheKey{style, src}
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.young[k]; ok {
		return e.p, e.err
	}
	e, ok := c.old[k]
	if !ok {
		e.p, e.err = Compile(style, src)
	}
	if len(c.young) >= c.size {
		c.old, c.young = c.young, make(map[cacheKey]cacheEntry, c.size)
	}
	c.young[k] = e
	return e.p, e.err
}
