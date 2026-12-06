package main

import (
	"bytes"
	"fmt"
	"math/bits"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

var mapper struct {
	cfg, saved            controllerConfig
	raw                   []byte
	path, problem, notice string
	selected              int
	keyboard              bool
	waiting               bool
	armed                 bool
	mask, keyMask         uint32
	slot                  int
	autoSlot              bool
	connected             bool
	lx, ly, rx, ry        int16
	lt, rt                uint8
	deadzone              int
}
var xget *syscall.LazyProc
var xtried bool

func controllerCandidatePaths() []string {
	seen := map[string]bool{}
	out := []string{}
	add := func(path string) {
		if path == "" {
			return
		}
		k := strings.ToLower(filepath.Clean(path))
		if !seen[k] {
			seen[k] = true
			out = append(out, path)
		}
	}
	if activeNightly != nil {
		add(controllerManagedPath(activeNightly.Profile))
	} else if target.Exe != "" {
		name := "longshot_options.ini"
		if strings.Contains(strings.ToLower(filepath.Base(target.Exe)), "hookshot") {
			name = "hookshot_options.ini"
		}
		for _, dir := range []string{filepath.Dir(target.Exe), target.Root} {
			add(filepath.Join(dir, name))
		}
	}
	return out
}

func controllerLoad() {
	mapper.path = ""
	mapper.raw = nil
	mapper.problem = ""
	mapper.notice = ""
	mapper.waiting = false
	mapper.armed = false
	mapper.selected = 0
	mapper.keyboard = false
	mapper.deadzone = 24
	mapper.slot = 0
	mapper.autoSlot = true
	mapper.cfg, _ = parseControllerConfig(nil)
	mapper.saved = mapper.cfg
	mapper.mask = 0
	mapper.keyMask = 0
	mapper.connected = false
	if target.Platform == "Emulator" || target.Platform == "NX2navi" || target.Platform == "Triforce" || target.Platform == "HeyListen" || target.Platform == "ReLink" {
		mapper.problem = "This installation uses its own controller settings; configure controls in the game or emulator."
		return
	}
	var raw []byte
	var c controllerConfig
	var loadErr string
	for _, candidate := range controllerCandidatePaths() {
		if !regular(candidate) {
			continue
		}
		if e := safeWithin(filepath.Dir(candidate), candidate); e != nil {
			loadErr = e.Error()
			continue
		}
		b, e := smallRead(candidate)
		if e != nil {
			loadErr = e.Error()
			continue
		}
		parsed, e := parseControllerConfig(b)
		if e != nil {
			loadErr = e.Error()
			continue
		}
		if !recognizedControllerFile(b, parsed) {
			loadErr = "No recognized controls. Set one binding in Longshot's Controls page, close the game, then reopen Controller."
			continue
		}
		mapper.path = candidate
		raw = b
		c = parsed
		break
	}
	if mapper.path == "" {
		if loadErr == "" {
			loadErr = "No existing controller settings file. Save controls in the game first."
		}
		mapper.problem = loadErr
		return
	}
	mapper.cfg = c
	mapper.saved = c
	mapper.raw = raw
	mapper.notice = "Editing " + filepath.Base(mapper.path) + " • changes save automatically."
}
func controllerStart() { controllerLoad(); call(user, "SetTimer", win, 507, 33, 0) }
func controllerStop() {
	mapper.waiting = false
	if win != 0 {
		call(user, "KillTimer", win, 507)
	}
}
func controllerAllowed() bool { return mapper.problem == "" && mapper.raw != nil }
func controllerSelect(i int) {
	mapper.selected = i
	mapper.waiting = false
	redraw()
}
func controllerCapture(i int) {
	mapper.selected = i
	mapper.waiting = false
	if !controllerAllowed() {
		redraw()
		return
	}
	if !mapper.keyboard && !mapper.connected {
		mapper.waiting = false
		mapper.notice = "Connect a controller."
		redraw()
		return
	}
	mapper.waiting = true
	mapper.keyMask = 0
	mapper.armed = false
	call(user, "SetFocus", win)
	redraw()
}
func controllerAssign(n int) {
	if controllerAllowed() && mapper.selected < 16 {
		i := mapper.selected
		next := mapper.saved
		next.setPad(i, n)
		notice := controlLabels[i] + " → " + next.bindingLabel(i, false)
		controllerCommit(next, notice)
	}
	mapper.waiting = false
	redraw()
}
func controllerCommit(next controllerConfig, notice string) {
	mapper.waiting = false
	if !controllerAllowed() {
		return
	}
	next.compareSaved(mapper.saved)
	if !next.dirty() {
		mapper.notice = "Mapping unchanged."
		redraw()
		return
	}
	cfg, raw, _, err := commitControllerEdit(mapper.path, mapper.raw, mapper.saved, next)
	if err != nil {
		// Never present an unsaved mapping as active. If the file changed or
		// readback failed, require reload rather than overwriting external edits.
		mapper.cfg = mapper.saved
		current, readErr := smallRead(mapper.path)
		if readErr != nil || !bytes.Equal(current, mapper.raw) {
			mapper.problem = "Settings changed or could not be verified. Reopen Controller before remapping."
		}
		mapper.notice = "Mapping not verified: " + err.Error()
		showOperationError("Controller mapping not saved", err.Error())
		redraw()
		return
	}
	mapper.raw = raw
	mapper.cfg = cfg
	mapper.saved = cfg
	mapper.notice = "Saved automatically • " + notice + " • Restart game to apply."
	redraw()
}

type xiState struct {
	Packet         uint32
	Buttons        uint16
	LT, RT         uint8
	LX, LY, RX, RY int16
}

var controllerPolling bool

func pollController() {
	if controllerPolling {
		return
	}
	controllerPolling = true
	defer func() { controllerPolling = false }()
	if page != "Controller" || len(menuOptions) > 0 || busy {
		return
	}
	if !xtried {
		xtried = true
		for _, n := range []string{"xinput1_4.dll", "xinput9_1_0.dll"} {
			p := syscall.NewLazyDLL(filepath.Join(os.Getenv("SystemRoot"), "System32", n)).NewProc("XInputGetState")
			if p.Find() == nil {
				xget = p
				break
			}
		}
	}
	var s xiState
	previousSlot := mapper.slot
	connected := false
	if xget != nil {
		mapper.slot, connected = chooseControllerSlot(mapper.slot, mapper.autoSlot, func(slot int) bool {
			var candidate xiState
			r, _, _ := xget.Call(uintptr(slot), uintptr(unsafe.Pointer(&candidate)))
			if r != 0 {
				return false
			}
			s = candidate
			return true
		})
	}
	if previousSlot != mapper.slot || mapper.connected != connected {
		if !mapper.keyboard {
			mapper.waiting = false
			mapper.armed = false
		}
		managerDiagnostic(fmt.Sprintf("XInput: slot %d connected=%t auto=%t", mapper.slot+1, connected, mapper.autoSlot))
	}

	mask := physicalMask(s.Buttons, s.LT, s.RT)
	changed := previousSlot != mapper.slot || mapper.connected != connected || mapper.mask != mask || mapper.lx != s.LX || mapper.ly != s.LY || mapper.rx != s.RX || mapper.ry != s.RY || mapper.lt != s.LT || mapper.rt != s.RT
	if mapper.waiting && !mapper.keyboard && (!connected || call(user, "GetForegroundWindow") != win) {
		mapper.armed = false
	}
	if mapper.waiting && !mapper.keyboard && connected && call(user, "GetForegroundWindow") == win {
		if !mapper.armed {
			if mask == 0 {
				mapper.armed = true
				changed = true
			}
		} else if fresh := mask &^ mapper.mask; fresh != 0 {
			if bits.OnesCount32(fresh) == 1 {
				controllerAssign(bits.TrailingZeros32(fresh))
			} else {
				mapper.armed = false
				mapper.notice = "Press just one input at a time."
			}
			changed = true
		}
	}
	mapper.connected = connected
	mapper.mask = mask
	mapper.lx = s.LX
	mapper.ly = s.LY
	mapper.rx = s.RX
	mapper.ry = s.RY
	mapper.lt = s.LT
	mapper.rt = s.RT
	var km uint32
	if mapper.keyboard && !mapper.waiting && call(user, "GetForegroundWindow") == win {
		km = mapper.cfg.keyboardPreview(func(v int) bool { return call(user, "GetAsyncKeyState", uintptr(v))&0x8000 != 0 })
	}
	if km != mapper.keyMask {
		changed = true
		mapper.keyMask = km
	}
	if changed {
		redraw()
	}
}

var suppressControllerMouseUp bool

// UI controls must remain clickable while keyboard capture is active.
// Mouse Left can be assigned by clicking the empty space between controls.
func controllerClickOnControl(x, y int32) bool {
	if page != "Controller" || !mapper.keyboard || !mapper.waiting {
		return false
	}
	for _, item := range hits {
		r := item.r
		if x >= r.L && x < r.R && y >= r.T && y < r.B {
			return true
		}
	}
	return false
}
func controllerMouse(v uintptr) bool {
	if page != "Controller" || !mapper.keyboard || !mapper.waiting || !controllerAllowed() || len(menuOptions) > 0 {
		return false
	}
	if v == 1 {
		suppressControllerMouseUp = true
	}
	return controllerKey(v)
}
func controllerKey(v uintptr) bool {
	if page != "Controller" || !mapper.waiting || len(menuOptions) > 0 {
		return false
	}
	if v == 27 {
		mapper.waiting = false
		redraw()
		return true
	}
	if !mapper.keyboard {
		return false
	}
	if v > 0 && v <= 255 && controllerAllowed() {
		if v == 46 {
			v = 0
		}
		next := mapper.saved
		next.setKey(mapper.selected, strconv.Itoa(int(v)))
		controllerCommit(next, controlLabels[mapper.selected]+" → "+next.bindingLabel(mapper.selected, true))
	}
	return true
}
func circle(dc uintptr, x, y, r int, fill, border uintptr) {
	b := call(gdi, "CreateSolidBrush", fill)
	p := call(gdi, "CreatePen", 0, 2, border)
	ob := call(gdi, "SelectObject", dc, b)
	op := call(gdi, "SelectObject", dc, p)
	call(gdi, "Ellipse", dc, uintptr(x-r), uintptr(y-r), uintptr(x+r), uintptr(y+r))
	call(gdi, "SelectObject", dc, op)
	call(gdi, "SelectObject", dc, ob)
	call(gdi, "DeleteObject", p)
	call(gdi, "DeleteObject", b)
}
func centeredPlain(dc uintptr, x, y, w, h, size int, s string, fg uintptr) {
	r := rc(x, y, w, h)
	old := call(gdi, "SelectObject", dc, font(size, false))
	call(gdi, "SetBkMode", dc, 1)
	call(gdi, "SetTextColor", dc, fg)
	call(user, "DrawTextW", dc, uintptr(unsafe.Pointer(u(s))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x1|0x4|0x20|0x8000|0x800)
	call(gdi, "SelectObject", dc, old)
}

// Rows are individually clickable and use the same mapped-action mask as the artwork.
func drawBindingRow(dc uintptr, x, y, w, h, i int, mapped uint32) {
	fill, border, fg := rgb(32, 54, 35), edge, white
	if i == mapper.selected {
		fill, border = rgb(47, 65, 40), gold
	}
	if mapped&(1<<uint(i)) != 0 {
		fill, border, fg = rgb(29, 65, 44), green, green
	}
	fill, border = hoverPalette(dc, x, y, w, h, !busy, fill, border)
	box(dc, x, y, w, h, fill, border)
	name := controlLabels[i]
	val := mapper.cfg.bindingLabel(i, mapper.keyboard)
	if i == mapper.selected && mapper.waiting {
		val = "Listening…"
	}
	// Compact labels for the D-pad; the group heading already identifies it.
	if i >= 12 && i <= 15 {
		name = strings.TrimPrefix(name, "D-pad ")
	}
	lw := w * 32 / 100
	// Preserve space for the actual input at narrow window sizes. The remap bar
	// still displays the complete default annotation.
	if h < 36 && w < 245 {
		val = strings.TrimSuffix(val, " (default)")
	}
	if i >= 16 {
		lw = w * 49 / 100
	}
	if h >= 36 && w < 245 {
		textAt(dc, x+7, y+1, w-14, 16, 13, name, gold, true)
		textAt(dc, x+7, y+16, w-14, h-17, 12, val, fg, false)
	} else {
		textAt(dc, x+7, y, lw-8, h, 13, name, gold, true)
		textAt(dc, x+lw, y, w-lw-5, h, 12, val, fg, false)
	}
	hitAt(x, y, w, h, func() { controllerCapture(i) })
}
func drawBindingGroup(dc uintptr, x, y, w int, l controllerLayout, title string, ids []int, mapped uint32) int {
	h := controllerGroupHeight(l, len(ids))
	box(dc, x, y, w, h, panel, edge)
	textAt(dc, x+9, y+1, w-18, l.HeaderH, 15, title, gold, true)
	for j, i := range ids {
		drawBindingRow(dc, x+5, y+l.HeaderH+j*l.RowH, w-10, l.RowH-3, i, mapped)
	}
	return y + h + l.Gap
}
func drawController(dc uintptr, x, y, cw, bottom int) {
	textAt(dc, x, y, cw-10, 22, 15, activeLabel(), gold, true)
	backend := "XInput"
	conn := "No controller detected"
	color := muted
	if mapper.connected {
		conn = fmt.Sprintf("Controller %d connected  •  %s", mapper.slot+1, backend)
		color = green
	}
	if mapper.keyboard {
		conn = "Keyboard preview • focus this window"
		color = green
	}
	textAt(dc, x, y+24, cw-146, 26, 14, conn, color, true)
	slotLabel := fmt.Sprintf("Controller %d  ›", mapper.slot+1)
	if mapper.autoSlot {
		slotLabel = "Auto  ›"
	}
	button(dc, x+cw-134, y+24, 134, 28, slotLabel, false, true, func() {
		if mapper.autoSlot {
			mapper.autoSlot = false
			mapper.slot = 0
		} else if mapper.slot < 3 {
			mapper.slot++
		} else {
			mapper.autoSlot = true
		}
		mapper.armed = false
		mapper.waiting = false
		mapper.connected = false
		mapper.mask = 0
		redraw()
	})
	l := controllerGeometry(cw, y, bottom, mapper.keyboard)
	center := x + l.CenterX
	tabW := l.CenterW/2 - 3
	if tabW > 180 {
		tabW = 180
	}
	tabX := center + (l.CenterW-2*tabW-6)/2
	button(dc, tabX, y+54, tabW, 28, "Gamepad", !mapper.keyboard, true, func() {
		mapper.keyboard = false
		mapper.keyMask = 0
		if mapper.selected >= 16 {
			mapper.selected = 0
		}
		mapper.waiting = false
		redraw()
	})
	button(dc, tabX+tabW+6, y+54, tabW, 28, "Keyboard", mapper.keyboard, true, func() {
		mapper.keyboard = true
		mapper.keyMask = 0
		mapper.waiting = false
		call(user, "SetFocus", win)
		redraw()
	})
	mapped := controllerPreviewMask()
	// Compact symmetrical binding panels, with no decorative connector lines.
	ly, ry := l.GroupY, l.GroupY
	for j, ids := range controllerLeftGroups {
		ly = drawBindingGroup(dc, x, ly, l.SideW, l, []string{"Left triggers", "Left stick", "D-pad"}[j], ids, mapped)
	}
	for j, ids := range controllerRightGroups {
		ry = drawBindingGroup(dc, x+cw-l.SideW, ry, l.SideW, l, []string{"Right triggers", "Face buttons", "Right stick"}[j], ids, mapped)
	}
	box(dc, center, l.GroupY, l.CenterW, l.SystemH, panel, edge)
	centeredPlain(dc, center, l.GroupY, l.CenterW, l.HeaderH, 14, "Menu buttons", gold)
	half := (l.CenterW - 15) / 2
	for j, i := range controllerSystemGroup {
		drawBindingRow(dc, center+5+j*(half+5), l.GroupY+l.HeaderH, half, l.RowH-3, i, mapped)
	}
	drawControllerArtwork(dc, x+l.ArtX, l.ArtY, l.ArtW, l.ArtH)
	if mapper.keyboard {
		yy := l.DirectionY
		box(dc, center, yy, l.CenterW, l.DirectionH, panel, edge)
		textAt(dc, center+8, yy, l.CenterW-16, 24, 13, "Movement  /  Camera", gold, true)
		for j, i := range controllerDirectionGroup {
			drawBindingRow(dc, center+5+(j/4)*(half+5), yy+24+(j%4)*27, half, 24, i, mapped)
		}
	}
	// Live source and mapped action remain distinct. The dead-zone adjustment is preview-only.
	pressed, actions := []string{}, []string{}
	for i, n := range padShortNames {
		if mapper.mask&(1<<uint(i)) != 0 {
			pressed = append(pressed, n)
		}
	}
	for i := range padBindings {
		if mapped&(1<<uint(i)) != 0 {
			actions = append(actions, controlLabels[i])
		}
	}
	if mapper.keyboard {
		pressed, actions = nil, nil
		for i := range controlLabels {
			if mapped&(1<<uint(i)) != 0 {
				pressed = append(pressed, mapper.cfg.bindingLabel(i, true))
				actions = append(actions, controlLabels[i])
			}
		}
	}
	rawLabel := "Press a button to test"
	if mapper.keyboard {
		rawLabel = "Press a mapped key or mouse button to test"
	}
	if len(pressed) > 0 {
		if len(actions) == 0 {
			actions = append(actions, "No resolved action")
		}
		rawLabel = strings.Join(pressed, ", ") + " → " + strings.Join(actions, ", ")
	}
	textAt(dc, x, l.InputY, cw-260, 27, 13, "INPUT  •  "+rawLabel, green, true)
	textAt(dc, x+cw-255, l.InputY, 164, 27, 12, fmt.Sprintf("Preview dead zone: %d%%", mapper.deadzone), muted, false)
	button(dc, x+cw-86, l.InputY+2, 40, 24, "−", false, mapper.deadzone > 0, func() { mapper.deadzone -= 4; redraw() })
	button(dc, x+cw-42, l.InputY+2, 40, 24, "+", false, mapper.deadzone < 48, func() { mapper.deadzone += 4; redraw() })
	// A compact action bar; selecting a binding begins capture immediately.
	ey := l.EditorY
	box(dc, x, ey, cw, 49, panel, edge)
	labelW := cw - 366
	label := controlLabels[mapper.selected] + "  •  " + mapper.cfg.bindingLabel(mapper.selected, mapper.keyboard)
	if mapper.waiting {
		label = controlLabels[mapper.selected] + "  •  Listening… (Esc to cancel)"
		if mapper.keyboard {
			label = controlLabels[mapper.selected] + "  •  Press key / click empty space"
		}
	}
	if mapper.problem != "" {
		label = mapper.problem
	}
	if !mapper.keyboard && !mapper.connected && mapper.problem == "" {
		label = controlLabels[mapper.selected] + "  •  Connect a controller to remap"
	}
	fg := gold
	if mapper.problem != "" {
		fg = red
	}
	textAt(dc, x+10, ey+3, labelW-10, 43, 14, label, fg, true)
	button(dc, x+cw-350, ey+7, 96, 35, "Unbind", false, controllerAllowed(), func() {
		if mapper.keyboard {
			next := mapper.saved
			next.setKey(mapper.selected, "0")
			controllerCommit(next, "Unbound")
		} else {
			controllerAssign(-1)
		}
	})
	button(dc, x+cw-248, ey+7, 114, 35, "Reset binding", false, controllerAllowed(), func() {
		next := mapper.saved
		next.resetBinding(mapper.selected, mapper.keyboard)
		controllerCommit(next, "Binding reset")
	})
	button(dc, x+cw-128, ey+7, 120, 35, "Reset defaults", false, controllerAllowed(), func() {
		next := mapper.saved
		next.resetMode(mapper.keyboard)
		controllerCommit(next, "Defaults restored")
	})

}

func controllerPreviewMask() uint32 {
	if mapper.keyboard {
		if mapper.waiting || call(user, "GetForegroundWindow") != win || len(menuOptions) > 0 {
			return 0
		}
		return mapper.keyMask
	}
	return mapper.cfg.previewMask(mapper.mask)
}
