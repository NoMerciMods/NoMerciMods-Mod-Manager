package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// Only persist the four public, unfiltered catalog rankings. Search terms and
// download URLs are deliberately excluded. Cache data is never install authority.
type diskCatalogPage struct {
	Sort  string    `json:"sort"`
	Page  int       `json:"page"`
	Saved time.Time `json:"saved"`
	Rows  []gbMod   `json:"rows"`
}

func catalogDiskPath(config string, k gbCatalogKey) string {
	if config == "" || k.query != "" || k.page < 1 || k.page > 4 {
		return ""
	}
	switch k.sort {
	case "Newest", "MostLiked", "MostDownloaded", "MostViewed":
	default:
		return ""
	}
	h := sha256.Sum256([]byte(k.sort + ":" + itoa(k.page)))
	return filepath.Join(filepath.Dir(config), "catalog-"+hex.EncodeToString(h[:8])+".json")
}
func storeCatalogPage(config string, k gbCatalogKey, rows []gbMod, now time.Time) {
	p := catalogDiskPath(config, k)
	if p == "" || len(rows) > 20 || len(rows) == 0 {
		return
	}
	if e := os.MkdirAll(filepath.Dir(p), 0755); e != nil {
		return
	}
	if safeDir(filepath.Dir(p)) != nil {
		return
	}
	if exists(p) {
		if i, e := safeInfo(p); e != nil || !i.Mode().IsRegular() {
			return
		}
	}
	clean := append([]gbMod(nil), rows...)
	for i := range clean {
		clean[i].Files = nil
	}
	b, e := json.Marshal(diskCatalogPage{k.sort, k.page, now, clean})
	if e != nil || len(b) > 512<<10 {
		return
	}
	_ = atomicWrite(p, b)
}
func loadCatalogPage(config string, k gbCatalogKey, now time.Time) ([]gbMod, bool) {
	p := catalogDiskPath(config, k)
	if p == "" || safeDir(filepath.Dir(p)) != nil {
		return nil, false
	}
	i, e := safeInfo(p)
	if e != nil || !i.Mode().IsRegular() || i.Size() > 512<<10 {
		return nil, false
	}
	b, e := smallRead(p)
	if e != nil {
		return nil, false
	}
	var c diskCatalogPage
	if json.Unmarshal(b, &c) != nil || c.Sort != k.sort || c.Page != k.page || len(c.Rows) > 20 || len(c.Rows) == 0 || c.Saved.IsZero() || now.Sub(c.Saved) < 0 || now.Sub(c.Saved) > 7*24*time.Hour {
		return nil, false
	}
	for i := range c.Rows {
		if c.Rows[i].ID <= 0 {
			return nil, false
		}
		c.Rows[i].Files = nil
	}
	return c.Rows, true
}
