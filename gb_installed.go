package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type gbReceipt struct {
	ID                 int
	Version, Rel, File string
	Variant            string
}
type gbReceipts map[string]gbReceipt

const receiptName = ".nomercimods-gamebanana.json"

func readGBReceipts(root string) (gbReceipts, error) {
	r := gbReceipts{}
	if root == "" {
		return r, nil
	}
	p := filepath.Join(root, receiptName)
	if !exists(p) {
		return r, nil
	}
	if _, err := safeInfo(p); err != nil {
		return nil, err
	}
	b, err := smallRead(p)
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(b, &r); err != nil || r == nil {
		return nil, fmt.Errorf("Cannot read GameBanana install records")
	}
	return r, nil
}
func saveGBReceipt(root string, r gbReceipt) error {
	if err := safeDir(root); err != nil {
		return err
	}
	rs, err := readGBReceipts(root)
	if err != nil {
		return err
	}
	rs[r.Rel] = r
	b, err := json.MarshalIndent(rs, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(filepath.Join(root, receiptName), b)
}

var versionPattern = regexp.MustCompile(`(?i)^v?([0-9]+(?:\.[0-9]+){0,5})$`)

func versionParts(s string) ([]int, bool) {
	m := versionPattern.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return nil, false
	}
	var out []int
	for _, p := range strings.Split(m[1], ".") {
		n, e := strconv.Atoi(p)
		if e != nil {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}
func newerGB(remote, local string) bool {
	a, ok := versionParts(remote)
	b, ok2 := versionParts(local)
	if !ok || !ok2 {
		return false
	}
	for i := 0; i < len(a) || i < len(b); i++ {
		x, y := 0, 0
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			return x > y
		}
	}
	return false
}

var gbSuffix = regexp.MustCompile(`(?i)[ _.-]+v[0-9]+(?:\.[0-9]+)*$`)
var gbPunct = regexp.MustCompile(`[^a-z0-9]+`)

func gbNameKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(s, "local~")
	s = strings.TrimPrefix(s, "local/")
	s = strings.TrimLeft(s, "_-.")
	s = strings.TrimPrefix(s, "nomercimods_")
	s = gbSuffix.ReplaceAllString(s, "")
	return gbPunct.ReplaceAllString(s, "")
}

// Match saved IDs first. Legacy exact names are recognized but are not used for destructive updates.
func gbMatch(m gbMod, mods []Mod, receipts gbReceipts) (Mod, gbReceipt, bool) {
	for _, v := range mods {
		if r, ok := receipts[v.Rel]; ok && r.ID == m.ID && m.ID > 0 {
			return v, r, true
		}
	}
	n := gbNameKey(m.Name)
	if n == "" {
		return Mod{}, gbReceipt{}, false
	}
	var matches []Mod
	for _, v := range mods {
		if r, ok := receipts[v.Rel]; ok && r.ID != m.ID {
			continue
		}
		if n == gbNameKey(v.Name) || n == gbNameKey(filepath.Base(v.Rel)) {
			matches = append(matches, v)
		}
	}
	if len(matches) == 1 {
		return matches[0], gbReceipt{}, true
	}
	if len(matches) > 1 {
		return Mod{}, gbReceipt{}, true
	}
	return Mod{}, gbReceipt{}, false
}
func gbState(m gbMod, mods []Mod, receipts gbReceipts) (string, Mod, gbReceipt) {
	v, r, ok := gbMatch(m, mods, receipts)
	if !ok {
		return "Install", v, r
	}
	if r.ID != 0 && newerGB(m.Version, r.Version) {
		return "Update", v, r
	}
	return "Installed", v, r
}
func newGBMod(before, after []Mod) (Mod, error) {
	seen := map[string]bool{}
	for _, m := range before {
		seen[strings.ToLower(m.Rel)] = true
	}
	var found []Mod
	for _, m := range after {
		if !seen[strings.ToLower(m.Rel)] {
			found = append(found, m)
		}
	}
	if len(found) != 1 {
		return Mod{}, fmt.Errorf("Cannot identify the newly installed mod unambiguously")
	}
	return found[0], nil
}
