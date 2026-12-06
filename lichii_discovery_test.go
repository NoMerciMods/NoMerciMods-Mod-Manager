package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLichiiVersionDiscovery(t *testing.T) {
	r := t.TempDir()
	app := filepath.Join(r, "AppData")
	games := filepath.Join(r, "Games")
	shared := filepath.Join(app, "Lichii", "load", ootTitleID)
	portable := filepath.Join(games, "Switch2 Emulator", "Lichii v1.2", "user", "load", strings.ToUpper(ootTitleID))
	for _, p := range []string{shared, portable, filepath.Join(games, "Lichii v0.8", "user", "load", "wrong-title")} {
		if err := os.MkdirAll(p, 0755); err != nil {
			t.Fatal(err)
		}
	}
	makeExe := func(parts ...string) string {
		p := filepath.Join(parts...)
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("fixture"), 0644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	a := makeExe(games, "Switch2 Emulator", "Lichii v1.0", "lichii.exe")
	b := makeExe(games, "Switch2 Emulator", "Lichii v1.1", "bin", "lichii-qt.exe")
	c := makeExe(games, "Switch2 Emulator", "Lichii v1.2", "lichii.exe")
	makeExe(games, "Lichii v0.8", "lichii.exe") // explicit portable root, wrong title: no fallback
	makeExe(games, "Lichii installer.exe")
	makeExe(games, "Lichii 1.0 updater.exe")
	makeExe(games, "unrelated.exe")
	bad := makeExe(games, "Lichii v0.7", "lichii.exe")
	out := lichiiTargets([]string{games, r, games}, emulatorTargets([]string{app}), func(p string) bool { return p != bad })
	if len(out) != 3 {
		t.Fatalf("expected three distinct builds: %+v", out)
	}
	byExe := map[string]Target{}
	for _, v := range out {
		byExe[v.Exe] = v
	}
	for _, exe := range []string{a, b} {
		v := byExe[exe]
		if v.Mods != shared || !strings.Contains(targetLabel(v), "shared mods") {
			t.Fatal(v, targetLabel(v))
		}
	}
	v := byExe[c]
	if v.Mods != portable || strings.Contains(targetLabel(v), "shared mods") {
		t.Fatal(v, targetLabel(v))
	}
	if sameTarget(byExe[a], byExe[b]) || targetIdentity(byExe[a]) == targetIdentity(byExe[b]) {
		t.Fatal("shared folder merged builds")
	}
	if targetLabel(byExe[a]) == targetLabel(byExe[b]) {
		t.Fatal("identical labels")
	}
}
func TestLichiiDiscoveryNoGuessWithoutModRoot(t *testing.T) {
	r := t.TempDir()
	p := filepath.Join(r, "lichii.exe")
	os.WriteFile(p, []byte("fixture"), 0644)
	if got := lichiiTargets([]string{r}, nil, func(string) bool { return true }); len(got) != 0 {
		t.Fatal(got)
	}
	if exists(filepath.Join(r, "load")) {
		t.Fatal("scanner created directories")
	}
}
