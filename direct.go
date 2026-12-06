package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

var managedID = regexp.MustCompile(`^(default|p-[0-9a-f]{8})$`)

type directTarget struct{ Exe, Dir, ProfileID, ProfileDir string }

// Launch the already-built game, not the builder or launcher. The runtime
// reads LONGSHOT_PROFILE as an absolute profile directory.
func targetFor(e entry, validPE func(string) bool) (directTarget, error) {
	fail := func(s string) (directTarget, error) {
		return directTarget{}, fmt.Errorf("Cannot start this installation: %s", s)
	}
	if e.Profile == nil || !managedID.MatchString(e.Profile.ID) {
		return fail("select an existing managed profile")
	}
	b, p := e.Build, *e.Profile
	if !b.ManagedProfile || !filepath.IsAbs(b.DataRoot) || !filepath.IsAbs(b.Directory) || !filepath.IsAbs(p.Directory) {
		return fail("invalid managed installation paths")
	}
	root := filepath.Dir(filepath.Dir(b.Directory))
	if key(filepath.Dir(b.Directory)) != key(filepath.Join(root, "builds")) || key(root) != key(filepath.Join(b.DataRoot, "versions", b.InstallationID)) {
		return fail("unexpected installation layout")
	}
	if key(p.Directory) != key(filepath.Join(b.DataRoot, "profiles", p.ID)) {
		return fail("profile path does not match the selected profile")
	}
	if err := safeWithin(b.DataRoot, p.Directory); err != nil {
		return fail("unsafe profile path: " + err.Error())
	}
	if err := safeWithin(b.DataRoot, b.Directory); err != nil {
		return fail("unsafe build path: " + err.Error())
	}
	if err := safeWithin(p.Directory, filepath.Join(p.Directory, "profile.json")); err != nil {
		return fail("unsafe profile metadata")
	}
	raw, err := smallRead(filepath.Join(p.Directory, "profile.json"))
	var profile map[string]json.RawMessage
	if err != nil || json.Unmarshal(raw, &profile) != nil || profile == nil {
		return fail("profile.json is missing or invalid")
	}
	exe := filepath.Join(b.Directory, "longshot.exe")
	if key(b.Executable) != key(exe) || !regular(exe) || !validPE(exe) {
		return fail("built game executable is missing or invalid: " + exe)
	}
	if !regular(filepath.Join(b.Directory, "data", "image.bin")) || !regular(filepath.Join(b.Directory, "data", "longshot_romfs.idx")) {
		return fail("game assets are missing; repair this build in Longshot first")
	}
	return directTarget{exe, b.Directory, p.ID, p.Directory}, nil
}

// Match the launcher's approach of clearing inherited developer overrides.
// Explicitly set the profile and its mod root for this child only; do not change machine or
// user environment, settings files, mod trust, or sandbox configuration.
func gameEnv(parent []string, t directTarget) []string {
	out := make([]string, 0, len(parent)+3)
	for _, v := range parent {
		name, _, _ := strings.Cut(v, "=")
		name = strings.ToUpper(name)
		if strings.HasPrefix(name, "LONGSHOT_") || strings.HasPrefix(name, "RX_") || strings.HasPrefix(name, "A64_") || strings.HasPrefix(name, "HOS_") {
			continue
		}
		out = append(out, v)
	}
	return append(out, "LONGSHOT_PROFILE="+t.ProfileDir, "HOS_MODS="+filepath.Join(t.ProfileDir, "mods"), "LONGSHOT_NO_UPDATE_CHECK=1")
}
