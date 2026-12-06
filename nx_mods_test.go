package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNX2ModINIAdapter(t *testing.T) {
	r := t.TempDir()
	put(t, filepath.Join(r, "nx2navi.exe"), "fixture")
	original := "[graphics]\r\n# keep this\r\nvsync = 1\r\n[mods]\r\nmods_order = B|A\r\nmods_disabled = A\r\n[controls]\r\nfoo=bar\r\n"
	p := filepath.Join(r, "nx2navi.ini")
	put(t, p, original)
	put(t, filepath.Join(r, "mods", "A", "romfs", "a"), "a")
	put(t, filepath.Join(r, "mods", "B", "romfs", "b"), "b")
	tgt, e := resolveTarget(r, "NX2navi")
	if e != nil {
		t.Fatal(e)
	}
	ms, e := scan(tgt)
	if e != nil || len(ms) != 2 || ms[0].Rel != "B" || ms[1].Enabled {
		t.Fatal(ms, e)
	}
	if e = tgt.toggle(ms[1]); e != nil {
		t.Fatal(e)
	}
	ms, e = scan(tgt)
	if e != nil || !ms[1].Enabled {
		t.Fatal(ms, e)
	}
	if e = tgt.reorder(ms, 1, -1); e != nil {
		t.Fatal(e)
	}
	ms, e = scan(tgt)
	if e != nil || ms[0].Rel != "A" {
		t.Fatal(ms, e)
	}
	b, _ := os.ReadFile(p)
	s := string(b)
	if !strings.Contains(s, "[graphics]\r\n# keep this\r\nvsync = 1\r\n") || !strings.Contains(s, "[controls]\r\nfoo=bar\r\n") || exists(filepath.Join(r, "mods.json")) {
		t.Fatal(s)
	}
}
func TestNX2AmbiguousINIRefusal(t *testing.T) {
	r := t.TempDir()
	put(t, filepath.Join(r, "nx2navi.exe"), "fixture")
	p := filepath.Join(r, "nx2navi.ini")
	raw := "[mods]\nmods_disabled = A,B\n"
	put(t, p, raw)
	tgt, e := resolveTarget(r, "NX2navi")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = readNXMods(tgt); e == nil {
		t.Fatal("ambiguous list accepted")
	}
	b, _ := os.ReadFile(p)
	if string(b) != raw {
		t.Fatal("settings changed")
	}
}
func TestAdditionalNativeForkDetection(t *testing.T) {
	r := t.TempDir()
	put(t, filepath.Join(r, "HeyListen", "heylisten.exe"), "fixture")
	put(t, filepath.Join(r, "ReLink", "bin", "relink-game.exe"), "fixture")
	ts := nativeTargets([]string{r}, accept)
	if len(ts) != 2 || ts[0].Platform != "HeyListen" || ts[1].Platform != "ReLink" {
		t.Fatal(ts)
	}
}
