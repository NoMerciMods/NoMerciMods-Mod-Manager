package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"time"
)

type availabilityResult struct {
	id  int
	mod gbMod
}

var availabilityCache = map[int]gbMetadataRecord{}
var availabilityPending = map[int]bool{}
var availabilityQueue []int
var availabilityRunning int
var metadataRetry = map[int]time.Time{}

var availabilityDone = make(chan availabilityResult, 64)

func rememberGBDetails(m gbMod) {
	if m.ID > 0 && (m.Files != nil || m.downloadCount() != nil) {
		old := availabilityCache[m.ID]
		m = withGBMetadata(m, old, time.Now())
		availabilityCache[m.ID] = gbMetadataRecord{ID: m.ID, Version: m.Version, Files: m.Files, Downloads: m.downloadCount(), At: time.Now()}
	}
}
func cachedGB(m gbMod) gbMod {
	return withGBMetadata(m, availabilityCache[m.ID], time.Now())
}
func freshGBFiles(m gbMod) bool {
	return m.Files != nil || (availabilityCache[m.ID].Files != nil && gbMetadataUsable(m, availabilityCache[m.ID], time.Now(), gbMetadataFresh))
}
func scheduleGBAvailability(rows []gbMod) {
	for _, m := range rows {
		if m.ID <= 0 || availabilityPending[m.ID] || time.Since(metadataRetry[m.ID]) < time.Minute {
			continue
		}
		if m.Files != nil && m.downloadCount() != nil {
			rememberGBDetails(m)
		}
		if freshGBFiles(m) && cachedGB(m).downloadCount() != nil {
			continue
		}
		if len(availabilityQueue) >= 80 {
			continue
		}
		availabilityPending[m.ID] = true
		availabilityQueue = append(availabilityQueue, m.ID)
	}
	startGBAvailability()
}
func startGBAvailability() {
	for availabilityRunning < 4 && len(availabilityQueue) > 0 {
		id := availabilityQueue[0]
		availabilityQueue = availabilityQueue[1:]
		availabilityRunning++
		go func() {
			m, e := gbAvailabilityDetail(id)
			if e != nil {
				m = gbMod{}
			} else {
				m.ID = id
			}
			availabilityDone <- availabilityResult{id: id, mod: m}
			call(user, "PostMessageW", win, 0x8009, 0, 0)
		}()
	}
}
func receiveGBAvailability() {
	changed := false
	for {
		select {
		case r := <-availabilityDone:
			availabilityRunning--
			delete(availabilityPending, r.id)
			if r.mod.ID > 0 {
				rememberGBDetails(r.mod)
				changed = changed || r.mod.Files != nil || r.mod.downloadCount() != nil
			}
			if r.mod.Files == nil || r.mod.downloadCount() == nil {
				metadataRetry[r.id] = time.Now()
			} else {
				delete(metadataRetry, r.id)
			}
		default:
			if changed {
				saveGBMetadata()
			}
			startGBAvailability()
			redraw()
			return
		}
	}
}

func gbMetadataPath() string {
	p := configPath()
	if p == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(p), "gamebanana-files.json")
}
func loadGBMetadata() {
	p := gbMetadataPath()
	if p == "" {
		return
	}
	b, e := smallRead(p)
	if e != nil {
		return
	}
	var entries []gbMetadataRecord
	if json.Unmarshal(b, &entries) != nil {
		return
	}
	for _, c := range entries {
		if gbMetadataUsable(gbMod{ID: c.ID}, c, time.Now(), gbMetadataTTL) && len(availabilityCache) < 1000 {
			availabilityCache[c.ID] = c
		}
	}
}
func saveGBMetadata() {
	p := gbMetadataPath()
	if p == "" {
		return
	}
	var entries []gbMetadataRecord
	now := time.Now()
	for id, c := range availabilityCache {
		if !gbMetadataUsable(gbMod{ID: id}, c, now, gbMetadataTTL) {
			delete(availabilityCache, id)
			continue
		}
		entries = append(entries, c)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].At.After(entries[j].At) })
	if len(entries) > 1000 {
		for _, c := range entries[1000:] {
			delete(availabilityCache, c.ID)
		}
		entries = entries[:1000]
	}
	for id, at := range metadataRetry {
		if now.Sub(at) > gbMetadataTTL {
			delete(metadataRetry, id)
		}
	}
	for len(entries) > 0 {
		b, e := json.Marshal(entries)
		if e != nil {
			return
		}
		if len(b) <= 2<<20 {
			if os.MkdirAll(filepath.Dir(p), 0700) == nil {
				_ = atomicWrite(p, b)
			}
			return
		}
		entries = entries[:len(entries)/2]
	}
}
