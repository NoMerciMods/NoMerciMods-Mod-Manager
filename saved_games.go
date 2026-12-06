package main

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

var saveAccount = regexp.MustCompile(`^[0-9a-fA-F]{32}$`)
var saveSlotName = regexp.MustCompile(`^slot_[0-9]{2,4}$`)
var saveScene = regexp.MustCompile(`[A-Za-z][A-Za-z0-9_]{2,90}_(Child|Adult)\b`)

type saveSlot struct {
	Account, Slot, Dir, Name, Scene string
	Date                            time.Time
	Picture                         image.Image
	Stats                           saveStats
	Kind                            string
	ProgressSize                    int64
	ProgressModified                time.Time
}

func saveProfilePath(e entry) (string, error) {
	if e.Profile == nil || !e.Build.ManagedProfile || !managedID.MatchString(e.Profile.ID) || !filepath.IsAbs(e.Build.DataRoot) || !filepath.IsAbs(e.Profile.Directory) {
		return "", fmt.Errorf("Select a managed Longshot game profile")
	}
	p := filepath.Join(e.Build.DataRoot, "profiles", e.Profile.ID)
	if filepath.Clean(p) != filepath.Clean(e.Profile.Directory) {
		return "", fmt.Errorf("Unexpected profile path")
	}
	if err := safeWithin(e.Build.DataRoot, p); err != nil {
		return "", err
	}
	if err := safeWithin(p, filepath.Join(p, "profile.json")); err != nil {
		return "", err
	}
	return p, nil
}
func nativeSaveProfileEntries(e entry) []entry {
	var out []entry
	if _, err := saveProfilePath(e); err != nil {
		return out
	}
	for _, p := range profiles(e.Build.DataRoot) {
		q := p
		v := entry{e.Build, &q}
		if _, err := saveProfilePath(v); err == nil {
			out = append(out, v)
		}
	}
	return out
}

func saveProfileEntries(e entry) []entry {
	out := nativeSaveProfileEntries(e)
	if !originalGameArchived(e) {
		return out
	}
	filtered := out[:0]
	for _, q := range out {
		if q.Profile.ID != "default" {
			filtered = append(filtered, q)
		}
	}
	return filtered
}
func readSaveCaption(path string) (image.Image, string) {
	i, err := safeInfo(path)
	if err != nil || !i.Mode().IsRegular() || i.Size() > 4<<20 || i.Size() < 1 {
		return nil, ""
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, ""
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 4<<20+1))
	if err != nil || len(raw) > 4<<20 {
		return nil, ""
	}
	scene := ""
	prefix := raw
	if off := bytes.Index(raw, []byte{0xff, 0xd8, 0xff}); off >= 0 {
		prefix = raw[:off]
	}
	scene = string(saveScene.Find(prefix))
	// Look only for a JPEG in the bounded native caption file. Validate dimensions before decoding.
	for off, attempts := 0, 0; off < len(raw) && attempts < 32; attempts++ {
		n := bytes.Index(raw[off:], []byte{0xff, 0xd8, 0xff})
		if n < 0 {
			break
		}
		off += n
		data := raw[off:]
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
		if err == nil && cfg.Width > 0 && cfg.Height > 0 && cfg.Width <= 2048 && cfg.Height <= 2048 && cfg.Width*cfg.Height <= 2<<20 {
			im, err := jpeg.Decode(bytes.NewReader(data))
			if err == nil {
				return scaleSaveThumbnail(im), scene
			}
		}
		off += 3
	}
	return nil, scene
}

// Bound retained image memory, even for unusually large embedded thumbnails.
func scaleSaveThumbnail(im image.Image) image.Image {
	b := im.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 320 && h <= 180 {
		return im
	}
	if w*180 > h*320 {
		h = max(1, h*320/w)
		w = 320
	} else {
		w = max(1, w*180/h)
		h = 180
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			out.Set(x, y, im.At(b.Min.X+x*b.Dx()/w, b.Min.Y+y*b.Dy()/h))
		}
	}
	return out
}
func saveAliases(p string) (map[string]string, error) {
	path := filepath.Join(p, "nomercimods-save-names.json")
	m := map[string]string{}
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		return m, nil
	} else if err != nil {
		return nil, err
	}
	if err := safeWithin(p, path); err != nil {
		return nil, err
	}
	b, err := smallRead(path)
	if err != nil {
		return nil, err
	}
	if json.Unmarshal(b, &m) != nil || m == nil {
		return nil, fmt.Errorf("Invalid save labels")
	}
	return m, nil
}
func listSaveSlots(e entry) ([]saveSlot, error) {
	p, err := saveProfilePath(e)
	if err != nil {
		return nil, err
	}
	sr, err := gameSaveRoot(e)
	if err != nil {
		return nil, err
	}
	base := filepath.Join(sr, "save")
	if _, err = os.Lstat(base); os.IsNotExist(err) {
		return nil, nil
	}
	if err = safeWithin(sr, base); err != nil {
		return nil, err
	}
	aliases, err := saveAliases(p)
	if err != nil {
		return nil, err
	}
	var out []saveSlot
	for _, acct := range childDirs(base) {
		if !saveAccount.MatchString(filepath.Base(acct)) || safeWithin(sr, acct) != nil {
			continue
		}
		for _, d := range childDirs(acct) {
			n := filepath.Base(d)
			if !saveSlotName.MatchString(n) || safeWithin(sr, d) != nil {
				continue
			}
			progress := filepath.Join(d, "progress.sav")
			i, err := safeInfo(progress)
			if err != nil || !i.Mode().IsRegular() || i.Size() == 0 {
				continue
			}
			s := saveSlot{Account: filepath.Base(acct), Slot: n, Dir: d, Date: i.ModTime(), ProgressSize: i.Size(), ProgressModified: i.ModTime()}
			s.Name = aliases[s.Account+"/"+n]
			if s.Name == "" {
				s.Name = "Save " + strings.TrimPrefix(n, "slot_")
			}
			s.Picture, s.Scene = readSaveCaption(filepath.Join(d, "caption.sav"))
			enrichSave(&s)
			out = append(out, s)
			if len(out) >= 128 {
				break
			}
		}
		if len(out) >= 128 {
			break
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Date.Equal(out[j].Date) {
			return out[i].Dir < out[j].Dir
		}
		return out[i].Date.After(out[j].Date)
	})
	return out, nil
}
func validSaveName(name string) bool {
	return strings.TrimSpace(name) != "" && utf8.ValidString(name) && len([]rune(name)) <= 64 && !strings.ContainsAny(name, "\x00\r\n\t") && strings.IndexFunc(name, func(r rune) bool { return r < 32 || r == 127 }) < 0
}
func createSaveProfile(e entry, name string) (entry, error) {
	var none entry
	if err := gameClosed(); err != nil {
		return none, err
	}
	if !validSaveName(name) {
		return none, fmt.Errorf("Enter a name of 1–64 characters")
	}
	p, err := saveProfilePath(e)
	if err != nil {
		return none, err
	}
	raw, err := smallRead(filepath.Join(p, "profile.json"))
	if err != nil {
		return none, err
	}
	var old map[string]json.RawMessage
	if json.Unmarshal(raw, &old) != nil || old == nil {
		return none, fmt.Errorf("Invalid profile metadata")
	}
	for _, k := range []string{"format", "format_version", "schema_version"} {
		if v, ok := old[k]; ok {
			var n int
			if json.Unmarshal(v, &n) == nil && n > 1 {
				return none, fmt.Errorf("Profile format is newer than supported; create the profile in Longshot's launcher instead")
			}
		}
	}
	// Copy only build/game selections, never saved progress, mod grants, account data or start slot.
	meta := map[string]json.RawMessage{}
	for _, k := range []string{"schema", "schema_version", "format", "format_version", "game", "upscalers", "version", "color"} {
		if v, ok := old[k]; ok {
			meta[k] = v
		}
	}
	meta["name"], _ = json.Marshal(strings.TrimSpace(name))
	meta["mods"] = json.RawMessage(`[]`)
	root := filepath.Join(e.Build.DataRoot, "profiles")
	if err = safeWithin(e.Build.DataRoot, root); err != nil {
		return none, err
	}
	var idBytes [4]byte
	if _, err = rand.Read(idBytes[:]); err != nil {
		return none, err
	}
	id := "p-" + hex.EncodeToString(idBytes[:])
	dest := filepath.Join(root, id)
	// Publish an entirely new profile, never replacing an existing profile directory.
	if err = os.Mkdir(dest, 0700); err != nil {
		return none, err
	}
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(dest)
		}
	}()
	for _, sub := range []string{"mods", "saves", "saves/save"} {
		if err = os.Mkdir(filepath.Join(dest, filepath.FromSlash(sub)), 0700); err != nil {
			return none, err
		}
	}
	b, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return none, err
	}
	if err = os.WriteFile(filepath.Join(dest, "profile.json"), b, 0600); err != nil {
		return none, err
	}
	// Copy only recognized controls/settings, not native code, trust or saves.
	settings := filepath.Join(p, "settings.ini")
	if _, err = os.Lstat(settings); err == nil {
		if err = safeWithin(p, settings); err != nil {
			return none, err
		}
		b, err = smallRead(settings)
		if err != nil {
			return none, err
		}
		if err = os.WriteFile(filepath.Join(dest, "settings.ini"), b, 0600); err != nil {
			return none, err
		}
	} else if !os.IsNotExist(err) {
		return none, err
	}
	q := Profile{id, strings.TrimSpace(name), dest, filepath.Join(dest, "mods"), true}
	result := entry{e.Build, &q}
	if err = markCodeChange(result); err != nil {
		return none, err
	}
	ok = true
	return result, nil
}
func renameSavedGame(e entry, slot *saveSlot, name string) error {
	if err := gameClosed(); err != nil {
		return err
	}
	if !validSaveName(name) {
		return fmt.Errorf("Enter a name of 1–64 characters")
	}
	name = strings.TrimSpace(name)
	p, err := saveProfilePath(e)
	if err != nil {
		return err
	}
	if slot == nil {
		path := filepath.Join(p, "profile.json")
		raw, err := smallRead(path)
		if err != nil {
			return err
		}
		var m map[string]json.RawMessage
		if json.Unmarshal(raw, &m) != nil || m == nil {
			return fmt.Errorf("Invalid profile metadata")
		}
		m["name"], _ = json.Marshal(name)
		b, err := json.MarshalIndent(m, "", "  ")
		if err != nil {
			return err
		}
		current, err := smallRead(path)
		if err != nil || !bytes.Equal(raw, current) {
			return fmt.Errorf("Profile changed; refresh and retry")
		}
		return atomicWrite(path, b)
	}
	sr, err := gameSaveRoot(e)
	if err != nil {
		return err
	}
	if !saveAccount.MatchString(slot.Account) || !saveSlotName.MatchString(slot.Slot) || safeWithin(sr, slot.Dir) != nil || filepath.Clean(slot.Dir) != filepath.Join(sr, "save", slot.Account, slot.Slot) {
		return fmt.Errorf("Invalid save slot")
	}
	m, err := saveAliases(p)
	if err != nil {
		return err
	}
	m[slot.Account+"/"+slot.Slot] = name
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(filepath.Join(p, "nomercimods-save-names.json"), b)
}
func exportSavedGame(e entry, slot *saveSlot, dest string) error {
	if err := gameClosed(); err != nil {
		return err
	}
	sr, err := gameSaveRoot(e)
	if err != nil {
		return err
	}
	root := filepath.Join(sr, "save")
	if slot != nil {
		if !saveAccount.MatchString(slot.Account) || !saveSlotName.MatchString(slot.Slot) {
			return fmt.Errorf("Invalid save slot")
		}
		root = filepath.Join(root, slot.Account, slot.Slot)
	}
	if err = safeWithin(sr, root); err != nil {
		return err
	}
	files, size, err := inspectTree(root)
	if err != nil {
		return err
	}
	if len(files) == 0 || len(files) > maxFiles || size > 4<<30 {
		return fmt.Errorf("No committed saves or export too large")
	}
	if err = safeDir(filepath.Dir(dest)); err != nil {
		return err
	}
	rel, err := filepath.Rel(e.Build.DataRoot, dest)
	if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("Export outside the managed Longshot data folder")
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
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err = safeWithin(root, path); err != nil {
			return err
		}
		i, err := safeInfo(path)
		if err != nil || !i.Mode().IsRegular() {
			return fmt.Errorf("Unsafe save file")
		}
		zipName := filepath.ToSlash(rel)
		if slot != nil {
			zipName = slot.Account + "/" + slot.Slot + "/" + zipName
		}
		w, err := z.Create(zipName)
		if err != nil {
			return err
		}
		r, err := os.Open(path)
		if err != nil {
			return err
		}
		_, err = io.Copy(w, r)
		r.Close()
		if err != nil {
			return err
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

// Delete is a reversible, same-volume move, never a recursive delete.
func archiveSaveProfile(e entry) (string, error) {
	if err := gameClosed(); err != nil {
		return "", err
	}
	p, err := saveProfilePath(e)
	if err != nil {
		return "", err
	}
	if st, er := readGameState(e); er != nil {
		return "", er
	} else if exists(filepath.Join(gamesRoot(e), "state.json")) && (st.Pending != "" || st.Active == e.Profile.ID) {
		return "", fmt.Errorf("Select another game first")
	}
	if e.Profile.ID == "default" {
		return "", fmt.Errorf("The default game is protected")
	}
	if owner, err := sharedLibraryOwner(e); err != nil {
		return "", err
	} else if owner != nil && sameEntry(*owner, e) {
		return "", fmt.Errorf("Select another game before deleting the shared library owner")
	}
	root := filepath.Join(e.Build.DataRoot, "nomercimods-deleted-games")
	if err = os.Mkdir(root, 0700); err != nil && !os.IsExist(err) {
		return "", err
	}
	if err = safeWithin(e.Build.DataRoot, root); err != nil {
		return "", err
	}
	dest := filepath.Join(root, e.Profile.ID+"-"+time.Now().Format("20060102-150405.000000000"))
	if _, err = os.Lstat(dest); !os.IsNotExist(err) {
		return "", fmt.Errorf("Recovery destination already exists")
	}
	if err = os.Rename(p, dest); err != nil {
		return "", err
	}
	return dest, nil
}

// Delete exactly one committed slot, never a parent or profile; only matching working mirrors are removed.
func deleteSavedSlot(e entry, s saveSlot) error {
	if err := gameClosed(); err != nil {
		return err
	}
	p, err := saveProfilePath(e)
	if err != nil {
		return err
	}
	if !saveAccount.MatchString(s.Account) || !saveSlotName.MatchString(s.Slot) {
		return fmt.Errorf("Invalid save slot")
	}
	sr, err := gameSaveRoot(e)
	if err != nil {
		return err
	}
	d := filepath.Join(sr, "save", s.Account, s.Slot)
	if filepath.Clean(s.Dir) != d {
		return fmt.Errorf("Invalid save path")
	}
	if err = safeWithin(sr, d); err != nil {
		return err
	}
	if err = safeDir(d); err != nil {
		return err
	}
	i, err := safeInfo(filepath.Join(d, "progress.sav"))
	if err != nil {
		return err
	}
	if !i.Mode().IsRegular() || s.ProgressModified.IsZero() || i.Size() != s.ProgressSize || !i.ModTime().Equal(s.ProgressModified) {
		return fmt.Errorf("Save changed. Reopen the game list and try again.")
	}
	if _, _, err = inspectTree(d); err != nil {
		return err
	}
	aliases, err := saveAliases(p)
	if err != nil {
		return err
	}
	if err = gameClosed(); err != nil {
		return err
	}
	paths := []string{d}
	for _, folder := range []string{"save.work", "save-work"} {
		root := filepath.Join(sr, folder)
		if _, err = os.Lstat(root); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return err
		}
		if err = safeWithin(sr, root); err != nil {
			return err
		}
		account := filepath.Join(root, s.Account)
		if _, err = os.Lstat(account); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return err
		}
		if err = safeWithin(sr, account); err != nil {
			return err
		}
		mirror := filepath.Join(account, s.Slot)
		if _, err = os.Lstat(mirror); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return err
		}
		if err = safeWithin(sr, mirror); err != nil {
			return err
		}
		if err = sameSaveTree(d, mirror); err != nil {
			return err
		}
		paths = append(paths, mirror)
	}
	var nonce [8]byte
	if _, err = rand.Read(nonce[:]); err != nil {
		return err
	}
	moved := []string{}
	for _, path := range paths {
		trash := filepath.Join(filepath.Dir(path), ".nmm-delete-"+hex.EncodeToString(nonce[:]))
		if _, err = os.Lstat(trash); !os.IsNotExist(err) {
			err = fmt.Errorf("Deletion destination unavailable")
		} else {
			err = os.Rename(path, trash)
		}
		if err != nil {
			for j := len(moved) - 1; j >= 0; j-- {
				if rollback := os.Rename(moved[j], paths[j]); rollback != nil {
					return fmt.Errorf("Delete failed; rollback failed: %w", rollback)
				}
			}
			return err
		}
		moved = append(moved, trash)
	}
	for _, trash := range moved {
		if err = os.RemoveAll(trash); err != nil {
			return fmt.Errorf("Save removed from list, but cleanup failed: %w", err)
		}
	}
	if _, ok := aliases[s.Account+"/"+s.Slot]; ok {
		delete(aliases, s.Account+"/"+s.Slot)
		b, err := json.MarshalIndent(aliases, "", "  ")
		if err != nil {
			return err
		}
		if err = atomicWrite(filepath.Join(p, "nomercimods-save-names.json"), b); err != nil {
			return fmt.Errorf("Save deleted; could not clear its label: %w", err)
		}
	}
	return nil
}

func sameSaveTree(a, b string) error {
	af, as, err := inspectTree(a)
	if err != nil {
		return err
	}
	bf, bs, err := inspectTree(b)
	if err != nil {
		return err
	}
	if len(af) != len(bf) || as != bs || as > 32<<20 {
		return fmt.Errorf("Save has a different working copy. Open and close the game before deleting.")
	}
	for i, n := range af {
		if n != bf[i] {
			return fmt.Errorf("Save working copy differs")
		}
		x, e := os.ReadFile(filepath.Join(a, filepath.FromSlash(n)))
		if e != nil {
			return e
		}
		y, e := os.ReadFile(filepath.Join(b, filepath.FromSlash(n)))
		if e != nil {
			return e
		}
		if !bytes.Equal(x, y) {
			return fmt.Errorf("Save working copy differs")
		}
	}
	return nil
}
