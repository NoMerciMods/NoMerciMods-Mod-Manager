package main

import (
	"fmt"
	"os"
	"path/filepath"
)

// Recognize recovery directories created by older versions. New deletions
// use the persistent state marker and never create a recovery directory.
func originalRecoveryPath(e entry) string {
	return filepath.Join(e.Build.DataRoot, "nomercimods-deleted-games", "default-saves")
}
func originalGameArchived(e entry) bool {
	if exists(originalRecoveryPath(e)) {
		return true
	}
	st, err := readGameState(e)
	return err == nil && st.OriginalDeleted
}

func deleteGameProfile(e entry) (string, error) {
	if err := gameClosed(); err != nil {
		return "", err
	}
	if _, err := saveProfilePath(e); err != nil {
		return "", err
	}
	if e.Profile.ID == "default" && originalGameArchived(e) {
		return "", fmt.Errorf("Game was already deleted")
	}
	base, err := fixedGame(e, "default")
	if err != nil {
		return "", err
	}
	if err = initSingleGames(base); err != nil {
		return "", err
	}
	s, err := readGameState(base)
	if err != nil {
		return "", err
	}
	if s.Pending != "" {
		return "", fmt.Errorf("Recover interrupted game switch first")
	}
	// Never remove a shared or independently populated mod library.
	if e.Profile.ID != "default" {
		if n, er := libraryCount(e); er != nil || n != 0 {
			return "", fmt.Errorf("Game has a separate mod library; move its mods before deleting")
		}
	}
	if s.Active == e.Profile.ID {
		var next entry
		for _, q := range saveProfileEntries(base) {
			if q.Profile.ID != e.Profile.ID {
				next = q
				break
			}
		}
		if next.Profile == nil {
			flags, er := snapshotFlags(base)
			if er != nil {
				return "", er
			}
			next, er = createSaveProfile(base, "New Game")
			if er != nil {
				return "", er
			}
			if er = storeFlags(base, next.Profile.ID, flags); er != nil {
				return "", er
			}
		}
		if err = switchSingleGame(base, next.Profile.ID); err != nil {
			return "", err
		}
	}
	s, err = readGameState(base)
	if err != nil {
		return "", err
	}
	if s.Pending != "" || s.Active == e.Profile.ID {
		return "", fmt.Errorf("Game is still active")
	}
	// The selected game's live saves are now safely parked and no longer used
	// by the game. Preserve the permanent native runtime container.
	victim, err := saveProfilePath(e)
	if err != nil {
		return "", err
	}
	if e.Profile.ID == "default" {
		victim, err = parkedGame(base, "default")
		if err != nil {
			return "", err
		}
	} else {
		if n, er := libraryCount(e); er != nil || n != 0 {
			return "", fmt.Errorf("Game has a separate mod library; deletion refused")
		}
	}
	if err = checkedSaveTree(base, victim); err != nil {
		return "", err
	}
	// Only remove this profile's manager-owned rolling backup, flags and labels.
	// User exports and older recovery archives are never swept or guessed.
	files := []string{
		filepath.Join(gamesRoot(base), "backups", e.Profile.ID+"-latest.zip"),
		gameFlagsPath(base, e.Profile.ID),
	}
	if e.Profile.ID == "default" {
		files = append(files, filepath.Join(e.Profile.Directory, "nomercimods-save-names.json"))
	}
	var present []string
	for _, p := range files {
		if absent, er := absentPath(p); er != nil {
			return "", er
		} else if absent {
			continue
		}
		if err = safeWithin(base.Build.DataRoot, p); err != nil {
			return "", err
		}
		i, er := safeInfo(p)
		if er != nil || !i.Mode().IsRegular() {
			return "", fmt.Errorf("Unsafe deletion file: %s", p)
		}
		present = append(present, p)
	}
	if err = gameClosed(); err != nil {
		return "", err
	}
	// Record deletion of the logical original before removing its parked data;
	// the native default directory must never be removed or rediscovered as a game.
	if e.Profile.ID == "default" {
		s.OriginalDeleted = true
		if err = writeGameState(base, s); err != nil {
			return "", err
		}
	}
	for _, p := range present {
		if err = os.Remove(p); err != nil {
			return "", fmt.Errorf("Could not finish deletion: %w", err)
		}
	}
	if err = os.RemoveAll(victim); err != nil {
		return "", fmt.Errorf("Could not finish deletion: %w", err)
	}
	return victim, nil
}
