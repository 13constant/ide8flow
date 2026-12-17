package workdb

import (
	"container/list"
	"sync"
)

// Cache is a byte-bounded LRU for immutable response bodies. Callers must
// check permissions and use a versioned key before every lookup.
type Cache[K comparable] struct {
	mu     sync.Mutex
	Limit  int
	size   int
	recent list.List
	index  map[K]*list.Element
}
type entry[K comparable] struct {
	key  K
	body []byte
}

func (c *Cache[K]) Get(key K) []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e := c.index[key]; e != nil {
		c.recent.MoveToFront(e)
		return e.Value.(entry[K]).body
	}
	return nil
}
func (c *Cache[K]) Put(key K, body []byte) {
	if len(body) == 0 || cap(body) > c.Limit {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.index == nil {
		c.index = make(map[K]*list.Element)
	}
	if c.index[key] != nil {
		return
	}
	c.index[key] = c.recent.PushFront(entry[K]{key, body})
	c.size += cap(body)
	for c.size > c.Limit {
		e := c.recent.Back()
		item := c.recent.Remove(e).(entry[K])
		delete(c.index, item.key)
		c.size -= cap(item.body)
	}
}
