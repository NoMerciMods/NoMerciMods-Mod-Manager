package main

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

var portableBindings = map[string]portableLocation{}
var portableViewKey string
var portableView *portableLocation
var portableViewState portableState
var portableViewError string
var portablePreviews = map[string][]saveSlot{}
var portableBrowse string

func resetPortableView() {
	portableViewKey = ""
	portableView = nil
	portableViewError = ""
	portablePreviews = map[string][]saveSlot{}
	portableBrowse = ""
}
func boundPortable() (portableLocation, bool) {
	l, ok := portableBindings[targetIdentity(target)]
	return l, ok
}
func verifiedBinding(l portableLocation) (portableLocation, error) {
	q, e := portableLocationFor(l.Live)
	if e != nil {
		return q, e
	}
	if !strings.EqualFold(q.Base, l.Base) {
		return q, fmt.Errorf("Save data location changed")
	}
	return q, nil
}
func refreshPortableView() {
	if activeNightly != nil || target.Root == "" || !supportedLegacy(target.Platform) {
		return
	}
	k := targetIdentity(target)
	if portableViewKey == k {
		return
	}
	portableViewKey = k
	portableView = nil
	portableViewError = ""
	portablePreviews = map[string][]saveSlot{}
	l, ok := boundPortable()
	if !ok {
		l, ok = automaticPortableLocation(target, portableBindings)
		if !ok {
			return
		}
		// Binding only updates manager configuration. No save files are moved.
		portableBindings[k] = l
		saveConfig()
	}
	q, err := verifiedBinding(l)
	if err != nil {
		portableViewError = err.Error()
		return
	}
	portableView = &q
	portableViewState, err = q.read()
	if err != nil {
		portableViewError = err.Error()
	} else if portableViewState.Pending != "" {
		portableViewError = "Interrupted save switch. Recover before launching."
	}
}
func portableActionError(err error) {
	resetPortableView()
	if err != nil {
		showOperationError("Saved Games", err.Error())
	}
	redraw()
}
func bindPortable(l portableLocation) {
	if _, err := verifiedBinding(l); err != nil {
		portableActionError(err)
		return
	}
	if _, err := l.read(); err != nil {
		portableActionError(err)
		return
	}
	portableBindings[targetIdentity(target)] = l
	saveConfig()
	resetPortableView()
	resetSaveBrowser()
	refreshPortableView()
	redraw()
}
func selectPortableAccount() {
	if activeNightly != nil || target.Root == "" || !supportedLegacy(target.Platform) {
		return
	}
	var opts []menuOption
	current, hasCurrent := boundPortable()
	foundCurrent := false
	for _, v := range portableCandidates(target) {
		q := v
		label := "Detected save location"
		if hasCurrent && key(current.Live) == key(q.Live) {
			label = "Current save location"
			foundCurrent = true
		}
		opts = append(opts, menuOption{label, q.Live, true, func() { bindPortable(q) }})
	}
	if hasCurrent && !foundCurrent {
		// Remember manually chosen folders even when they are outside discovery roots.
		q := current
		opts = append(opts, menuOption{"Current save location (saved)", q.Live, true, func() { bindPortable(q) }})
	}
	opts = append(opts, menuOption{"Choose save folder manually…", "Open the game's exact save data location first", true, func() {
		p := pickFolder()
		if p == "" {
			return
		}
		l, err := portableLocationFor(p)
		if err != nil {
			portableActionError(err)
			return
		}
		bindPortable(l)
	}})
	showMenu("Save location", opts)
}
func portableIDs(s portableState) []string {
	out := []string{}
	for id := range s.Names {
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i] == out[j] {
			return false
		}
		if out[i] == "default" {
			return true
		}
		if out[j] == "default" {
			return false
		}
		return strings.ToLower(s.Names[out[i]]) < strings.ToLower(s.Names[out[j]])
	})
	return out
}
func portableName() string {
	refreshPortableView()
	if portableView != nil && portableViewError == "" {
		return portableViewState.Names[portableViewState.Active]
	}
	return ""
}
func portableChooseGame() {
	refreshPortableView()
	if portableView == nil || portableViewError != "" {
		return
	}
	l := *portableView
	s := portableViewState
	var opts []menuOption
	for _, v := range portableIDs(s) {
		id := v
		detail := ""
		if id == s.Active {
			detail = "Active adventure"
		}
		opts = append(opts, menuOption{s.Names[id], detail, true, func() { portableActionError(l.switchTo(id)) }})
	}
	showMenu("Select saved game", opts)
}
func portableLaunchReady() bool {
	refreshPortableView()
	l, ok := boundPortable()
	if !ok {
		return true
	}
	q, e := verifiedBinding(l)
	if e == nil {
		_, e = q.recover()
	}
	if e != nil {
		portableActionError(e)
		return false
	}
	return true
}
func portableNew(l portableLocation, source string) {
	name := "New adventure"
	if source != "" {
		name = "Imported adventure"
	}
	beginSaveEdit(name, func(n string) error {
		var id string
		var err error
		if strings.EqualFold(filepath.Ext(source), ".zip") {
			id, err = l.importZip(n, source)
		} else {
			id, err = l.create(n, source)
		}
		if err == nil {
			err = l.switchTo(id)
		}
		resetPortableView()
		return err
	})
}
func portableExport(l portableLocation, id string, slot *saveSlot) {
	dest := pickFolder()
	if dest == "" {
		return
	}
	p := filepath.Join(dest, "Ocarina-of-Time-"+id+"-"+time.Now().Format("20060102-150405.000")+".zip")
	work("Exporting saved game…", func() (string, error) { return "Saved games exported to " + p, l.exportSlot(id, slot, p) })
}
func portableDelete(l portableLocation, id, name string) {
	showMenu("Delete game?", []menuOption{{"Delete", name, true, func() { portableActionError(l.delete(id)) }}, {"Cancel", "", true, func() {}}})
}
func drawPortableSavedGames(dc uintptr, x, y, cw, bottom int) {
	refreshPortableView()
	heading(dc, x, y, cw-330, 36, 25, "Saved Games")
	if target.Root == "" {
		textAt(dc, x, y+48, cw, 30, 15, "Select a game installation to manage saved games.", muted, false)
		button(dc, x, y+88, 180, 36, "Select installation", true, true, selectInstallation)
		return
	}
	if portableView == nil || portableViewError != "" {
		box(dc, x, y+48, cw, 150, panel, edge)
		textAt(dc, x+16, y+58, cw-32, 30, 17, targetLabel(target), gold, true)
		msg := "No save location selected. Choose a location in Settings, or save in game first."
		if portableViewError != "" {
			msg = portableViewError
		}
		textAt(dc, x+16, y+93, cw-32, 28, 14, msg, white, false)
		button(dc, x+16, y+136, 180, 34, "Open Settings", true, true, func() { changePage("Settings") })
		if portableView != nil && portableViewState.Pending != "" {
			l := *portableView
			button(dc, x+208, y+136, 180, 34, "Recover switch", false, true, func() { _, e := l.recover(); portableActionError(e) })
		}
		button(dc, x, y+216, 180, 36, "Select installation", false, true, selectInstallation)
		return
	}
	l := *portableView
	s := portableViewState
	button(dc, x+cw-330, y, 156, 32, "Import Save", false, true, func() {
		showMenu("Import saved game", []menuOption{{"Import folder", "Choose a folder with the original save files", true, func() {
			p := pickFolder()
			if p != "" {
				portableNew(l, p)
			}
		}}, {"Import ZIP", "Choose a save export archive", true, func() {
			p := chooseFile("Select save ZIP", []string{"ZIP archives (*.zip)", "*.zip"})
			if p != "" {
				portableNew(l, p)
			}
		}}})
	})
	button(dc, x+cw-164, y, 164, 32, "New Game", true, true, func() { portableNew(l, "") })
	textAt(dc, x, y+38, cw, 25, 13, "Active: "+s.Names[s.Active], gold, true)
	end := bottom - 8
	if saveEditing {
		end = bottom - 74
	}
	start := y + 74
	ids := portableIDs(s)
	if portableBrowse != "" {
		id := portableBrowse
		button(dc, x, y+69, 100, 30, "Back", true, true, func() { portableBrowse = ""; saveScroll.jump(0); redraw() })
		textAt(dc, x+112, y+70, cw-112, 28, 16, s.Names[id], gold, true)
		start = y + 108
		ids = []string{id}
	}
	rowH := saveCardHeight(cw-20) + 8
	type card struct {
		id   string
		slot saveSlot
		has  bool
	}
	var cards []card
	for _, id := range ids {
		rows, ok := portablePreviews[id]
		if !ok {
			if p, err := l.profilePath(s, id); err == nil {
				rows = portableSlots(p)
				for i := range rows {
					if n := s.SlotNames[id+"/"+rows[i].Slot]; n != "" {
						rows[i].Name = n
					}
				}
			}
			portablePreviews[id] = rows
		}
		if portableBrowse != "" {
			for _, slot := range rows {
				cards = append(cards, card{id, slot, true})
			}
		} else {
			var slot saveSlot
			if len(rows) > 0 {
				slot = rows[0]
			}
			cards = append(cards, card{id, slot, len(rows) > 0})
		}
	}
	if len(cards) == 0 {
		textAt(dc, x, start, cw, 40, 15, "No saves yet", muted, false)
	}
	content := len(cards) * rowH
	saveScroll.resize(content, end-start)
	saved := call(gdi, "SaveDC", dc)
	call(gdi, "IntersectClipRect", dc, uintptr(x), uintptr(start), uintptr(x+cw-16), uintptr(end))
	for j, c := range cards {
		yy := start + j*rowH - saveScroll.Pos
		if yy+rowH <= start || yy >= end {
			continue
		}
		first := len(hits)
		ww := cw - 20
		id := c.id
		name := s.Names[id]
		if portableBrowse != "" {
			name = c.slot.Name
		} else {
			hitAt(x, yy, ww, rowH-8, func() { portableBrowse = id; saveScroll.jump(0); redraw() })
		}
		drawSaveCard(dc, x, yy, ww, rowH-8, name, c.slot, c.has, portableBrowse == "", saveHoverRow(x, yy, ww, rowH-8, start, end))
		if portableBrowse == "" {
			button(dc, x+ww-106, yy+12, 96, 30, "Rename", false, true, func() {
				beginSaveEdit(s.Names[id], func(n string) error { e := l.rename(id, n); resetPortableView(); return e })
			})
			button(dc, x+ww-106, yy+48, 96, 30, "Export all", false, c.has, func() { portableExport(l, id, nil) })
			saveDeleteButton(dc, x+ww-106, yy+84, 96, 32, id != s.Active, func() { portableDelete(l, id, s.Names[id]) })
			label := "Select"
			if id == s.Active {
				label = "Active"
			}
			button(dc, x+ww-106, yy+122, 96, 30, label, id != s.Active, id != s.Active, func() { portableActionError(l.switchTo(id)) })
		} else {
			slot := c.slot
			button(dc, x+ww-106, yy+18, 96, 34, "Rename", false, true, func() {
				beginSaveEdit(slot.Name, func(n string) error {
					e := l.renameSlot(id, slot, n)
					resetPortableView()
					portableBrowse = id
					return e
				})
			})
			button(dc, x+ww-106, yy+70, 96, 34, "Export ZIP", false, true, func() { portableExport(l, id, &slot) })
			saveDeleteButton(dc, x+ww-106, yy+122, 96, 34, id != s.Active, func() {
				showMenu("Permanently delete this save?", []menuOption{{"Delete " + slot.Name, "This cannot be undone.", true, func() { portableActionError(l.deleteSlot(id, slot)) }}, {"Cancel", "", true, func() {}}})
			})
		}
		clipRowHits(first, start, end)
	}
	call(gdi, "RestoreDC", dc, saved)
	drawScrollbar(dc, x+cw-12, start, end-start, content, &saveScroll)
	if saveEditing && !busy && len(menuOptions) == 0 {
		box(dc, x, bottom-64, cw, 54, panel, gold)
		textAt(dc, x+9, bottom-57, 74, 39, 14, "Name", gold, true)
		setLibraryEdit(x+78, bottom-55, cw-288, 32, saveEditName, "")
		button(dc, x+cw-199, bottom-55, 90, 32, "Save", true, true, finishSaveEdit)
		button(dc, x+cw-101, bottom-55, 90, 32, "Cancel", false, true, func() { saveEditing = false; saveEditAction = nil; hideLibraryEdit(); redraw() })
	} else {
		hideLibraryEdit()
	}
}

var portableAfterPlay bool

func portableGameStarted() {
	if activeNightly == nil && target.Root != "" && supportedLegacy(target.Platform) {
		portableAfterPlay = true
	}
}
func portableRefreshAfterPlay() {
	if portableAfterPlay && gameClosed() == nil {
		portableAfterPlay = false
		resetPortableView()
		redraw()
	}
}
