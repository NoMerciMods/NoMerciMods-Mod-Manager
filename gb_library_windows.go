package main

import (
	"time"
	"unsafe"
)

type libraryMetadata struct {
	key    string
	mod    gbMod
	at     time.Time
	failed bool
}

var libraryStartup libraryStartupBatch

var libraryMetadataCache = map[string]libraryMetadata{}
var libraryMetadataPending = map[string]bool{}
var libraryMetadataDone = make(chan libraryMetadata, 16)
var libraryRecords = map[string]libraryCacheRecord{}
var libraryNextRequest time.Time

func loadLibraryMetadata() {
	now := time.Now()
	libraryRecords = readLibraryCache(libraryCachePath(configPath()), now)
	libraryNextRequest = now.Add(libraryStartupDelay)
	for k, r := range libraryRecords {
		if r.verified(now) {
			libraryMetadataCache[k] = libraryMetadata{key: k, mod: gbMod{ID: r.ID, Name: r.Name, Version: r.Version}, at: r.Checked}
		}
	}
}

var libraryHoverRects []libraryCardHit
var libraryHover string
var gbReturnPage string

type libraryCardHit struct {
	rel string
	r   rect
}

func libraryRemote(v Mod) (gbMod, bool) {
	r := currentGBReceipts[v.Rel]
	a, ok := libraryMetadataCache[installedLookupKey(v, r)]
	if ok && a.mod.ID > 0 && time.Since(a.at) >= 0 && time.Since(a.at) < libraryCacheTTL {
		return a.mod, true
	}
	if r.ID > 0 {
		return gbMod{ID: r.ID, Name: v.Name}, true
	}
	return gbMod{}, false
}
func libraryUpdate(v Mod) (gbMod, bool) {
	m, ok := libraryRemote(v)
	return m, ok && installedUpdateAvailable(v, currentGBReceipts[v.Rel], m)
}
func scheduleLibraryMetadata() {
	if win == 0 || busy || gbBusy || time.Now().Before(libraryNextRequest) || len(libraryMetadataPending) > 0 {
		return
	}
	item, ok := libraryStartup.next()
	if !ok {
		return
	}
	candidate, receipt, key := item.mod, item.receipt, item.key
	libraryMetadataPending[key] = true
	go func(v Mod, r gbReceipt, k string) {
		var m gbMod
		var failed bool
		if r.ID > 0 {
			if d, e := gbDetail(r.ID); e == nil {
				m = d
				m.ID = r.ID
			} else {
				failed = true
			}
		} else {
			if rows, e := gbFetch("Newest", 1, installedSearchName(v)); e == nil {
				if a, ok := legacyGBLink(v, rows); ok {
					m = a
				}
			} else {
				failed = true
			}
		}
		libraryMetadataDone <- libraryMetadata{key: k, mod: m, at: time.Now(), failed: failed}
		call(user, "PostMessageW", win, 0x8007, 0, 0)
	}(candidate, receipt, key)
}

func receiveLibraryMetadata() {
	for {
		select {
		case a := <-libraryMetadataDone:
			record := libraryRecords[a.key].result(a.key, a.mod, a.at, a.failed)
			if record.verified(a.at) {
				libraryMetadataCache[a.key] = libraryMetadata{key: a.key, mod: gbMod{ID: record.ID, Name: record.Name, Version: record.Version}, at: record.Checked}
			} else {
				delete(libraryMetadataCache, a.key)
			}
			libraryRecords[a.key] = record
			libraryNextRequest = a.at.Add(libraryRequestSpacing)
			if a.failed {
				libraryStartup.stop()
			}
			_ = writeLibraryCache(libraryCachePath(configPath()), libraryRecords, a.at)
			delete(libraryMetadataPending, a.key)
		default:
			scheduleLibraryMetadata()
			redraw()
			return
		}
	}
}
func libraryCard(dc uintptr, v Mod, x, y, w, h, top, bottom int) bool {
	t, b, visible := visibleSpan(y, h, top, bottom)
	if !visible {
		return false
	}
	r := rc(x, t, w, b-t)
	libraryHoverRects = append(libraryHoverRects, libraryCardHit{v.Rel, r})
	var p point
	call(user, "GetCursorPos", uintptr(unsafe.Pointer(&p)))
	call(user, "ScreenToClient", win, uintptr(unsafe.Pointer(&p)))
	hover := !busy && len(menuOptions) == 0 && p.X >= r.L && p.X < r.R && p.Y >= r.T && p.Y < r.B
	if hover {
		libraryHover = v.Rel
	}
	return hover
}
func clipRowHits(from, top, bottom int) {
	for k := from; k < len(hits); k++ {
		r := &hits[k].r
		t, b, _ := visibleSpan(int(r.T), int(r.B-r.T), top, bottom)
		r.T, r.B = int32(t), int32(b)
	}
}
func openInstalledGB(v Mod, update bool) {
	if busy || gbBusy {
		return
	}
	m, ok := libraryRemote(v)
	if !ok {
		q := installedSearchName(v)
		showMenu("Find mod on GameBanana", []menuOption{{"Search GameBanana", q, true, func() {
			changePage("GameBanana")
			gbDetailRow = nil
			gbSearch = q
			gbPage = 1
			if gbEdit != 0 {
				call(user, "SetWindowTextW", gbEdit, uintptr(unsafe.Pointer(u(q))))
			}
			if gbBusy {
				gbSearchPending = true
			} else {
				loadGB()
			}
		}}})
		return
	}
	from := page
	closeMenu()
	scrollEnd()
	page = "GameBanana"
	gbReturnPage = from
	gbDetailRow = nil
	gbInfoScroll.jump(0)
	// Cached full metadata makes card navigation immediate; refresh incomplete data.
	if !update && m.descriptionText() != "" {
		gbDetailRow = &m
		redraw()
		return
	}
	requestGB(m, update)
}
func backFromGBDetail() {
	p := gbReturnPage
	gbReturnPage = ""
	gbDetailRow = nil
	gbDetailOffset = 0
	gbInfoScroll.jump(0)
	if p != "" && p != "GameBanana" {
		page = p
		refresh()
	}
	redraw()
}
func headerStatus() string {
	if busy {
		if launchAfterRebuild && !busySince.IsZero() {
			return status + "  •  " + time.Since(busySince).Truncate(time.Second).String()
		}
		return status
	}

	return ""
}
