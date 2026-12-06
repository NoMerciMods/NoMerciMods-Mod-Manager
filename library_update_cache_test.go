package main

import (
	"path/filepath"
	"testing"
	"time"
)

func TestAutomaticLibraryCheckPolicy(t *testing.T) {
	now := time.Date(2026, 12, 3, 20, 0, 0, 0, time.UTC)
	var r libraryCacheRecord
	if !r.due(now, false) || !libraryAutoPage("Home") || !libraryAutoPage("My Mods") || libraryAutoPage("Settings") {
		t.Fatal("automatic check eligibility")
	}
	r = r.result("id:7", gbMod{ID: 7, Name: "Mod", Version: "2.0"}, now, false)
	if r.due(now.Add(time.Minute), false) || !r.due(now.Add(libraryCheckInterval), false) || !r.due(now, true) {
		t.Fatal("refresh cadence")
	}
	r = r.result("id:7", gbMod{}, now.Add(time.Minute), true)
	if r.Version != "2.0" || !r.verified(now.Add(time.Minute)) || r.due(now.Add(libraryNetworkPause), false) {
		t.Fatal("failed request lost verified update or retried too early")
	}
	if !r.due(now.Add(time.Hour+time.Minute), false) {
		t.Fatal("retry never becomes due")
	}
	if r.verified(now.Add(libraryCacheTTL)) {
		t.Fatal("expired version accepted")
	}
}
func TestLibraryCacheSurvivesRestart(t *testing.T) {
	now := time.Date(2026, 12, 3, 20, 0, 0, 0, time.UTC)
	p := filepath.Join(t.TempDir(), "cache.json")
	a := libraryCacheRecord{}.result("id:7", gbMod{ID: 7, Name: "Mod", Version: "2.0"}, now, false)
	a = a.result("id:7", gbMod{}, now.Add(time.Minute), true)
	if err := writeLibraryCache(p, map[string]libraryCacheRecord{a.Key: a}, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	got := readLibraryCache(p, now.Add(2*time.Minute))[a.Key]
	if got.Version != "2.0" || !got.Failed || !got.verified(now.Add(2*time.Minute)) || got.due(now.Add(2*time.Minute), false) {
		t.Fatalf("cache not restored: %+v", got)
	}
	if next := libraryResumeAt(map[string]libraryCacheRecord{a.Key: got}, now.Add(2*time.Minute)); !next.Equal(a.Attempt.Add(libraryNetworkPause)) {
		t.Fatal("cooldown lost after restart", next)
	}
	if !installedUpdateAvailable(Mod{}, gbReceipt{ID: 7, Version: "1.0"}, gbMod{ID: got.ID, Version: got.Version}) {
		t.Fatal("cached update not recognized")
	}
	if installedUpdateAvailable(Mod{}, gbReceipt{Version: "1.0"}, gbMod{ID: got.ID, Version: got.Version}) {
		t.Fatal("unverified name authorized update")
	}
}
func TestLibraryCheckFairness(t *testing.T) {
	now := time.Now()
	checked := libraryCacheRecord{Attempt: now}
	var unseen libraryCacheRecord
	if !libraryPrefer(unseen, checked, false, false) || libraryPrefer(checked, unseen, false, false) || !libraryPrefer(checked, unseen, true, false) {
		t.Fatal("incorrect lookup priority")
	}
}
func TestLibraryIncompleteVersionRetainsVerified(t *testing.T) {
	now := time.Now()
	r := libraryCacheRecord{}.result("id:7", gbMod{ID: 7, Version: "2.0"}, now, false)
	r = r.result("id:7", gbMod{ID: 7}, now.Add(time.Minute), false)
	if r.Version != "2.0" || !r.Checked.Equal(now) {
		t.Fatal("incomplete response discarded verified version")
	}
}
