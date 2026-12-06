package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Receipts are the authoritative identity for installed packages. A unique
// legacy name match can be used for navigation, but never for replacement.
func installedLookupKey(v Mod, r gbReceipt) string {
	if r.ID > 0 {
		return fmt.Sprintf("id:%d", r.ID)
	}
	return "name:" + gbNameKey(v.Name) + ":" + gbNameKey(filepath.Base(v.Rel))
}
func installedSearchName(v Mod) string {
	s := strings.TrimSpace(v.Name)
	s = strings.TrimPrefix(s, "local~")
	if strings.HasPrefix(strings.ToLower(s), "nomercimods_") {
		s = s[len("nomercimods_"):]
	}
	s = gbSuffix.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "_", " ")
	s = strings.ReplaceAll(s, "-", " ")
	s = strings.TrimSpace(s)
	return s
}
func legacyGBLink(v Mod, rows []gbMod) (gbMod, bool) {
	names := map[string]bool{gbNameKey(v.Name): true, gbNameKey(filepath.Base(v.Rel)): true}
	delete(names, "")
	var found gbMod
	for _, m := range rows {
		if m.ID <= 0 || !names[gbNameKey(m.Name)] {
			continue
		}
		if found.ID != 0 && found.ID != m.ID {
			return gbMod{}, false
		}
		found = m
	}
	return found, found.ID > 0
}
func installedUpdateAvailable(v Mod, r gbReceipt, remote gbMod) bool {
	return r.ID > 0 && r.ID == remote.ID && newerGB(remote.Version, r.Version)
}

// Use the same clipping for card visuals and mouse targets. Inverted spans
// are never clickable, including buttons entirely beyond the viewport.
func visibleSpan(y, h, top, bottom int) (int, int, bool) {
	t, b := max(y, top), min(y+h, bottom)
	return t, b, b > t
}

// The startup snapshot is immutable except for consuming pending checks.
// Opening another page, refreshing the library or installing a mod cannot add work.
type libraryStartupItem struct {
	mod     Mod
	receipt gbReceipt
	key     string
}
type libraryStartupBatch struct {
	started bool
	items   []libraryStartupItem
}

func (b *libraryStartupBatch) begin(mods []Mod, receipts gbReceipts) {
	if b.started {
		return
	}
	b.started = true
	seen := map[string]bool{}
	for _, v := range mods {
		r := receipts[v.Rel]
		k := installedLookupKey(v, r)
		if seen[k] {
			continue
		}
		seen[k] = true
		b.items = append(b.items, libraryStartupItem{v, r, k})
	}
}
func (b *libraryStartupBatch) next() (libraryStartupItem, bool) {
	if len(b.items) == 0 {
		return libraryStartupItem{}, false
	}
	v := b.items[0]
	b.items = b.items[1:]
	return v, true
}
func (b *libraryStartupBatch) stop() { b.items = nil }

// Installed-mod metadata has its own cache, separate from download metadata.
// A failed request never replaces the last verified version.
const libraryCheckInterval = 30 * time.Minute
const libraryFailureInterval = time.Hour
const libraryNetworkPause = 15 * time.Minute
const libraryCacheTTL = 7 * 24 * time.Hour
const libraryStartupDelay = 10 * time.Second
const libraryRequestSpacing = 3 * time.Second

type libraryCacheRecord struct {
	Key     string    `json:"key"`
	ID      int       `json:"id,omitempty"`
	Name    string    `json:"name,omitempty"`
	Version string    `json:"version,omitempty"`
	Checked time.Time `json:"checked,omitempty"`
	Attempt time.Time `json:"attempt"`
	Failed  bool      `json:"failed,omitempty"`
}

func (r libraryCacheRecord) due(now time.Time, manual bool) bool {
	if manual {
		return true
	}
	elapsed := now.Sub(r.Attempt)
	if elapsed < 0 {
		return true
	}
	interval := libraryCheckInterval
	if r.Failed {
		interval = libraryFailureInterval
	}
	return r.Attempt.IsZero() || elapsed >= interval
}
func (r libraryCacheRecord) verified(now time.Time) bool {
	age := now.Sub(r.Checked)
	return r.ID > 0 && !r.Checked.IsZero() && age >= 0 && age < libraryCacheTTL
}
func libraryAutoPage(page string) bool {
	return page == "Home" || page == "My Mods" || page == "GameBanana"
}
func libraryCachePath(config string) string {
	if config == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(config), "installed-mod-updates.json")
}
func readLibraryCache(p string, now time.Time) map[string]libraryCacheRecord {
	out := map[string]libraryCacheRecord{}
	if p == "" {
		return out
	}
	b, err := smallRead(p)
	if err != nil {
		return out
	}
	var rows []libraryCacheRecord
	if json.Unmarshal(b, &rows) != nil {
		return out
	}
	for _, r := range rows {
		if len(out) >= 1000 {
			break
		}
		age := now.Sub(r.Attempt)
		if r.Key != "" && len(r.Key) <= 512 && age >= 0 && age < libraryCacheTTL {
			out[r.Key] = r
		}
	}
	return out
}
func writeLibraryCache(p string, records map[string]libraryCacheRecord, now time.Time) error {
	if p == "" {
		return nil
	}
	rows := make([]libraryCacheRecord, 0, len(records))
	for _, r := range records {
		if age := now.Sub(r.Attempt); age >= 0 && age < libraryCacheTTL {
			rows = append(rows, r)
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Attempt.After(rows[j].Attempt) })
	if len(rows) > 1000 {
		rows = rows[:1000]
	}
	b, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	if len(b) > 2<<20 {
		return fmt.Errorf("Update metadata cache exceeds limit")
	}
	if err = os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		return err
	}
	return atomicWrite(p, b)
}

func libraryPrefer(candidate, current libraryCacheRecord, manual, currentManual bool) bool {
	if manual != currentManual {
		return manual
	}
	return candidate.Attempt.Before(current.Attempt)
}
func libraryResumeAt(records map[string]libraryCacheRecord, now time.Time) time.Time {
	next := now.Add(libraryStartupDelay)
	var last libraryCacheRecord
	for _, r := range records {
		if r.Attempt.After(last.Attempt) {
			last = r
		}
	}
	if last.Failed && last.Attempt.Add(libraryNetworkPause).After(next) {
		next = last.Attempt.Add(libraryNetworkPause)
	}
	return next
}
func (r libraryCacheRecord) result(key string, m gbMod, now time.Time, failed bool) libraryCacheRecord {
	r.Key, r.Attempt, r.Failed = key, now, failed
	if !failed && m.ID > 0 && (m.Version != "" || !r.verified(now)) {
		r.ID, r.Name, r.Version, r.Checked = m.ID, m.Name, m.Version, now
	}
	return r
}
