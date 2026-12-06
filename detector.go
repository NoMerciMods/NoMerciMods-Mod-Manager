package main

import (
	"debug/pe"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type Profile struct {
	ID                  string
	Name                string
	Directory           string
	ModsDirectory       string
	ModsDirectoryExists bool
}
type Build struct {
	Version        string
	InstallationID string
	Directory      string
	Executable     string
	Launcher       string
	DataRoot       string
	Profiles       []Profile
	Label          string
	ManagedProfile bool
	DetectionOnly  bool
}
type record struct {
	Builder  string                     `json:"builder"`
	Features []string                   `json:"features"`
	Files    map[string]json.RawMessage `json:"files"`
}

var nightly = regexp.MustCompile(`(?i)^nightly-[0-9]+-[a-f0-9]{7,64}$`)
var stable = regexp.MustCompile(`(?i)^v?[0-9]+\.[0-9]+\.[0-9]+(?:[-+][a-z0-9.-]+)?$`)

func smallRead(path string) ([]byte, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 2<<20+1))
	if len(b) > 2<<20 {
		return nil, os.ErrInvalid
	}
	return b, e
}
func regular(p string) bool {
	s, e := os.Stat(p)
	return e == nil && s.Mode().IsRegular() && s.Size() > 0
}
func dirExists(p string) bool { s, e := os.Stat(p); return e == nil && s.IsDir() }
func peGame(p string) bool {
	f, e := pe.Open(p)
	if e != nil {
		return false
	}
	defer f.Close()
	return f.Machine == pe.IMAGE_FILE_MACHINE_AMD64 && f.Characteristics&0x0002 != 0 && f.Characteristics&0x2000 == 0 && f.OptionalHeader != nil
}
func versionFields(p string) map[string]string {
	m := map[string]string{}
	b, e := smallRead(p)
	if e != nil {
		return m
	}
	for _, l := range strings.Split(strings.TrimPrefix(string(b), "\ufeff"), "\n") {
		k, v, ok := strings.Cut(l, "=")
		if ok {
			m[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return m
}
func canon(p string) string {
	q, e := filepath.EvalSymlinks(p)
	if e == nil {
		p = q
	}
	a, e := filepath.Abs(p)
	if e == nil {
		p = a
	}
	return filepath.Clean(p)
}
func key(p string) string { return strings.ToLower(canon(p)) }
func childDirs(p string) []string {
	es, _ := os.ReadDir(p)
	var out []string
	for _, e := range es {
		if e.IsDir() && e.Type()&os.ModeSymlink == 0 {
			out = append(out, filepath.Join(p, e.Name()))
		}
	}
	return out
}
func roots() []string {
	var out []string
	for _, env := range []string{"LOCALAPPDATA", "APPDATA"} {
		if p := os.Getenv(env); p != "" {
			out = append(out, filepath.Join(p, "Longshot", "data"), filepath.Join(p, "Longshot"), filepath.Join(p, "LongshotLauncher", "data"), filepath.Join(p, "LongshotLauncher"))
		}
	}
	return out
}
func profiles(root string) []Profile {
	out := []Profile{}
	for _, p := range childDirs(filepath.Join(root, "profiles")) {
		b, e := smallRead(filepath.Join(p, "profile.json"))
		if e != nil {
			continue
		}
		var data map[string]json.RawMessage
		if json.Unmarshal(b, &data) != nil || data == nil {
			continue
		}
		id := filepath.Base(p)
		name := ""
		_ = json.Unmarshal(data["name"], &name)
		if name == "" {
			name = id
		}
		mods := filepath.Join(p, "mods")
		out = append(out, Profile{id, name, p, mods, dirExists(mods)})
	}
	return out
}
func detect(roots []string, validPE func(string) bool) []Build {
	seen := map[string]bool{}
	out := []Build{}
	for _, root := range roots {
		if !dirExists(root) {
			continue
		}
		root = canon(root)
		ps := profiles(root)
		for _, v := range childDirs(filepath.Join(root, "versions")) {
			for _, d := range childDirs(filepath.Join(v, "builds")) {
				exe := filepath.Join(d, "longshot.exe")
				if seen[key(exe)] || !regular(exe) || !validPE(exe) {
					continue
				}
				b, e := smallRead(filepath.Join(d, "longshot_build.json"))
				var rec record
				if e != nil || json.Unmarshal(b, &rec) != nil {
					continue
				}
				fields := versionFields(filepath.Join(d, "longshot_version.txt"))
				ver := fields["version"]
				if !nightly.MatchString(ver) && !stable.MatchString(ver) {
					continue
				}
				if rec.Builder == "" || !regular(filepath.Join(d, "data", "image.bin")) || !regular(filepath.Join(d, "data", "longshot_romfs.idx")) {
					continue
				}
				managed := false
				for _, f := range rec.Features {
					if f == "managed_profile_id" || f == "profile" {
						managed = true
					}
				}
				if !managed {
					continue
				}
				launcher := fields["builder"]
				if !filepath.IsAbs(launcher) || !strings.EqualFold(filepath.Base(launcher), "LongshotLauncher.exe") || !regular(launcher) {
					launcher = ""
				}
				seen[key(exe)] = true
				out = append(out, Build{ver, filepath.Base(v), d, exe, launcher, root, ps, "Longshot " + ver, true, true})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Version == out[j].Version {
			return out[i].Directory < out[j].Directory
		}
		return out[i].Version < out[j].Version
	})
	counts := map[string]int{}
	for i := range out {
		counts[out[i].Version]++
		if counts[out[i].Version] > 1 {
			out[i].Label += " #" + itoa(counts[out[i].Version])
		}
	}
	return out
}
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}
