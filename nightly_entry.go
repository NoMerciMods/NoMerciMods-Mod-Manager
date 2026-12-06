package main

import (
	"fmt"
	"path/filepath"
	"strings"
)

type entry struct {
	Build   Build
	Profile *Profile
}

func entries(builds []Build) []entry {
	out := []entry{}
	for _, b := range builds {
		if len(b.Profiles) == 0 {
			out = append(out, entry{Build: b})
			continue
		}
		for _, p := range b.Profiles {
			q := p
			out = append(out, entry{b, &q})
		}
	}
	return out
}
func (e entry) title() string {
	if e.Profile == nil {
		return e.Build.Label + " | No profile found"
	}
	return e.Build.Label + " | " + e.Profile.Name + " (" + e.Profile.ID + ")"
}
func (e entry) details() string {
	p := "No profile verified.\r\n"
	if e.Profile != nil {
		p = fmt.Sprintf("Profile: %s (%s)\r\nMods: %s\r\n", e.Profile.Name, e.Profile.ID, e.Profile.ModsDirectory)
		if !e.Profile.ModsDirectoryExists {
			p += "Mods folder does not exist.\r\n"
		}
	}
	return fmt.Sprintf("Build: %s\r\nInstallation ID: %s\r\nExecutable: %s\r\n%sLauncher: %s\r\n\r\nStart Game runs the built game directly with the selected profile and its mods, without opening the launcher or builder. Install ZIP / LSMOD uses Longshot’s own import command; code mods may require approval and a rebuild in the official launcher.", e.Build.Version, e.Build.InstallationID, e.Build.Executable, p, e.Build.Launcher)
}
func sameEntry(a, b entry) bool {
	if !strings.EqualFold(a.Build.Executable, b.Build.Executable) {
		return false
	}
	if a.Profile == nil || b.Profile == nil {
		return a.Profile == nil && b.Profile == nil
	}
	return strings.EqualFold(a.Profile.Directory, b.Profile.Directory)
}

// The Settings picker represents physical installations, not logical save profiles.
// A managed installation launches its default executable and uses the default
// physical profile even when another logical game is active. Preserve separate
// installations with identical version strings and independent data roots.
func installationEntries(all []entry) []entry {
	type identity struct{ root, id string }
	indexes := map[identity]int{}
	out := []entry{}
	rank := func(e entry) int {
		n := 0
		if strings.EqualFold(filepath.Base(e.Build.Directory), "default") {
			n += 2
		}
		if e.Profile != nil && e.Profile.ID == "default" {
			n++
		}
		return n
	}
	for _, e := range all {
		id := identity{key(e.Build.DataRoot), strings.ToLower(e.Build.InstallationID)}
		if i, ok := indexes[id]; ok {
			if rank(e) > rank(out[i]) {
				out[i] = e
			}
		} else {
			indexes[id] = len(out)
			out = append(out, e)
		}
	}
	counts := map[string]int{}
	for i := range out {
		e := &out[i]
		if rank(*e) != 3 {
			e.Profile = nil
		}
		base := "Longshot " + e.Build.Version
		counts[base]++
		e.Build.Label = base
		if counts[base] > 1 {
			e.Build.Label += " #" + itoa(counts[base])
		}
	}
	return out
}
