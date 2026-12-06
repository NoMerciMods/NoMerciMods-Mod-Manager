package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDeleteGameProfiles(t *testing.T) {
	for _, tc := range []struct {
		name                            string
		activeNew, deleteOriginal, last bool
	}{
		{"inactive original", true, true, false},
		{"active original", false, true, false},
		{"inactive new", false, false, false},
		{"active new", true, false, false},
		{"last original", false, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, _ := directFixture(t)
			live := filepath.Join(e.Profile.Directory, "saves")
			nightPut(t, slot34(live), "original")
			mod := filepath.Join(e.Profile.ModsDirectory, "local~example", "romfs", "asset.bin")
			nightPut(t, mod, "shared mod")
			nightPut(t, filepath.Join(e.Profile.ModsDirectory, "local~example", "mod.json"), `{"id":"local/example","version":"1"}`)
			nightPut(t, filepath.Join(e.Profile.Directory, "mods.json"), `{"mods":[{"id":"local/local~example","enabled":true}]}`)
			nightPut(t, filepath.Join(e.Profile.Directory, "settings.ini"), "shared settings")
			if err := initSingleGames(e); err != nil {
				t.Fatal(err)
			}
			var q entry
			if !tc.last {
				var err error
				q, err = createSaveProfile(e, "Other game")
				if err != nil {
					t.Fatal(err)
				}
				nightPut(t, slot34(filepath.Join(q.Profile.Directory, "saves")), "other")
				if err = storeFlags(e, q.Profile.ID, map[string]bool{"local/local~example": true}); err != nil {
					t.Fatal(err)
				}
				if tc.activeNew {
					if err = switchSingleGame(e, q.Profile.ID); err != nil {
						t.Fatal(err)
					}
				}
			}
			victim := q
			if tc.deleteOriginal {
				victim = e
			}
			dest, err := deleteGameProfile(victim)
			if err != nil {
				t.Fatal(err)
			}
			state, err := readGameState(e)
			if err != nil || state.Pending != "" || state.Active == victim.Profile.ID {
				t.Fatal(state, err)
			}
			rows := saveProfileEntries(e)
			if len(rows) != 1 || rows[0].Profile.ID != state.Active {
				t.Fatal(rows, state)
			}
			if err = recoverGameSwitch(e); err != nil {
				t.Fatal(err)
			}
			for path, want := range map[string]string{mod: "shared mod", filepath.Join(e.Profile.Directory, "settings.ini"): "shared settings"} {
				if b, er := os.ReadFile(path); er != nil || string(b) != want {
					t.Fatal(path, string(b), er)
				}
			}
			if !exists(filepath.Join(e.Profile.Directory, "profile.json")) {
				t.Fatal("native profile lost")
			}
			if exists(filepath.Join(gamesRoot(e), "backups", victim.Profile.ID+"-latest.zip")) {
				t.Fatal("deleted game backup retained")
			}
			var retained string
			if tc.deleteOriginal {
				retained = "other"
				if !originalGameArchived(e) {
					t.Fatal("original not hidden")
				}
				if switchSingleGame(e, "default") == nil {
					t.Fatal("deleted original could be selected")
				}
			} else {
				retained = "original"
				if exists(q.Profile.Directory) {
					t.Fatal("profile still visible")
				}
			}
			if exists(dest) || exists(filepath.Join(e.Build.DataRoot, "nomercimods-deleted-games")) || exists(gameFlagsPath(e, victim.Profile.ID)) {
				t.Fatal("deleted game data or recovery directory retained")
			}
			if !tc.last && !exists(filepath.Join(gamesRoot(e), "backups", state.Active+"-latest.zip")) {
				t.Fatal("other game backup lost")
			}
			if tc.last {
				if exists(slot34(live)) {
					t.Fatal("new game contains old progress")
				}
			} else if b, er := os.ReadFile(slot34(live)); er != nil || string(b) != retained {
				t.Fatal(string(b), er)
			}
			if _, err = deleteGameProfile(victim); err == nil {
				t.Fatal("second delete accepted")
			}
		})
	}
}
func TestDeleteLastNonDefaultGame(t *testing.T) {
	e, _ := directFixture(t)
	nightPut(t, slot34(filepath.Join(e.Profile.Directory, "saves")), "original")
	if _, err := deleteGameProfile(e); err != nil {
		t.Fatal(err)
	}
	rows := saveProfileEntries(e)
	if len(rows) != 1 {
		t.Fatal(rows)
	}
	q := rows[0]
	nightPut(t, slot34(filepath.Join(e.Profile.Directory, "saves")), "second")
	if _, err := deleteGameProfile(q); err != nil {
		t.Fatal(err)
	}
	rows = saveProfileEntries(e)
	if len(rows) != 1 || rows[0].Profile.ID == q.Profile.ID || rows[0].Profile.ID == "default" {
		t.Fatal(rows)
	}
	if exists(slot34(filepath.Join(e.Profile.Directory, "saves"))) {
		t.Fatal("new game contains deleted progress")
	}
}

func TestOriginalDeletionPersistsWithoutRecovery(t *testing.T) {
	e, _ := directFixture(t)
	nightPut(t, slot34(filepath.Join(e.Profile.Directory, "saves")), "original")
	dest, err := deleteGameProfile(e)
	if err != nil {
		t.Fatal(err)
	}
	if exists(dest) || exists(originalRecoveryPath(e)) {
		t.Fatal("recovery data retained")
	}
	if !originalGameArchived(e) || len(saveProfileEntries(e)) != 1 {
		t.Fatal("deleted original returned")
	}
	if err = switchSingleGame(e, "default"); err == nil {
		t.Fatal("deleted game selected")
	}
}
