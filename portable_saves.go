package main

import (
	"archive/zip"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Account-level save adapter. Never move an entire user, NAND, or game folder.
type portableLocation struct{ Base, Live string }
type portableState struct {
	Live, Active, Pending string
	Names                 map[string]string
	SlotNames             map[string]string `json:",omitempty"`
}

var emulatorFamilies = []string{"Lichii", "Switch2", "Fritchii", "Eden", "Eglantine", "Orchid", "CheezyEmu", "Selevet", "PokeDinner", "Hortensia", "Ryujinx", "Yuzu"}

func portableLocationFor(path string) (portableLocation, error) {
	p, err := filepath.Abs(path)
	if err != nil {
		return portableLocation{}, err
	}
	p = filepath.Clean(p)
	var base string
	if strings.EqualFold(filepath.Base(p), ootTitleID) && saveAccount.MatchString(filepath.Base(filepath.Dir(p))) {
		a := filepath.Dir(filepath.Dir(p))
		b := filepath.Dir(a)
		c := filepath.Dir(b)
		d := filepath.Dir(c)
		if !strings.EqualFold(filepath.Base(b), "save") || !strings.EqualFold(filepath.Base(c), "user") || !strings.EqualFold(filepath.Base(d), "nand") || !strings.EqualFold(filepath.Base(a), "0000000000000000") {
			return portableLocation{}, fmt.Errorf("Not a recognized emulator title save path")
		}
		base = filepath.Dir(d)
	} else if saveAccount.MatchString(filepath.Base(p)) && strings.EqualFold(filepath.Base(filepath.Dir(p)), "save") {
		base = filepath.Dir(filepath.Dir(p))
		if !nativeSaveBase(filepath.Base(base)) {
			return portableLocation{}, fmt.Errorf("Select a recognized game account folder under user/save or profile/save")
		}
	} else {
		return portableLocation{}, fmt.Errorf("Select the exact account or Ocarina of Time title save folder, not its parent")
	}
	l := portableLocation{base, p}
	if err = l.validate(); err != nil {
		return portableLocation{}, err
	}
	return l, nil
}
func (l portableLocation) validate() error {
	if !filepath.IsAbs(l.Base) || !filepath.IsAbs(l.Live) {
		return fmt.Errorf("Invalid save location")
	}
	// Check all ancestors, including junctions above the data root.
	for p := l.Base; ; p = filepath.Dir(p) {
		if err := safeDir(p); err != nil {
			return err
		}
		if filepath.Dir(p) == p {
			break
		}
	}
	if err := safeWithin(l.Base, filepath.Dir(l.Live)); err != nil {
		return err
	}
	if exists(l.Live) {
		return safeWithin(l.Base, l.Live)
	}
	return nil
}
func portableTree(path string) error {
	if err := safeDir(path); err != nil {
		return err
	}
	files, size, err := inspectTree(path)
	if err != nil {
		return err
	}
	if len(files) > maxFiles || size > 4<<30 {
		return fmt.Errorf("Save folder exceeds safety limits")
	}
	return nil
}
func recognizedPortableSave(path string) bool {
	if portableTree(path) != nil {
		return false
	}
	for _, d := range childDirs(path) {
		if saveSlotName.MatchString(filepath.Base(d)) && readSaveFields(filepath.Join(d, "progress.sav")).values != nil {
			return true
		}
	}
	// An account with only options may be an initialized, unplayed game; require the actual game file format.
	return readSaveFields(filepath.Join(path, "account.sav")).values != nil && readSaveFields(filepath.Join(path, "option.sav")).values != nil
}
func (l portableLocation) store() string {
	h := sha256.Sum256([]byte(strings.ToLower(filepath.Clean(l.Live))))
	return filepath.Join(l.Base, "NoMerciMods_SaveProfiles_"+hex.EncodeToString(h[:8]))
}
func (l portableLocation) parked(id string) string { return filepath.Join(l.store(), id) }
func (l portableLocation) journal() string         { return filepath.Join(l.store(), "state.json") }
func (l portableLocation) read() (portableState, error) {
	s := portableState{Live: l.Live, Active: "default", Names: map[string]string{"default": "Original Game"}}
	if err := l.validate(); err != nil {
		return s, err
	}
	if !exists(l.store()) {
		if !recognizedPortableSave(l.Live) {
			return s, fmt.Errorf("No recognized Ocarina of Time save found; save in game first")
		}
		return s, nil
	}
	if err := safeWithin(l.Base, l.journal()); err != nil {
		return s, err
	}
	b, err := smallRead(l.journal())
	if err != nil {
		return s, err
	}
	if json.Unmarshal(b, &s) != nil || !strings.EqualFold(s.Live, l.Live) || !managedID.MatchString(s.Active) || s.Names == nil || s.Names[s.Active] == "" || len(s.Names) > 128 {
		return s, fmt.Errorf("Invalid save profile journal")
	}
	for id, n := range s.Names {
		if !managedID.MatchString(id) || !validSaveName(n) {
			return s, fmt.Errorf("Invalid save profile metadata")
		}
	}
	for k, v := range s.SlotNames {
		id, slot, ok := strings.Cut(k, "/")
		if !ok || s.Names[id] == "" || !saveSlotName.MatchString(slot) || !validSaveName(v) {
			return s, fmt.Errorf("Invalid saved-game labels")
		}
	}
	if s.Pending != "" && (s.Pending == s.Active || s.Names[s.Pending] == "") {
		return s, fmt.Errorf("Invalid pending save profile")
	}
	return s, nil
}
func (l portableLocation) write(s portableState) error {
	if err := l.validate(); err != nil {
		return err
	}
	if err := ensureDir(l.store()); err != nil {
		return err
	}
	if err := safeWithin(l.Base, l.store()); err != nil {
		return err
	}
	if exists(l.journal()) {
		if err := safeWithin(l.store(), l.journal()); err != nil {
			return err
		}
	}
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return atomicWrite(l.journal(), b)
}
func (l portableLocation) guard() error {
	if err := gameClosed(); err != nil {
		return err
	}
	if err := l.validate(); err != nil {
		return err
	}
	// Never use working copies or replay another runner's uncommitted transaction.
	for _, d := range []string{filepath.Join(l.Base, "save-work"), filepath.Join(l.Base, "save.work"), filepath.Join(l.Base, "save-tx")} {
		if !exists(d) {
			continue
		}
		if err := safeWithin(l.Base, d); err != nil {
			return err
		}
		files, _, err := inspectTree(d)
		if err != nil {
			return err
		}
		for _, f := range files {
			if filepath.Base(d) == "save-tx" || strings.Contains(strings.ToLower(f), "journal") {
				return fmt.Errorf("Uncommitted save transaction detected. Open the game directly and quit cleanly before switching.")
			}
		}
	}
	return nil
}
func (l portableLocation) recover() (portableState, error) {
	s, err := l.read()
	if err != nil {
		return s, err
	}
	if err = l.guard(); err != nil {
		return s, err
	}
	old := l.parked(s.Active)
	if s.Pending == "" {
		if exists(old) {
			return s, fmt.Errorf("Conflicting active and parked save; no files changed")
		}
		return s, portableTree(l.Live)
	}
	next := l.parked(s.Pending)
	a, err := absentPath(l.Live)
	if err != nil {
		return s, err
	}
	b, err := absentPath(old)
	if err != nil {
		return s, err
	}
	c, err := absentPath(next)
	if err != nil {
		return s, err
	}
	for _, p := range []string{l.Live, old, next} {
		if exists(p) {
			if err = safeWithin(l.Base, p); err != nil {
				return s, err
			}
			if err = portableTree(p); err != nil {
				return s, err
			}
		}
	}
	if !a && b && !c {
		if err = os.Rename(l.Live, old); err != nil {
			return s, err
		}
		a = true
		b = false
	}
	if a && !b && !c {
		if err = os.Rename(next, l.Live); err != nil {
			return s, err
		}
		a = false
		c = true
	}
	if a || b || !c {
		return s, fmt.Errorf("Ambiguous interrupted switch; no save overwritten")
	}
	s.Active = s.Pending
	s.Pending = ""
	return s, l.write(s)
}
func (l portableLocation) switchTo(id string) error {
	s, err := l.recover()
	if err != nil {
		return err
	}
	if s.Names[id] == "" {
		return fmt.Errorf("Unknown adventure")
	}
	if id == s.Active {
		return nil
	}
	if err = safeWithin(l.Base, l.parked(id)); err != nil {
		return err
	}
	if err = portableTree(l.parked(id)); err != nil {
		return err
	}
	s.Pending = id
	if err = l.write(s); err != nil {
		return err
	}
	_, err = l.recover()
	return err
}
func (l portableLocation) create(name, source string) (string, error) {
	if !validSaveName(name) {
		return "", fmt.Errorf("Invalid adventure name")
	}
	s, err := l.recover()
	if err != nil {
		return "", err
	}
	if len(s.Names) >= 128 {
		return "", fmt.Errorf("Too many adventures")
	}
	if source != "" {
		source, err = filepath.Abs(source)
		if err != nil {
			return "", err
		}
		if rel, e := filepath.Rel(key(source), key(l.store())); e == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("Import folder contains the destination profile store")
		}
		files, size, e := inspectTree(source)
		if e != nil {
			return "", e
		}
		if len(files) > maxFiles || size > 32<<20 {
			return "", fmt.Errorf("Save import exceeds 32 MiB or file count limit")
		}
	}
	if err = l.write(s); err != nil {
		return "", err
	}
	var b [4]byte
	if _, err = rand.Read(b[:]); err != nil {
		return "", err
	}
	id := "p-" + hex.EncodeToString(b[:])
	p := l.parked(id)
	if err = os.Mkdir(p, 0700); err != nil {
		return "", err
	}
	if source != "" {
		for a := source; ; a = filepath.Dir(a) {
			if err = safeDir(a); err != nil {
				os.Remove(p)
				return "", err
			}
			if filepath.Dir(a) == a {
				break
			}
		}
		if src, e := portableLocationFor(source); e == nil {
			if err = src.guard(); err != nil {
				os.Remove(p)
				return "", err
			}
			if ss, e := src.read(); e == nil && ss.Pending != "" {
				os.Remove(p)
				return "", fmt.Errorf("Source has an interrupted switch")
			}
		}
		if !recognizedPortableSave(source) {
			os.Remove(p)
			return "", fmt.Errorf("Import requires a recognized Ocarina of Time save account folder")
		}
		if err = os.Remove(p); err != nil {
			return "", err
		}
		if err = copyTree(source, p); err != nil {
			return "", err
		}
		if err = sameSaveTree(source, p); err != nil {
			return "", err
		}
	}
	s.Names[id] = name
	if err = l.write(s); err != nil {
		return "", err
	}
	return id, nil
}
func (l portableLocation) rename(id, name string) error {
	if !validSaveName(name) {
		return fmt.Errorf("Invalid adventure name")
	}
	s, err := l.recover()
	if err != nil {
		return err
	}
	if s.Names[id] == "" {
		return fmt.Errorf("Unknown adventure")
	}
	s.Names[id] = name
	return l.write(s)
}
func (l portableLocation) delete(id string) error {
	s, err := l.recover()
	if err != nil {
		return err
	}
	if id == s.Active || s.Names[id] == "" {
		return fmt.Errorf("Switch to another adventure before deleting this one")
	}
	p := l.parked(id)
	if err = safeWithin(l.store(), p); err != nil {
		return err
	}
	if err = portableTree(p); err != nil {
		return err
	}
	if err = os.RemoveAll(p); err != nil {
		return err
	}
	delete(s.Names, id)
	for k := range s.SlotNames {
		if strings.HasPrefix(k, id+"/") {
			delete(s.SlotNames, k)
		}
	}
	return l.write(s)
}
func (l portableLocation) profilePath(s portableState, id string) (string, error) {
	if s.Pending != "" {
		return "", fmt.Errorf("Finish interrupted switch first")
	}
	if s.Names[id] == "" {
		return "", fmt.Errorf("Unknown adventure")
	}
	p := l.parked(id)
	if id == s.Active {
		p = l.Live
	}
	if err := safeWithin(l.Base, p); err != nil {
		return "", err
	}
	return p, nil
}
func portableSlots(root string) []saveSlot {
	var out []saveSlot
	for _, d := range childDirs(root) {
		n := filepath.Base(d)
		if !saveSlotName.MatchString(n) || safeWithin(root, d) != nil {
			continue
		}
		p := filepath.Join(d, "progress.sav")
		i, err := safeInfo(p)
		if err != nil || !i.Mode().IsRegular() || i.Size() == 0 {
			continue
		}
		s := saveSlot{Slot: n, Dir: d, Name: "Save " + strings.TrimPrefix(n, "slot_"), Date: i.ModTime(), ProgressSize: i.Size(), ProgressModified: i.ModTime()}
		s.Picture, s.Scene = readSaveCaption(filepath.Join(d, "caption.sav"))
		enrichSave(&s)
		out = append(out, s)
		if len(out) >= 128 {
			break
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Date.After(out[j].Date) })
	return out
}
func (l portableLocation) export(id, dest string) error { return l.exportSlot(id, nil, dest) }
func (l portableLocation) exportSlot(id string, slot *saveSlot, dest string) error {
	s, err := l.recover()
	if err != nil {
		return err
	}
	root, err := l.profilePath(s, id)
	if slot != nil {
		root, err = l.slotPath(s, id, *slot)
	}
	if err != nil {
		return err
	}
	if err = portableTree(root); err != nil {
		return err
	}
	files, _, err := inspectTree(root)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("No saves to export")
	}
	if rel, e := filepath.Rel(l.Base, dest); e == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("Export outside the game data folder")
	}
	f, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		f.Close()
		if !ok {
			os.Remove(dest)
		}
	}()
	z := zip.NewWriter(f)
	for _, rel := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err = safeWithin(root, p); err != nil {
			return err
		}
		name := rel
		if slot != nil {
			name = slot.Slot + "/" + rel
		}
		w, e := z.Create(name)
		if e != nil {
			return e
		}
		r, e := os.Open(p)
		if e != nil {
			return e
		}
		_, e = io.Copy(w, r)
		r.Close()
		if e != nil {
			return e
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
	ok = true
	return nil
}
func portableCandidates(t Target) []portableLocation {
	var paths []string
	if t.Platform == "Emulator" {
		// Only the data root corresponding to this installation's mod folder.
		d := filepath.Dir(t.Mods)
		if strings.EqualFold(filepath.Base(d), "contents") {
			d = filepath.Dir(d)
		}
		base := filepath.Dir(d)
		for _, acct := range childDirs(filepath.Join(base, "nand", "user", "save", "0000000000000000")) {
			for _, p := range childDirs(acct) {
				if strings.EqualFold(filepath.Base(p), ootTitleID) {
					paths = append(paths, p)
				}
			}
		}
	} else if t.Root != "" {
		bases := []string{t.Root, filepath.Dir(t.Exe)}
		if strings.EqualFold(filepath.Base(t.Root), "rc") || strings.EqualFold(filepath.Base(t.Root), "bin") {
			bases = append(bases, filepath.Dir(t.Root))
		}
		for _, b := range bases {
			for _, n := range []string{"user", "profile"} {
				paths = append(paths, childDirs(filepath.Join(b, n, "save"))...)
			}
		}
		if t.Platform == "Longshot" || t.Platform == "Hookshot" || t.Platform == "Triforce" || t.Platform == "NX2navi" || t.Platform == "HeyListen" || t.Platform == "ReLink" {
			for _, env := range []string{"APPDATA", "LOCALAPPDATA"} {
				if r := os.Getenv(env); r != "" {
					paths = append(paths, childDirs(filepath.Join(r, t.Platform, "save"))...)
				}
			}
		}
	}
	var out []portableLocation
	seen := map[string]bool{}
	for _, p := range paths {
		l, e := portableLocationFor(p)
		if e == nil && !seen[key(p)] {
			if _, e = l.read(); e == nil {
				seen[key(p)] = true
				out = append(out, l)
			}
		}
	}
	return out
}

// A remembered binding is authoritative, even when discovery finds another account.
// Only a single distinct validated candidate can be automatically selected.
func automaticPortableLocation(t Target, bindings map[string]portableLocation) (portableLocation, bool) {
	if t.Root == "" || !supportedLegacy(t.Platform) {
		return portableLocation{}, false
	}
	if _, exists := bindings[targetIdentity(t)]; exists {
		return portableLocation{}, false
	}
	candidates := portableCandidates(t)
	if len(candidates) != 1 {
		return portableLocation{}, false
	}
	return candidates[0], true
}

func supportedLegacy(p string) bool {
	return p == "Longshot" || p == "Hookshot" || p == "Triforce" || p == "NX2navi" || p == "HeyListen" || p == "ReLink" || p == "Emulator"
}
func emulatorFamilyDir(n string) bool {
	for _, f := range emulatorFamilies {
		if strings.EqualFold(f, n) {
			return true
		}
	}
	return lichiiName(n)
}

func (l portableLocation) importZip(name, path string) (string, error) {
	if err := l.guard(); err != nil {
		return "", err
	}
	if _, err := safeInfo(path); err != nil {
		return "", err
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		return "", err
	}
	var total uint64
	for _, f := range z.File {
		if f.UncompressedSize64 > (32<<20)-total {
			z.Close()
			return "", fmt.Errorf("Save ZIP exceeds 32 MiB import limit")
		}
		total += f.UncompressedSize64
	}
	if len(z.File) > maxFiles {
		z.Close()
		return "", fmt.Errorf("Save ZIP exceeds file count limit")
	}
	z.Close()
	tmp, err := os.MkdirTemp("", "nmm-save-import-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	if err = unpackZip(path, tmp); err != nil {
		return "", err
	}
	var found []string
	var visit func(string, int)
	visit = func(p string, d int) {
		if d > 4 || len(found) > 1 {
			return
		}
		if recognizedPortableSave(p) {
			found = append(found, p)
			return
		}
		for _, q := range childDirs(p) {
			visit(q, d+1)
		}
	}
	visit(tmp, 0)
	if len(found) != 1 {
		return "", fmt.Errorf("ZIP must contain exactly one recognized Ocarina of Time account")
	}
	return l.create(name, found[0])
}

func (l portableLocation) slotPath(s portableState, id string, slot saveSlot) (string, error) {
	root, err := l.profilePath(s, id)
	if err != nil {
		return "", err
	}
	if !saveSlotName.MatchString(slot.Slot) {
		return "", fmt.Errorf("Invalid save slot")
	}
	p := filepath.Join(root, slot.Slot)
	if key(p) != key(slot.Dir) {
		return "", fmt.Errorf("Save location changed; refresh")
	}
	if err = safeWithin(root, p); err != nil {
		return "", err
	}
	i, err := safeInfo(filepath.Join(p, "progress.sav"))
	if err != nil {
		return "", err
	}
	if !i.Mode().IsRegular() || i.Size() != slot.ProgressSize || !i.ModTime().Equal(slot.ProgressModified) {
		return "", fmt.Errorf("Save changed; refresh before editing")
	}
	return p, nil
}
func (l portableLocation) renameSlot(id string, slot saveSlot, name string) error {
	if !validSaveName(name) {
		return fmt.Errorf("Invalid save name")
	}
	s, err := l.recover()
	if err != nil {
		return err
	}
	if _, err = l.slotPath(s, id, slot); err != nil {
		return err
	}
	if s.SlotNames == nil {
		s.SlotNames = map[string]string{}
	}
	s.SlotNames[id+"/"+slot.Slot] = name
	return l.write(s)
}
func (l portableLocation) deleteSlot(id string, slot saveSlot) error {
	s, err := l.recover()
	if err != nil {
		return err
	}
	if id == s.Active {
		return fmt.Errorf("Switch to another adventure before permanently deleting a slot")
	}
	p, err := l.slotPath(s, id, slot)
	if err != nil {
		return err
	}
	if err = portableTree(p); err != nil {
		return err
	}
	if err = os.RemoveAll(p); err != nil {
		return err
	}
	delete(s.SlotNames, id+"/"+slot.Slot)
	return l.write(s)
}

func nativeSaveBase(n string) bool {
	switch strings.ToLower(n) {
	case "user", "profile", "longshot", "hookshot", "triforce", "nx2navi", "heylisten", "relink":
		return true
	}
	return false
}
