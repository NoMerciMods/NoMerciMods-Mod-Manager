package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestControllerAllTargets(t *testing.T) {
	c, e := parseControllerConfig([]byte("volume=75\n"))
	if e != nil {
		t.Fatal(e)
	}
	for i := range padBindings {
		c.setPad(i, padBindings[i].Default)
	}
	for i := range c.Keys {
		c.setKey(i, "65,66")
	}
	b, e := renderControllerConfig([]byte("volume=75\n"), c)
	if e != nil {
		t.Fatal(e)
	}
	d, e := parseControllerConfig(b)
	if e != nil {
		t.Fatal(e)
	}
	for i, v := range d.Pad {
		if v != padBindings[i].Default {
			t.Fatalf("pad %d: %d", i, v)
		}
	}
	for i, v := range d.Keys {
		if v != "65,66" {
			t.Fatalf("key %d: %q", i, v)
		}
	}
	if !strings.Contains(string(b), "volume=75\n") {
		t.Fatal("lost other option")
	}
}
func TestControllerConfigPreserve(t *testing.T) {
	raw := []byte("\ufeff# Comment\r\nvolume=75\r\npad_a=1\r\nunknown_setting = preserve  \r\npad_b=0\r\nkey_a=65,13\r\n")
	c, e := parseControllerConfig(raw)
	if e != nil {
		t.Fatal(e)
	}
	c.setPad(0, 0)
	b, e := renderControllerConfig(raw, c)
	if e != nil {
		t.Fatal(e)
	}
	want := "\ufeff# Comment\r\nvolume=75\r\npad_a=0\r\nunknown_setting = preserve  \r\npad_b=1\r\nkey_a=65,13\r\n"
	if string(b) != want {
		t.Fatalf("got %q", b)
	}
	if !c.dirty() {
		t.Fatal("not dirty")
	}
}
func TestControllerRejectUnsupported(t *testing.T) {
	for _, raw := range []string{"[Controls]\npad_a=1\n", "pad_a=east\n", "pad_a=99\n", "pad_a=0\nPAD_A=1\n", "key_a=999\n", "key_a=1,2,3\n", "\x00abc"} {
		t.Run(fmt.Sprintf("%q", raw), func(t *testing.T) {
			if _, e := parseControllerConfig([]byte(raw)); e == nil {
				t.Fatal("accepted unsafe schema")
			}
		})
	}
}
func TestControllerSaveBackupAndExternalChange(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "settings.ini")
	raw := []byte("pad_a=1\npad_b=0\nvolume=80\n")
	if e := os.WriteFile(p, raw, 0600); e != nil {
		t.Fatal(e)
	}
	c, _ := parseControllerConfig(raw)
	c.setPad(0, 0)
	backup, e := saveControllerConfig(p, raw, c)
	if e != nil {
		t.Fatal(e)
	}
	old, e := os.ReadFile(backup)
	if e != nil || !bytes.Equal(old, raw) {
		t.Fatal("backup not exact", e)
	}
	now, _ := os.ReadFile(p)
	if string(now) != "pad_a=0\npad_b=1\nvolume=80\n" {
		t.Fatalf("bad save %s", now)
	}
	if _, e := saveControllerConfig(p, raw, c); e == nil {
		t.Fatal("accepted stale write")
	}
	check, _ := os.ReadFile(p)
	if !bytes.Equal(check, now) {
		t.Fatal("stale write changed file")
	}
}
func TestControllerResetBindings(t *testing.T) {
	raw := []byte("pad_a=0\nkey_a=65\nkey_cam_up=66\nother=1\n")
	c, _ := parseControllerConfig(raw)
	c.reset()
	b, e := renderControllerConfig(raw, c)
	if e != nil {
		t.Fatal(e)
	}
	if string(b) != "other=1\n" {
		t.Fatalf("reset changed unrelated settings %q", b)
	}
}
func TestControllerXInputPositions(t *testing.T) {
	if got := physicalMask(0xf3ff, 255, 255); got != ((1<<17)-1)&^(1<<5) {
		t.Fatalf("all inputs %017b", got)
	}
	if physicalMask(0, 40, 40) != 0 {
		t.Fatal("trigger threshold")
	}
	if physicalMask(0x1000, 0, 0) != 1 {
		t.Fatal("face button")
	}
	if physicalMask(0, 41, 0) != 1<<15 {
		t.Fatal("trigger")
	}
}

func TestControllerMappedPreviewAfterSwap(t *testing.T) {
	raw := []byte("pad_a=1\npad_b=0\nvolume=75\n")
	original, _ := parseControllerConfig(raw)
	c := original
	if got := c.mappedMask(1); got != 2 {
		t.Fatalf("before: %b", got)
	}
	c.setPad(0, 0)
	c.compareSaved(original)
	if got := c.mappedMask(1); got != 1 {
		t.Fatalf("after swap: %b", got)
	}
	if got := c.mappedMask(2); got != 2 {
		t.Fatalf("after swap: %b", got)
	}
	if c.changedCount() != 2 {
		t.Fatal("expected both swapped rows")
	}
	if c.mappedMask(1<<3) != 0 {
		t.Fatal("implicit defaults should not claim verified action")
	}
	c.setPad(0, 1)
	c.compareSaved(original)
	if c.dirty() {
		t.Fatal("reverting swap remains dirty")
	}
}
func TestControllerReadbackVerified(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.ini")
	raw := []byte("pad_a=1\npad_b=0\nkey_a=69,13\nvolume=90\n")
	if e := os.WriteFile(p, raw, 0600); e != nil {
		t.Fatal(e)
	}
	c, _ := parseControllerConfig(raw)
	c.setPad(0, 0)
	c.setKey(0, "65")
	expected, e := renderControllerConfig(raw, c)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = saveControllerConfig(p, raw, c); e != nil {
		t.Fatal(e)
	}
	got, e := os.ReadFile(p)
	if e != nil {
		t.Fatal(e)
	}
	verified, e := verifiedControllerReadback(got, expected)
	if e != nil || verified.Pad[0] != 0 || verified.Pad[1] != 1 || verified.Keys[0] != "65" || verified.dirty() {
		t.Fatalf("readback: %+v %v", verified, e)
	}
	if _, e = verifiedControllerReadback(raw, expected); e == nil {
		t.Fatal("stale disk contents accepted")
	}
}
func TestControllerLabels(t *testing.T) {
	for _, v := range []struct{ in, want string }{{"69,13", "E / Enter"}, {"0", "Unbound"}, {"", "Game default"}, {"38", "Up Arrow"}, {"112", "F1"}, {"1", "Mouse Left"}} {
		if got := keyboardName(v.in); got != v.want {
			t.Fatalf("%q: %q", v.in, got)
		}
	}
	if padShortName(-2) != "Game default" || padShortName(0) != "Face: bottom" || padShortName(-1) != "Unbound" {
		t.Fatal("bad pad labels")
	}
}
func TestControllerLayoutFits(t *testing.T) {
	for _, v := range []struct{ w, h int }{{769, 650}, {1009, 819}, {1500, 650}, {1800, 1200}} {
		for _, kb := range []bool{false, true} {
			t.Run(fmt.Sprintf("%dx%d-%t", v.w, v.h, kb), func(t *testing.T) {
				l := controllerGeometry(v.w, 86, v.h, kb)
				if l.RowH < 25 || l.SideW < 160 || l.ArtW < 140 || l.ArtH < 90 {
					t.Fatal("unusable geometry", l)
				}
				if l.ArtX < l.CenterX || l.ArtX+l.ArtW > l.CenterX+l.CenterW || l.ArtY < l.GroupY+l.SystemH {
					t.Fatal("art overlaps panels", l)
				}
				if 3*(l.HeaderH+8)+7*l.RowH+2*l.Gap > l.GroupH {
					t.Fatal("side group overflow", l)
				}
				if kb && l.ArtY+l.ArtH > l.DirectionY {
					t.Fatal("keyboard directions overlap art", l)
				}
				if !kb && l.ArtY+l.ArtH > l.GroupY+l.GroupH {
					t.Fatal("art overflows group", l)
				}
				if l.GroupY+l.GroupH > l.InputY || l.InputY+27 > l.EditorY || l.EditorY+49 > l.Footer || l.Footer > v.h {
					t.Fatal("footer overlap", l)
				}
				if l.ArtX*2+l.ArtW < v.w-1 || l.ArtX*2+l.ArtW > v.w+1 {
					t.Fatal("art not centered", l)
				}
			})
		}
	}
}
func TestControllerGroupsCoverAllBindings(t *testing.T) {
	seen := map[int]bool{}
	for _, groups := range [][][]int{controllerLeftGroups, controllerRightGroups, {controllerSystemGroup, controllerDirectionGroup}} {
		for _, ids := range groups {
			for _, i := range ids {
				if i < 0 || i >= 24 || seen[i] {
					t.Fatal("invalid/duplicate action", i)
				}
				seen[i] = true
			}
		}
	}
	if len(seen) != 24 {
		t.Fatal("missing action", seen)
	}
}

func TestControllerManagedProfilePath(t *testing.T) {
	p := &Profile{Directory: filepath.Join(t.TempDir(), "profile")}
	if got := controllerManagedPath(p); got != filepath.Join(p.Directory, "settings.ini") {
		t.Fatal(got)
	}
	if controllerManagedPath(nil) != "" {
		t.Fatal("unverified profile")
	}
}
func TestControllerPresetSwapAndSave(t *testing.T) {
	raw := []byte("layout_preset=0\nvolume=80\n")
	c, e := parseControllerConfig(raw)
	if e != nil || !recognizedControllerFile(raw, c) {
		t.Fatal(e)
	}
	c.setPad(0, 0)
	out, e := renderControllerConfig(raw, c)
	if e != nil {
		t.Fatal(e)
	}
	d, e := parseControllerConfig(out)
	if e != nil || d.Preset != 3 || d.Pad[0] != 0 || d.Pad[1] != 1 || d.Pad[2] != 3 {
		t.Fatalf("unexpected bindings: %+v %v", d, e)
	}
	if !strings.Contains(string(out), "volume=80\n") {
		t.Fatal("unrelated setting lost")
	}
	d.reset()
	out, e = renderControllerConfig(out, d)
	if e != nil || !strings.Contains(string(out), "layout_preset=0\n") {
		t.Fatalf("reset %s %v", out, e)
	}
}
func TestControllerImplicitSwapWithoutPreset(t *testing.T) {
	c, e := parseControllerConfig([]byte("pad_a=1\n"))
	if e != nil {
		t.Fatal(e)
	}
	c.setPad(0, 0)
	if c.Pad[0] != 0 || c.Pad[1] != 1 {
		t.Fatalf("implicit swap failed: %+v", c.Pad)
	}
}

func TestControllerImmediateRemapLifecycle(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.ini")
	raw := []byte("layout_preset=0\nvolume=83\n")
	if err := os.WriteFile(p, raw, 0600); err != nil {
		t.Fatal(err)
	}
	saved, _ := parseControllerConfig(raw)
	next := saved
	next.setPad(2, 9) // X now receives physical left shoulder; L receives top face.
	cfg, after, backup, err := commitControllerEdit(p, raw, saved, next)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.dirty() || cfg.Pad[2] != 9 || cfg.Pad[4] != 3 || cfg.Preset != 3 {
		t.Fatalf("incorrect saved swap: %+v", cfg)
	}
	if mask := cfg.previewMask(physicalMask(0x100, 0, 0)); mask != 1<<2 {
		t.Fatalf("left shoulder must light X only: %b", mask)
	}
	if mask := cfg.previewMask(physicalMask(0x8000, 0, 0)); mask != 1<<4 {
		t.Fatalf("top face must light L only: %b", mask)
	}
	old, err := os.ReadFile(backup)
	if err != nil || !bytes.Equal(old, raw) {
		t.Fatal("bad original backup", err)
	}
	if !strings.Contains(string(after), "volume=83\n") {
		t.Fatal("unrelated option lost")
	}
	next = cfg
	next.setKey(0, "65")
	cfg2, after2, _, err := commitControllerEdit(p, after, cfg, next)
	if err != nil || cfg2.Keys[0] != "65" || cfg2.dirty() {
		t.Fatal("keyboard auto-save", err)
	}
	next = cfg2
	next.setPad(2, -1)
	cfg3, after3, _, err := commitControllerEdit(p, after2, cfg2, next)
	if err != nil || cfg3.previewMask(1<<9) != 0 {
		t.Fatal("unbind auto-save", err)
	}
	next = cfg3
	next.reset()
	cfg4, after4, _, err := commitControllerEdit(p, after3, cfg3, next)
	if err != nil || cfg4.Preset != 0 || cfg4.Keys[0] != "" || cfg4.previewMask(1<<9) != 1<<4 {
		t.Fatal("reset auto-save", err)
	}
	if string(after4) != "layout_preset=0\nvolume=83\n" {
		t.Fatal(string(after4))
	}
	_, _, backup, err = commitControllerEdit(p, after4, cfg4, cfg4)
	if err != nil || backup != "" {
		t.Fatal("no-op creates backup", err)
	}
}

func TestControllerImmediateRemapRejectsExternalEdits(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.ini")
	raw := []byte("pad_a=1\npad_b=0\n")
	if err := os.WriteFile(p, raw, 0600); err != nil {
		t.Fatal(err)
	}
	saved, _ := parseControllerConfig(raw)
	next := saved
	next.setPad(0, 0)
	external := []byte("pad_a=3\npad_b=0\nvolume=70\n")
	if err := os.WriteFile(p, external, 0600); err != nil {
		t.Fatal(err)
	}
	cfg, returned, backup, err := commitControllerEdit(p, raw, saved, next)
	if err == nil || cfg != saved || !bytes.Equal(returned, raw) || backup != "" {
		t.Fatal("failed edit must retain last verified state")
	}
	got, _ := os.ReadFile(p)
	if !bytes.Equal(got, external) {
		t.Fatal("external settings overwritten")
	}
}

func TestControllerMappedPreviewAllActions(t *testing.T) {
	c, _ := parseControllerConfig([]byte("layout_preset=0\n"))
	for i, b := range padBindings {
		if got := c.previewMask(1 << uint(b.Default)); got != 1<<uint(i) {
			t.Fatalf("default %s: %b", b.Label, got)
		}
	}
	c.setPad(2, 9)
	if c.previewMask((1<<9)|(1<<3)) != (1<<2)|(1<<4) {
		t.Fatal("multiple mapped actions")
	}
	c.setPad(2, -1)
	if c.previewMask(1<<9) != 0 {
		t.Fatal("unbound input lights an action")
	}
}
