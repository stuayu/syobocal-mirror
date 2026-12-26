// Package server は HTTP の応答を作る。
package server

import (
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

// 1 件ごとの map や時刻の分。空の応答が大量に来ても上限で止まるように数える。
const overhead = 256

func cost(key string, v response) int { return overhead + len(key) + len(v.body) }

// CDN を素通りしたリクエストも DB に届きにくくする、プロセス内キャッシュ。
type cache struct {
	mu      sync.Mutex
	entries map[string]entry
	size    int
	max     int
	group   singleflight.Group
}

type entry struct {
	value   response
	expires time.Time
}

type response struct {
	status int
	body   []byte
}

func newCache(max int) *cache { return &cache{entries: map[string]entry{}, max: max} }

func (c *cache) fetch(key string, ttl time.Duration, make func() (response, error)) (response, error) {
	c.mu.Lock()
	e, ok := c.entries[key]
	c.mu.Unlock()
	if ok && time.Now().Before(e.expires) {
		return e.value, nil
	}
	v, err, _ := c.group.Do(key, func() (any, error) {
		value, err := make()
		if err == nil {
			c.put(key, entry{value, time.Now().Add(ttl)})
		}
		return value, err
	})
	if err != nil {
		return response{}, err
	}
	return v.(response), nil
}

func (c *cache) put(key string, e entry) {
	n := cost(key, e.value)
	if n > c.max/4 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if old, ok := c.entries[key]; ok {
		c.size -= cost(key, old.value)
	}
	// map の走査順は不定なので、あふれた分は適当に捨てる。
	for k, v := range c.entries {
		if c.size+n <= c.max {
			break
		}
		delete(c.entries, k)
		c.size -= cost(k, v.value)
	}
	c.entries[key] = e
	c.size += n
}
