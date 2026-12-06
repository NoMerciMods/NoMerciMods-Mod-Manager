package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestActualTrainerPatchLifecycle(t *testing.T) {
	dir := os.Getenv("NMM_TRAINER_PATCH_FIXTURES")
	if dir == "" {
		t.Skip("Exact trainer archives not supplied")
	}
	names := []string{"NoMerciMods_Trainer_v0.2.0_Nightly_Test.zip", "NoMerciMods_Trainer_v0.3.0_Nightly_Prototype.zip", "NoMerciMods_Trainer_v0.4.0_Nightly_Prototype.zip"}
	e, d := directFixture(t)
	// The old package has the official escaped directory name and was not
	// installed by this manager. Preserve even its disabled and trust records.
	list := `{"mods":[{"id":"local/local~nomercimods-trainer","enabled":false,"granted":["exefs"],"accepted":"old"},{"id":"local/other","enabled":true,"opaque":42}],"cheats":{"other":true},"trust":{"other":"keep"}}`
	lp := filepath.Join(d.ProfileDir, "mods.json")
	nightPut(t, lp, list)
	old := filepath.Join(e.Profile.ModsDirectory, "local~nomercimods-trainer")
	if err := ensureDir(e.Profile.ModsDirectory); err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	if err := unpackArchive(filepath.Join(dir, names[0]), tmp); err != nil {
		t.Fatal(err)
	}
	roots := modRoots(tmp)
	if len(roots) != 1 {
		t.Fatal(roots)
	}
	if err := copyTree(roots[0], old); err != nil {
		t.Fatal(err)
	}
	ms, err := managedMods(e)
	if err != nil || len(ms) != 1 || ms[0].Enabled {
		t.Fatal(ms, err)
	}
	if err = removeTrainerPatch(e, ms[0]); err != nil {
		t.Fatal(err)
	}
	if exists(old) || !codeChangePending(e) {
		t.Fatal("old package not removed or rebuild not marked")
	}
	b, _ := os.ReadFile(lp)
	if string(b) != list {
		t.Fatal("list changed")
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			archive := filepath.Join(dir, name)
			p, cleanup, _, err := prepareVariantFor(archive, nil, "Longshot Nightly")
			if err != nil {
				t.Fatal(err)
			}
			defer cleanup()
			tmp := t.TempDir()
			if err = unpackArchive(p, tmp); err != nil {
				t.Fatal(err)
			}
			roots := modRoots(tmp)
			if len(roots) != 1 {
				t.Fatal(roots)
			}
			if !trainerPatchManifest(roots[0]) {
				t.Fatal("not routed as Trainer")
			}
			want, err := inspectTrainerPatch(roots[0])
			if err != nil {
				t.Fatal(err)
			}
			if err = stageTrainerPatch(e, roots[0]); err != nil {
				t.Fatal(err)
			}
			if err = stageTrainerPatch(e, roots[0]); err == nil {
				t.Fatal("duplicate accepted")
			}
			got, err := inspectTrainerPatch(old)
			if err != nil {
				t.Fatal(err)
			}
			for f, b := range want {
				if !bytes.Equal(got[f], b) {
					t.Fatal(f)
				}
			}
			raw, _ := os.ReadFile(lp)
			if string(raw) != list {
				t.Fatal("list or trust changed")
			}
			ms, err := managedMods(e)
			if err != nil || len(ms) != 1 || ms[0].Enabled {
				t.Fatal(ms, err)
			}
			if err = patchStateFallback(e, ms[0], "enable"); err != nil {
				t.Fatal(err)
			}
			ms, err = managedMods(e)
			if err != nil || !ms[0].Enabled {
				t.Fatal(ms, err)
			}
			if err = patchStateFallback(e, ms[0], "disable"); err != nil {
				t.Fatal(err)
			}
			// Switches may reformat JSON; all opaque approval fields remain.
			raw, _ = os.ReadFile(lp)
			for _, s := range []string{"granted", "accepted", "old", "opaque", "cheats", "trust", "keep"} {
				if !bytes.Contains(raw, []byte(s)) {
					t.Fatal("lost", s)
				}
			}
			if err = removeTrainerPatch(e, ms[0]); err != nil {
				t.Fatal(err)
			}
			if exists(old) {
				t.Fatal("not removed")
			}
			list = string(raw)
		})
	}
}
func TestTrainerPatchRejectsBadIPS(t *testing.T) {
	for _, b := range [][]byte{nil, []byte("IPS32EEOF"), []byte("IPS32\x00\x00\x00\x01\x00\x05\x01EEOF")} {
		if validTrainerIPS(b) {
			t.Fatal("accepted broken patch")
		}
	}
}

func TestTrainerRemovalOfDamagedInstall(t *testing.T) {
	e, _ := directFixture(t)
	root := filepath.Join(e.Profile.ModsDirectory, "local~nomercimods-trainer")
	nightPut(t, filepath.Join(root, "mod.json"), `{"id":"local/nomercimods-trainer","version":"0.2.0","extra_metadata":true}`)
	nightPut(t, filepath.Join(root, "exefs", "damaged.ips"), "bad bytes")
	other := filepath.Join(e.Profile.ModsDirectory, "other", "romfs", "test.zs")
	nightPut(t, other, "keep")
	ms, err := managedMods(e)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range ms {
		if m.NativeID == trainerID {
			if err = removeTrainerPatch(e, m); err != nil {
				t.Fatal(err)
			}
		}
	}
	if exists(root) || !exists(other) || !codeChangePending(e) {
		t.Fatal("failed targeted removal")
	}
}
func TestTrainerLegacyDisabledAlias(t *testing.T) {
	e, d := directFixture(t)
	src := t.TempDir()
	nightPut(t, filepath.Join(src, "mod.json"), `{"id":"local/nomercimods-trainer","name":"Trainer","version":"0.2.0","game":{"builds":["`+cheatBuild+`"]}}`)
	nightPut(t, filepath.Join(src, "exefs", cheatBuild+".ips"), "IPS32\x00\x00\x00\x01\x00\x01\x01EEOF")
	lp := filepath.Join(d.ProfileDir, "mods.json")
	nightPut(t, lp, `{"mods":[{"id":"local/nomercimods-trainer","enabled":false,"granted":["exefs"]}]}`)
	if err := stageTrainerPatch(e, src); err != nil {
		t.Fatal(err)
	}
	ms, err := managedMods(e)
	if err != nil || len(ms) != 1 || ms[0].Enabled {
		t.Fatal(ms, err)
	}
	b, _ := os.ReadFile(lp)
	if !bytes.Contains(b, []byte("local/local~nomercimods-trainer")) || !bytes.Contains(b, []byte("granted")) {
		t.Fatal(string(b))
	}
}
