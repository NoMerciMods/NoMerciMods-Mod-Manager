package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

// Field IDs and format: Traiver/OOT-SW2SE (MIT), https://github.com/Traiver/OOT-SW2SE .
// Playtime: WereWolfAD, LongshotLauncher PR #253. Independent read-only parser.
type saveFields struct {
	raw    []byte
	values map[uint32]uint32
	end    int
}

func parseSaveFields(b []byte) saveFields {
	f := saveFields{}
	if len(b) < 40 || len(b) > 4<<20 || binary.LittleEndian.Uint32(b) != 0x01020304 || binary.LittleEndian.Uint32(b[4:]) != 0x002D80EB {
		return f
	}
	end := int(binary.LittleEndian.Uint32(b[8:]))
	if end < 40 || end > len(b) || (end-40)%8 != 0 {
		return f
	}
	m := map[uint32]uint32{}
	for i := 40; i < end; i += 8 {
		k := binary.LittleEndian.Uint32(b[i:])
		if k == 0 {
			continue
		}
		if _, ok := m[k]; ok {
			return f
		}
		m[k] = binary.LittleEndian.Uint32(b[i+4:])
	}
	return saveFields{b, m, end}
}
func readSaveFields(path string) saveFields {
	i, e := safeInfo(path)
	if e != nil || !i.Mode().IsRegular() || i.Size() > 4<<20 {
		return saveFields{}
	}
	f, e := os.Open(path)
	if e != nil {
		return saveFields{}
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 4<<20+1))
	if e != nil {
		return saveFields{}
	}
	return parseSaveFields(b)
}
func (f saveFields) get(k uint32, max uint32) (uint32, bool) {
	n, ok := f.values[k]
	return n, ok && n <= max
}
func (f saveFields) str(k uint32) string {
	off, ok := f.values[k]
	if !ok || int(off) < f.end || int(off) > len(f.raw)-64 {
		return ""
	}
	b := f.raw[int(off) : int(off)+64]
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	for _, c := range b {
		if c < 32 || c > 126 {
			return ""
		}
	}
	return string(b)
}

type saveStats struct {
	Vitals, Currency, Unlocks string
	Health, MaxHealth         uint32
	HasHealth                 bool
	Quest                     [9]int8
}

func (s saveStats) lines() []string { return []string{s.Vitals, s.Currency, s.Unlocks} }
func saveLocation(s saveSlot) string {
	v := prettySaveScene(s.Scene)
	if s.Kind != "" {
		if v != "" {
			v += "  •  "
		}
		v += s.Kind
	}
	return v
}
func parseSaveStats(p, c saveFields) (saveStats, time.Time, string, string) {
	var s saveStats
	for i := range s.Quest {
		s.Quest[i] = -1
	}
	var vit, cur, un []string
	h, ok := p.get(0x31AB5580, 80)
	mh, mok := p.get(0xFBE01DA1, 80)
	if ch, cok := c.get(0x1E55ECC5, 80); cok {
		h, ok = ch, true
	}
	if ch, cok := c.get(0x74BD05D0, 80); cok {
		mh, mok = ch, true
	}
	if ok && mok && mh > 0 && h <= mh {
		s.Health, s.MaxHealth, s.HasHealth = h, mh, true
		vit = append(vit, fmt.Sprintf("Hearts %g/%g", float64(h)/4, float64(mh)/4))
	}
	if n, ok := p.get(0x76B18200, 480); ok {
		if m, ok := p.get(0x12D63A97, 480); ok && m > 0 && n <= m {
			vit = append(vit, fmt.Sprintf("Magic %g/%g", float64(n)/10, float64(m)/10))
		}
	}
	if n, ok := p.get(0xE573F564, 3153600000); ok {
		vit = append(vit, fmt.Sprintf("%d:%02d:%02d", n/3600, n/60%60, n%60))
	}
	r, ok := p.get(0xA77921D7, 999999)
	if n, cok := c.get(0xA9557547, 999999); cok {
		r, ok = n, true
	}
	if ok {
		v := fmt.Sprintf("Rupees %d", r)
		if m, mok := p.get(0xE0010A50, 999999); mok && m >= r && m > 0 {
			v += fmt.Sprintf("/%d", m)
		}
		cur = append(cur, v)
	}
	if n, ok := p.get(0x04735978, 100); ok {
		cur = append(cur, fmt.Sprintf("Skulltulas %d/100", n))
	}
	if n, ok := p.get(0x51EC97B3, 3); ok {
		cur = append(cur, fmt.Sprintf("Heart pieces %d/4", n))
	}
	songs := []uint32{0x01C20002, 0xB492AC33, 0xD3F8BFCC, 0x165DD1AD, 0x03B3450E, 0x2B39DD4F, 0xDC0A0B54, 0x49041AB9, 0x3FA63986, 0xC2FB95F4, 0x802A36A8, 0xD6320BA4}
	n, k := 0, 0
	for _, id := range songs {
		if v, ok := p.get(id, 1); ok {
			k++
			n += int(v)
		}
	}
	if k == len(songs) {
		un = append(un, fmt.Sprintf("Songs %d/12", n))
	}
	questIndex := 0
	for _, group := range []struct {
		name string
		ids  []uint32
	}{
		{"Stones", []uint32{0xcbd1e58c, 0x7d69ad47, 0xb8e3bf45}},
		{"Medallions", []uint32{0x692d57cb, 0x5ce254a6, 0x0151a68f, 0x204d2063, 0x0c7a5fd0, 0x235c7d9a}},
	} {
		count, valid := 0, 0
		for _, id := range group.ids {
			if v, ok := p.get(id, 1); ok {
				count += int(v)
				valid++
				s.Quest[questIndex] = int8(v)
			}
			questIndex++
		}
		if valid == len(group.ids) {
			un = append(un, fmt.Sprintf("%s %d/%d", group.name, count, len(group.ids)))
		}
	}

	s.Vitals = strings.Join(vit, "  •  ")
	s.Currency = strings.Join(cur, "  •  ")
	s.Unlocks = strings.Join(un, "  •  ")
	ids := []uint32{0x9811A3F7, 0xDFD840D3, 0xBD46F485, 0x23F3D75E, 0x27853BF7, 0x5EE50BED}
	vals := make([]int, 6)
	valid := true
	for i, id := range ids {
		v, ok := c.get(id, 2107)
		if !ok && i != 5 {
			valid = false
		}
		vals[i] = int(v)
	}
	var d time.Time
	if valid && vals[0] >= 1980 && vals[1] >= 1 && vals[1] <= 12 && vals[2] >= 1 && vals[2] <= 31 && vals[3] < 24 && vals[4] < 60 && vals[5] < 60 {
		t := time.Date(vals[0], time.Month(vals[1]), vals[2], vals[3], vals[4], vals[5], 0, time.Local)
		if t.Day() == vals[2] {
			d = t
		}
	}
	kind := ""
	if v, ok := c.get(0x25F03CAA, 1); ok {
		kind = "Manual save"
		if v == 1 {
			kind = "Autosave"
		}
	}
	return s, d, kind, p.str(0x1D6189DA)
}
func enrichSave(s *saveSlot) {
	p := readSaveFields(filepath.Join(s.Dir, "progress.sav"))
	c := readSaveFields(filepath.Join(s.Dir, "caption.sav"))
	stats, date, kind, scene := parseSaveStats(p, c)
	s.Stats = stats
	s.Kind = kind
	if !date.IsZero() {
		s.Date = date
	}
	if location := c.str(0xF74E0E8E); location != "" {
		s.Scene = location
	} else if scene != "" && s.Scene == "" {
		s.Scene = scene
	}
}

func prettySaveScene(scene string) string {
	var b strings.Builder
	var prev rune
	for _, r := range strings.ReplaceAll(scene, "_", " ") {
		if unicode.IsUpper(r) && unicode.IsLower(prev) {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
		prev = r
	}
	return strings.Join(strings.Fields(b.String()), " ")
}
