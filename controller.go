package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type padBinding struct {
	Key, Label string
	Default    int
}

var padBindings = []padBinding{{"a", "A", 1}, {"b", "B", 0}, {"x", "X", 3}, {"y", "Y", 2}, {"l", "L", 9}, {"r", "R", 10}, {"zl", "ZL", 15}, {"zr", "ZR", 16}, {"plus", "+", 6}, {"minus", "−", 4}, {"ls", "L3", 7}, {"rs", "R3", 8}, {"left", "D-pad Left", 13}, {"up", "D-pad Up", 11}, {"right", "D-pad Right", 14}, {"down", "D-pad Down", 12}}
var padInputNames = []string{"Bottom face", "Right face", "Left face", "Top face", "Back / Minus", "Home / Guide", "Start / Plus", "Left stick click", "Right stick click", "Left shoulder", "Right shoulder", "D-pad Up", "D-pad Down", "D-pad Left", "D-pad Right", "Left trigger", "Right trigger"}

func padName(n int) string {
	if n == -1 {
		return "Unbound"
	}
	if n >= 0 && n < len(padInputNames) {
		return padInputNames[n]
	}
	return "Default / unknown"
}

// Compact physical-position names avoid Xbox/Nintendo face-label ambiguity.
var padShortNames = []string{"Face: bottom", "Face: right", "Face: left", "Face: top", "Back / Minus", "Home / Guide", "Start / Plus", "L3 click", "R3 click", "L shoulder", "R shoulder", "D-pad Up", "D-pad Down", "D-pad Left", "D-pad Right", "L trigger", "R trigger"}

func padShortName(n int) string {
	if n == -2 {
		return "Game default"
	}
	if n == -1 {
		return "Unbound"
	}
	if n >= 0 && n < len(padShortNames) {
		return padShortNames[n]
	}
	return "Unknown"
}

var controlLabels = []string{"A", "B", "X", "Y", "L", "R", "ZL", "ZR", "Plus", "Minus", "L3", "R3", "D-pad Left", "D-pad Up", "D-pad Right", "D-pad Down", "Move Up", "Move Down", "Move Left", "Move Right", "Camera Up", "Camera Down", "Camera Left", "Camera Right"}

func keyboardName(v string) string {
	if v == "" {
		return "Game default"
	}
	parts := strings.Split(v, ",")
	names := make([]string, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil {
			names = append(names, "Unknown")
			continue
		}
		name := map[int]string{0: "Unbound", 1: "Mouse Left", 2: "Mouse Right", 4: "Mouse Middle", 5: "Mouse X1", 6: "Mouse X2", 8: "Backspace", 9: "Tab", 13: "Enter", 16: "Shift", 17: "Ctrl", 18: "Alt", 19: "Pause", 20: "Caps Lock", 27: "Esc", 32: "Space", 33: "Page Up", 34: "Page Down", 35: "End", 36: "Home", 37: "Left Arrow", 38: "Up Arrow", 39: "Right Arrow", 40: "Down Arrow", 45: "Insert", 46: "Delete", 91: "Left Win", 92: "Right Win", 160: "Left Shift", 161: "Right Shift", 162: "Left Ctrl", 163: "Right Ctrl", 164: "Left Alt", 165: "Right Alt", 186: ";", 187: "=", 188: ",", 189: "-", 190: ".", 191: "/", 192: "`", 219: "[", 220: "Backslash", 221: "]", 222: "'"}[n]
		if name == "" {
			switch {
			case n >= 65 && n <= 90 || n >= 48 && n <= 57:
				name = string(rune(n))
			case n >= 112 && n <= 135:
				name = fmt.Sprintf("F%d", n-111)
			case n >= 96 && n <= 105:
				name = fmt.Sprintf("Num %d", n-96)
			default:
				name = fmt.Sprintf("Key %d", n)
			}
		}
		names = append(names, name)
	}
	return strings.Join(names, " / ")
}

// Only explicit settings can be previewed with certainty; implicit defaults
// depend on the game's current preset. Do not infer these as active actions.
func (c controllerConfig) mappedMask(physical uint32) uint32 {
	var out uint32
	for i, n := range c.Pad {
		if n == -2 && c.Preset == 0 {
			n = padBindings[i].Default
		}
		if n >= 0 && n <= 16 && physical&(1<<uint(n)) != 0 {
			out |= 1 << uint(i)
		}
	}
	return out
}

// The artwork and binding table use the same action-indexed mask.
// Raw device indices must never directly light up game action sprites.
func (c controllerConfig) previewMask(physical uint32) uint32 {
	return c.mappedMask(physical)
}

// Commit one edit immediately and return only verified on-disk state.
// On failure the caller retains its previously verified snapshot.
func commitControllerEdit(path string, raw []byte, saved, next controllerConfig) (controllerConfig, []byte, string, error) {
	next.compareSaved(saved)
	if !next.dirty() {
		return saved, raw, "", nil
	}
	expected, err := renderControllerConfig(raw, next)
	if err != nil {
		return saved, raw, "", err
	}
	backup, err := saveControllerConfig(path, raw, next)
	if err != nil {
		return saved, raw, backup, err
	}
	actual, err := smallRead(path)
	if err != nil {
		return saved, raw, backup, fmt.Errorf("Could not verify settings after writing: %w", err)
	}
	verified, err := verifiedControllerReadback(actual, expected)
	if err != nil {
		return saved, raw, backup, err
	}
	return verified, actual, backup, nil
}

func (c controllerConfig) changedCount() int {
	n := 0
	for _, v := range c.changedPad {
		if v {
			n++
		}
	}
	for _, v := range c.changedKey {
		if v {
			n++
		}
	}
	return n
}
func (c controllerConfig) bindingLabel(i int, keyboard bool) string {
	if keyboard {
		return keyboardName(c.Keys[i])
	}
	if c.Pad[i] == -2 && c.Preset == 0 {
		return padShortName(padBindings[i].Default) + " (default)"
	}
	return padShortName(c.Pad[i])
}
func (c controllerConfig) differs(i int, keyboard bool) bool {
	if keyboard {
		return c.changedKey[i]
	}
	return c.changedPad[i]
}
func verifiedControllerReadback(raw, expected []byte) (controllerConfig, error) {
	if !bytes.Equal(raw, expected) {
		return controllerConfig{}, fmt.Errorf("Saved settings differ from the expected file. Reload and check the game settings; the original backup is retained.")
	}
	return parseControllerConfig(raw)
}

// Layout is shared with host tests so minimum-size and wide/short windows are covered.
// All positions are relative to the controller page, not the window.
type controllerLayout struct {
	SideW, CenterX, CenterW, GroupY, GroupH, RowH, HeaderH, Gap int
	ArtX, ArtY, ArtW, ArtH, SystemH, DirectionY, DirectionH     int
	InputY, EditorY, Footer                                     int
}

func controllerGeometry(cw, y, bottom int, keyboard bool) controllerLayout {
	l := controllerLayout{SideW: cw * 24 / 100, Gap: 10, HeaderH: 23, GroupY: y + 87, Footer: bottom - 10}
	if l.SideW > 340 {
		l.SideW = 340
	}
	l.CenterX = l.SideW + l.Gap
	l.CenterW = cw - 2*l.CenterX
	l.EditorY = l.Footer - 49
	l.InputY = l.EditorY - 32
	l.GroupH = l.InputY - l.GroupY - 8
	l.RowH = (l.GroupH - 3*(l.HeaderH+8) - 2*l.Gap) / 7
	if l.RowH > 50 {
		l.RowH = 50
	}
	l.SystemH = l.HeaderH + l.RowH + 8
	l.ArtW = l.CenterW
	if l.ArtW > 780 {
		l.ArtW = 780
	}
	avail := l.GroupH - l.SystemH - 12
	if keyboard {
		l.DirectionH = 4*27 + 28
		avail -= l.DirectionH + 4
	}
	if maxW := avail * 3 / 2; l.ArtW > maxW {
		l.ArtW = maxW
	}
	if l.ArtW < 1 {
		l.ArtW = 1
	}
	l.ArtH = l.ArtW * 2 / 3
	l.ArtX = l.CenterX + (l.CenterW-l.ArtW)/2
	l.ArtY = l.GroupY + l.SystemH + 6
	if !keyboard {
		l.ArtY += (avail - l.ArtH) / 2
	}
	l.DirectionY = l.GroupY + l.GroupH - l.DirectionH
	return l
}
func controllerGroupHeight(l controllerLayout, rows int) int { return l.HeaderH + rows*l.RowH + 8 }

// Group order mirrors the physical controller. Every supported game action appears once.
var controllerLeftGroups = [][]int{{6, 4}, {10}, {13, 12, 14, 15}}
var controllerRightGroups = [][]int{{7, 5}, {2, 3, 0, 1}, {11}}
var controllerSystemGroup = []int{9, 8}
var controllerDirectionGroup = []int{16, 17, 18, 19, 20, 21, 22, 23}

// Reverting a staged change to its original value should not count as an edit.
func (c *controllerConfig) compareSaved(saved controllerConfig) {
	for i, v := range c.Pad {
		c.changedPad[i] = v != saved.Pad[i]
	}
	for i, v := range c.Keys {
		c.changedKey[i] = v != saved.Keys[i]
	}
}

// -2 means absent, allowing the game's existing preset to remain authoritative.
type controllerConfig struct {
	Preset     int // -1 means no explicit layout preset
	Pad        [16]int
	Keys       [24]string
	changedPad [16]bool
	changedKey [24]bool
}

var directionKeys = []string{"move_up", "move_down", "move_left", "move_right", "cam_up", "cam_down", "cam_left", "cam_right"}

func keyNameAt(i int) string {
	if i < 16 {
		return padBindings[i].Key
	}
	return directionKeys[i-16]
}
func iniPair(line string) (string, string, bool) {
	t := strings.TrimSpace(line)
	if t == "" || strings.HasPrefix(t, ";") || strings.HasPrefix(t, "#") {
		return "", "", false
	}
	k, v, ok := strings.Cut(t, "=")
	return strings.ToLower(strings.TrimSpace(k)), strings.TrimSpace(v), ok
}
func validKeyValue(s string) bool {
	parts := strings.Split(s, ",")
	if len(parts) > 2 || len(parts) == 0 {
		return false
	}
	for _, p := range parts {
		n, e := strconv.Atoi(strings.TrimSpace(p))
		if e != nil || n < 0 || n > 255 {
			return false
		}
	}
	return true
}
func parseControllerConfig(raw []byte) (controllerConfig, error) {
	var c controllerConfig
	c.Preset = -1
	for i := range c.Pad {
		c.Pad[i] = -2
	}
	if !utf8.Valid(raw) || bytes.Contains(raw, []byte{0}) {
		return c, fmt.Errorf("Unsupported settings encoding")
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(strings.TrimPrefix(string(raw), "\ufeff"), "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "[") {
			return c, fmt.Errorf("Sectioned settings format is not supported by this editor")
		}
		k, v, ok := iniPair(line)
		if !ok {
			continue
		}
		if k == "layout_preset" {
			n, e := strconv.Atoi(v)
			if e != nil || n < 0 || n > 3 || seen[k] {
				return c, fmt.Errorf("Unsupported layout preset")
			}
			c.Preset = n
			seen[k] = true
		}
		for i, b := range padBindings {
			if k == "pad_"+b.Key {
				n, e := strconv.Atoi(v)
				if e != nil || n < -1 || n > 16 || seen[k] {
					return c, fmt.Errorf("Unsupported or duplicate binding: %s", k)
				}
				c.Pad[i] = n
				seen[k] = true
			}
		}
		for i := range c.Keys {
			if k == "key_"+keyNameAt(i) {
				if !validKeyValue(v) || seen[k] {
					return c, fmt.Errorf("Unsupported or duplicate binding: %s", k)
				}
				c.Keys[i] = v
				seen[k] = true
			}
		}
	}
	return c, nil
}
func (c *controllerConfig) setPad(i, n int) {
	if i < 0 || i >= 16 || n < -1 || n > 16 {
		return
	}
	old := c.Pad[i]
	if old == -2 && c.Preset <= 0 {
		old = padBindings[i].Default
	}
	if c.Preset == 0 {
		// Explicitly retain the Nintendo defaults when switching to Custom.
		for j, v := range c.Pad {
			if v == -2 {
				c.Pad[j] = padBindings[j].Default
				c.changedPad[j] = true
			}
		}
	}
	if c.Pad[i] == n {
		return
	}
	if n >= 0 {
		for j, v := range c.Pad {
			if v == -2 && c.Preset <= 0 {
				v = padBindings[j].Default
			}
			if j != i && v == n {
				if old >= -1 {
					c.Pad[j] = old
				} else {
					c.Pad[j] = -1
				}
				c.changedPad[j] = true
			}
		}
	}
	c.Pad[i] = n
	c.changedPad[i] = true
}
func (c controllerConfig) dirty() bool {
	for _, v := range c.changedPad {
		if v {
			return true
		}
	}
	for _, v := range c.changedKey {
		if v {
			return true
		}
	}
	return false
}
func (c *controllerConfig) setKey(i int, v string) {
	if i >= 0 && i < len(c.Keys) && validKeyValue(v) {
		if c.Keys[i] == v {
			return
		}
		c.Keys[i] = v
		c.changedKey[i] = true
	}
}
func (c *controllerConfig) resetMode(keyboard bool) {
	if keyboard {
		for i := range c.Keys {
			c.Keys[i] = ""
			c.changedKey[i] = true
		}
	} else {
		for i := range c.Pad {
			c.Pad[i] = -2
			c.changedPad[i] = true
		}
	}
}
func (c *controllerConfig) resetBinding(i int, keyboard bool) {
	if keyboard {
		if i >= 0 && i < len(c.Keys) {
			c.Keys[i] = ""
			c.changedKey[i] = true
		}
		return
	}
	if i < 0 || i >= len(c.Pad) {
		return
	}
	if c.Preset == 0 {
		for j, v := range c.Pad {
			if v == -2 {
				c.Pad[j] = padBindings[j].Default
				c.changedPad[j] = true
			}
		}
	}
	c.Pad[i] = padBindings[i].Default
	c.changedPad[i] = true
}
func (c *controllerConfig) reset() { c.resetMode(false); c.resetMode(true) }

// Only edit known binding lines. Preserve other settings, comments, newline style and BOM.
func renderControllerConfig(raw []byte, c controllerConfig) ([]byte, error) {
	if _, e := parseControllerConfig(raw); e != nil {
		return nil, e
	}
	changes := map[string]string{}
	order := []string{}
	for i, b := range padBindings {
		if c.changedPad[i] {
			k := "pad_" + b.Key
			v := ""
			if c.Pad[i] >= -1 {
				v = strconv.Itoa(c.Pad[i])
			}
			changes[k] = v
			order = append(order, k)
		}
	}
	for i, v := range c.Keys {
		if c.changedKey[i] {
			k := "key_" + keyNameAt(i)
			changes[k] = v
			order = append(order, k)
		}
	}
	if len(order) == 0 {
		return raw, nil
	}
	padChanged, allDefault := false, true
	for i, v := range c.Pad {
		padChanged = padChanged || c.changedPad[i]
		allDefault = allDefault && v == -2
	}
	if padChanged && c.Preset >= 0 {
		v := "3"
		if allDefault {
			v = "0"
		}
		changes["layout_preset"] = v
		order = append(order, "layout_preset")
	}
	s := string(raw)
	bom := ""
	if strings.HasPrefix(s, "\ufeff") {
		bom = "\ufeff"
		s = strings.TrimPrefix(s, bom)
	}
	nl := "\n"
	if strings.Contains(s, "\r\n") {
		nl = "\r\n"
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.Split(s, "\n")
	out := []string{}
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	for _, line := range lines {
		k, _, ok := iniPair(line)
		if v, found := changes[k]; ok && found {
			if v != "" {
				out = append(out, k+"="+v)
			}
			delete(changes, k)
		} else {
			out = append(out, line)
		}
	}
	for _, k := range order {
		if v, ok := changes[k]; ok && v != "" {
			out = append(out, k+"="+v)
		}
	}
	return []byte(bom + strings.Join(out, nl) + nl), nil
}
func saveControllerConfig(path string, original []byte, c controllerConfig) (string, error) {
	if e := gameClosed(); e != nil {
		return "", e
	}
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("Invalid settings path")
	}
	if e := safeWithin(filepath.Dir(path), path); e != nil {
		return "", e
	}
	if !regular(path) {
		return "", fmt.Errorf("Settings file does not exist")
	}
	now, e := smallRead(path)
	if e != nil {
		return "", e
	}
	if !bytes.Equal(now, original) {
		return "", fmt.Errorf("Settings changed externally. Reload before saving.")
	}
	b, e := renderControllerConfig(now, c)
	if e != nil {
		return "", e
	}
	if bytes.Equal(b, now) {
		return "", nil
	}
	// A separate timestamped backup, never overwrite a previous backup.
	backup := path + ".nmm-controller-" + time.Now().UTC().Format("20060102T150405.000000000") + ".bak"
	f, e := os.OpenFile(backup, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return "", e
	}
	_, e = f.Write(now)
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		_ = os.Remove(backup)
		return "", e
	}
	check, e := smallRead(path)
	if e != nil || !bytes.Equal(check, now) {
		return backup, fmt.Errorf("Settings changed during save; no changes applied")
	}
	if e = atomicWrite(path, b); e != nil {
		return backup, e
	}
	return backup, nil
}

// Convert XInput's digital bits and trigger values to documented physical positions.
func physicalMask(buttons uint16, lt, rt uint8) uint32 {
	m := uint32(0)
	for _, p := range []struct {
		bit   uint16
		index uint
	}{{0x1000, 0}, {0x2000, 1}, {0x4000, 2}, {0x8000, 3}, {0x20, 4}, {0x10, 6}, {0x40, 7}, {0x80, 8}, {0x100, 9}, {0x200, 10}, {1, 11}, {2, 12}, {4, 13}, {8, 14}} {
		if buttons&p.bit != 0 {
			m |= 1 << p.index
		}
	}
	if lt > 40 {
		m |= 1 << 15
	}
	if rt > 40 {
		m |= 1 << 16
	}
	return m
}

// A managed game declares the profile settings path; the historical HID log label is not a filesystem path.
func controllerManagedPath(profile *Profile) string {
	if profile == nil || profile.Directory == "" {
		return ""
	}
	return filepath.Join(profile.Directory, "settings.ini")
}
func recognizedControllerFile(raw []byte, c controllerConfig) bool {
	for _, v := range c.Pad {
		if v >= -1 {
			return true
		}
	}
	for _, v := range c.Keys {
		if v != "" {
			return true
		}
	}
	if c.Preset >= 0 {
		return true
	}
	return false
}

// Retain a working slot; automatic mode searches other slots on disconnect.
func chooseControllerSlot(preferred int, automatic bool, probe func(int) bool) (int, bool) {
	if preferred < 0 || preferred > 3 {
		preferred = 0
	}
	if probe(preferred) {
		return preferred, true
	}
	if automatic {
		for i := 0; i < 4; i++ {
			if i != preferred && probe(i) {
				return i, true
			}
		}
	}
	return preferred, false
}
