package main

import (
	"encoding/json"
	"sync"
)

// Session-only cache; never cache failed or partial results. Separate keys for
// search, page and sort prevent stale content from appearing under another query.
type gbCatalogKey struct {
	sort  string
	page  int
	query string
}
type gbCatalogCache struct {
	mu    sync.Mutex
	pages map[gbCatalogKey][]byte
	order []gbCatalogKey
}

func (c *gbCatalogCache) put(k gbCatalogKey, rows []gbMod) {
	// Store public metadata for browsing only, never executable download links.
	clean := append([]gbMod(nil), rows...)
	for i := range clean {
		clean[i].Files = nil
	}
	b, e := json.Marshal(clean)
	if e != nil || len(b) > 512<<10 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pages == nil {
		c.pages = make(map[gbCatalogKey][]byte)
	}
	if _, ok := c.pages[k]; ok {
		for i, v := range c.order {
			if v == k {
				c.order = append(c.order[:i], c.order[i+1:]...)
				break
			}
		}
	}
	if len(c.order) >= 16 {
		delete(c.pages, c.order[0])
		c.order = c.order[1:]
	}
	c.pages[k] = b
	c.order = append(c.order, k)
}
func (c *gbCatalogCache) get(k gbCatalogKey) ([]gbMod, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	b, ok := c.pages[k]
	if !ok {
		return nil, false
	}
	var rows []gbMod
	if json.Unmarshal(b, &rows) != nil {
		return nil, false
	}
	return rows, true
}
