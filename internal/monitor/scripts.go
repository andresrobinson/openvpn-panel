package monitor

import (
	"encoding/json"
	"os"
	"sync"
)

type AuthCache struct {
	path string
	mu   sync.Mutex
	max  int
}

type cacheEntry struct {
	Username string `json:"username"`
}

func NewAuthCache(path string, max int) *AuthCache {
	if max == 0 {
		max = 100
	}
	return &AuthCache{path: path, max: max}
}

func (c *AuthCache) Add(username string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	entries := c.load()
	entries = append(entries, cacheEntry{Username: username})
	if len(entries) > c.max {
		entries = entries[len(entries)-c.max:]
	}
	c.save(entries)
}

func (c *AuthCache) Exists(username string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	for _, e := range c.load() {
		if e.Username == username {
			return true
		}
	}
	return false
}

func (c *AuthCache) load() []cacheEntry {
	var entries []cacheEntry
	data, err := os.ReadFile(c.path)
	if err != nil {
		return entries
	}
	json.Unmarshal(data, &entries)
	return entries
}

func (c *AuthCache) save(entries []cacheEntry) {
	data, _ := json.Marshal(entries)
	os.WriteFile(c.path, data, 0600)
}