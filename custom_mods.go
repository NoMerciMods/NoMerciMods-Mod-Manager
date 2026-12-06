package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Support unambiguous, existing local dedicated mod directories from the
// documented HOS_MODS config. Do not modify env files or interpret expansion,
// shell syntax, relative paths, shared libraries or custom roots on other volumes.
func configuredLocalMods(root, exe, platform string) (string, error) {
	if os.Getenv("HOS_MODS") != "" {
		return "", fmt.Errorf("Global HOS_MODS override is ambiguous; clear it or use the native loader")
	}
	var selected string
	seen := map[string]bool{}
	for _, d := range []string{root, filepath.Dir(exe)} {
		for _, n := range []string{"longshot_env.txt", "hookshot_env.txt", "ocarina_reborn_env.txt", "heylisten_env.txt", "relink_env.txt", "triforce_env.txt"} {
			p := filepath.Join(d, n)
			if seen[key(p)] || !exists(p) {
				continue
			}
			seen[key(p)] = true
			if err := safeWithin(root, p); err != nil {
				return "", err
			}
			b, e := smallRead(p)
			if e != nil {
				return "", e
			}
			for _, line := range strings.Split(string(b), "\n") {
				k, v, ok := strings.Cut(strings.TrimSpace(strings.TrimPrefix(line, "\ufeff")), "=")
				if !ok || !strings.EqualFold(strings.TrimSpace(k), "HOS_MODS") {
					continue
				}
				v = strings.TrimSpace(v)
				// Only native loader family with documented env-file support.
				if platform != "Longshot" && platform != "Hookshot" {
					return "", fmt.Errorf("Custom HOS_MODS is not verified on this platform")
				}
				if !filepath.IsAbs(v) || strings.ContainsAny(v, "%\"'\x00\r\n") {
					return "", fmt.Errorf("Custom HOS_MODS must be an explicit absolute local path")
				}
				v = filepath.Clean(v)
				name := strings.ToLower(filepath.Base(v))
				// Restrict to a dedicated direct child, not a general data folder.
				if key(filepath.Dir(v)) != key(root) || !validPart(filepath.Base(v)) || !strings.Contains(name, "mod") || strings.HasPrefix(name, "nomercimods_backups") || name == "modcache" || strings.HasPrefix(name, ".") {
					return "", fmt.Errorf("Custom HOS_MODS must be an existing dedicated mod folder directly inside the installation")
				}
				if e := safeWithin(root, v); e != nil {
					return "", e
				}
				if e := safeDir(v); e != nil {
					return "", e
				}
				// A custom folder must contain only package directories or normal loader metadata.
				// It cannot be an individual package's payload root.
				for _, f := range []string{"romfs", "exefs", "cheats", "data", "user", "save", "saves", "profiles", "versions"} {
					if exists(filepath.Join(v, f)) {
						return "", fmt.Errorf("Custom mod folder looks like a game or package data directory")
					}
				}
				if selected != "" && key(selected) != key(v) {
					return "", fmt.Errorf("Conflicting custom mod paths")
				}
				selected = v
			}
		}
	}
	return selected, nil
}
