package main

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const acct34 = "5a3c9e1f0b7d24680000000000000001"

func slot34(root string) string {
	return filepath.Join(root, "save", acct34, "slot_00", "progress.sav")
}
func TestSingleNativeProfileRoundTrip(t *testing.T) {
	e, _ := directFixture(t)
	live := filepath.Join(e.Profile.Directory, "saves")
	nightPut(t, slot34(live), "old")
	nightPut(t, filepath.Join(live, "save-work", acct34, "slot_00", "progress.sav"), "old work")
	nightPut(t, filepath.Join(e.Profile.ModsDirectory, "local~example", "mod.json"), `{"id":"local/example","version":"1"}`)
	nightPut(t, filepath.Join(e.Profile.ModsDirectory, "local~example", "romfs", "a.bin"), "content")
	nightPut(t, filepath.Join(e.Profile.Directory, "mods.json"), `{"mods":[{"id":"local/local~example","enabled":true,"granted":["romfs.provide"]}],"opaque":"preserve"}`)
	if err := initSingleGames(e); err != nil {
		t.Fatal(err)
	}
	q, err := createSaveProfile(e, "New Game")
	if err != nil {
		t.Fatal(err)
	}
	flags, err := snapshotFlags(e)
	if err != nil {
		t.Fatal(err)
	}
	if err = storeFlags(e, q.Profile.ID, flags); err != nil {
		t.Fatal(err)
	}
	if err = switchSingleGame(e, q.Profile.ID); err != nil {
		t.Fatal(err)
	}
	if exists(slot34(live)) {
		t.Fatal("old save visible")
	}
	if rows, err := listSaveSlots(q); err != nil || len(rows) != 0 {
		t.Fatal(rows, err)
	}
	if rows, err := listSaveSlots(e); err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
	if needsBuilderVerification(e) {
		t.Fatal("same flags marked rebuild")
	}
	if !exists(filepath.Join(e.Profile.ModsDirectory, "local~example", "romfs", "a.bin")) {
		t.Fatal("mod library moved")
	}
	nightPut(t, slot34(live), "new")
	if err = applyGameFlags(e, map[string]bool{"local/local~example": false}); err != nil {
		t.Fatal(err)
	}
	if err = switchSingleGame(e, "default"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(slot34(live)); string(b) != "old" {
		t.Fatal(string(b))
	}
	if b, _ := os.ReadFile(filepath.Join(live, "save-work", acct34, "slot_00", "progress.sav")); string(b) != "old work" {
		t.Fatal(string(b))
	}
	if b, _ := os.ReadFile(filepath.Join(e.Profile.Directory, "mods.json")); !bytes.Contains(b, []byte("granted")) || !bytes.Contains(b, []byte("preserve")) {
		t.Fatal(string(b))
	}
	for _, id := range []string{"default", q.Profile.ID} {
		z, err := zip.OpenReader(filepath.Join(gamesRoot(e), "backups", id+"-latest.zip"))
		if err != nil {
			t.Fatal(err)
		}
		if len(z.File) != 1 {
			t.Fatal(len(z.File))
		}
		r, err := z.File[0].Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(r)
		r.Close()
		z.Close()
		want := "old"
		if id != "default" {
			want = "new"
		}
		if string(b) != want {
			t.Fatal(string(b))
		}
	}
	if err = switchSingleGame(e, q.Profile.ID); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(slot34(live)); string(b) != "new" {
		t.Fatal(string(b))
	}
	ms, err := managedMods(e)
	if err != nil || len(ms) != 1 || ms[0].Enabled {
		t.Fatal(ms, err)
	}
}
func TestInterruptedSaveSwap(t *testing.T) {
	for stage := 0; stage < 3; stage++ {
		t.Run(string(rune('0'+stage)), func(t *testing.T) {
			e, _ := directFixture(t)
			live := filepath.Join(e.Profile.Directory, "saves")
			nightPut(t, slot34(live), "original")
			if err := initSingleGames(e); err != nil {
				t.Fatal(err)
			}
			q, err := createSaveProfile(e, "new")
			if err != nil {
				t.Fatal(err)
			}
			next := filepath.Join(q.Profile.Directory, "saves")
			nightPut(t, slot34(next), "target")
			old, _ := parkedGame(e, "default")
			if err = writeGameState(e, gameSwitchState{Active: "default", Pending: q.Profile.ID}); err != nil {
				t.Fatal(err)
			}
			if stage >= 1 {
				if err = os.Rename(live, old); err != nil {
					t.Fatal(err)
				}
			}
			if stage >= 2 {
				if err = os.Rename(next, live); err != nil {
					t.Fatal(err)
				}
			}
			if err = recoverGameSwitch(e); err != nil {
				t.Fatal(err)
			}
			if b, _ := os.ReadFile(slot34(live)); string(b) != "target" {
				t.Fatal(string(b))
			}
			if b, _ := os.ReadFile(slot34(old)); string(b) != "original" {
				t.Fatal(string(b))
			}
			s, err := readGameState(e)
			if err != nil || s.Active != q.Profile.ID || s.Pending != "" {
				t.Fatal(s, err)
			}
		})
	}
}
func TestSingleGameRefusesCollision(t *testing.T) {
	e, _ := directFixture(t)
	live := filepath.Join(e.Profile.Directory, "saves")
	nightPut(t, slot34(live), "original")
	if err := initSingleGames(e); err != nil {
		t.Fatal(err)
	}
	q, err := createSaveProfile(e, "new")
	if err != nil {
		t.Fatal(err)
	}
	old, _ := parkedGame(e, "default")
	nightPut(t, slot34(old), "conflict")
	if err = switchSingleGame(e, q.Profile.ID); err == nil {
		t.Fatal("collision accepted")
	}
	if b, _ := os.ReadFile(slot34(live)); string(b) != "original" {
		t.Fatal(string(b))
	}
	if b, _ := os.ReadFile(slot34(old)); string(b) != "conflict" {
		t.Fatal(string(b))
	}
}
func TestCombinedTrainerHUD(t *testing.T) {
	e, _ := directFixture(t)
	src := t.TempDir()
	nightPut(t, filepath.Join(src, "mod.json"), `{"id":"local/nomercimods-trainer","name":"Trainer","version":"0.10.0","game":{"builds":["`+cheatBuild+`"]},"permissions":["exefs","romfs.provide"]}`)
	nightPut(t, filepath.Join(src, "exefs", cheatBuild+".ips"), "IPS32\x00\x00\x00\x01\x00\x01\x01EEOF")
	hud := filepath.Join("romfs", "Layout", "Trainer.blarc.zs")
	nightPut(t, filepath.Join(src, hud), "fixture layout data")
	if err := stageTrainerPatch(e, src); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(e.Profile.ModsDirectory, "local~nomercimods-trainer")
	if b, _ := os.ReadFile(filepath.Join(dest, hud)); string(b) != "fixture layout data" {
		t.Fatal(string(b))
	}
	ms, err := managedMods(e)
	if err != nil || len(ms) != 1 || !strings.Contains(ms[0].Kind, "ExeFS") {
		t.Fatal(ms, err)
	}
	if err = patchStateFallback(e, ms[0], "disable"); err != nil {
		t.Fatal(err)
	}
	ms, err = managedMods(e)
	if err != nil || ms[0].Enabled {
		t.Fatal(ms, err)
	}
	if err = removeTrainerPatch(e, ms[0]); err != nil || exists(dest) {
		t.Fatal(err)
	}
	nightPut(t, filepath.Join(src, "romfs", "bad.exe"), "bad")
	if _, err = inspectTrainerPatch(src); err == nil {
		t.Fatal("binary accepted")
	}
}
func TestSaveIconArtwork(t *testing.T) {
	for _, n := range []string{"card", "card_selected", "heart", "heart_empty", "heart_1", "heart_2", "heart_3", "rupee", "skull", "piece", "magic", "ocarina", "clock", "quest_base"} {
		if saveArt(n) == nil {
			t.Fatal(n)
		}
	}
	flags := [9]int8{1, 1, 1, 1, 1, 1, 0, 0, 1}
	if questArtwork(flags) == nil {
		t.Fatal("quest artwork missing")
	}
	s := saveStats{Vitals: "Hearts 12/12  •  Magic 48/48  •  21:58:38", Currency: "Rupees 441/500  •  Skulltulas 32/100  •  Heart pieces 3/4", Unlocks: "Songs 10/12  •  Stones 3/3  •  Medallions 4/6"}
	v := saveIconValues(s)
	if len(v) != 6 || v[1].Icon != "skull" || v[4].Icon != "ocarina" {
		t.Fatal(v)
	}
}

func TestBuildReceiptChanges(t *testing.T) {
	e, _ := directFixture(t)
	p := filepath.Join(e.Profile.ModsDirectory, "local~code")
	nightPut(t, filepath.Join(p, "mod.json"), `{"id":"local/code","version":"1"}`)
	nightPut(t, filepath.Join(p, "exefs", "a.ips"), "code1")
	nightPut(t, filepath.Join(e.Profile.Directory, "mods.json"), `{"mods":[{"id":"local/code","enabled":true}]}`)
	check := func(want bool) {
		t.Helper()
		v, err := needsVerifiedGameBuild(e)
		if err != nil || v != want {
			t.Fatalf("want %v got %v %v", want, v, err)
		}
	}
	check(true)
	if err := recordVerifiedGameBuild(e); err != nil {
		t.Fatal(err)
	}
	check(false)
	nightPut(t, filepath.Join(p, "exefs", "a.ips"), "code2")
	check(true)
	if err := recordVerifiedGameBuild(e); err != nil {
		t.Fatal(err)
	}
	check(false)
	if err := os.RemoveAll(p); err != nil {
		t.Fatal(err)
	}
	check(true)
}
