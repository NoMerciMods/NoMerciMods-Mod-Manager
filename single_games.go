package main

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type gameSwitchState struct {
	Active          string
	OriginalDeleted bool            `json:",omitempty"`
	Pending         string          `json:",omitempty"`
	Flags           map[string]bool `json:",omitempty"`
}

func gamesRoot(e entry) string { return filepath.Join(e.Build.DataRoot, "nomercimods-games") }
func fixedGame(e entry, id string) (entry, error) {
	if !managedID.MatchString(id) {
		return entry{}, fmt.Errorf("Invalid game ID")
	}
	for _, p := range profiles(e.Build.DataRoot) {
		if p.ID == id {
			q := p
			v := entry{e.Build, &q}
			_, err := saveProfilePath(v)
			return v, err
		}
	}
	return entry{}, fmt.Errorf("Game profile missing: %s", id)
}
func readGameState(e entry) (gameSwitchState, error) {
	s := gameSwitchState{Active: "default"}
	p := filepath.Join(gamesRoot(e), "state.json")
	if _, err := os.Lstat(p); os.IsNotExist(err) {
		return s, nil
	} else if err != nil {
		return s, err
	}
	if err := safeWithin(e.Build.DataRoot, p); err != nil {
		return s, err
	}
	b, err := smallRead(p)
	if err != nil {
		return s, err
	}
	if json.Unmarshal(b, &s) != nil || !managedID.MatchString(s.Active) || (s.Pending != "" && (!managedID.MatchString(s.Pending) || s.Pending == s.Active)) {
		return s, fmt.Errorf("Invalid game switch journal")
	}
	return s, nil
}
func writeGameState(e entry, s gameSwitchState) error {
	r := gamesRoot(e)
	if err := ensureDir(r); err != nil {
		return err
	}
	if err := safeWithin(e.Build.DataRoot, r); err != nil {
		return err
	}
	p := filepath.Join(r, "state.json")
	if exists(p) {
		if err := safeWithin(r, p); err != nil {
			return err
		}
	}
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return atomicWrite(p, b)
}
func parkedGame(e entry, id string) (string, error) {
	q, err := fixedGame(e, id)
	if err != nil {
		return "", err
	}
	if id == "default" {
		return filepath.Join(gamesRoot(e), "default-saves"), nil
	}
	return filepath.Join(q.Profile.Directory, "saves"), nil
}
func liveGame(e entry) (string, error) {
	q, err := fixedGame(e, "default")
	if err != nil {
		return "", err
	}
	return filepath.Join(q.Profile.Directory, "saves"), nil
}
func gameSaveRoot(e entry) (string, error) {
	p, err := saveProfilePath(e)
	if err != nil {
		return "", err
	}
	if _, er := os.Lstat(filepath.Join(gamesRoot(e), "state.json")); os.IsNotExist(er) {
		return filepath.Join(p, "saves"), nil
	} else if er != nil {
		return "", er
	}
	s, err := readGameState(e)
	if err != nil {
		return "", err
	}
	if s.Pending != "" {
		return "", fmt.Errorf("Recover interrupted game switch first")
	}
	if s.Active == e.Profile.ID {
		return liveGame(e)
	}
	return parkedGame(e, e.Profile.ID)
}
func gameFlagsPath(e entry, id string) string { return filepath.Join(gamesRoot(e), id+"-mods.json") }
func flagTarget(e entry) Target {
	return Target{Platform: "Longshot Nightly", Root: e.Profile.Directory, Mods: e.Profile.ModsDirectory}
}
func listFlags(e entry) (map[string]bool, error) {
	l, err := readList(flagTarget(e))
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	if l != nil {
		for _, it := range l.Items {
			var id string
			var on bool
			_ = json.Unmarshal(it["id"], &id)
			_ = json.Unmarshal(it["enabled"], &on)
			out[strings.ToLower(id)] = on
		}
	}
	return out, nil
}
func snapshotFlags(e entry) (map[string]bool, error) {
	m, err := listFlags(e)
	if err != nil {
		return nil, err
	}
	ms, err := managedMods(e)
	if err != nil {
		return nil, err
	}
	for _, v := range ms {
		if v.Managed && v.State == "" {
			m[strings.ToLower(folderListID(v))] = v.Enabled
		}
	}
	return m, nil
}
func storeFlags(e entry, id string, m map[string]bool) error {
	p := gameFlagsPath(e, id)
	if exists(p) {
		if err := safeWithin(gamesRoot(e), p); err != nil {
			return err
		}
	}
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return atomicWrite(p, b)
}
func loadFlags(e entry, id string) (map[string]bool, error) {
	p := gameFlagsPath(e, id)
	if _, err := os.Lstat(p); os.IsNotExist(err) {
		q, err := fixedGame(e, id)
		if err != nil {
			return nil, err
		}
		return listFlags(q)
	} else if err != nil {
		return nil, err
	}
	if err := safeWithin(gamesRoot(e), p); err != nil {
		return nil, err
	}
	b, err := smallRead(p)
	if err != nil {
		return nil, err
	}
	var m map[string]bool
	if json.Unmarshal(b, &m) != nil || m == nil {
		return nil, fmt.Errorf("Invalid game mod settings")
	}
	return m, nil
}
func applyGameFlags(e entry, flags map[string]bool) error {
	t := flagTarget(e)
	l, err := readList(t)
	if err != nil {
		return err
	}
	fresh := l == nil
	if fresh {
		l = &LoaderList{Path: filepath.Join(t.Root, "mods.json"), Raw: map[string]json.RawMessage{}}
	}
	ms, err := managedMods(e)
	if err != nil {
		return err
	}
	changed, code := false, false
	for _, m := range ms {
		if !m.Managed {
			continue
		}
		id := strings.ToLower(folderListID(m))
		on, ok := flags[id]
		if !ok {
			on, ok = flags[strings.ToLower(m.NativeID)]
		}
		if !ok {
			on, ok = flags[strings.ToLower(m.Rel)]
		}
		if !ok || m.State == "" && m.Enabled == on {
			continue
		}
		changed = true
		if strings.Contains(m.Kind, "ExeFS") {
			code = true
		}
		found := false
		for _, it := range l.Items {
			var v string
			_ = json.Unmarshal(it["id"], &v)
			if strings.EqualFold(v, id) || strings.EqualFold(v, m.NativeID) || strings.EqualFold(v, m.Rel) {
				it["enabled"], _ = json.Marshal(on)
				found = true
			}
		}
		if !found {
			l.set(m.Rel, on)
		}
	}
	if !changed {
		return nil
	}
	if code {
		if err = markCodeChange(e); err != nil {
			return err
		}
	}
	if !fresh {
		if key(l.Path) != key(filepath.Join(t.Root, "mods.json")) {
			return fmt.Errorf("Unexpected mod list path")
		}
		return l.write(t)
	}
	l.Raw["mods"], err = json.Marshal(l.Items)
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(l.Raw, "", "  ")
	if err != nil {
		return err
	}
	if exists(l.Path) {
		return fmt.Errorf("Mod settings appeared; retry")
	}
	return atomicWrite(l.Path, b)
}
func checkedSaveTree(e entry, p string) error {
	if err := safeWithin(e.Build.DataRoot, p); err != nil {
		return err
	}
	if err := safeDir(p); err != nil {
		return err
	}
	_, _, err := inspectTree(p)
	return err
}
func absentPath(p string) (bool, error) {
	_, err := os.Lstat(p)
	if os.IsNotExist(err) {
		return true, nil
	}
	return false, err
}
func recoverGameSwitch(e entry) error {
	if err := gameClosed(); err != nil {
		return err
	}
	s, err := readGameState(e)
	if err != nil {
		return err
	}
	if s.Pending == "" {
		live, err := liveGame(e)
		if err != nil {
			return err
		}
		if _, err = fixedGame(e, s.Active); err != nil {
			return err
		}
		if err = checkedSaveTree(e, live); err != nil {
			return err
		}
		old, err := parkedGame(e, s.Active)
		if err != nil {
			return err
		}
		if absent, err := absentPath(old); err != nil || !absent {
			return fmt.Errorf("Active game has conflicting stored saves; no launch")
		}
		return nil
	}
	base, err := fixedGame(e, "default")
	if err != nil {
		return err
	}
	live, err := liveGame(e)
	if err != nil {
		return err
	}
	old, err := parkedGame(e, s.Active)
	if err != nil {
		return err
	}
	next, err := parkedGame(e, s.Pending)
	if err != nil {
		return err
	}
	a, err := absentPath(live)
	if err != nil {
		return err
	}
	b, err := absentPath(old)
	if err != nil {
		return err
	}
	c, err := absentPath(next)
	if err != nil {
		return err
	}
	for _, p := range []string{live, old, next} {
		if exists(p) {
			if err := checkedSaveTree(e, p); err != nil {
				return err
			}
		}
	}
	if !a && b && !c {
		if err = os.Rename(live, old); err != nil {
			return err
		}
		a = true
		b = false
	}
	if a && !b && !c {
		if err = os.Rename(next, live); err != nil {
			return err
		}
		a = false
		c = true
	}
	if a || b || !c {
		return fmt.Errorf("Ambiguous save switch; no folder overwritten")
	}
	if err = applyGameFlags(base, s.Flags); err != nil {
		return err
	}
	s.Active = s.Pending
	s.Pending = ""
	s.Flags = nil
	return writeGameState(e, s)
}
func initSingleGames(e entry) error {
	if err := gameClosed(); err != nil {
		return err
	}
	base, err := fixedGame(e, "default")
	if err != nil {
		return err
	}
	if exists(filepath.Join(gamesRoot(e), "state.json")) {
		return recoverGameSwitch(e)
	}
	if err = ensureDir(gamesRoot(e)); err != nil {
		return err
	}
	if err = safeWithin(e.Build.DataRoot, gamesRoot(e)); err != nil {
		return err
	}
	for _, q := range saveProfileEntries(base) {
		m, er := listFlags(q)
		if er != nil {
			return er
		}
		if er = storeFlags(e, q.Profile.ID, m); er != nil {
			return er
		}
		if er = backupLatestGame(e, q.Profile.ID); er != nil {
			return er
		}
	}
	populated := 0
	for _, q := range saveProfileEntries(base) {
		n, er := libraryCount(q)
		if er != nil {
			return er
		}
		if n > 0 {
			populated++
		}
	}
	if populated > 1 {
		return fmt.Errorf("Multiple existing mod libraries; no library overwritten")
	}
	if err = switchSharedLibrary(e, base); err != nil {
		return err
	}
	f, err := loadFlags(e, "default")
	if err != nil {
		return err
	}
	if err = applyGameFlags(base, f); err != nil {
		return err
	}
	live, err := liveGame(e)
	if err != nil {
		return err
	}
	if _, err = os.Lstat(live); os.IsNotExist(err) {
		if err = ensureDir(live); err != nil {
			return err
		}
		if err = ensureDir(filepath.Join(live, "save")); err != nil {
			return err
		}
	}
	if err = checkedSaveTree(e, live); err != nil {
		return err
	}
	if exists(filepath.Join(gamesRoot(e), "default-saves")) {
		return fmt.Errorf("Inactive default saves already exist")
	}
	return writeGameState(e, gameSwitchState{Active: "default"})
}
func switchSingleGame(e entry, id string) error {
	if id == "default" && originalGameArchived(e) {
		return fmt.Errorf("Game was deleted")
	}
	if err := initSingleGames(e); err != nil {
		return err
	}
	s, err := readGameState(e)
	if err != nil {
		return err
	}
	base, err := fixedGame(e, "default")
	if err != nil {
		return err
	}
	if id == s.Active {
		return backupLatestGame(e, id)
	}
	if _, err = fixedGame(e, id); err != nil {
		return err
	}
	old, err := parkedGame(e, s.Active)
	if err != nil {
		return err
	}
	next, err := parkedGame(e, id)
	if err != nil {
		return err
	}
	if a, err := absentPath(old); err != nil || !a {
		return fmt.Errorf("Inactive save destination occupied")
	}
	if err = checkedSaveTree(e, next); err != nil {
		return err
	}
	if err = backupLatestGame(e, s.Active); err != nil {
		return err
	}
	if err = backupLatestGame(e, id); err != nil {
		return err
	}
	flags, err := snapshotFlags(base)
	if err != nil {
		return err
	}
	if err = storeFlags(e, s.Active, flags); err != nil {
		return err
	}
	f, err := loadFlags(e, id)
	if err != nil {
		return err
	}
	if err = gameClosed(); err != nil {
		return err
	}
	s.Pending = id
	s.Flags = f
	if err = writeGameState(e, s); err != nil {
		return err
	}
	return recoverGameSwitch(e)
}
func backupLatestGame(e entry, id string) error {
	if err := gameClosed(); err != nil {
		return err
	}
	q, err := fixedGame(e, id)
	if err != nil {
		return err
	}
	rows, err := listSaveSlots(q)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	s := rows[0]
	files, size, err := inspectTree(s.Dir)
	if err != nil {
		return err
	}
	if len(files) > maxFiles || size > 64<<20 {
		return fmt.Errorf("Latest save too large to back up")
	}
	root := filepath.Join(gamesRoot(e), "backups")
	if err = ensureDir(root); err != nil {
		return err
	}
	if err = safeWithin(e.Build.DataRoot, root); err != nil {
		return err
	}
	dest := filepath.Join(root, id+"-latest.zip")
	if exists(dest) {
		if err = safeWithin(root, dest); err != nil {
			return err
		}
	}
	f, err := os.CreateTemp(root, ".backup-")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	defer f.Close()
	z := zip.NewWriter(f)
	for _, n := range files {
		p := filepath.Join(s.Dir, filepath.FromSlash(n))
		if err = safeWithin(s.Dir, p); err != nil {
			return err
		}
		w, er := z.Create(s.Account + "/" + s.Slot + "/" + n)
		if er != nil {
			return er
		}
		r, er := os.Open(p)
		if er != nil {
			return er
		}
		_, er = io.Copy(w, r)
		r.Close()
		if er != nil {
			return er
		}
	}
	if err = z.Close(); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	zr, err := zip.OpenReader(name)
	if err != nil {
		return err
	}
	for _, v := range zr.File {
		r, er := v.Open()
		if er == nil {
			_, er = io.Copy(io.Discard, r)
			r.Close()
		}
		if er != nil {
			zr.Close()
			return er
		}
	}
	zr.Close()
	if err = gameClosed(); err != nil {
		return err
	}
	return replaceFile(name, dest)
}
